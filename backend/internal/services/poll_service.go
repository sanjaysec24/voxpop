package services

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"voxpop/backend/internal/models"
	"voxpop/backend/internal/repositories"
	"voxpop/backend/internal/validators"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const (
	DefaultPage     = 1
	DefaultLimit    = 10
	MaxLimit        = 50
	maxSlugAttempts = 5
)

var (
	ErrPollNotFound = errors.New("Poll not found")
	ErrPollConflict = errors.New("Only draft polls can be modified or published")
)

// PollRepository defines persistence operations required by PollService.
type PollRepository interface {
	Create(ctx context.Context, poll *models.Poll) error
	FindByID(ctx context.Context, id bson.ObjectID) (*models.Poll, error)
	FindBySlug(ctx context.Context, slug string) (*models.Poll, error)
	FindByOwner(ctx context.Context, ownerID bson.ObjectID, status models.PollStatus, page, limit int) ([]models.Poll, error)
	CountByOwner(ctx context.Context, ownerID bson.ObjectID, status models.PollStatus) (int64, error)
	Update(ctx context.Context, poll *models.Poll) error
	UpdateStatus(ctx context.Context, id, ownerID bson.ObjectID, fromStatus, toStatus models.PollStatus, publishedAt *time.Time) (*models.Poll, error)
	SoftDelete(ctx context.Context, id, ownerID bson.ObjectID) error
	FindPublicPolls(ctx context.Context, query repositories.PublicPollQuery) ([]models.Poll, int64, map[bson.ObjectID]int64, error)
}

// PollDirectoryVoteCounter fetches batch vote counts for public poll directory pages.
type PollDirectoryVoteCounter interface {
	CountVotesByPollIDs(ctx context.Context, pollIDs []bson.ObjectID) (map[bson.ObjectID]int64, error)
}

// UserNameLookup fetches public display names and matching creator IDs for poll creators.
type UserNameLookup interface {
	FindNamesByIDs(ctx context.Context, ids []bson.ObjectID) (map[bson.ObjectID]string, error)
	FindIDsByName(ctx context.Context, nameQuery string) ([]bson.ObjectID, error)
}

// PollService implements creator and public poll management business logic.
type PollService struct {
	pollRepo    PollRepository
	voteCounter PollDirectoryVoteCounter
	userNames   UserNameLookup
	notifier    NotificationEmitter
	frontendURL string
}

// NewPollService creates a new PollService.
func NewPollService(pollRepo PollRepository, frontendURL string) *PollService {
	return &PollService{
		pollRepo:    pollRepo,
		frontendURL: strings.TrimRight(frontendURL, "/"),
	}
}

func (s *PollService) WithNotifier(notifier NotificationEmitter) *PollService {
	s.notifier = notifier
	return s
}

// WithDirectoryDeps attaches vote counting and creator display-name lookup for GET /api/public/polls.
func (s *PollService) WithDirectoryDeps(
	voteCounter PollDirectoryVoteCounter,
	userNames UserNameLookup,
) *PollService {
	s.voteCounter = voteCounter
	s.userNames = userNames
	return s
}

func (s *PollService) CreatePoll(ctx context.Context, ownerIDHex string, req models.CreatePollRequest) (*models.Poll, error) {
	ownerID, err := parseObjectID(ownerIDHex, "Invalid creator ID")
	if err != nil {
		return nil, err
	}

	if err := validators.ValidateCreatePollRequest(&req); err != nil {
		return nil, err
	}

	options, err := buildPollOptions(req.Options)
	if err != nil {
		return nil, fmt.Errorf("failed to generate option IDs: %w", err)
	}

	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		t := req.ExpiresAt.UTC()
		expiresAt = &t
	}

	for attempt := 0; attempt < maxSlugAttempts; attempt++ {
		slug, err := generateSecureSlug()
		if err != nil {
			return nil, fmt.Errorf("failed to generate poll slug: %w", err)
		}

		poll := &models.Poll{
			OwnerID:                 ownerID,
			Question:                req.Question,
			Description:             req.Description,
			Options:                 options,
			Slug:                    slug,
			Status:                  models.PollStatusDraft,
			AllowMultipleSelections: req.AllowMultipleSelections,
			ExpiresAt:               expiresAt,
		}

		if err := s.pollRepo.Create(ctx, poll); err != nil {
			if errors.Is(err, repositories.ErrDuplicateSlug) {
				continue
			}
			return nil, fmt.Errorf("failed to create poll: %w", err)
		}
		return poll, nil
	}

	return nil, errors.New("failed to allocate unique poll slug")
}

