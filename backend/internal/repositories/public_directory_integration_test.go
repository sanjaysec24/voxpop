package repositories_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"voxpop/backend/internal/handlers"
	"voxpop/backend/internal/models"
	"voxpop/backend/internal/repositories"
	"voxpop/backend/internal/routes"
	"voxpop/backend/internal/services"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestPublicPollDirectoryIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mongoURI := os.Getenv("MONGODB_URI")
	if mongoURI == "" {
		mongoURI = "mongodb://localhost:27017"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := mongo.Connect(options.Client().ApplyURI(mongoURI))
	if err != nil {
		t.Fatalf("MongoDB connect error: %v", err)
	}
	defer func() {
		_ = client.Disconnect(context.Background())
	}()
	if err := client.Ping(ctx, nil); err != nil {
		t.Fatalf("MongoDB not reachable: %v", err)
	}

	db := client.Database("voxpop_integration_test")
	userRepo := repositories.NewUserRepository(db)
	pollRepo := repositories.NewPollRepository(db)
	voteRepo := repositories.NewVoteRepository(db)
	_ = userRepo.EnsureIndexes(ctx)
	_ = pollRepo.EnsureIndexes(ctx)
	_ = voteRepo.EnsureIndexes(ctx)

	ts := time.Now().UnixNano()
	creator := &models.User{
		Name:         "Directory Creator",
		Email:        fmt.Sprintf("dir_%d@example.com", ts),
		PasswordHash: "hashed",
	}
	if err := userRepo.Create(ctx, creator); err != nil {
		t.Fatalf("userRepo.Create failed: %v", err)
	}

	future := time.Now().UTC().Add(2 * time.Hour)
	past := time.Now().UTC().Add(-2 * time.Hour)
	pubNow := time.Now().UTC()

	livePoll := &models.Poll{
		OwnerID:     creator.ID,
		Question:    fmt.Sprintf("Live Dir Poll %d", ts),
		Description: "Searchable keyword alpha",
		Options:     []models.PollOption{{ID: "o1", Text: "A"}, {ID: "o2", Text: "B"}},
		Slug:        fmt.Sprintf("dir-live-%d", ts),
		Status:      models.PollStatusPublished,
		ExpiresAt:   &future,
		PublishedAt: &pubNow,
	}
	expiredPoll := &models.Poll{
		OwnerID:     creator.ID,
		Question:    fmt.Sprintf("Expired Dir Poll %d", ts),
		Options:     []models.PollOption{{ID: "o1", Text: "A"}, {ID: "o2", Text: "B"}},
		Slug:        fmt.Sprintf("dir-exp-%d", ts),
		Status:      models.PollStatusPublished,
		ExpiresAt:   &past,
		PublishedAt: &pubNow,
	}
	draftPoll := &models.Poll{
		OwnerID:  creator.ID,
		Question: fmt.Sprintf("Draft Dir Poll %d", ts),
		Options:  []models.PollOption{{ID: "o1", Text: "A"}, {ID: "o2", Text: "B"}},
		Slug:     fmt.Sprintf("dir-draft-%d", ts),
		Status:   models.PollStatusDraft,
	}
	deletedPoll := &models.Poll{
		OwnerID:  creator.ID,
		Question: fmt.Sprintf("Deleted Dir Poll %d", ts),
		Options:  []models.PollOption{{ID: "o1", Text: "A"}, {ID: "o2", Text: "B"}},
		Slug:     fmt.Sprintf("dir-del-%d", ts),
		Status:   models.PollStatusDeleted,
	}

	for _, p := range []*models.Poll{livePoll, expiredPoll, draftPoll, deletedPoll} {
		if err := pollRepo.Create(ctx, p); err != nil {
			t.Fatalf("pollRepo.Create failed: %v", err)
		}
	}

	// Add 2 votes to livePoll.
	for i := 0; i < 2; i++ {
		err := voteRepo.Create(ctx, &models.Vote{
			PollID:    livePoll.ID,
			OptionIDs: []string{"o1"},
			VoterID:   fmt.Sprintf("voter_%d_%d", ts, i),
		})
		if err != nil {
			t.Fatalf("voteRepo.Create failed: %v", err)
		}
	}

	defer func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = db.Collection("users").DeleteOne(cleanCtx, bson.M{"_id": creator.ID})
		_, _ = db.Collection("polls").DeleteMany(cleanCtx, bson.M{"owner_id": creator.ID})
		_, _ = db.Collection("votes").DeleteMany(cleanCtx, bson.M{"poll_id": livePoll.ID})
	}()

	pollService := services.NewPollService(pollRepo, "http://localhost:3000").WithDirectoryDeps(voteRepo, userRepo)
	pollHandler := handlers.NewPollHandler(pollService)

	router := gin.New()
	routes.RegisterRoutes(router, nil, pollHandler, nil, nil, nil, nil, nil)

	// 1. Public access without JWT, search for unique timestamp, status=live excludes draft, deleted, and expired.
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/public/polls?status=live&search=%d&sort=most_voted", ts), nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	raw := rec.Body.String()
	if strings.Contains(raw, creator.Email) {
		t.Fatalf("public directory must never expose creator email: %s", raw)
	}

	var resp struct {
		Success bool                               `json:"success"`
		Data    models.PublicPollDirectoryResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if resp.Data.Pagination.Total != 1 || len(resp.Data.Polls) != 1 {
		t.Fatalf("expected exactly 1 live poll, got %+v", resp.Data)
	}
	got := resp.Data.Polls[0]
	if got.ID != livePoll.ID.Hex() || got.TotalVotes != 2 || got.CreatorName != "Directory Creator" {
		t.Fatalf("unexpected directory item: %+v", got)
	}

	// 2. status=closed includes expired published poll.
	reqClosed := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/public/polls?status=closed&search=%d", ts), nil)
	recClosed := httptest.NewRecorder()
	router.ServeHTTP(recClosed, reqClosed)
	if recClosed.Code != http.StatusOK {
		t.Fatalf("expected 200 for closed filter, got %d", recClosed.Code)
	}
	var respClosed struct {
		Data models.PublicPollDirectoryResponse `json:"data"`
	}
	_ = json.Unmarshal(recClosed.Body.Bytes(), &respClosed)
	if respClosed.Data.Pagination.Total != 1 || !respClosed.Data.Polls[0].IsExpired {
		t.Fatalf("expected 1 expired poll in closed filter, got %+v", respClosed.Data)
	}

	// 3. Search by creator name (case-insensitive) finds livePoll.
	creator2 := &models.User{
		Name:         fmt.Sprintf("CommunityCreator_%d", ts),
		Email:        fmt.Sprintf("dir2_%d@example.com", ts),
		PasswordHash: "hashed",
	}
	if err := userRepo.Create(ctx, creator2); err != nil {
		t.Fatalf("userRepo.Create creator2 failed: %v", err)
	}
	otherPoll := &models.Poll{
		OwnerID:     creator2.ID,
		Question:    fmt.Sprintf("Other Creator Poll %d", ts),
		Options:     []models.PollOption{{ID: "o1", Text: "Yes"}, {ID: "o2", Text: "No"}},
		Slug:        fmt.Sprintf("dir-other-%d", ts),
		Status:      models.PollStatusPublished,
		PublishedAt: &pubNow,
	}
	if err := pollRepo.Create(ctx, otherPoll); err != nil {
		t.Fatalf("pollRepo.Create otherPoll failed: %v", err)
	}
	for i := 0; i < 5; i++ {
		if err := voteRepo.Create(ctx, &models.Vote{
			PollID:    otherPoll.ID,
			OptionIDs: []string{"o1"},
			VoterID:   fmt.Sprintf("voter2_%d_%d", ts, i),
		}); err != nil {
			t.Fatalf("voteRepo.Create otherPoll failed: %v", err)
		}
	}
	defer func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = db.Collection("users").DeleteOne(cleanCtx, bson.M{"_id": creator2.ID})
		_, _ = db.Collection("polls").DeleteMany(cleanCtx, bson.M{"owner_id": creator2.ID})
		_, _ = db.Collection("votes").DeleteMany(cleanCtx, bson.M{"poll_id": otherPoll.ID})
	}()

	reqByCreator := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/public/polls?status=live&search=communitycreator_%d", ts), nil)
	recByCreator := httptest.NewRecorder()
	router.ServeHTTP(recByCreator, reqByCreator)
	if recByCreator.Code != http.StatusOK {
		t.Fatalf("expected 200 searching by creator name, got %d", recByCreator.Code)
	}
	var respCreator struct {
		Data models.PublicPollDirectoryResponse `json:"data"`
	}
	_ = json.Unmarshal(recByCreator.Body.Bytes(), &respCreator)
	if respCreator.Data.Pagination.Total != 1 || respCreator.Data.Polls[0].ID != otherPoll.ID.Hex() {
		t.Fatalf("expected otherPoll when searching by creator name, got %+v", respCreator.Data)
	}

	// 4. Search by full public URL (/p/:slug) resolves to exact poll.
	fullURL := fmt.Sprintf("http://localhost:3000/p/%s?utm=share", livePoll.Slug)
	reqByURL := httptest.NewRequest(http.MethodGet, "/api/public/polls?status=all&search="+fullURL, nil)
	recByURL := httptest.NewRecorder()
	router.ServeHTTP(recByURL, reqByURL)
	if recByURL.Code != http.StatusOK {
		t.Fatalf("expected 200 searching by URL, got %d", recByURL.Code)
	}
	var respURL struct {
		Data models.PublicPollDirectoryResponse `json:"data"`
	}
	_ = json.Unmarshal(recByURL.Body.Bytes(), &respURL)
	if respURL.Data.Pagination.Total != 1 || respURL.Data.Polls[0].Slug != livePoll.Slug {
		t.Fatalf("expected livePoll when searching by full /p/:slug URL, got %+v", respURL.Data)
	}

	// 5. Most-voted ranking across multiple creators orders 5 votes before 2 votes.
	reqRanked := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/public/polls?status=live&search=%d&sort=most_voted", ts), nil)
	recRanked := httptest.NewRecorder()
	router.ServeHTTP(recRanked, reqRanked)
	if recRanked.Code != http.StatusOK {
		t.Fatalf("expected 200 on ranked query, got %d", recRanked.Code)
	}
	var respRanked struct {
		Data models.PublicPollDirectoryResponse `json:"data"`
	}
	_ = json.Unmarshal(recRanked.Body.Bytes(), &respRanked)
	if len(respRanked.Data.Polls) != 2 ||
		respRanked.Data.Polls[0].TotalVotes != 5 ||
		respRanked.Data.Polls[1].TotalVotes != 2 {
		t.Fatalf("expected [5 votes, 2 votes] ordering, got %+v", respRanked.Data.Polls)
	}
}

func TestExtractSlugFromSearch(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"http://localhost:3000/p/abc123xyz", "abc123xyz"},
		{"https://voxpop.app/p/abc123xyz?ref=copy#top", "abc123xyz"},
		{"/p/my-poll-slug/", "my-poll-slug"},
		{"regular search query", ""},
	}
	for _, tc := range cases {
		if got := repositories.ExtractSlugFromSearch(tc.input); got != tc.want {
			t.Fatalf("ExtractSlugFromSearch(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
