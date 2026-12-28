package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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

type inMemoryVoteRepo struct {
	mu    sync.Mutex
	votes []models.Vote
	seen  map[string]struct{}
}

func newInMemoryVoteRepo() *inMemoryVoteRepo {
	return &inMemoryVoteRepo{
		seen: make(map[string]struct{}),
	}
}

func (r *inMemoryVoteRepo) Create(_ context.Context, vote *models.Vote) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := vote.PollID.Hex() + ":" + vote.VoterID
	if _, exists := r.seen[key]; exists {
		return repositories.ErrAlreadyVoted
	}
	r.seen[key] = struct{}{}
	vote.ID = bson.NewObjectID()
	vote.CreatedAt = time.Now().UTC()
	stored := *vote
	stored.OptionIDs = append([]string(nil), vote.OptionIDs...)
	r.votes = append(r.votes, stored)
	return nil
}

func (r *inMemoryVoteRepo) CountVotesByPoll(_ context.Context, pollID bson.ObjectID) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var count int64
	for _, v := range r.votes {
		if v.PollID == pollID {
			count++
		}
	}
	return count, nil
}

func (r *inMemoryVoteRepo) CountVotesByOption(_ context.Context, pollID bson.ObjectID) (map[string]int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	counts := make(map[string]int64)
	for _, v := range r.votes {
		if v.PollID == pollID {
			for _, optID := range v.OptionIDs {
				counts[optID]++
			}
		}
	}
	return counts, nil
}

type inMemoryPollLookup struct {
	mu    sync.Mutex
	polls map[string]*models.Poll
}

func (l *inMemoryPollLookup) FindBySlugForPublic(_ context.Context, slug string) (*models.Poll, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	p, ok := l.polls[slug]
	if !ok || (p.Status != models.PollStatusPublished && p.Status != models.PollStatusClosed) {
		return nil, nil
	}
	cp := *p
	cp.Options = append([]models.PollOption(nil), p.Options...)
	return &cp, nil
}

type inMemoryVoteCounter struct {
	mu          sync.Mutex
	counts      map[string]map[string]int64
	totals      map[string]int64
	failNextInc bool
	failGet     bool
}

func newInMemoryVoteCounter() *inMemoryVoteCounter {
	return &inMemoryVoteCounter{
		counts: make(map[string]map[string]int64),
		totals: make(map[string]int64),
	}
}

func (c *inMemoryVoteCounter) IncrementVote(_ context.Context, pollID string, optionIDs []string) (map[string]int64, int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.failNextInc {
		c.failNextInc = false
		return nil, 0, errors.New("simulated redis failure")
	}

	if c.counts[pollID] == nil {
		c.counts[pollID] = make(map[string]int64)
	}
	for _, optID := range optionIDs {
		c.counts[pollID][optID]++
	}
	c.totals[pollID]++

	out := make(map[string]int64, len(c.counts[pollID]))
	for k, v := range c.counts[pollID] {
		out[k] = v
	}
	return out, c.totals[pollID], nil
}

func (c *inMemoryVoteCounter) GetCounts(_ context.Context, pollID string) (map[string]int64, int64, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.failGet {
		return nil, 0, false, errors.New("simulated redis read failure")
	}
	total, ok := c.totals[pollID]
	if !ok {
		return nil, 0, false, nil
	}
	out := make(map[string]int64, len(c.counts[pollID]))
	for k, v := range c.counts[pollID] {
		out[k] = v
	}
	return out, total, true, nil
}

func (c *inMemoryVoteCounter) SetCounts(_ context.Context, pollID string, counts map[string]int64, total int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.counts[pollID] = make(map[string]int64, len(counts))
	for k, v := range counts {
		c.counts[pollID][k] = v
	}
	c.totals[pollID] = total
	return nil
}

func (c *inMemoryVoteCounter) Invalidate(_ context.Context, pollID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.counts, pollID)
	delete(c.totals, pollID)
	return nil
}

type recordingEventPublisher struct {
	mu     sync.Mutex
	events []models.VoteEvent
}

func (p *recordingEventPublisher) PublishVoteEvent(_ context.Context, event models.VoteEvent) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, event)
	return nil
}

func setupVoteTestEnv(t *testing.T) (*gin.Engine, *inMemoryPollLookup, *inMemoryVoteRepo, *inMemoryVoteCounter, *recordingEventPublisher) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	pollLookup := &inMemoryPollLookup{polls: make(map[string]*models.Poll)}
	voteRepo := newInMemoryVoteRepo()
	counter := newInMemoryVoteCounter()
	publisher := &recordingEventPublisher{}
	voterMgr, err := services.NewVoterIdentityManager("vote-handler-test-secret-at-least-32-chars")
	if err != nil {
		t.Fatalf("NewVoterIdentityManager failed: %v", err)
	}

	voteService := services.NewVoteService(pollLookup, voteRepo, counter, publisher)
	voteHandler := handlers.NewVoteHandler(voteService, voterMgr, false)

	router := gin.New()
	routes.RegisterRoutes(router, nil, nil, voteHandler, nil, nil, nil, nil)
	return router, pollLookup, voteRepo, counter, publisher
}

