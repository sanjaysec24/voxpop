package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"voxpop/backend/internal/config"
	"voxpop/backend/internal/database"
	"voxpop/backend/internal/handlers"
	"voxpop/backend/internal/middleware"
	"voxpop/backend/internal/repositories"
	"voxpop/backend/internal/routes"
	"voxpop/backend/internal/services"
	"voxpop/backend/internal/ws"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatalf("Configuration validation failed: %v", err)
	}

	// Connect to MongoDB and Redis.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	clients, err := database.Connect(ctx, cfg)
	cancel()

	if err != nil {
		log.Fatalf("Database startup failed: %v", err)
	}

	defer func() {
		_ = clients.Redis.Close()

		shutdownCtx, shutdownCancel := context.WithTimeout(
			context.Background(), 5*time.Second,
		)
		defer shutdownCancel()

		_ = clients.Mongo.Disconnect(shutdownCtx)
	}()

	db := clients.Mongo.Database(cfg.MongoDatabase)
	userRepo := repositories.NewUserRepository(db)
	pollRepo := repositories.NewPollRepository(db)
	voteRepo := repositories.NewVoteRepository(db)
	settingsRepo := repositories.NewSettingsRepository(db)
	notifRepo := repositories.NewNotificationRepository(db)

	indexCtx, indexCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := userRepo.EnsureIndexes(indexCtx); err != nil {
		indexCancel()
		log.Fatalf("Failed to ensure user indexes: %v", err)
	}
	if err := pollRepo.EnsureIndexes(indexCtx); err != nil {
		indexCancel()
		log.Fatalf("Failed to ensure poll indexes: %v", err)
	}
	if err := voteRepo.EnsureIndexes(indexCtx); err != nil {
		indexCancel()
		log.Fatalf("Failed to ensure vote indexes: %v", err)
	}
	if err := settingsRepo.EnsureIndexes(indexCtx); err != nil {
		indexCancel()
		log.Fatalf("Failed to ensure settings indexes: %v", err)
	}
	if err := notifRepo.EnsureIndexes(indexCtx); err != nil {
		indexCancel()
		log.Fatalf("Failed to ensure notification indexes: %v", err)
	}
	indexCancel()

	jwtManager, err := services.NewJWTManager(cfg.JWTSecret, services.DefaultTokenTTL)
	if err != nil {
		log.Fatalf("Failed to initialize JWT manager: %v", err)
	}
	voterIdentity, err := services.NewVoterIdentityManager(cfg.JWTSecret)
	if err != nil {
		log.Fatalf("Failed to initialize voter identity manager: %v", err)
	}

	notifService := services.NewNotificationService(notifRepo).WithSettingsRepo(settingsRepo)
	notifHandler := handlers.NewNotificationHandler(notifService)
	authService := services.NewAuthService(userRepo, jwtManager).WithNotifier(notifService)
	authHandler := handlers.NewAuthHandler(authService)
	userService := services.NewUserService(userRepo)
	userHandler := handlers.NewUserHandler(userService)
	settingsService := services.NewSettingsService(settingsRepo, userRepo, notifService)
	settingsHandler := handlers.NewSettingsHandler(settingsService)
	pollService := services.NewPollService(pollRepo, cfg.FrontendURL).
		WithDirectoryDeps(voteRepo, userRepo).
		WithNotifier(notifService)
	pollHandler := handlers.NewPollHandler(pollService)
	voteCounter := services.NewRedisVoteCounter(clients.Redis)
	votePublisher := services.NewRedisVoteEventPublisher(clients.Redis)
	voteService := services.NewVoteService(pollRepo, voteRepo, voteCounter, votePublisher)
	voteHandler := handlers.NewVoteHandler(voteService, voterIdentity, cfg.Environment == "production")

	authMiddleware := middleware.RequireAuth(jwtManager)
	authRateLimiter := middleware.NewRateLimiter(20, time.Minute).Middleware()
	voteRateLimiter := middleware.NewRateLimiter(120, time.Minute).Middleware()
	resultsRateLimiter := middleware.NewRateLimiter(240, time.Minute).Middleware()
	wsRateLimiter := middleware.NewRateLimiter(60, time.Minute).Middleware()

	if cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.Default()

	var allowOrigins []string
	if cfg.Environment == "production" {
		if cfg.FrontendURL != "" {
			allowOrigins = []string{cfg.FrontendURL}
		}
	} else {
		allowOrigins = []string{
			"http://localhost:5173",
			"http://localhost:3000",
		}
		if cfg.FrontendURL != "" && cfg.FrontendURL != "http://localhost:5173" && cfg.FrontendURL != "http://localhost:3000" {
			allowOrigins = append(allowOrigins, cfg.FrontendURL)
		}
	}

	wsSubscriber := ws.NewRedisPubSubSubscriber(clients.Redis)
	wsHub := ws.NewHub(wsSubscriber, voteService)
	wsHandler := handlers.NewWSHandler(wsHub, pollRepo, voteService, allowOrigins, cfg.Environment == "production")

	router.Use(cors.New(cors.Config{
		AllowOrigins: allowOrigins,
		AllowMethods: []string{
			"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS",
		},
		AllowHeaders: []string{
			"Origin", "Content-Type", "Authorization",
		},
		AllowCredentials: true,
	}))

	// Basic API health endpoint.
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "VOXPOP API is running!",
		})
	})

	// Readiness endpoint verifying MongoDB and Redis connectivity without exposing credentials.
	router.GET("/ready", func(c *gin.Context) {
		checkCtx, checkCancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer checkCancel()

		mongoStatus := "up"
		if err := clients.Mongo.Ping(checkCtx, nil); err != nil {
			mongoStatus = "down"
		}

		redisStatus := "up"
		if err := clients.Redis.Ping(checkCtx).Err(); err != nil {
			redisStatus = "down"
		}

		ready := mongoStatus == "up" && redisStatus == "up"
		statusCode := http.StatusOK
		statusLabel := "ready"
		if !ready {
			statusCode = http.StatusServiceUnavailable
			statusLabel = "not_ready"
		}

		c.JSON(statusCode, gin.H{
			"success": ready,
			"status":  statusLabel,
			"services": gin.H{
				"mongodb": mongoStatus,
				"redis":   redisStatus,
			},
		})
	})

	routes.RegisterRoutes(
		router,
		authHandler,
		pollHandler,
		voteHandler,
		authMiddleware,
		authRateLimiter,
		voteRateLimiter,
		resultsRateLimiter,
	)
	routes.RegisterUserRoutes(router, userHandler, settingsHandler, authMiddleware)
	routes.RegisterNotificationRoutes(router, notifHandler, authMiddleware)
	routes.RegisterWSRoutes(router, wsHandler, wsRateLimiter)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("VOXPOP API running on port %s", cfg.Port)

		if err := server.ListenAndServe(); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Server error: %v", err)
		}
	}()

	// Graceful shutdown.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("Shutting down VOXPOP API...")

	shutdownCtx, shutdownCancel := context.WithTimeout(
		context.Background(), 5*time.Second,
	)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("Server shutdown error: %v", err)
	}
	wsHub.Shutdown(3 * time.Second)
}
