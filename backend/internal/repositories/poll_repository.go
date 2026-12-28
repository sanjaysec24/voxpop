package repositories

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"voxpop/backend/internal/models"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var (
	ErrDuplicateSlug   = errors.New("poll slug already exists")
	ErrPollNotFound    = errors.New("poll not found")
	ErrPollNotEditable = errors.New("poll cannot be modified in its current status")
)

type PollRepository struct {
	collection *mongo.Collection
}

func NewPollRepository(db *mongo.Database) *PollRepository {
	return &PollRepository{
		collection: db.Collection("polls"),
	}
}

// EnsureIndexes creates required MongoDB indexes for the polls collection.
func (r *PollRepository) EnsureIndexes(ctx context.Context) error {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	indexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "slug", Value: 1}},
			Options: options.Index().SetUnique(true).SetName("idx_polls_slug_unique"),
		},
		{
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "created_at", Value: -1}},
			Options: options.Index().SetName("idx_polls_owner_created"),
		},
		{
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "status", Value: 1}},
			Options: options.Index().SetName("idx_polls_owner_status"),
		},
		{
			Keys:    bson.D{{Key: "status", Value: 1}, {Key: "published_at", Value: -1}},
			Options: options.Index().SetName("idx_polls_status_published"),
		},
		{
			Keys:    bson.D{{Key: "status", Value: 1}, {Key: "expires_at", Value: 1}},
			Options: options.Index().SetName("idx_polls_status_expires"),
		},
	}

	_, err := r.collection.Indexes().CreateMany(opCtx, indexes)
	return err
}

func (r *PollRepository) Create(ctx context.Context, poll *models.Poll) error {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	now := time.Now().UTC()
	poll.CreatedAt = now
	poll.UpdatedAt = now

	result, err := r.collection.InsertOne(opCtx, poll)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrDuplicateSlug
		}
		return err
	}

	if id, ok := result.InsertedID.(bson.ObjectID); ok {
		poll.ID = id
	}
	return nil
}

func (r *PollRepository) FindByID(ctx context.Context, id bson.ObjectID) (*models.Poll, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	var poll models.Poll
	err := r.collection.FindOne(opCtx, bson.M{
		"_id":    id,
		"status": bson.M{"$ne": models.PollStatusDeleted},
	}).Decode(&poll)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &poll, nil
}

func (r *PollRepository) FindBySlug(ctx context.Context, slug string) (*models.Poll, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	var poll models.Poll
	err := r.collection.FindOne(opCtx, bson.M{
		"slug":   slug,
		"status": models.PollStatusPublished,
	}).Decode(&poll)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &poll, nil
}

// FindBySlugForPublic returns a poll by slug when it is published or closed (excluding draft and deleted).
func (r *PollRepository) FindBySlugForPublic(ctx context.Context, slug string) (*models.Poll, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	var poll models.Poll
	err := r.collection.FindOne(opCtx, bson.M{
		"slug": slug,
		"status": bson.M{
			"$in": []models.PollStatus{models.PollStatusPublished, models.PollStatusClosed},
		},
	}).Decode(&poll)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &poll, nil
}

func (r *PollRepository) FindByOwner(
	ctx context.Context,
	ownerID bson.ObjectID,
	status models.PollStatus,
	page, limit int,
) ([]models.Poll, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	filter := buildOwnerFilter(ownerID, status)
	skip := int64((page - 1) * limit)

	findOpts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(limit))

	cursor, err := r.collection.Find(opCtx, filter, findOpts)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cursor.Close(opCtx)
	}()

	polls := make([]models.Poll, 0)
	if err := cursor.All(opCtx, &polls); err != nil {
		return nil, err
	}
	return polls, nil
}

func (r *PollRepository) CountByOwner(
	ctx context.Context,
	ownerID bson.ObjectID,
	status models.PollStatus,
) (int64, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	filter := buildOwnerFilter(ownerID, status)
	return r.collection.CountDocuments(opCtx, filter)
}

