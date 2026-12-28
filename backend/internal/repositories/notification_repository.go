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

var ErrNotificationNotFound = errors.New("notification not found")

type NotificationRepository struct {
	collection *mongo.Collection
}

func NewNotificationRepository(db *mongo.Database) *NotificationRepository {
	return &NotificationRepository{
		collection: db.Collection("notifications"),
	}
}

func (r *NotificationRepository) EnsureIndexes(ctx context.Context) error {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	indexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "created_at", Value: -1}},
			Options: options.Index().SetName("idx_notifications_user_created"),
		},
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "is_read", Value: 1}, {Key: "created_at", Value: -1}},
			Options: options.Index().SetName("idx_notifications_user_read_created"),
		},
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "event_key", Value: 1}},
			Options: options.Index().SetUnique(true).SetSparse(true).SetName("idx_notifications_user_event_key_unique"),
		},
	}

	_, err := r.collection.Indexes().CreateMany(opCtx, indexes)
	return err
}

func (r *NotificationRepository) Create(ctx context.Context, notification *models.Notification) error {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	notification.CreatedAt = time.Now().UTC()
	res, err := r.collection.InsertOne(opCtx, notification)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil
		}
		return err
	}
	if id, ok := res.InsertedID.(bson.ObjectID); ok {
		notification.ID = id
	}
	return nil
}

func (r *NotificationRepository) FindByUser(
	ctx context.Context,
	userID bson.ObjectID,
	unreadOnly bool,
	page, limit int,
) ([]models.Notification, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	filter := bson.M{"user_id": userID}
	if unreadOnly {
		filter["is_read"] = false
	}

	skip := int64((page - 1) * limit)
	opts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(limit))

	cursor, err := r.collection.Find(opCtx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cursor.Close(opCtx)
	}()

	items := make([]models.Notification, 0)
	if err := cursor.All(opCtx, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *NotificationRepository) CountByUser(
	ctx context.Context,
	userID bson.ObjectID,
	unreadOnly bool,
) (int64, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	filter := bson.M{"user_id": userID}
	if unreadOnly {
		filter["is_read"] = false
	}
	return r.collection.CountDocuments(opCtx, filter)
}

func (r *NotificationRepository) CountUnreadByUser(ctx context.Context, userID bson.ObjectID) (int64, error) {
	return r.CountByUser(ctx, userID, true)
}

func (r *NotificationRepository) MarkRead(ctx context.Context, id, userID bson.ObjectID) (*models.Notification, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	var updated models.Notification
	err := r.collection.FindOneAndUpdate(
		opCtx,
		bson.M{"_id": id, "user_id": userID},
		bson.M{"$set": bson.M{"is_read": true}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotificationNotFound
	}
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (r *NotificationRepository) MarkAllRead(ctx context.Context, userID bson.ObjectID) (int64, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	res, err := r.collection.UpdateMany(
		opCtx,
		bson.M{"user_id": userID, "is_read": false},
		bson.M{"$set": bson.M{"is_read": true}},
	)
	if err != nil {
		return 0, err
	}
	return res.ModifiedCount, nil
}

func (r *NotificationRepository) Delete(ctx context.Context, id, userID bson.ObjectID) error {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	res, err := r.collection.DeleteOne(opCtx, bson.M{"_id": id, "user_id": userID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrNotificationNotFound
	}
	return nil
}
