package ws

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"voxpop/backend/internal/models"

	"github.com/gorilla/websocket"
)

const (
	subscribeReadyTimeout = 3 * time.Second
	initialRetryDelay     = 500 * time.Millisecond
	maxRetryDelay         = 5 * time.Second
)

// SnapshotProvider fetches authoritative poll results for initial snapshots and reconnect recovery.
type SnapshotProvider interface {
	GetResults(ctx context.Context, slug string) (*models.PollResultsResponse, error)
}

// Room manages all connected WebSocket clients and the single Redis subscription for one poll.
type Room struct {
	pollID         string
	slug           string
	mu             sync.Mutex
	clients        map[*Client]struct{}
	buffering      map[*Client][]models.VoteEvent
	lastTotalVotes int64
	ready          chan struct{}
	readyOnce      sync.Once
	cancel         context.CancelFunc
}

func newRoom(pollID, slug string, cancel context.CancelFunc) *Room {
	return &Room{
		pollID:    pollID,
		slug:      slug,
		clients:   make(map[*Client]struct{}),
		buffering: make(map[*Client][]models.VoteEvent),
		ready:     make(chan struct{}),
		cancel:    cancel,
	}
}

func (r *Room) markReady() {
	r.readyOnce.Do(func() {
		close(r.ready)
	})
}

// Hub coordinates poll-specific WebSocket rooms and graceful shutdown.
type Hub struct {
	mu               sync.RWMutex
	rooms            map[string]*Room
	subscriber       PubSubSubscriber
	snapshotProvider SnapshotProvider
	ctx              context.Context
	cancel           context.CancelFunc
	wg               sync.WaitGroup
}

func NewHub(subscriber PubSubSubscriber, snapshotProvider SnapshotProvider) *Hub {
	ctx, cancel := context.WithCancel(context.Background())
	return &Hub{
		rooms:            make(map[string]*Room),
		subscriber:       subscriber,
		snapshotProvider: snapshotProvider,
		ctx:              ctx,
		cancel:           cancel,
	}
}

// RegisterClient adds a client to the poll's room, ensuring the room's Redis subscription is active.
// The client starts in buffering mode until CompleteSnapshot is called.
func (h *Hub) RegisterClient(ctx context.Context, pollID, slug string, conn *websocket.Conn) (*Client, error) {
	h.mu.Lock()
	room, exists := h.rooms[pollID]
	if !exists {
		roomCtx, roomCancel := context.WithCancel(h.ctx)
		room = newRoom(pollID, slug, roomCancel)
		h.rooms[pollID] = room
		h.wg.Add(1)
		go h.runRoom(roomCtx, room)
	}

	client := NewClient(h, room, conn)
	room.mu.Lock()
	room.clients[client] = struct{}{}
	room.buffering[client] = nil
	room.mu.Unlock()
	h.mu.Unlock()

	select {
	case <-room.ready:
	case <-time.After(subscribeReadyTimeout):
	case <-ctx.Done():
		h.Unregister(client)
		return nil, ctx.Err()
	}

	return client, nil
}

// CompleteSnapshot sends the initial authoritative snapshot and replays any newer buffered events.
func (h *Hub) CompleteSnapshot(client *Client, snapshot *models.PollResultsResponse, extra ...models.WSMessage) {
	room := client.room

	snapshotBytes, err := json.Marshal(models.WSMessage{
		Type: models.WSMessageResultsSnapshot,
		Data: snapshot,
	})
	if err == nil {
		if !client.enqueue(snapshotBytes) {
			h.Unregister(client)
			return
		}
	}

	for _, msg := range extra {
		if b, err := json.Marshal(msg); err == nil {
			if !client.enqueue(b) {
				h.Unregister(client)
				return
			}
		}
	}

	room.mu.Lock()
	buffered := room.buffering[client]
	delete(room.buffering, client)
	if snapshot.TotalVotes > room.lastTotalVotes {
		room.lastTotalVotes = snapshot.TotalVotes
	}
	room.mu.Unlock()

	for _, ev := range buffered {
		if ev.TotalVotes <= snapshot.TotalVotes {
			continue
		}
		if b, err := json.Marshal(models.WSMessage{
			Type: models.WSMessageVoteUpdate,
			Data: ev,
		}); err == nil {
			if !client.enqueue(b) {
				h.Unregister(client)
				return
			}
		}
	}
}

// Unregister removes a client from its room and cleans up empty rooms and Redis subscriptions.
func (h *Hub) Unregister(client *Client) {
	if client == nil || client.room == nil {
		return
	}

	room := client.room
	client.closeSend()

	h.mu.Lock()
	defer h.mu.Unlock()

	room.mu.Lock()
	delete(room.clients, client)
	delete(room.buffering, client)
	remaining := len(room.clients)
	room.mu.Unlock()

	if remaining == 0 {
		if current, ok := h.rooms[room.pollID]; ok && current == room {
			delete(h.rooms, room.pollID)
			room.cancel()
		}
	}
}

