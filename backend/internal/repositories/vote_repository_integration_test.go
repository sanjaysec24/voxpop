package repositories_test

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"voxpop/backend/internal/models"
	"voxpop/backend/internal/repositories"
	"voxpop/backend/internal/services"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestVoteEngineMongoAndRedisIntegration(t *testing.T) {
	mongoURI := os.Getenv("MONGODB_URI")
	if mongoURI == "" {
		mongoURI = "mongodb://localhost:27017"
	}
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	mongoClient, err := mongo.Connect(options.Client().ApplyURI(mongoURI))
	if err != nil {
		t.Fatalf("MongoDB connect error: %v", err)
	}
	defer func() {
		_ = mongoClient.Disconnect(context.Background())
	}()
	if err := mongoClient.Ping(ctx, nil); err != nil {
		t.Fatalf("MongoDB not reachable at %s: %v", mongoURI, err)
	}

	redisClient := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer func() {
		_ = redisClient.Close()
	}()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		t.Fatalf("Redis not reachable at %s: %v", redisAddr, err)
	}

	db := mongoClient.Database("voxpop_integration_test")
	pollRepo := repositories.NewPollRepository(db)
	voteRepo := repositories.NewVoteRepository(db)
	if err := pollRepo.EnsureIndexes(ctx); err != nil {
		t.Fatalf("pollRepo.EnsureIndexes failed: %v", err)
	}
	if err := voteRepo.EnsureIndexes(ctx); err != nil {
		t.Fatalf("voteRepo.EnsureIndexes failed: %v", err)
	}

	slug := fmt.Sprintf("vote-int-%d", time.Now().UnixNano())
	poll := &models.Poll{
		OwnerID:  bson.NewObjectID(),
		Question: "Mongo+Redis integration poll?",
		Options: []models.PollOption{
			{ID: "opt_a", Text: "Alpha"},
			{ID: "opt_b", Text: "Beta"},
		},
		Slug:                    slug,
		Status:                  models.PollStatusPublished,
		AllowMultipleSelections: false,
	}
	if err := pollRepo.Create(ctx, poll); err != nil {
		t.Fatalf("pollRepo.Create failed: %v", err)
	}

	counter := services.NewRedisVoteCounter(redisClient)
	voteService := services.NewVoteService(pollRepo, voteRepo, counter, services.NewRedisVoteEventPublisher(redisClient))

	defer func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = db.Collection("polls").DeleteOne(cleanCtx, bson.M{"_id": poll.ID})
		_, _ = db.Collection("votes").DeleteMany(cleanCtx, bson.M{"poll_id": poll.ID})
		_ = counter.Invalidate(cleanCtx, poll.ID.Hex())
	}()

	// Concurrent duplicate vote attempts for the same voterID against real MongoDB unique index.
	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- voteService.SubmitVote(ctx, slug, "same-voter-id-123", models.SubmitVoteRequest{
				OptionIDs: []string{"opt_a"},
			})
		}()
	}
	wg.Wait()
	close(errs)

	successCount := 0
	dupCount := 0
	for e := range errs {
		switch e {
		case nil:
			successCount++
		case services.ErrAlreadyVoted:
			dupCount++
		default:
			t.Fatalf("unexpected error during concurrent vote: %v", e)
		}
	}
	if successCount != 1 || dupCount != workers-1 {
		t.Fatalf("expected 1 success and %d ErrAlreadyVoted, got success=%d dup=%d", workers-1, successCount, dupCount)
	}

	// Verify Redis counters directly.
	counts, total, found, err := counter.GetCounts(ctx, poll.ID.Hex())
	if err != nil || !found || total != 1 || counts["opt_a"] != 1 {
		t.Fatalf("unexpected Redis counts: found=%v total=%d counts=%+v err=%v", found, total, counts, err)
	}

	// Delete Redis keys and verify GetResults reconciles from MongoDB and repopulates Redis.
	if err := counter.Invalidate(ctx, poll.ID.Hex()); err != nil {
		t.Fatalf("counter.Invalidate failed: %v", err)
	}
	results, err := voteService.GetResults(ctx, slug)
	if err != nil {
		t.Fatalf("GetResults after Redis invalidation failed: %v", err)
	}
	if results.TotalVotes != 1 || results.Options[0].Votes != 1 || results.Options[0].Percentage != 100 {
		t.Fatalf("unexpected reconciled results: %+v", results)
	}

	// Confirm Redis was repopulated.
	_, totalAfter, foundAfter, err := counter.GetCounts(ctx, poll.ID.Hex())
	if err != nil || !foundAfter || totalAfter != 1 {
		t.Fatalf("expected Redis to be repopulated after reconciliation: found=%v total=%d err=%v", foundAfter, totalAfter, err)
	}
}
