package repositories

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"voxpop/backend/internal/models"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const defaultDBTimeout = 5 * time.Second

// ErrDuplicateEmail is returned when attempting to insert a user with an email that already exists.
var (
	ErrDuplicateEmail = errors.New("email already registered")
	ErrUserNotFound   = errors.New("user not found")
)

type UserRepository struct {
	collection *mongo.Collection
}

func NewUserRepository(db *mongo.Database) *UserRepository {
	return &UserRepository{
		collection: db.Collection("users"),
	}
}

// EnsureIndexes creates required MongoDB indexes for the users collection.
func (r *UserRepository) EnsureIndexes(ctx context.Context) error {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	indexModel := mongo.IndexModel{
		Keys:    bson.D{{Key: "email", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("idx_users_email_unique"),
	}

	_, err := r.collection.Indexes().CreateOne(opCtx, indexModel)
	return err
}

func (r *UserRepository) Create(ctx context.Context, user *models.User) error {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	now := time.Now().UTC()
	user.CreatedAt = now
	user.UpdatedAt = now

	result, err := r.collection.InsertOne(opCtx, user)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrDuplicateEmail
		}
		return err
	}

	if id, ok := result.InsertedID.(bson.ObjectID); ok {
		user.ID = id
	}

	return nil
}

func (r *UserRepository) FindByEmail(
	ctx context.Context,
	email string,
) (*models.User, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	var user models.User

	err := r.collection.FindOne(
		opCtx,
		bson.M{"email": email},
	).Decode(&user)

	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return &user, nil
}

func (r *UserRepository) FindByID(ctx context.Context, id bson.ObjectID) (*models.User, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	var user models.User
	err := r.collection.FindOne(opCtx, bson.M{"_id": id}).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) UpdateProfile(
	ctx context.Context,
	id bson.ObjectID,
	req models.UpdateProfileRequest,
) (*models.User, error) {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	now := time.Now().UTC()
	update := bson.M{
		"$set": bson.M{
			"name":                req.Name,
			"role":                req.Role,
			"headline":            req.Headline,
			"registration_number": req.RegistrationNumber,
			"department":          req.Department,
			"academic_year":       req.AcademicYear,
			"residential_status":  req.ResidentialStatus,
			"gender":              req.Gender,
			"bio":                 req.Bio,
			"skills":              req.Skills,
			"avatar_url":          req.AvatarURL,
			"cover_url":           req.CoverURL,
			"updated_at":          now,
		},
	}

	var updated models.User
	err := r.collection.FindOneAndUpdate(
		opCtx,
		bson.M{"_id": id},
		update,
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (r *UserRepository) UpdatePasswordHash(
	ctx context.Context,
	id bson.ObjectID,
	passwordHash string,
) error {
	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	res, err := r.collection.UpdateOne(
		opCtx,
		bson.M{"_id": id},
		bson.M{
			"$set": bson.M{
				"password_hash": passwordHash,
				"updated_at":    time.Now().UTC(),
			},
		},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrUserNotFound
	}
	return nil
}

// FindNamesByIDs returns a map of user ObjectID to public display name only.
func (r *UserRepository) FindNamesByIDs(
	ctx context.Context,
	ids []bson.ObjectID,
) (map[bson.ObjectID]string, error) {
	result := make(map[bson.ObjectID]string)
	if len(ids) == 0 {
		return result, nil
	}

	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	cursor, err := r.collection.Find(
		opCtx,
		bson.M{"_id": bson.M{"$in": ids}},
		options.Find().SetProjection(bson.M{"_id": 1, "name": 1}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cursor.Close(opCtx)
	}()

	type nameRow struct {
		ID   bson.ObjectID `bson:"_id"`
		Name string        `bson:"name"`
	}
	for cursor.Next(opCtx) {
		var row nameRow
		if err := cursor.Decode(&row); err == nil {
			result[row.ID] = row.Name
		}
	}
	return result, cursor.Err()
}

// FindIDsByName returns up to 100 user ObjectIDs whose public display name matches the escaped query.
func (r *UserRepository) FindIDsByName(
	ctx context.Context,
	nameQuery string,
) ([]bson.ObjectID, error) {
	trimmed := strings.TrimSpace(nameQuery)
	if trimmed == "" {
		return []bson.ObjectID{}, nil
	}

	opCtx, cancel := withTimeout(ctx, defaultDBTimeout)
	defer cancel()

	pattern := regexp.QuoteMeta(trimmed)
	cursor, err := r.collection.Find(
		opCtx,
		bson.M{"name": bson.M{"$regex": pattern, "$options": "i"}},
		options.Find().SetProjection(bson.M{"_id": 1}).SetLimit(100),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cursor.Close(opCtx)
	}()

	var ids []bson.ObjectID
	type idRow struct {
		ID bson.ObjectID `bson:"_id"`
	}
	for cursor.Next(opCtx) {
		var row idRow
		if err := cursor.Decode(&row); err == nil && !row.ID.IsZero() {
			ids = append(ids, row.ID)
		}
	}
	return ids, cursor.Err()
}

func withTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, d)
}
