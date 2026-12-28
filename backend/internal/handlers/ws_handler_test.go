package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"voxpop/backend/internal/handlers"
	"voxpop/backend/internal/models"
	"voxpop/backend/internal/routes"
	"voxpop/backend/internal/services"
	"voxpop/backend/internal/ws"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type localPubSubBroker struct {
	mu   sync.Mutex
	subs map[string][]chan string
}

func newLocalPubSubBroker() *localPubSubBroker {
	return &localPubSubBroker{
		subs: make(map[string][]chan string),
	}
}

func (b *localPubSubBroker) PublishVoteEvent(_ context.Context, event models.VoteEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	channel := ws.PollEventsChannel(event.PollID)

	b.mu.Lock()
	defer b.mu.Unlock()
	for _, ch := range b.subs[channel] {
		select {
		case ch <- string(payload):
		default:
		}
	}
	return nil
}

func (b *localPubSubBroker) Subscribe(_ context.Context, channel string) (ws.PubSubSubscription, error) {
	ch := make(chan string, 32)
	b.mu.Lock()
	b.subs[channel] = append(b.subs[channel], ch)
	b.mu.Unlock()

	return &localSub{broker: b, channel: channel, ch: ch}, nil
}

type localSub struct {
	broker  *localPubSubBroker
	channel string
	ch      chan string
	once    sync.Once
}

func (s *localSub) Messages() <-chan string { return s.ch }

func (s *localSub) Close() error {
	s.once.Do(func() {
		s.broker.mu.Lock()
		list := s.broker.subs[s.channel]
		for i, c := range list {
			if c == s.ch {
				s.broker.subs[s.channel] = append(list[:i], list[i+1:]...)
				break
			}
		}
		s.broker.mu.Unlock()
		close(s.ch)
	})
	return nil
}