func (s *PollService) GetCreatorPolls(
	ctx context.Context,
	ownerIDHex string,
	statusFilter string,
	page, limit int,
) (*models.PollListResponse, error) {
	ownerID, err := parseObjectID(ownerIDHex, "Invalid creator ID")
	if err != nil {
		return nil, err
	}

	status, err := validators.ValidatePollStatusFilter(statusFilter)
	if err != nil {
		return nil, err
	}

	if page < 1 {
		page = DefaultPage
	}
	if limit < 1 {
		limit = DefaultLimit
	} else if limit > MaxLimit {
		limit = MaxLimit
	}

	total, err := s.pollRepo.CountByOwner(ctx, ownerID, status)
	if err != nil {
		return nil, fmt.Errorf("failed to count polls: %w", err)
	}

	polls, err := s.pollRepo.FindByOwner(ctx, ownerID, status, page, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch polls: %w", err)
	}

	totalPages := int(math.Ceil(float64(total) / float64(limit)))
	return &models.PollListResponse{
		Polls: polls,
		Pagination: models.PaginationMeta{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages,
		},
	}, nil
}

func (s *PollService) GetPollByID(ctx context.Context, ownerIDHex, pollIDHex string) (*models.Poll, error) {
	ownerID, err := parseObjectID(ownerIDHex, "Invalid creator ID")
	if err != nil {
		return nil, err
	}
	pollID, err := parseObjectID(pollIDHex, "Invalid poll ID")
	if err != nil {
		return nil, err
	}

	poll, err := s.pollRepo.FindByID(ctx, pollID)
	if err != nil {
		return nil, fmt.Errorf("failed to find poll: %w", err)
	}
	if poll == nil || poll.OwnerID != ownerID {
		return nil, ErrPollNotFound
	}

	return poll, nil
}

func (s *PollService) UpdatePoll(
	ctx context.Context,
	ownerIDHex, pollIDHex string,
	req models.UpdatePollRequest,
) (*models.Poll, error) {
	ownerID, err := parseObjectID(ownerIDHex, "Invalid creator ID")
	if err != nil {
		return nil, err
	}
	pollID, err := parseObjectID(pollIDHex, "Invalid poll ID")
	if err != nil {
		return nil, err
	}

	if err := validators.ValidateUpdatePollRequest(&req); err != nil {
		return nil, err
	}

	existing, err := s.pollRepo.FindByID(ctx, pollID)
	if err != nil {
		return nil, fmt.Errorf("failed to find poll: %w", err)
	}
	if existing == nil || existing.OwnerID != ownerID {
		return nil, ErrPollNotFound
	}
	if existing.Status != models.PollStatusDraft {
		return nil, ErrPollConflict
	}

	options, err := buildPollOptions(req.Options)
	if err != nil {
		return nil, fmt.Errorf("failed to generate option IDs: %w", err)
	}

	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		t := req.ExpiresAt.UTC()
		expiresAt = &t
	}

	existing.Question = req.Question
	existing.Description = req.Description
	existing.Options = options
	existing.AllowMultipleSelections = req.AllowMultipleSelections
	existing.ExpiresAt = expiresAt

	if err := s.pollRepo.Update(ctx, existing); err != nil {
		if errors.Is(err, repositories.ErrPollNotEditable) {
			return nil, ErrPollConflict
		}
		return nil, fmt.Errorf("failed to update poll: %w", err)
	}

	return existing, nil
}

func (s *PollService) DeletePoll(ctx context.Context, ownerIDHex, pollIDHex string) error {
	ownerID, err := parseObjectID(ownerIDHex, "Invalid creator ID")
	if err != nil {
		return err
	}
	pollID, err := parseObjectID(pollIDHex, "Invalid poll ID")
	if err != nil {
		return err
	}

	if err := s.pollRepo.SoftDelete(ctx, pollID, ownerID); err != nil {
		if errors.Is(err, repositories.ErrPollNotFound) {
			return ErrPollNotFound
		}
		return fmt.Errorf("failed to delete poll: %w", err)
	}

	if s.notifier != nil {
		s.notifier.Notify(
			ctx,
			ownerID,
			models.NotificationPollDeleted,
			"Poll Deleted",
			"A poll was removed from your active workspace.",
			pollID.Hex(),
			"",
		)
	}

	return nil
}

