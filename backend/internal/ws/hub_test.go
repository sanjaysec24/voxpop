package ws

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"voxpop/backend/internal/models"

	"github.com/gorilla/websocket"
)

type fakeSub struct {
	ch     chan string
	closed bool
	mu     sync.Mutex
}

func newFakeSub() *fakeSub {
	return &fakeSub{ch: make(chan string, 16)}
}

func (s *fakeSub) Messages() <-chan string {
	return s.ch
}

func (s *fakeSub) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		close(s.ch)
	}
	return nil
}

type fakeSubscriber struct {
	mu       sync.Mutex
	subCalls int
	subs     []*fakeSub
}

func (f *fakeSubscriber) Subscribe(_ context.Context, _ string) (PubSubSubscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.subCalls++
	sub := newFakeSub()
	f.subs = append(f.subs, sub)
	return sub, nil
}

type fakeSnapshotProvider struct {
	mu       sync.Mutex
	snapshot *models.PollResultsResponse
}

func (p *fakeSnapshotProvider) GetResults(_ context.Context, _ string) (*models.PollResultsResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	cp := *p.snapshot
	return &cp, nil
}

func TestHubSlowClientEvictionAndRoomCleanup(t *testing.T) {
	sub := &fakeSubscriber{}
	snap := &fakeSnapshotProvider{
		snapshot: &models.PollResultsResponse{
			PollID:     "poll_1",
			Question:   "Test?",
			Status:     models.PollStatusPublished,
			TotalVotes: 0,
		},
	}

	hub := NewHub(sub, snap)
	defer hub.Shutdown(2 * time.Second)

	fastClient, err := hub.RegisterClient(context.Background(), "poll_1", "slug-1", (*websocket.Conn)(nil))
	if err != nil {
		t.Fatalf("RegisterClient fast failed: %v", err)
	}
	slowClient, err := hub.RegisterClient(context.Background(), "poll_1", "slug-1", (*websocket.Conn)(nil))
	if err != nil {
		t.Fatalf("RegisterClient slow failed: %v", err)
	}

	hub.CompleteSnapshot(fastClient, snap.snapshot)
	hub.CompleteSnapshot(slowClient, snap.snapshot)

	// Drain initial snapshot from fastClient, but leave slowClient unread and fill its buffer.
	<-fastClient.send
	for i := 0; i < sendBufferSize; i++ {
		_ = slowClient.enqueue([]byte(`{"type":"filler"}`))
	}

	sub.mu.Lock()
	activeSub := sub.subs[0]
	sub.mu.Unlock()

	eventBytes, _ := json.Marshal(models.VoteEvent{
		PollID:       "poll_1",
		OptionCounts: map[string]int64{"opt_1": 1},
		TotalVotes:   1,
		Timestamp:    time.Now().UTC(),
	})
	activeSub.ch <- string(eventBytes)

	// Fast client must receive the vote_update without being blocked.
	select {
	case msg := <-fastClient.send:
		if len(msg) == 0 {
			t.Fatal("expected non-empty vote_update")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for fastClient to receive vote_update")
	}

	// Slow client should have been evicted.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if hub.ClientCount("poll_1") == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if hub.ClientCount("poll_1") != 1 {
		t.Fatalf("expected slowClient to be evicted leaving 1 client, got %d", hub.ClientCount("poll_1"))
	}

	hub.Unregister(fastClient)
	if hub.RoomCount() != 0 {
		t.Fatalf("expected empty room to be removed, got RoomCount=%d", hub.RoomCount())
	}
}

func TestHubRedisDisconnectAndReconnectRecovery(t *testing.T) {
	sub := &fakeSubscriber{}
	snap := &fakeSnapshotProvider{
		snapshot: &models.PollResultsResponse{
			PollID:     "poll_reconnect",
			Question:   "Reconnect?",
			Status:     models.PollStatusPublished,
			TotalVotes: 0,
		},
	}

	hub := NewHub(sub, snap)
	defer hub.Shutdown(2 * time.Second)

	client, err := hub.RegisterClient(context.Background(), "poll_reconnect", "slug-rec", (*websocket.Conn)(nil))
	if err != nil {
		t.Fatalf("RegisterClient failed: %v", err)
	}
	hub.CompleteSnapshot(client, snap.snapshot)
	<-client.send // consume initial snapshot

	// Update authoritative snapshot and close the first Redis subscription to simulate disconnect.
	snap.mu.Lock()
	snap.snapshot = &models.PollResultsResponse{
		PollID:     "poll_reconnect",
		Question:   "Reconnect?",
		Status:     models.PollStatusPublished,
		TotalVotes: 5,
	}
	snap.mu.Unlock()

	sub.mu.Lock()
	firstSub := sub.subs[0]
	sub.mu.Unlock()
	_ = firstSub.Close()

	// Hub should reconnect and broadcast a recovery results_snapshot with totalVotes=5.
	select {
	case raw := <-client.send:
		var msg struct {
			Type string                     `json:"type"`
			Data models.PollResultsResponse `json:"data"`
		}
		if err := json.Unmarshal(raw, &msg); err != nil {
			t.Fatalf("unmarshal recovery message failed: %v", err)
		}
		if msg.Type != models.WSMessageResultsSnapshot || msg.Data.TotalVotes != 5 {
			t.Fatalf("expected recovery results_snapshot with totalVotes=5, got %+v", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for reconnect recovery snapshot")
	}

	sub.mu.Lock()
	calls := sub.subCalls
	sub.mu.Unlock()
	if calls < 2 {
		t.Fatalf("expected at least 2 Subscribe calls after reconnect, got %d", calls)
	}
}