// RoomCount returns the number of active poll rooms (useful for monitoring and tests).
func (h *Hub) RoomCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms)
}

// ClientCount returns the number of active clients in a given poll room.
func (h *Hub) ClientCount(pollID string) int {
	h.mu.RLock()
	room, ok := h.rooms[pollID]
	h.mu.RUnlock()
	if !ok {
		return 0
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	return len(room.clients)
}

// Shutdown gracefully closes all active rooms and waits for goroutines to exit.
func (h *Hub) Shutdown(timeout time.Duration) {
	h.cancel()

	h.mu.Lock()
	for _, room := range h.rooms {
		room.mu.Lock()
		for c := range room.clients {
			c.closeSend()
		}
		room.clients = make(map[*Client]struct{})
		room.buffering = make(map[*Client][]models.VoteEvent)
		room.mu.Unlock()
		room.cancel()
	}
	h.rooms = make(map[string]*Room)
	h.mu.Unlock()

	done := make(chan struct{})
	go func() {
		h.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(timeout):
		log.Println("WebSocket hub shutdown timed out waiting for rooms")
	}
}

func (h *Hub) runRoom(ctx context.Context, room *Room) {
	defer h.wg.Done()

	channel := PollEventsChannel(room.pollID)
	retryDelay := initialRetryDelay
	firstConnect := true

	for {
		if ctx.Err() != nil {
			return
		}

		sub, err := h.subscriber.Subscribe(ctx, channel)
		if err != nil {
			room.markReady()
			if ctx.Err() != nil {
				return
			}
			log.Printf("Redis subscribe failed for room %s: %v; retrying in %v", room.pollID, err, retryDelay)
			select {
			case <-time.After(retryDelay):
				retryDelay = minDuration(retryDelay*2, maxRetryDelay)
				continue
			case <-ctx.Done():
				return
			}
		}

		room.markReady()
		retryDelay = initialRetryDelay

		// On reconnect, broadcast an authoritative snapshot to heal any missed Pub/Sub events.
		if !firstConnect && h.snapshotProvider != nil {
			h.broadcastRecoverySnapshot(ctx, room)
		}
		firstConnect = false

		disconnected := h.consumeSubscription(ctx, room, sub)
		_ = sub.Close()

		if !disconnected || ctx.Err() != nil {
			return
		}

		log.Printf("Redis subscription lost for room %s; reconnecting...", room.pollID)
		select {
		case <-time.After(retryDelay):
		case <-ctx.Done():
			return
		}
	}
}

func (h *Hub) consumeSubscription(ctx context.Context, room *Room, sub PubSubSubscription) bool {
	msgCh := sub.Messages()
	for {
		select {
		case <-ctx.Done():
			return false
		case payload, ok := <-msgCh:
			if !ok {
				return true
			}
			var event models.VoteEvent
			if err := json.Unmarshal([]byte(payload), &event); err != nil {
				log.Printf("Invalid VoteEvent payload on room %s: %v", room.pollID, err)
				continue
			}
			h.broadcastVoteEvent(room, event)
		}
	}
}

func (h *Hub) broadcastVoteEvent(room *Room, event models.VoteEvent) {
	envelope, err := json.Marshal(models.WSMessage{
		Type: models.WSMessageVoteUpdate,
		Data: event,
	})
	if err != nil {
		return
	}

	var slowClients []*Client

	room.mu.Lock()
	if event.TotalVotes < room.lastTotalVotes {
		room.mu.Unlock()
		return
	}
	room.lastTotalVotes = event.TotalVotes

	for client := range room.clients {
		if _, isBuffering := room.buffering[client]; isBuffering {
			room.buffering[client] = append(room.buffering[client], event)
			continue
		}
		if !client.enqueue(envelope) {
			slowClients = append(slowClients, client)
		}
	}
	room.mu.Unlock()

	for _, slow := range slowClients {
		h.Unregister(slow)
	}
}

func (h *Hub) broadcastRecoverySnapshot(ctx context.Context, room *Room) {
	snapCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	snapshot, err := h.snapshotProvider.GetResults(snapCtx, room.slug)
	if err != nil {
		log.Printf("Failed to fetch recovery snapshot for room %s: %v", room.pollID, err)
		return
	}

	envelope, err := json.Marshal(models.WSMessage{
		Type: models.WSMessageResultsSnapshot,
		Data: snapshot,
	})
	if err != nil {
		return
	}

	var slowClients []*Client
	room.mu.Lock()
	if snapshot.TotalVotes > room.lastTotalVotes {
		room.lastTotalVotes = snapshot.TotalVotes
	}
	for client := range room.clients {
		if _, isBuffering := room.buffering[client]; isBuffering {
			continue
		}
		if !client.enqueue(envelope) {
			slowClients = append(slowClients, client)
		}
	}
	room.mu.Unlock()

	for _, slow := range slowClients {
		h.Unregister(slow)
	}
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
