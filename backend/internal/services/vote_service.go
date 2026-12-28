package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"voxpop/backend/internal/models"
	"voxpop/backend/internal/repositories"
	"voxpop/backend/internal/validators"

	"go.mongodb.org/mongo-driver/v2/bson"
)

var (
	ErrPollUnavailable = errors.New("Poll not found or unavailable")
	ErrPollClosed      = errors.New("This poll is no longer accepting votes")
	ErrAlreadyVoted    = errors.New("You have already voted on this poll")
)

// PollLookupRepository defines poll lookup needed by VoteService.
type PollLookupRepository interface {
	FindBySlugForPublic(ctx context.Context, slug string) (*models.Poll, error)
}

// VoteRepository defines vote persistence and aggregation operations.
type VoteRepository interface {
	Create(ctx context.Context, vote *models.Vote) error
	CountVotesByPoll(ctx context.Context, pollID bson.ObjectID) (int64, error)
	CountVotesByOption(ctx context.Context, pollID bson.ObjectID) (map[string]int64, error)
}

// VoteService implements public vote submission, duplicate prevention, Redis counting, and results retrieval.
type VoteService struct {
	pollRepo  PollLookupRepository
	voteRepo  VoteRepository
	counter   VoteCounter
	publisher VoteEventPublisher
}

func NewVoteService(
	pollRepo PollLookupRepository,
	voteRepo VoteRepository,
	counter VoteCounter,
	publisher VoteEventPublisher,
) *VoteService {
	return &VoteService{
		pollRepo:  pollRepo,
		voteRepo:  voteRepo,
		counter:   counter,
		publisher: publisher,
	}
}

func (s *VoteService) SubmitVote(ctx context.Context, slug, voterID string, req models.SubmitVoteRequest) error {
	cleanSlug := strings.TrimSpace(slug)
	if cleanSlug == "" {
		return ErrPollUnavailable
	}

	poll, err := s.pollRepo.FindBySlugForPublic(ctx, cleanSlug)
	if err != nil {
		return fmt.Errorf("failed to find poll: %w", err)
	}
	if poll == nil {
		return ErrPollUnavailable
	}

	if poll.Status != models.PollStatusPublished {
		return ErrPollClosed
	}
	if poll.ExpiresAt != nil && !poll.ExpiresAt.UTC().After(time.Now().UTC()) {
		return ErrPollClosed
	}

	cleanedOptions, err := validators.ValidateVoteSelection(poll, req.OptionIDs)
	if err != nil {
		return err
	}

	vote := &models.Vote{
		PollID:    poll.ID,
		OptionIDs: cleanedOptions,
		VoterID:   voterID,
	}

	// MongoDB is the durable source of truth; unique index (poll_id, voter_id) prevents concurrent duplicates.
	if err := s.voteRepo.Create(ctx, vote); err != nil {
		if errors.Is(err, repositories.ErrAlreadyVoted) {
			return ErrAlreadyVoted
		}
		return fmt.Errorf("failed to persist vote: %w", err)
	}

	pollIDHex := poll.ID.Hex()
	counts, total, err := s.counter.IncrementVote(ctx, pollIDHex, cleanedOptions)
	if err != nil {
		log.Printf("Redis IncrementVote failed for poll %s; reconciling from MongoDB: %v", pollIDHex, err)
		_ = s.counter.Invalidate(ctx, pollIDHex)
		if recCounts, recTotal, recErr := s.reconcileFromMongo(ctx, poll.ID); recErr == nil {
			counts = recCounts
			total = recTotal
		}
	}

	if s.publisher != nil && counts != nil {
		event := models.VoteEvent{
			PollID:       pollIDHex,
			OptionCounts: counts,
			TotalVotes:   total,
			Timestamp:    time.Now().UTC(),
		}
		if pubErr := s.publisher.PublishVoteEvent(ctx, event); pubErr != nil {
			log.Printf("Failed to publish vote event for poll %s: %v", pollIDHex, pubErr)
		}
	}

	return nil
}

func (s *VoteService) GetResults(ctx context.Context, slug string) (*models.PollResultsResponse, error) {
	cleanSlug := strings.TrimSpace(slug)
	if cleanSlug == "" {
		return nil, ErrPollUnavailable
	}

	poll, err := s.pollRepo.FindBySlugForPublic(ctx, cleanSlug)
	if err != nil {
		return nil, fmt.Errorf("failed to find poll: %w", err)
	}
	if poll == nil {
		return nil, ErrPollUnavailable
	}

	pollIDHex := poll.ID.Hex()
	counts, total, found, err := s.counter.GetCounts(ctx, pollIDHex)
	if err != nil {
		log.Printf("Redis GetCounts failed for poll %s; falling back to MongoDB: %v", pollIDHex, err)
	}
	if err != nil || !found {
		counts, total, err = s.reconcileFromMongo(ctx, poll.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to reconcile poll results: %w", err)
		}
	}

	optionResults := make([]models.OptionResult, 0, len(poll.Options))
	for _, opt := range poll.Options {
		votes := counts[opt.ID]
		percentage := 0.0
		if total > 0 {
			percentage = math.Round((float64(votes)/float64(total))*10000) / 100
		}
		optionResults = append(optionResults, models.OptionResult{
			ID:         opt.ID,
			Text:       opt.Text,
			Votes:      votes,
			Percentage: percentage,
		})
	}

	status := poll.Status
	if poll.ExpiresAt != nil && !poll.ExpiresAt.UTC().After(time.Now().UTC()) {
		status = models.PollStatusClosed
	}

	return &models.PollResultsResponse{
		PollID:     pollIDHex,
		Question:   poll.Question,
		Status:     status,
		TotalVotes: total,
		Options:    optionResults,
	}, nil
}

func (s *VoteService) reconcileFromMongo(ctx context.Context, pollID bson.ObjectID) (map[string]int64, int64, error) {
	total, err := s.voteRepo.CountVotesByPoll(ctx, pollID)
	if err != nil {
		return nil, 0, err
	}

	counts, err := s.voteRepo.CountVotesByOption(ctx, pollID)
	if err != nil {
		return nil, 0, err
	}

	if setErr := s.counter.SetCounts(ctx, pollID.Hex(), counts, total); setErr != nil {
		log.Printf("Failed to rebuild Redis counts for poll %s: %v", pollID.Hex(), setErr)
	}

	return counts, total, nil
}