func (r *PollRepository) Update(ctx context.Context, poll *models.Poll) error {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	now := time.Now().UTC()
	poll.UpdatedAt = now

	update := bson.M{
		"$set": bson.M{
			"question":                  poll.Question,
			"description":               poll.Description,
			"options":                   poll.Options,
			"allow_multiple_selections": poll.AllowMultipleSelections,
			"expires_at":                poll.ExpiresAt,
			"updated_at":                now,
		},
	}

	var updated models.Poll
	err := r.collection.FindOneAndUpdate(
		opCtx,
		bson.M{
			"_id":      poll.ID,
			"owner_id": poll.OwnerID,
			"status":   models.PollStatusDraft,
		},
		update,
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return ErrPollNotEditable
	}
	if err != nil {
		return err
	}

	*poll = updated
	return nil
}

func (r *PollRepository) UpdateStatus(
	ctx context.Context,
	id, ownerID bson.ObjectID,
	fromStatus, toStatus models.PollStatus,
	publishedAt *time.Time,
) (*models.Poll, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	now := time.Now().UTC()
	setFields := bson.M{
		"status":     toStatus,
		"updated_at": now,
	}
	if publishedAt != nil {
		setFields["published_at"] = *publishedAt
	}

	var updated models.Poll
	err := r.collection.FindOneAndUpdate(
		opCtx,
		bson.M{
			"_id":      id,
			"owner_id": ownerID,
			"status":   fromStatus,
		},
		bson.M{"$set": setFields},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrPollNotEditable
	}
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (r *PollRepository) SoftDelete(ctx context.Context, id, ownerID bson.ObjectID) error {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	now := time.Now().UTC()
	res, err := r.collection.UpdateOne(
		opCtx,
		bson.M{
			"_id":      id,
			"owner_id": ownerID,
			"status":   bson.M{"$ne": models.PollStatusDeleted},
		},
		bson.M{
			"$set": bson.M{
				"status":     models.PollStatusDeleted,
				"updated_at": now,
			},
		},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrPollNotFound
	}
	return nil
}

func buildOwnerFilter(ownerID bson.ObjectID, status models.PollStatus) bson.M {
	filter := bson.M{
		"owner_id": ownerID,
	}
	if status != "" {
		filter["status"] = status
	} else {
		filter["status"] = bson.M{"$ne": models.PollStatusDeleted}
	}
	return filter
}

type PublicPollQuery struct {
	Page       int
	Limit      int
	Search     string
	CreatorIDs []bson.ObjectID
	Status     string // "", "all", "live", "ending_soon", "closed"
	Sort       string // "", "recent", "most_voted", "ending_soon"
}

// ExtractSlugFromSearch extracts a poll slug when the user pastes a /p/:slug URL or path.
func ExtractSlugFromSearch(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	idx := strings.LastIndex(lower, "/p/")
	if idx == -1 {
		return ""
	}
	rest := trimmed[idx+3:]
	if qIdx := strings.IndexAny(rest, "?#/"); qIdx != -1 {
		rest = rest[:qIdx]
	}
	if unescaped, err := url.PathUnescape(rest); err == nil {
		rest = unescaped
	}
	return strings.TrimSpace(rest)
}

// FindPublicPolls returns paginated publicly visible polls along with total matching count and vote counts.
func (r *PollRepository) FindPublicPolls(
	ctx context.Context,
	query PublicPollQuery,
) ([]models.Poll, int64, map[bson.ObjectID]int64, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	now := time.Now().UTC()
	filter := buildPublicPollFilter(query, now)

	total, err := r.collection.CountDocuments(opCtx, filter)
	if err != nil {
		return nil, 0, nil, err
	}
	if total == 0 {
		return []models.Poll{}, 0, map[bson.ObjectID]int64{}, nil
	}

	skip := int64((query.Page - 1) * query.Limit)
	voteCounts := make(map[bson.ObjectID]int64)

	if query.Sort == "most_voted" {
		pipeline := mongo.Pipeline{
			{{Key: "$match", Value: filter}},
			{{Key: "$lookup", Value: bson.M{
				"from": "votes",
				"let":  bson.M{"pid": "$_id"},
				"pipeline": mongo.Pipeline{
					{{Key: "$match", Value: bson.M{"$expr": bson.M{"$eq": []any{"$poll_id", "$$pid"}}}}},
					{{Key: "$count", Value: "count"}},
				},
				"as": "vote_meta",
			}}},
			{{Key: "$addFields", Value: bson.M{
				"total_votes": bson.M{
					"$ifNull": []any{bson.M{"$arrayElemAt": []any{"$vote_meta.count", 0}}, int64(0)},
				},
			}}},
			{{Key: "$sort", Value: bson.D{
				{Key: "total_votes", Value: -1},
				{Key: "published_at", Value: -1},
				{Key: "created_at", Value: -1},
			}}},
			{{Key: "$skip", Value: skip}},
			{{Key: "$limit", Value: int64(query.Limit)}},
		}

		cursor, err := r.collection.Aggregate(opCtx, pipeline)
		if err != nil {
			return nil, 0, nil, err
		}
		defer func() { _ = cursor.Close(opCtx) }()

		type pollWithVotes struct {
			models.Poll `bson:",inline"`
			TotalVotes  int64 `bson:"total_votes"`
		}
		polls := make([]models.Poll, 0, query.Limit)
		for cursor.Next(opCtx) {
			var row pollWithVotes
			if err := cursor.Decode(&row); err != nil {
				return nil, 0, nil, err
			}
			polls = append(polls, row.Poll)
			voteCounts[row.Poll.ID] = row.TotalVotes
		}
		return polls, total, voteCounts, cursor.Err()
	}

	sortDoc := bson.D{{Key: "published_at", Value: -1}, {Key: "created_at", Value: -1}}
	if query.Sort == "ending_soon" || query.Status == "ending_soon" {
		sortDoc = bson.D{{Key: "expires_at", Value: 1}, {Key: "published_at", Value: -1}}
	}

	findOpts := options.Find().
		SetSort(sortDoc).
		SetSkip(skip).
		SetLimit(int64(query.Limit))

	cursor, err := r.collection.Find(opCtx, filter, findOpts)
	if err != nil {
		return nil, 0, nil, err
	}
	defer func() { _ = cursor.Close(opCtx) }()

	polls := make([]models.Poll, 0, query.Limit)
	if err := cursor.All(opCtx, &polls); err != nil {
		return nil, 0, nil, err
	}
	return polls, total, voteCounts, nil
}

func buildPublicPollFilter(query PublicPollQuery, now time.Time) bson.M {
	conditions := make([]bson.M, 0, 3)

	switch query.Status {
	case "live", "published":
		conditions = append(conditions, bson.M{
			"status": models.PollStatusPublished,
			"$or": []bson.M{
				{"expires_at": nil},
				{"expires_at": bson.M{"$exists": false}},
				{"expires_at": bson.M{"$gt": now}},
			},
		})
	case "ending_soon":
		conditions = append(conditions, bson.M{
			"status":     models.PollStatusPublished,
			"expires_at": bson.M{"$gt": now},
		})
	case "closed":
		conditions = append(conditions, bson.M{
			"$or": []bson.M{
				{"status": models.PollStatusClosed},
				{
					"status":     models.PollStatusPublished,
					"expires_at": bson.M{"$lte": now},
				},
			},
		})
	default:
		conditions = append(conditions, bson.M{
			"status": bson.M{
				"$in": []models.PollStatus{models.PollStatusPublished, models.PollStatusClosed},
			},
		})
	}

	if query.Sort == "ending_soon" && query.Status != "ending_soon" {
		conditions = append(conditions, bson.M{
			"status":     models.PollStatusPublished,
			"expires_at": bson.M{"$gt": now},
		})
	}

	if query.Search != "" {
		if extractedSlug := ExtractSlugFromSearch(query.Search); extractedSlug != "" {
			slugPattern := "^" + regexp.QuoteMeta(extractedSlug) + "$"
			conditions = append(conditions, bson.M{
				"slug": bson.M{"$regex": slugPattern, "$options": "i"},
			})
		} else {
			pattern := regexp.QuoteMeta(query.Search)
			orConditions := []bson.M{
				{"question": bson.M{"$regex": pattern, "$options": "i"}},
				{"description": bson.M{"$regex": pattern, "$options": "i"}},
				{"slug": bson.M{"$regex": pattern, "$options": "i"}},
			}
			if len(query.CreatorIDs) > 0 {
				orConditions = append(orConditions, bson.M{
					"owner_id": bson.M{"$in": query.CreatorIDs},
				})
			}
			conditions = append(conditions, bson.M{"$or": orConditions})
		}
	}

	if len(conditions) == 1 {
		return conditions[0]
	}
	return bson.M{"$and": conditions}
}
