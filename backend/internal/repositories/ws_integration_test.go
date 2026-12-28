package repositories_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"voxpop/backend/internal/handlers"
	"voxpop/backend/internal/models"
	"voxpop/backend/internal/repositories"
	"voxpop/backend/internal/routes"
	"voxpop/backend/internal/services"
	"voxpop/backend/internal/ws"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestWebSocketLiveBroadcastMongoAndRedisIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mongoURI := os.Getenv("MONGODB_URI")
	if mongoURI == "" {
		mongoURI = "mongodb://localhost:27017"
	}
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	mongoClient, err := mongo.Connect(options.Client().ApplyURI(mongoURI))
	if err != nil {
		t.Fatalf("MongoDB connect error: %v", err)
	}
	defer func() {
		_ = mongoClient.Disconnect(context.Background())
	}()
	if err := mongoClient.Ping(ctx, nil); err != nil {
		t.Fatalf("MongoDB not reachable at %s: %v", mongoURI, err)
	}

	redisClient := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer func() {
		_ = redisClient.Close()
	}()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		t.Fatalf("Redis not reachable at %s: %v", redisAddr, err)
	}

	db := mongoClient.Database("voxpop_integration_test")
	pollRepo := repositories.NewPollRepository(db)
	voteRepo := repositories.NewVoteRepository(db)
	_ = pollRepo.EnsureIndexes(ctx)
	_ = voteRepo.EnsureIndexes(ctx)

	slug := fmt.Sprintf("ws-int-%d", time.Now().UnixNano())
	poll := &models.Poll{
		OwnerID:  bson.NewObjectID(),
		Question: "Live Redis+WS Poll?",
		Options: []models.PollOption{
			{ID: "opt_1", Text: "Go"},
			{ID: "opt_2", Text: "Rust"},
		},
		Slug:   slug,
		Status: models.PollStatusPublished,
	}
	if err := pollRepo.Create(ctx, poll); err != nil {
		t.Fatalf("pollRepo.Create failed: %v", err)
	}

	counter := services.NewRedisVoteCounter(redisClient)
	publisher := services.NewRedisVoteEventPublisher(redisClient)
	voteService := services.NewVoteService(pollRepo, voteRepo, counter, publisher)
	voterMgr, _ := services.NewVoterIdentityManager("ws-int-test-secret-at-least-32-characters")
	voteHandler := handlers.NewVoteHandler(voteService, voterMgr, false)

	hub := ws.NewHub(ws.NewRedisPubSubSubscriber(redisClient), voteService)
	defer hub.Shutdown(2 * time.Second)
	wsHandler := handlers.NewWSHandler(hub, pollRepo, voteService, []string{"http://localhost:5173"}, false)

	defer func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = db.Collection("polls").DeleteOne(cleanCtx, bson.M{"_id": poll.ID})
		_, _ = db.Collection("votes").DeleteMany(cleanCtx, bson.M{"poll_id": poll.ID})
		_ = counter.Invalidate(cleanCtx, poll.ID.Hex())
	}()

	router := gin.New()
	routes.RegisterRoutes(router, nil, nil, voteHandler, nil, nil, nil, nil)
	routes.RegisterWSRoutes(router, wsHandler, nil)

	srv := httptest.NewServer(router)
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/polls/" + slug
	c1, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial c1 failed: %v", err)
	}
	defer func() { _ = c1.Close() }()

	c2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial c2 failed: %v", err)
	}
	defer func() { _ = c2.Close() }()

	// Consume initial results_snapshot from both clients.
	for _, conn := range []*websocket.Conn{c1, c2} {
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, raw, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("failed reading initial snapshot: %v", err)
		}
		var env struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal(raw, &env)
		if env.Type != models.WSMessageResultsSnapshot {
			t.Fatalf("expected results_snapshot, got %s", env.Type)
		}
	}

	// Cast a real HTTP vote -> MongoDB + Redis HINCRBY + Redis Pub/Sub -> both WS clients.
	resp, err := http.Post(srv.URL+"/api/public/polls/"+slug+"/vote", "application/json", bytes.NewBufferString(`{"optionIds":["opt_1"]}`))
	if err != nil {
		t.Fatalf("HTTP vote failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 vote, got %d", resp.StatusCode)
	}

	for idx, conn := range []*websocket.Conn{c1, c2} {
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, raw, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("client %d failed reading vote_update: %v", idx+1, err)
		}
		var msg struct {
			Type string           `json:"type"`
			Data models.VoteEvent `json:"data"`
		}
		_ = json.Unmarshal(raw, &msg)
		if msg.Type != models.WSMessageVoteUpdate || msg.Data.TotalVotes != 1 || msg.Data.OptionCounts["opt_1"] != 1 {
			t.Fatalf("client %d received unexpected update: %+v", idx+1, msg)
		}
	}
}
