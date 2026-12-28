package database

import (
	"context"
	"fmt"
	"strings"
	"time"

	"voxpop/backend/internal/config"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Clients struct {
	Mongo *mongo.Client
	Redis *redis.Client
}

func Connect(ctx context.Context, cfg *config.Config) (*Clients, error) {
	// Connect to MongoDB with bounded connect and server selection timeouts.
	mongoOpts := options.Client().
		ApplyURI(cfg.MongoURI).
		SetConnectTimeout(10 * time.Second).
		SetServerSelectionTimeout(10 * time.Second)
	mongoClient, err := mongo.Connect(mongoOpts)
	if err != nil {
		return nil, fmt.Errorf("MongoDB connection failed: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := mongoClient.Ping(pingCtx, nil); err != nil {
		_ = mongoClient.Disconnect(context.Background())
		return nil, fmt.Errorf("MongoDB ping failed: %w", err)
	}

	// Connect to Redis with bounded dial timeout (supports host:port and redis:// / rediss:// URLs).
	var redisOpts *redis.Options
	if strings.HasPrefix(cfg.RedisAddress, "redis://") || strings.HasPrefix(cfg.RedisAddress, "rediss://") {
		parsedOpts, parseErr := redis.ParseURL(cfg.RedisAddress)
		if parseErr != nil {
			_ = mongoClient.Disconnect(context.Background())
			return nil, fmt.Errorf("invalid REDIS_ADDR URL: %w", parseErr)
		}
		if parsedOpts.Password == "" && cfg.RedisPassword != "" {
			parsedOpts.Password = cfg.RedisPassword
		}
		if parsedOpts.DialTimeout == 0 {
			parsedOpts.DialTimeout = 5 * time.Second
		}
		redisOpts = parsedOpts
	} else {
		redisOpts = &redis.Options{
			Addr:        cfg.RedisAddress,
			Password:    cfg.RedisPassword,
			DB:          cfg.RedisDB,
			DialTimeout: 5 * time.Second,
		}
	}
	redisClient := redis.NewClient(redisOpts)

	if err := redisClient.Ping(pingCtx).Err(); err != nil {
		_ = redisClient.Close()
		_ = mongoClient.Disconnect(context.Background())
		return nil, fmt.Errorf("Redis ping failed: %w", err)
	}

	return &Clients{
		Mongo: mongoClient,
		Redis: redisClient,
	}, nil
}
