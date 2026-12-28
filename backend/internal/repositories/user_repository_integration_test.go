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

func TestUserRepositoryMongoIntegration(t *testing.T) {
	uri := os.Getenv("MONGODB_URI")
	if uri == "" {
		uri = "mongodb://localhost:27017"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Skipf("skipping MongoDB integration test (connect error): %v", err)
	}
	defer func() {
		_ = client.Disconnect(context.Background())
	}()

	if err := client.Ping(ctx, nil); err != nil {
		t.Skipf("skipping MongoDB integration test (MongoDB not reachable): %v", err)
	}

	db := client.Database("voxpop_integration_test")
	repo := repositories.NewUserRepository(db)

	if err := repo.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes failed: %v", err)
	}

	email := fmt.Sprintf("integration_%d@example.com", time.Now().UnixNano())
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = db.Collection("users").DeleteOne(cleanupCtx, bson.M{"email": email})
	}()

	user := &models.User{
		Name:         "Integration Creator",
		Email:        email,
		PasswordHash: "hashed-password",
	}

	if err := repo.Create(ctx, user); err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if user.ID.IsZero() {
		t.Fatal("expected user ID to be populated after Create")
	}

	found, err := repo.FindByEmail(ctx, email)
	if err != nil {
		t.Fatalf("FindByEmail failed: %v", err)
	}
	if found == nil || found.Email != email {
		t.Fatalf("expected user with email %s, got %+v", email, found)
	}

	duplicate := &models.User{
		Name:         "Duplicate Creator",
		Email:        email,
		PasswordHash: "hashed-password-2",
	}
	err = repo.Create(ctx, duplicate)
	if !errors.Is(err, repositories.ErrDuplicateEmail) {
		t.Fatalf("expected ErrDuplicateEmail, got %v", err)
	}
}
