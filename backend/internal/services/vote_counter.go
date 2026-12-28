package services

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const defaultRedisTimeout = 3 * time.Second

// VoteCounter abstracts atomic vote counting and cache reconciliation.
type VoteCounter interface {
	IncrementVote(ctx context.Context, pollID string, optionIDs []string) (map[string]int64, int64, error)
	GetCounts(ctx context.Context, pollID string) (map[string]int64, int64, bool, error)
	SetCounts(ctx context.Context, pollID string, counts map[string]int64, total int64) error
	Invalidate(ctx context.Context, pollID string) error
}

// RedisVoteCounter implements atomic vote counters using Redis hashes and keys.
type RedisVoteCounter struct {
	client *redis.Client
}

func NewRedisVoteCounter(client *redis.Client) *RedisVoteCounter {
	return &RedisVoteCounter{client: client}
}

func pollVotesKey(pollID string) string {
	return fmt.Sprintf("voxpop:poll:%s:votes", pollID)
}

func pollTotalKey(pollID string) string {
	return fmt.Sprintf("voxpop:poll:%s:total", pollID)
}

func (r *RedisVoteCounter) IncrementVote(ctx context.Context, pollID string, optionIDs []string) (map[string]int64, int64, error) {
	opCtx, cancel := withRedisTimeout(ctx)
	defer cancel()

	votesKey := pollVotesKey(pollID)
	totalKey := pollTotalKey(pollID)

	pipe := r.client.TxPipeline()
	for _, optID := range optionIDs {
		pipe.HIncrBy(opCtx, votesKey, optID, 1)
	}
	totalCmd := pipe.Incr(opCtx, totalKey)
	allCmd := pipe.HGetAll(opCtx, votesKey)

	if _, err := pipe.Exec(opCtx); err != nil {
		return nil, 0, err
	}

	rawMap, err := allCmd.Result()
	if err != nil {
		return nil, 0, err
	}

	counts := make(map[string]int64, len(rawMap))
	for k, v := range rawMap {
		parsed, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, 0, fmt.Errorf("invalid redis count for option %s: %w", k, err)
		}
		counts[k] = parsed
	}

	return counts, totalCmd.Val(), nil
}

func (r *RedisVoteCounter) GetCounts(ctx context.Context, pollID string) (map[string]int64, int64, bool, error) {
	opCtx, cancel := withRedisTimeout(ctx)
	defer cancel()

	votesKey := pollVotesKey(pollID)
	totalKey := pollTotalKey(pollID)

	pipe := r.client.Pipeline()
	totalCmd := pipe.Get(opCtx, totalKey)
	allCmd := pipe.HGetAll(opCtx, votesKey)
	_, err := pipe.Exec(opCtx)
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, 0, false, err
	}

	totalStr, err := totalCmd.Result()
	if errors.Is(err, redis.Nil) {
		return nil, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}

	total, err := strconv.ParseInt(totalStr, 10, 64)
	if err != nil {
		return nil, 0, false, fmt.Errorf("invalid redis total count: %w", err)
	}

	rawMap, err := allCmd.Result()
	if err != nil {
		return nil, 0, false, err
	}

	counts := make(map[string]int64, len(rawMap))
	for k, v := range rawMap {
		parsed, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, 0, false, fmt.Errorf("invalid redis count for option %s: %w", k, err)
		}
		counts[k] = parsed
	}

	return counts, total, true, nil
}

func (r *RedisVoteCounter) SetCounts(ctx context.Context, pollID string, counts map[string]int64, total int64) error {
	opCtx, cancel := withRedisTimeout(ctx)
	defer cancel()

	votesKey := pollVotesKey(pollID)
	totalKey := pollTotalKey(pollID)

	pipe := r.client.TxPipeline()
	pipe.Del(opCtx, votesKey, totalKey)
	if len(counts) > 0 {
		fields := make(map[string]any, len(counts))
		for k, v := range counts {
			fields[k] = v
		}
		pipe.HSet(opCtx, votesKey, fields)
	}
	pipe.Set(opCtx, totalKey, total, 0)

	_, err := pipe.Exec(opCtx)
	return err
}

func (r *RedisVoteCounter) Invalidate(ctx context.Context, pollID string) error {
	opCtx, cancel := withRedisTimeout(ctx)
	defer cancel()

	return r.client.Del(opCtx, pollVotesKey(pollID), pollTotalKey(pollID)).Err()
}

func withRedisTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, defaultRedisTimeout)
}