func (s *PollService) PublishPoll(ctx context.Context, ownerIDHex, pollIDHex string) (*models.PublishPollResponse, error) {
	ownerID, err := parseObjectID(ownerIDHex, "Invalid creator ID")
	if err != nil {
		return nil, err
	}
	pollID, err := parseObjectID(pollIDHex, "Invalid poll ID")
	if err != nil {
		return nil, err
	}

	existing, err := s.pollRepo.FindByID(ctx, pollID)
	if err != nil {
		return nil, fmt.Errorf("failed to find poll: %w", err)
	}
	if existing == nil || existing.OwnerID != ownerID {
		return nil, ErrPollNotFound
	}
	if existing.Status != models.PollStatusDraft {
		return nil, ErrPollConflict
	}

	if strings.TrimSpace(existing.Question) == "" || utf8.RuneCountInString(existing.Question) > validators.MaxQuestionLength {
		return nil, &validators.ValidationError{Message: "Poll question is invalid"}
	}
	if len(existing.Options) < validators.MinPollOptions {
		return nil, &validators.ValidationError{Message: "At least 2 valid options are required to publish"}
	}
	if existing.ExpiresAt != nil && !existing.ExpiresAt.UTC().After(time.Now().UTC()) {
		return nil, &validators.ValidationError{Message: "Expiration time must be in the future"}
	}

	now := time.Now().UTC()
	updated, err := s.pollRepo.UpdateStatus(
		ctx,
		pollID,
		ownerID,
		models.PollStatusDraft,
		models.PollStatusPublished,
		&now,
	)
	if err != nil {
		if errors.Is(err, repositories.ErrPollNotEditable) {
			return nil, ErrPollConflict
		}
		return nil, fmt.Errorf("failed to publish poll: %w", err)
	}

	if s.notifier != nil {
		s.notifier.Notify(
			ctx,
			ownerID,
			models.NotificationPollPublished,
			"Poll Published",
			fmt.Sprintf("\"%s\" is now live for public voting.", updated.Question),
			updated.ID.Hex(),
			updated.Slug,
		)
	}

	return &models.PublishPollResponse{
		Message:   "Poll published successfully",
		Slug:      updated.Slug,
		PublicURL: fmt.Sprintf("%s/p/%s", s.frontendURL, updated.Slug),
	}, nil
}

func (s *PollService) GetPublicPollBySlug(ctx context.Context, slug string) (*models.PublicPollResponse, error) {
	cleanSlug := strings.TrimSpace(slug)
	if cleanSlug == "" {
		return nil, ErrPollNotFound
	}

	poll, err := s.pollRepo.FindBySlug(ctx, cleanSlug)
	if err != nil {
		return nil, fmt.Errorf("failed to find public poll: %w", err)
	}
	if poll == nil {
		return nil, ErrPollNotFound
	}

	isExpired := poll.ExpiresAt != nil && !poll.ExpiresAt.UTC().After(time.Now().UTC())
	status := poll.Status
	if isExpired {
		status = models.PollStatusClosed
	}

	return &models.PublicPollResponse{
		Slug:                    poll.Slug,
		Question:                poll.Question,
		Description:             poll.Description,
		Options:                 poll.Options,
		AllowMultipleSelections: poll.AllowMultipleSelections,
		Status:                  status,
		IsExpired:               isExpired,
		ExpiresAt:               poll.ExpiresAt,
		PublishedAt:             poll.PublishedAt,
	}, nil
}

