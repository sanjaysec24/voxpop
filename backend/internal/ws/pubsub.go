package ws

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// PubSubSubscription represents an active subscription to a single pub/sub channel.
type PubSubSubscription interface {
	Messages() <-chan string
	Close() error
}

// PubSubSubscriber creates subscriptions to pub/sub channels.
type PubSubSubscriber interface {
	Subscribe(ctx context.Context, channel string) (PubSubSubscription, error)
}

// PollEventsChannel returns the canonical Redis Pub/Sub channel name for a poll ID.
func PollEventsChannel(pollID string) string {
	return fmt.Sprintf("voxpop:poll:%s:events", pollID)
}

// RedisPubSubSubscriber implements PubSubSubscriber using go-redis v9.
type RedisPubSubSubscriber struct {
	client *redis.Client
}

func NewRedisPubSubSubscriber(client *redis.Client) *RedisPubSubSubscriber {
	return &RedisPubSubSubscriber{client: client}
}

func (s *RedisPubSubSubscriber) Subscribe(ctx context.Context, channel string) (PubSubSubscription, error) {
	pubsub := s.client.Subscribe(ctx, channel)
	// Wait for confirmation that subscription is created before returning.
	if _, err := pubsub.Receive(ctx); err != nil {
		_ = pubsub.Close()
		return nil, err
	}

	msgCh := make(chan string, 64)
	subCtx, cancel := context.WithCancel(context.Background())

	go func() {
		defer close(msgCh)
		redisCh := pubsub.Channel()
		for {
			select {
			case <-subCtx.Done():
				return
			case msg, ok := <-redisCh:
				if !ok {
					return
				}
				select {
				case msgCh <- msg.Payload:
				case <-subCtx.Done():
					return
				}
			}
		}
	}()

	return &redisSub{
		pubsub: pubsub,
		msgCh:  msgCh,
		cancel: cancel,
	}, nil
}

type redisSub struct {
	pubsub *redis.PubSub
	msgCh  chan string
	cancel context.CancelFunc
}

func (r *redisSub) Messages() <-chan string {
	return r.msgCh
}

func (r *redisSub) Close() error {
	r.cancel()
	return r.pubsub.Close()
}
