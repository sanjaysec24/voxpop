package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"voxpop/backend/internal/handlers"
	"voxpop/backend/internal/middleware"
	"voxpop/backend/internal/models"
	"voxpop/backend/internal/repositories"
	"voxpop/backend/internal/routes"
	"voxpop/backend/internal/services"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type inMemoryPollRepo struct {
	mu    sync.Mutex
	polls map[bson.ObjectID]*models.Poll
	slugs map[string]bson.ObjectID
}

func newInMemoryPollRepo() *inMemoryPollRepo {
	return &inMemoryPollRepo{
		polls: make(map[bson.ObjectID]*models.Poll),
		slugs: make(map[string]bson.ObjectID),
	}
}

func (r *inMemoryPollRepo) Create(_ context.Context, poll *models.Poll) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.slugs[poll.Slug]; exists {
		return repositories.ErrDuplicateSlug
	}

	now := time.Now().UTC()
	poll.ID = bson.NewObjectID()
	poll.CreatedAt = now
	poll.UpdatedAt = now

	stored := *poll
	stored.Options = append([]models.PollOption(nil), poll.Options...)
	r.polls[poll.ID] = &stored
	r.slugs[poll.Slug] = poll.ID
	return nil
}

func (r *inMemoryPollRepo) FindByID(_ context.Context, id bson.ObjectID) (*models.Poll, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	poll, exists := r.polls[id]
	if !exists || poll.Status == models.PollStatusDeleted {
		return nil, nil
	}
	copyPoll := *poll
	copyPoll.Options = append([]models.PollOption(nil), poll.Options...)
	return &copyPoll, nil
}

func (r *inMemoryPollRepo) FindBySlug(_ context.Context, slug string) (*models.Poll, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	id, exists := r.slugs[slug]
	if !exists {
		return nil, nil
	}
	poll := r.polls[id]
	if poll == nil || poll.Status != models.PollStatusPublished {
		return nil, nil
	}
	copyPoll := *poll
	copyPoll.Options = append([]models.PollOption(nil), poll.Options...)
	return &copyPoll, nil
}

func (r *inMemoryPollRepo) FindByOwner(_ context.Context, ownerID bson.ObjectID, status models.PollStatus, page, limit int) ([]models.Poll, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var matched []models.Poll
	for _, p := range r.polls {
		if p.OwnerID != ownerID {
			continue
		}
		if status != "" {
			if p.Status != status {
				continue
			}
		} else if p.Status == models.PollStatusDeleted {
			continue
		}
		copyPoll := *p
		matched = append(matched, copyPoll)
	}

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].CreatedAt.After(matched[j].CreatedAt)
	})

	start := (page - 1) * limit
	if start >= len(matched) {
		return []models.Poll{}, nil
	}
	end := start + limit
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], nil
}

func (r *inMemoryPollRepo) CountByOwner(_ context.Context, ownerID bson.ObjectID, status models.PollStatus) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var count int64
	for _, p := range r.polls {
		if p.OwnerID != ownerID {
			continue
		}
		if status != "" {
			if p.Status != status {
				continue
			}
		} else if p.Status == models.PollStatusDeleted {
			continue
		}
		count++
	}
	return count, nil
}

func (r *inMemoryPollRepo) Update(_ context.Context, poll *models.Poll) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	existing, exists := r.polls[poll.ID]
	if !exists || existing.OwnerID != poll.OwnerID || existing.Status != models.PollStatusDraft {
		return repositories.ErrPollNotEditable
	}

	now := time.Now().UTC()
	existing.Question = poll.Question
	existing.Description = poll.Description
	existing.Options = append([]models.PollOption(nil), poll.Options...)
	existing.AllowMultipleSelections = poll.AllowMultipleSelections
	existing.ExpiresAt = poll.ExpiresAt
	existing.UpdatedAt = now

	*poll = *existing
	return nil
}

func (r *inMemoryPollRepo) UpdateStatus(
	_ context.Context,
	id, ownerID bson.ObjectID,
	fromStatus, toStatus models.PollStatus,
	publishedAt *time.Time,
) (*models.Poll, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	existing, exists := r.polls[id]
	if !exists || existing.OwnerID != ownerID || existing.Status != fromStatus {
		return nil, repositories.ErrPollNotEditable
	}

	existing.Status = toStatus
	existing.UpdatedAt = time.Now().UTC()
	if publishedAt != nil {
		t := *publishedAt
		existing.PublishedAt = &t
	}
	copyPoll := *existing
	return &copyPoll, nil
}

func (r *inMemoryPollRepo) SoftDelete(_ context.Context, id, ownerID bson.ObjectID) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	existing, exists := r.polls[id]
	if !exists || existing.OwnerID != ownerID || existing.Status == models.PollStatusDeleted {
		return repositories.ErrPollNotFound
	}
	existing.Status = models.PollStatusDeleted
	existing.UpdatedAt = time.Now().UTC()
	return nil
}