// GetPublicPollsDirectory returns paginated, publicly accessible polls with real vote counts and creator names.
func (s *PollService) GetPublicPollsDirectory(
	ctx context.Context,
	page, limit int,
	search, statusFilter, sortBy string,
) (*models.PublicPollDirectoryResponse, error) {
	if page < 1 {
		page = DefaultPage
	}
	if limit < 1 {
		limit = 12
	} else if limit > MaxLimit {
		limit = MaxLimit
	}

	cleanSearch := strings.TrimSpace(search)
	if utf8.RuneCountInString(cleanSearch) > 100 {
		return nil, &validators.ValidationError{Message: "Search query must not exceed 100 characters"}
	}

	cleanStatus := strings.ToLower(strings.TrimSpace(statusFilter))
	switch cleanStatus {
	case "", "all", "live", "published", "ending_soon", "closed":
	default:
		return nil, &validators.ValidationError{Message: "Invalid status filter"}
	}

	cleanSort := strings.ToLower(strings.TrimSpace(sortBy))
	switch cleanSort {
	case "", "recent", "most_voted", "ending_soon":
	default:
		return nil, &validators.ValidationError{Message: "Invalid sort parameter"}
	}

	var creatorIDs []bson.ObjectID
	if cleanSearch != "" && s.userNames != nil && repositories.ExtractSlugFromSearch(cleanSearch) == "" {
		if matchedIDs, lookupErr := s.userNames.FindIDsByName(ctx, cleanSearch); lookupErr == nil {
			creatorIDs = matchedIDs
		}
	}

	polls, total, voteCounts, err := s.pollRepo.FindPublicPolls(ctx, repositories.PublicPollQuery{
		Page:       page,
		Limit:      limit,
		Search:     cleanSearch,
		CreatorIDs: creatorIDs,
		Status:     cleanStatus,
		Sort:       cleanSort,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch public polls: %w", err)
	}

	if len(polls) > 0 && cleanSort != "most_voted" && s.voteCounter != nil {
		pollIDs := make([]bson.ObjectID, 0, len(polls))
		for _, p := range polls {
			pollIDs = append(pollIDs, p.ID)
		}
		if fetchedCounts, countErr := s.voteCounter.CountVotesByPollIDs(ctx, pollIDs); countErr == nil {
			voteCounts = fetchedCounts
		}
	}

	creatorNames := make(map[bson.ObjectID]string)
	if len(polls) > 0 && s.userNames != nil {
		ownerSet := make(map[bson.ObjectID]struct{})
		ownerIDs := make([]bson.ObjectID, 0, len(polls))
		for _, p := range polls {
			if _, exists := ownerSet[p.OwnerID]; !exists {
				ownerSet[p.OwnerID] = struct{}{}
				ownerIDs = append(ownerIDs, p.OwnerID)
			}
		}
		if fetchedNames, nameErr := s.userNames.FindNamesByIDs(ctx, ownerIDs); nameErr == nil {
			creatorNames = fetchedNames
		}
	}

	now := time.Now().UTC()
	items := make([]models.PublicPollDirectoryItem, 0, len(polls))
	for _, p := range polls {
		isExpired := p.ExpiresAt != nil && !p.ExpiresAt.UTC().After(now)
		effectiveStatus := p.Status
		if isExpired {
			effectiveStatus = models.PollStatusClosed
		}
		items = append(items, models.PublicPollDirectoryItem{
			ID:                      p.ID.Hex(),
			Slug:                    p.Slug,
			Question:                p.Question,
			Description:             p.Description,
			OptionsCount:            len(p.Options),
			Options:                 p.Options,
			Status:                  effectiveStatus,
			IsExpired:               isExpired,
			AllowMultipleSelections: p.AllowMultipleSelections,
			TotalVotes:              voteCounts[p.ID],
			CreatorName:             creatorNames[p.OwnerID],
			ExpiresAt:               p.ExpiresAt,
			PublishedAt:             p.PublishedAt,
		})
	}

	totalPages := int(math.Ceil(float64(total) / float64(limit)))
	return &models.PublicPollDirectoryResponse{
		Polls: items,
		Pagination: models.PaginationMeta{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages,
		},
	}, nil
}

func parseObjectID(raw, errMsg string) (bson.ObjectID, error) {
	id, err := bson.ObjectIDFromHex(strings.TrimSpace(raw))
	if err != nil {
		return bson.NilObjectID, &validators.ValidationError{Message: errMsg}
	}
	return id, nil
}

func buildPollOptions(inputs []models.PollOptionInput) ([]models.PollOption, error) {
	options := make([]models.PollOption, 0, len(inputs))
	for _, in := range inputs {
		optID, err := generateOptionID()
		if err != nil {
			return nil, err
		}
		options = append(options, models.PollOption{
			ID:   optID,
			Text: in.Text,
		})
	}
	return options, nil
}

func generateSecureSlug() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func generateOptionID() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "opt_" + hex.EncodeToString(buf), nil
}
