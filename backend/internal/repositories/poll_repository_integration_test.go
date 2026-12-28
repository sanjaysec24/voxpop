package repositories_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"voxpop/backend/internal/models"
	"voxpop/backend/internal/repositories"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestPollRepositoryMongoIntegration(t *testing.T) {
	uri := os.Getenv("MONGODB_URI")
	if uri == "" {
		uri = "mongodb://localhost:27017"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatalf("MongoDB connect error: %v", err)
	}
	defer func() {
		_ = client.Disconnect(context.Background())
	}()

	if err := client.Ping(ctx, nil); err != nil {
		t.Fatalf("MongoDB not reachable at %s: %v", uri, err)
	}

	db := client.Database("voxpop_integration_test")
	repo := repositories.NewPollRepository(db)

	if err := repo.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes failed: %v", err)
	}

	ownerID := bson.NewObjectID()
	slug := fmt.Sprintf("test-slug-%d", time.Now().UnixNano())

	poll := &models.Poll{
		OwnerID:  ownerID,
		Question: "Integration test poll?",
		Options: []models.PollOption{
			{ID: "opt_1", Text: "Yes"},
			{ID: "opt_2", Text: "No"},
		},
		Slug:   slug,
		Status: models.PollStatusDraft,
	}

	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = db.Collection("polls").DeleteMany(cleanupCtx, bson.M{"owner_id": ownerID})
	}()

	if err := repo.Create(ctx, poll); err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if poll.ID.IsZero() {
		t.Fatal("expected poll.ID to be populated")
	}

	// Enforce unique slug index.
	dupPoll := &models.Poll{
		OwnerID:  ownerID,
		Question: "Duplicate slug?",
		Options: []models.PollOption{
			{ID: "opt_1", Text: "A"},
			{ID: "opt_2", Text: "B"},
		},
		Slug:   slug,
		Status: models.PollStatusDraft,
	}
	if err := repo.Create(ctx, dupPoll); !errors.Is(err, repositories.ErrDuplicateSlug) {
		t.Fatalf("expected ErrDuplicateSlug, got %v", err)
	}

	// Count and list by owner.
	count, err := repo.CountByOwner(ctx, ownerID, "")
	if err != nil || count != 1 {
		t.Fatalf("expected count=1, got %d (err=%v)", count, err)
	}
	list, err := repo.FindByOwner(ctx, ownerID, models.PollStatusDraft, 1, 10)
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 draft poll, got %d (err=%v)", len(list), err)
	}

	// Publish poll.
	now := time.Now().UTC()
	published, err := repo.UpdateStatus(ctx, poll.ID, ownerID, models.PollStatusDraft, models.PollStatusPublished, &now)
	if err != nil || published.Status != models.PollStatusPublished {
		t.Fatalf("UpdateStatus failed: %v", err)
	}

	// FindBySlug returns published poll.
	bySlug, err := repo.FindBySlug(ctx, slug)
	if err != nil || bySlug == nil || bySlug.ID != poll.ID {
		t.Fatalf("FindBySlug failed: %+v (err=%v)", bySlug, err)
	}

	// Soft delete excludes poll from FindByID and FindBySlug.
	if err := repo.SoftDelete(ctx, poll.ID, ownerID); err != nil {
		t.Fatalf("SoftDelete failed: %v", err)
	}
	afterDelete, err := repo.FindByID(ctx, poll.ID)
	if err != nil || afterDelete != nil {
		t.Fatalf("expected nil after soft delete, got %+v (err=%v)", afterDelete, err)
	}
	publicAfterDelete, err := repo.FindBySlug(ctx, slug)
	if err != nil || publicAfterDelete != nil {
		t.Fatalf("expected nil from FindBySlug after soft delete, got %+v (err=%v)", publicAfterDelete, err)
	}
}