func (r *inMemoryPollRepo) FindPublicPolls(_ context.Context, _ repositories.PublicPollQuery) ([]models.Poll, int64, map[bson.ObjectID]int64, error) {
	return []models.Poll{}, 0, map[bson.ObjectID]int64{}, nil
}

func setupPollTestRouter(t *testing.T) (*gin.Engine, *inMemoryPollRepo, string, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	jwtManager, err := services.NewJWTManager("poll-handler-test-secret-at-least-32-chars", 24*time.Hour)
	if err != nil {
		t.Fatalf("NewJWTManager failed: %v", err)
	}

	creator1ID := bson.NewObjectID().Hex()
	creator2ID := bson.NewObjectID().Hex()

	token1, err := jwtManager.GenerateToken(creator1ID, "creator1@example.com")
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}
	token2, err := jwtManager.GenerateToken(creator2ID, "creator2@example.com")
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	repo := newInMemoryPollRepo()
	pollService := services.NewPollService(repo, "http://localhost:5173")
	pollHandler := handlers.NewPollHandler(pollService)
	authMiddleware := middleware.RequireAuth(jwtManager)

	router := gin.New()
	routes.RegisterRoutes(router, nil, pollHandler, nil, authMiddleware, nil, nil, nil)
	return router, repo, token1, token2
}