func TestVoteHandlersAndResults(t *testing.T) {
	router, pollLookup, _, counter, publisher := setupVoteTestEnv(t)

	singlePoll := &models.Poll{
		ID:       bson.NewObjectID(),
		OwnerID:  bson.NewObjectID(),
		Question: "Single choice poll?",
		Options: []models.PollOption{
			{ID: "opt_go", Text: "Go"},
			{ID: "opt_py", Text: "Python"},
		},
		Slug:                    "single-slug",
		Status:                  models.PollStatusPublished,
		AllowMultipleSelections: false,
	}
	multiPoll := &models.Poll{
		ID:       bson.NewObjectID(),
		OwnerID:  bson.NewObjectID(),
		Question: "Multi choice poll?",
		Options: []models.PollOption{
			{ID: "opt_1", Text: "A"},
			{ID: "opt_2", Text: "B"},
			{ID: "opt_3", Text: "C"},
		},
		Slug:                    "multi-slug",
		Status:                  models.PollStatusPublished,
		AllowMultipleSelections: true,
	}
	draftPoll := &models.Poll{
		ID:       bson.NewObjectID(),
		Question: "Draft?",
		Options:  []models.PollOption{{ID: "opt_a", Text: "A"}, {ID: "opt_b", Text: "B"}},
		Slug:     "draft-slug",
		Status:   models.PollStatusDraft,
	}
	closedPoll := &models.Poll{
		ID:       bson.NewObjectID(),
		Question: "Closed?",
		Options:  []models.PollOption{{ID: "opt_a", Text: "A"}, {ID: "opt_b", Text: "B"}},
		Slug:     "closed-slug",
		Status:   models.PollStatusClosed,
	}
	past := time.Now().UTC().Add(-time.Minute)
	expiredPoll := &models.Poll{
		ID:        bson.NewObjectID(),
		Question:  "Expired?",
		Options:   []models.PollOption{{ID: "opt_a", Text: "A"}, {ID: "opt_b", Text: "B"}},
		Slug:      "expired-slug",
		Status:    models.PollStatusPublished,
		ExpiresAt: &past,
	}
	deletedPoll := &models.Poll{
		ID:       bson.NewObjectID(),
		Question: "Deleted?",
		Options:  []models.PollOption{{ID: "opt_a", Text: "A"}, {ID: "opt_b", Text: "B"}},
		Slug:     "deleted-slug",
		Status:   models.PollStatusDeleted,
	}

	pollLookup.polls[singlePoll.Slug] = singlePoll
	pollLookup.polls[multiPoll.Slug] = multiPoll
	pollLookup.polls[draftPoll.Slug] = draftPoll
	pollLookup.polls[closedPoll.Slug] = closedPoll
	pollLookup.polls[expiredPoll.Slug] = expiredPoll
	pollLookup.polls[deletedPoll.Slug] = deletedPoll

	t.Run("zero-vote results return 0% without division by zero", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodGet, "/api/public/polls/single-slug/results", "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			Data models.PollResultsResponse `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.Data.TotalVotes != 0 || len(resp.Data.Options) != 2 {
			t.Fatalf("unexpected zero-vote results: %+v", resp.Data)
		}
		for _, opt := range resp.Data.Options {
			if opt.Votes != 0 || opt.Percentage != 0 {
				t.Errorf("expected 0 votes and 0%%, got %+v", opt)
			}
		}
	})

	var voter1Cookie *http.Cookie

	t.Run("successful single-option vote without authentication issues HTTP-only cookie and publishes event", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodPost, "/api/public/polls/single-slug/vote", "", map[string]any{
			"optionIds": []string{"opt_go"},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		for _, ck := range rec.Result().Cookies() {
			if ck.Name == middleware.VoterCookieName {
				voter1Cookie = ck
			}
		}
		if voter1Cookie == nil || !voter1Cookie.HttpOnly {
			t.Fatal("expected HttpOnly voxpop_voter cookie to be set")
		}
		if len(publisher.events) != 1 || publisher.events[0].TotalVotes != 1 {
			t.Fatalf("expected 1 VoteEvent with totalVotes=1, got %+v", publisher.events)
		}
	})

	t.Run("duplicate voter rejection returns 409 and does not double-count", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/public/polls/single-slug/vote", strings.NewReader(`{"optionIds":["opt_go"]}`))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(voter1Cookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409 for duplicate voter, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("second voter votes Python -> 50% / 50% results", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodPost, "/api/public/polls/single-slug/vote", "", map[string]any{
			"optionIds": []string{"opt_py"},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d", rec.Code)
		}

		resRec := performAuthJSONRequest(router, http.MethodGet, "/api/public/polls/single-slug/results", "", nil)
		var resp struct {
			Data models.PollResultsResponse `json:"data"`
		}
		_ = json.Unmarshal(resRec.Body.Bytes(), &resp)
		if resp.Data.TotalVotes != 2 {
			t.Fatalf("expected totalVotes=2, got %d", resp.Data.TotalVotes)
		}
		if resp.Data.Options[0].Percentage != 50 || resp.Data.Options[1].Percentage != 50 {
			t.Fatalf("expected 50/50 split, got %+v", resp.Data.Options)
		}
	})

	t.Run("multiple-selection vote counts 1 unique totalVote", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodPost, "/api/public/polls/multi-slug/vote", "", map[string]any{
			"optionIds": []string{"opt_1", "opt_3"},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}

		resRec := performAuthJSONRequest(router, http.MethodGet, "/api/public/polls/multi-slug/results", "", nil)
		var resp struct {
			Data models.PollResultsResponse `json:"data"`
		}
		_ = json.Unmarshal(resRec.Body.Bytes(), &resp)
		if resp.Data.TotalVotes != 1 {
			t.Fatalf("expected totalVotes=1 for multi-select vote, got %d", resp.Data.TotalVotes)
		}
		if resp.Data.Options[0].Votes != 1 || resp.Data.Options[1].Votes != 0 || resp.Data.Options[2].Votes != 1 {
			t.Fatalf("unexpected option counts: %+v", resp.Data.Options)
		}
	})

	t.Run("validation and status rejections", func(t *testing.T) {
		cases := []struct {
			name   string
			slug   string
			body   string
			expect int
		}{
			{"invalid slug", "nonexistent", `{"optionIds":["opt_go"]}`, http.StatusNotFound},
			{"draft poll", "draft-slug", `{"optionIds":["opt_a"]}`, http.StatusNotFound},
			{"deleted poll", "deleted-slug", `{"optionIds":["opt_a"]}`, http.StatusNotFound},
			{"closed poll", "closed-slug", `{"optionIds":["opt_a"]}`, http.StatusConflict},
			{"expired poll", "expired-slug", `{"optionIds":["opt_a"]}`, http.StatusConflict},
			{"empty options", "single-slug", `{"optionIds":[]}`, http.StatusBadRequest},
			{"invalid option ID", "single-slug", `{"optionIds":["opt_invalid"]}`, http.StatusBadRequest},
			{"multiple options when disabled", "single-slug", `{"optionIds":["opt_go","opt_py"]}`, http.StatusBadRequest},
			{"duplicate option IDs", "multi-slug", `{"optionIds":["opt_1","opt_1"]}`, http.StatusBadRequest},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodPost, "/api/public/polls/"+tc.slug+"/vote", strings.NewReader(tc.body))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if rec.Code != tc.expect {
					t.Fatalf("%s: expected %d, got %d (%s)", tc.name, tc.expect, rec.Code, rec.Body.String())
				}
			})
		}
	})

	t.Run("redis failure recovery reconciles from MongoDB", func(t *testing.T) {
		counter.failNextInc = true
		rec := performAuthJSONRequest(router, http.MethodPost, "/api/public/polls/single-slug/vote", "", map[string]any{
			"optionIds": []string{"opt_go"},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("vote should still succeed when Redis fails, got %d", rec.Code)
		}

		// Simulate Redis read failure -> should fall back to MongoDB and return accurate 3 totalVotes.
		counter.failGet = true
		resRec := performAuthJSONRequest(router, http.MethodGet, "/api/public/polls/single-slug/results", "", nil)
		counter.failGet = false
		if resRec.Code != http.StatusOK {
			t.Fatalf("results fallback expected 200, got %d", resRec.Code)
		}
		var resp struct {
			Data models.PollResultsResponse `json:"data"`
		}
		_ = json.Unmarshal(resRec.Body.Bytes(), &resp)
		if resp.Data.TotalVotes != 3 {
			t.Fatalf("expected reconciled totalVotes=3, got %d", resp.Data.TotalVotes)
		}
	})

	t.Run("concurrent duplicate requests allow exactly one vote", func(t *testing.T) {
		const workers = 10
		var wg sync.WaitGroup
		results := make(chan int, workers)

		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				req := httptest.NewRequest(http.MethodPost, "/api/public/polls/multi-slug/vote", strings.NewReader(`{"optionIds":["opt_2"]}`))
				req.Header.Set("Content-Type", "application/json")
				req.AddCookie(voter1Cookie)
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				results <- rec.Code
			}()
		}
		wg.Wait()
		close(results)

		createdCount := 0
		conflictCount := 0
		for code := range results {
			switch code {
			case http.StatusCreated:
				createdCount++
			case http.StatusConflict:
				conflictCount++
			default:
				t.Fatalf("unexpected status code in concurrent test: %d", code)
			}
		}
		if createdCount != 1 || conflictCount != workers-1 {
			t.Fatalf("expected 1 created and %d conflicts, got created=%d conflict=%d", workers-1, createdCount, conflictCount)
		}
	})
}
