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

var ErrAlreadyVoted = errors.New("you have already voted on this poll")

type VoteRepository struct {
	collection *mongo.Collection
}

func NewVoteRepository(db *mongo.Database) *VoteRepository {
	return &VoteRepository{
		collection: db.Collection("votes"),
	}
}

// EnsureIndexes creates the unique compound index on (poll_id, voter_id) to enforce one vote per voter per poll.
func (r *VoteRepository) EnsureIndexes(ctx context.Context) error {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	indexModel := mongo.IndexModel{
		Keys:    bson.D{{Key: "poll_id", Value: 1}, {Key: "voter_id", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("idx_votes_poll_voter_unique"),
	}

	_, err := r.collection.Indexes().CreateOne(opCtx, indexModel)
	return err
}

func (r *VoteRepository) Create(ctx context.Context, vote *models.Vote) error {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	vote.CreatedAt = time.Now().UTC()
	result, err := r.collection.InsertOne(opCtx, vote)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrAlreadyVoted
		}
		return err
	}

	if id, ok := result.InsertedID.(bson.ObjectID); ok {
		vote.ID = id
	}
	return nil
}

func (r *VoteRepository) FindByPollID(ctx context.Context, pollID bson.ObjectID) ([]models.Vote, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	cursor, err := r.collection.Find(opCtx, bson.M{"poll_id": pollID})
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cursor.Close(opCtx)
	}()

	votes := make([]models.Vote, 0)
	if err := cursor.All(opCtx, &votes); err != nil {
		return nil, err
	}
	return votes, nil
}

func (r *VoteRepository) HasVoted(ctx context.Context, pollID bson.ObjectID, voterID string) (bool, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	count, err := r.collection.CountDocuments(
		opCtx,
		bson.M{"poll_id": pollID, "voter_id": voterID},
		options.Count().SetLimit(1),
	)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *VoteRepository) CountVotesByPoll(ctx context.Context, pollID bson.ObjectID) (int64, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	return r.collection.CountDocuments(opCtx, bson.M{"poll_id": pollID})
}

func (r *VoteRepository) CountVotesByPollIDs(ctx context.Context, pollIDs []bson.ObjectID) (map[bson.ObjectID]int64, error) {
	counts := make(map[bson.ObjectID]int64, len(pollIDs))
	if len(pollIDs) == 0 {
		return counts, nil
	}

	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"poll_id": bson.M{"$in": pollIDs}}}},
		{{Key: "$group", Value: bson.M{
			"_id":   "$poll_id",
			"count": bson.M{"$sum": int64(1)},
		}}},
	}

	cursor, err := r.collection.Aggregate(opCtx, pipeline)
	if err != nil {
		return nil, err
	}
	defer func() { _ = cursor.Close(opCtx) }()

	type aggRow struct {
		ID    bson.ObjectID `bson:"_id"`
		Count int64         `bson:"count"`
	}
	for cursor.Next(opCtx) {
		var row aggRow
		if err := cursor.Decode(&row); err != nil {
			return nil, err
		}
		counts[row.ID] = row.Count
	}
	return counts, cursor.Err()
}

func (r *VoteRepository) CountVotesByOption(ctx context.Context, pollID bson.ObjectID) (map[string]int64, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"poll_id": pollID}}},
		{{Key: "$unwind", Value: "$option_ids"}},
		{{Key: "$group", Value: bson.M{
			"_id":   "$option_ids",
			"count": bson.M{"$sum": int64(1)},
		}}},
	}

	cursor, err := r.collection.Aggregate(opCtx, pipeline)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cursor.Close(opCtx)
	}()

	type aggRow struct {
		ID    string `bson:"_id"`
		Count int64  `bson:"count"`
	}

	counts := make(map[string]int64)
	for cursor.Next(opCtx) {
		var row aggRow
		if err := cursor.Decode(&row); err != nil {
			return nil, err
		}
		counts[row.ID] = row.Count
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	return counts, nil
}