func performAuthJSONRequest(router *gin.Engine, method, path, token string, payload any) *httptest.ResponseRecorder {
	var bodyReader *bytes.Reader
	if payload != nil {
		bodyBytes, _ := json.Marshal(payload)
		bodyReader = bytes.NewReader(bodyBytes)
	} else {
		bodyReader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestPollManagementHandlers(t *testing.T) {
	router, repo, token1, token2 := setupPollTestRouter(t)

	var createdPoll models.Poll

	t.Run("rejects unauthenticated poll creation", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodPost, "/api/polls", "", map[string]any{
			"question": "Which language?",
			"options":  []map[string]string{{"text": "Go"}, {"text": "Rust"}},
		})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("successful poll creation", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodPost, "/api/polls", token1, map[string]any{
			"question":                "  Which programming language do you prefer?  ",
			"description":             "  Vote for your favourite language.  ",
			"options":                 []map[string]string{{"text": "Go"}, {"text": "Python"}, {"text": "TypeScript"}},
			"allowMultipleSelections": false,
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}

		var resp struct {
			Success bool `json:"success"`
			Data    struct {
				Message string      `json:"message"`
				Poll    models.Poll `json:"poll"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal failed: %v", err)
		}
		createdPoll = resp.Data.Poll
		if createdPoll.Status != models.PollStatusDraft {
			t.Errorf("expected draft status, got %s", createdPoll.Status)
		}
		if createdPoll.Slug == "" {
			t.Error("expected non-empty slug")
		}
		if len(createdPoll.Options) != 3 {
			t.Errorf("expected 3 options, got %d", len(createdPoll.Options))
		}
		for _, opt := range createdPoll.Options {
			if opt.ID == "" {
				t.Error("expected each option to have an ID")
			}
		}
	})

	t.Run("validation rejects missing question, empty/few/many/duplicate options, and past expiration", func(t *testing.T) {
		past := time.Now().UTC().Add(-1 * time.Hour).Format(time.RFC3339)
		tooMany := make([]map[string]string, 11)
		for i := range tooMany {
			tooMany[i] = map[string]string{"text": fmt.Sprintf("Option %d", i+1)}
		}

		cases := []struct {
			name string
			body map[string]any
		}{
			{
				name: "missing question",
				body: map[string]any{
					"question": "   ",
					"options":  []map[string]string{{"text": "A"}, {"text": "B"}},
				},
			},
			{
				name: "empty option",
				body: map[string]any{
					"question": "Valid?",
					"options":  []map[string]string{{"text": "A"}, {"text": "  "}},
				},
			},
			{
				name: "less than 2 options",
				body: map[string]any{
					"question": "Valid?",
					"options":  []map[string]string{{"text": "Only one"}},
				},
			},
			{
				name: "more than 10 options",
				body: map[string]any{
					"question": "Valid?",
					"options":  tooMany,
				},
			},
			{
				name: "duplicate options case-insensitive",
				body: map[string]any{
					"question": "Valid?",
					"options":  []map[string]string{{"text": "Go"}, {"text": " go "}},
				},
			},
			{
				name: "past expiration date",
				body: map[string]any{
					"question":  "Valid?",
					"options":   []map[string]string{{"text": "Go"}, {"text": "Rust"}},
					"expiresAt": past,
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				rec := performAuthJSONRequest(router, http.MethodPost, "/api/polls", token1, tc.body)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("%s: expected 400, got %d: %s", tc.name, rec.Code, rec.Body.String())
				}
			})
		}
	})

	t.Run("creator isolation and invalid ObjectID", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodGet, "/api/polls/"+createdPoll.ID.Hex(), token1, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("owner GET expected 200, got %d", rec.Code)
		}

		recOther := performAuthJSONRequest(router, http.MethodGet, "/api/polls/"+createdPoll.ID.Hex(), token2, nil)
		if recOther.Code != http.StatusNotFound {
			t.Fatalf("cross-owner GET expected 404, got %d", recOther.Code)
		}

		recList2 := performAuthJSONRequest(router, http.MethodGet, "/api/polls", token2, nil)
		if recList2.Code != http.StatusOK {
			t.Fatalf("creator2 list expected 200, got %d", recList2.Code)
		}
		if strings.Contains(recList2.Body.String(), createdPoll.ID.Hex()) {
			t.Fatal("creator2 list must not contain creator1 poll")
		}

		recInvalid := performAuthJSONRequest(router, http.MethodGet, "/api/polls/not-an-object-id", token1, nil)
		if recInvalid.Code != http.StatusBadRequest {
			t.Fatalf("invalid ObjectID expected 400, got %d", recInvalid.Code)
		}
	})

	t.Run("public retrieval rejects draft poll", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodGet, "/api/public/polls/"+createdPoll.Slug, "", nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for draft poll on public endpoint, got %d", rec.Code)
		}
	})

	t.Run("successful draft update preserves slug and ID", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodPut, "/api/polls/"+createdPoll.ID.Hex(), token1, map[string]any{
			"question":                "Updated: Favourite backend language?",
			"description":             "Updated description",
			"options":                 []map[string]string{{"text": "Go"}, {"text": "Rust"}},
			"allowMultipleSelections": true,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}

		var resp struct {
			Data struct {
				Poll models.Poll `json:"poll"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.Data.Poll.Slug != createdPoll.Slug {
			t.Errorf("expected slug %s preserved, got %s", createdPoll.Slug, resp.Data.Poll.Slug)
		}
		if !resp.Data.Poll.AllowMultipleSelections {
			t.Error("expected allowMultipleSelections=true")
		}
	})

	t.Run("publish draft poll and prevent double publish or editing published poll", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodPost, "/api/polls/"+createdPoll.ID.Hex()+"/publish", token1, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("publish expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "http://localhost:5173/p/"+createdPoll.Slug) {
			t.Fatalf("expected publicUrl in publish response, got %s", rec.Body.String())
		}

		recDouble := performAuthJSONRequest(router, http.MethodPost, "/api/polls/"+createdPoll.ID.Hex()+"/publish", token1, nil)
		if recDouble.Code != http.StatusConflict {
			t.Fatalf("second publish expected 409, got %d", recDouble.Code)
		}

		recEdit := performAuthJSONRequest(router, http.MethodPut, "/api/polls/"+createdPoll.ID.Hex(), token1, map[string]any{
			"question": "Should fail?",
			"options":  []map[string]string{{"text": "Yes"}, {"text": "No"}},
		})
		if recEdit.Code != http.StatusConflict {
			t.Fatalf("editing published poll expected 409, got %d", recEdit.Code)
		}
	})

	t.Run("public retrieval returns published poll without ownerId", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodGet, "/api/public/polls/"+createdPoll.Slug, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("public GET expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "ownerId") {
			t.Fatalf("public poll response must not expose ownerId: %s", rec.Body.String())
		}
	})

	t.Run("expired public poll returns closed and isExpired=true", func(t *testing.T) {
		repo.mu.Lock()
		p := repo.polls[createdPoll.ID]
		past := time.Now().UTC().Add(-2 * time.Minute)
		p.ExpiresAt = &past
		repo.mu.Unlock()

		rec := performAuthJSONRequest(router, http.MethodGet, "/api/public/polls/"+createdPoll.Slug, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var resp struct {
			Data models.PublicPollResponse `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if !resp.Data.IsExpired || resp.Data.Status != models.PollStatusClosed {
			t.Fatalf("expected isExpired=true and status=closed, got %+v", resp.Data)
		}
	})

	t.Run("soft delete prevents other creator, excludes from public & listings, and rejects repeat delete", func(t *testing.T) {
		recOther := performAuthJSONRequest(router, http.MethodDelete, "/api/polls/"+createdPoll.ID.Hex(), token2, nil)
		if recOther.Code != http.StatusNotFound {
			t.Fatalf("cross-owner delete expected 404, got %d", recOther.Code)
		}

		recDel := performAuthJSONRequest(router, http.MethodDelete, "/api/polls/"+createdPoll.ID.Hex(), token1, nil)
		if recDel.Code != http.StatusOK {
			t.Fatalf("owner delete expected 200, got %d", recDel.Code)
		}

		recPub := performAuthJSONRequest(router, http.MethodGet, "/api/public/polls/"+createdPoll.Slug, "", nil)
		if recPub.Code != http.StatusNotFound {
			t.Fatalf("deleted poll should return 404 on public endpoint, got %d", recPub.Code)
		}

		recAgain := performAuthJSONRequest(router, http.MethodDelete, "/api/polls/"+createdPoll.ID.Hex(), token1, nil)
		if recAgain.Code != http.StatusNotFound {
			t.Fatalf("already-deleted poll expected 404, got %d", recAgain.Code)
		}
	})
}
