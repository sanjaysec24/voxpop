package services

import (
	"context"
	"encoding/json"
	"fmt"

	"voxpop/backend/internal/models"

	"github.com/redis/go-redis/v9"
)

// VoteEventPublisher defines the boundary for publishing real-time vote updates (used by WebSockets).
type VoteEventPublisher interface {
	PublishVoteEvent(ctx context.Context, event models.VoteEvent) error
}

// RedisVoteEventPublisher publishes VoteEvents to a per-poll Redis Pub/Sub channel.
type RedisVoteEventPublisher struct {
	client *redis.Client
}

func NewRedisVoteEventPublisher(client *redis.Client) *RedisVoteEventPublisher {
	return &RedisVoteEventPublisher{client: client}
}

func pollEventsChannel(pollID string) string {
	return fmt.Sprintf("voxpop:poll:%s:events", pollID)
}

func (p *RedisVoteEventPublisher) PublishVoteEvent(ctx context.Context, event models.VoteEvent) error {
	opCtx, cancel := withRedisTimeout(ctx)
	defer cancel()

	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal vote event: %w", err)
	}
	return p.client.Publish(opCtx, pollEventsChannel(event.PollID), payload).Err()
}

// NoopVoteEventPublisher is a safe no-op publisher for environments without Pub/Sub.
type NoopVoteEventPublisher struct{}

func (NoopVoteEventPublisher) PublishVoteEvent(context.Context, models.VoteEvent) error {
	return nil
}
