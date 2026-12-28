package repositories

import (
	"context"
	"errors"
	"time"

	"voxpop/backend/internal/models"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type SettingsRepository struct {
	collection *mongo.Collection
}

func NewSettingsRepository(db *mongo.Database) *SettingsRepository {
	return &SettingsRepository{
		collection: db.Collection("user_settings"),
	}
}

func (r *SettingsRepository) EnsureIndexes(ctx context.Context) error {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	indexModel := mongo.IndexModel{
		Keys:    bson.D{{Key: "user_id", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("idx_user_settings_user_unique"),
	}
	_, err := r.collection.Indexes().CreateOne(opCtx, indexModel)
	return err
}

func (r *SettingsRepository) FindByUserID(ctx context.Context, userID bson.ObjectID) (*models.UserSettings, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	var settings models.UserSettings
	err := r.collection.FindOne(opCtx, bson.M{"user_id": userID}).Decode(&settings)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &settings, nil
}

func (r *SettingsRepository) Upsert(ctx context.Context, userID bson.ObjectID, req models.UpdateSettingsRequest) (*models.UserSettings, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	now := time.Now().UTC()
	update := bson.M{
		"$set": bson.M{
			"profile_preferences": req.ProfilePreferences,
			"poll_defaults":       req.PollDefaults,
			"notifications":       req.Notifications,
			"appearance":          req.Appearance,
			"sharing":             req.Sharing,
			"updated_at":          now,
		},
		"$setOnInsert": bson.M{
			"user_id": userID,
		},
	}

	var updated models.UserSettings
	err := r.collection.FindOneAndUpdate(
		opCtx,
		bson.M{"user_id": userID},
		update,
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		return nil, err
	}
	return &updated, nil
}