func TestWebSocketHandlerEndToEnd(t *testing.T) {
	gin.SetMode(gin.TestMode)

	pollLookup := &inMemoryPollLookup{polls: make(map[string]*models.Poll)}
	voteRepo := newInMemoryVoteRepo()
	counter := newInMemoryVoteCounter()
	broker := newLocalPubSubBroker()

	poll1 := &models.Poll{
		ID:       bson.NewObjectID(),
		OwnerID:  bson.NewObjectID(),
		Question: "Poll 1?",
		Options: []models.PollOption{
			{ID: "opt_go", Text: "Go"},
			{ID: "opt_py", Text: "Python"},
		},
		Slug:   "poll-1",
		Status: models.PollStatusPublished,
	}
	poll2 := &models.Poll{
		ID:       bson.NewObjectID(),
		OwnerID:  bson.NewObjectID(),
		Question: "Poll 2?",
		Options: []models.PollOption{
			{ID: "opt_a", Text: "A"},
			{ID: "opt_b", Text: "B"},
		},
		Slug:   "poll-2",
		Status: models.PollStatusPublished,
	}
	draftPoll := &models.Poll{
		ID:       bson.NewObjectID(),
		Question: "Draft?",
		Options:  []models.PollOption{{ID: "opt_1", Text: "1"}, {ID: "opt_2", Text: "2"}},
		Slug:     "draft-ws",
		Status:   models.PollStatusDraft,
	}
	deletedPoll := &models.Poll{
		ID:       bson.NewObjectID(),
		Question: "Deleted?",
		Options:  []models.PollOption{{ID: "opt_1", Text: "1"}, {ID: "opt_2", Text: "2"}},
		Slug:     "deleted-ws",
		Status:   models.PollStatusDeleted,
	}

	pollLookup.polls[poll1.Slug] = poll1
	pollLookup.polls[poll2.Slug] = poll2
	pollLookup.polls[draftPoll.Slug] = draftPoll
	pollLookup.polls[deletedPoll.Slug] = deletedPoll

	voterMgr, err := services.NewVoterIdentityManager("ws-handler-test-secret-at-least-32-chars")
	if err != nil {
		t.Fatalf("NewVoterIdentityManager failed: %v", err)
	}

	voteService := services.NewVoteService(pollLookup, voteRepo, counter, broker)
	voteHandler := handlers.NewVoteHandler(voteService, voterMgr, false)

	hub := ws.NewHub(broker, voteService)
	defer hub.Shutdown(2 * time.Second)

	wsHandler := handlers.NewWSHandler(hub, pollLookup, voteService, []string{"http://localhost:5173"}, false)

	router := gin.New()
	routes.RegisterRoutes(router, nil, nil, voteHandler, nil, nil, nil, nil)
	routes.RegisterWSRoutes(router, wsHandler, nil)

	srv := httptest.NewServer(router)
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	t.Run("origin validation", func(t *testing.T) {
		prodHandler := handlers.NewWSHandler(hub, pollLookup, voteService, []string{"https://voxpop.app"}, true)

		reqNoOrigin, _ := http.NewRequest(http.MethodGet, srv.URL+"/ws/polls/poll-1", nil)
		if prodHandler.CheckOrigin(reqNoOrigin) {
			t.Fatal("production CheckOrigin must reject empty Origin")
		}

		reqBadOrigin, _ := http.NewRequest(http.MethodGet, srv.URL+"/ws/polls/poll-1", nil)
		reqBadOrigin.Header.Set("Origin", "https://evil.example")
		if prodHandler.CheckOrigin(reqBadOrigin) {
			t.Fatal("production CheckOrigin must reject unknown Origin")
		}

		reqGoodOrigin, _ := http.NewRequest(http.MethodGet, srv.URL+"/ws/polls/poll-1", nil)
		reqGoodOrigin.Header.Set("Origin", "https://voxpop.app")
		if !prodHandler.CheckOrigin(reqGoodOrigin) {
			t.Fatal("production CheckOrigin must accept configured Origin")
		}
	})

	t.Run("rejects draft, deleted, and invalid slug", func(t *testing.T) {
		for _, slug := range []string{"draft-ws", "deleted-ws", "does-not-exist"} {
			_, resp, err := websocket.DefaultDialer.Dial(wsURL+"/ws/polls/"+slug, nil)
			if err == nil {
				t.Fatalf("expected dial error for slug %s", slug)
			}
			if resp == nil || resp.StatusCode != http.StatusNotFound {
				t.Fatalf("expected 404 for slug %s, got %+v", slug, resp)
			}
		}
	})

	t.Run("initial snapshot, room isolation, multi-client broadcast, and disconnect cleanup", func(t *testing.T) {
		reqHeader := http.Header{"Origin": []string{"http://localhost:5173"}}
		c1, _, err := websocket.DefaultDialer.Dial(wsURL+"/ws/polls/poll-1", reqHeader)
		if err != nil {
			t.Fatalf("dial c1 failed: %v", err)
		}
		c2, _, err := websocket.DefaultDialer.Dial(wsURL+"/ws/polls/poll-1", reqHeader)
		if err != nil {
			t.Fatalf("dial c2 failed: %v", err)
		}
		cOther, _, err := websocket.DefaultDialer.Dial(wsURL+"/ws/polls/poll-2", reqHeader)
		if err != nil {
			t.Fatalf("dial cOther failed: %v", err)
		}

		readMsg := func(conn *websocket.Conn) (string, string) {
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			_, raw, err := conn.ReadMessage()
			if err != nil {
				t.Fatalf("ReadMessage failed: %v", err)
			}
			var env struct {
				Type string `json:"type"`
			}
			_ = json.Unmarshal(raw, &env)
			return env.Type, string(raw)
		}

		for _, conn := range []*websocket.Conn{c1, c2, cOther} {
			msgType, raw := readMsg(conn)
			if msgType != models.WSMessageResultsSnapshot {
				t.Fatalf("expected results_snapshot first, got %s: %s", msgType, raw)
			}
		}

		// Submit a real vote to poll-1 via HTTP.
		voteResp, err := http.Post(srv.URL+"/api/public/polls/poll-1/vote", "application/json", bytes.NewBufferString(`{"optionIds":["opt_go"]}`))
		if err != nil {
			t.Fatalf("HTTP vote failed: %v", err)
		}
		_ = voteResp.Body.Close()
		if voteResp.StatusCode != http.StatusCreated {
			t.Fatalf("expected 201 vote, got %d", voteResp.StatusCode)
		}

		// Both c1 and c2 must receive vote_update with totalVotes=1 and no voterId.
		for idx, conn := range []*websocket.Conn{c1, c2} {
			msgType, raw := readMsg(conn)
			if msgType != models.WSMessageVoteUpdate {
				t.Fatalf("client %d expected vote_update, got %s: %s", idx+1, msgType, raw)
			}
			if strings.Contains(raw, "voterId") || strings.Contains(raw, "voter_id") {
				t.Fatalf("WS message must never expose voterId: %s", raw)
			}
			var update struct {
				Data models.VoteEvent `json:"data"`
			}
			_ = json.Unmarshal([]byte(raw), &update)
			if update.Data.TotalVotes != 1 || update.Data.OptionCounts["opt_go"] != 1 {
				t.Fatalf("unexpected vote_update payload: %+v", update.Data)
			}
		}

		// Unrelated poll-2 client must NOT receive poll-1's vote_update.
		_ = cOther.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		if _, raw, err := cOther.ReadMessage(); err == nil {
			t.Fatalf("poll-2 client received unexpected message: %s", string(raw))
		}

		// Disconnect all clients and verify empty room cleanup.
		_ = c1.Close()
		_ = c2.Close()
		_ = cOther.Close()

		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if hub.RoomCount() == 0 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if hub.RoomCount() != 0 {
			t.Fatalf("expected RoomCount=0 after all disconnects, got %d", hub.RoomCount())
		}
	})
}
