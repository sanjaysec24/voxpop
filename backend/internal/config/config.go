package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

const MinJWTSecretLength = 32

type Config struct {
	Port          string
	Environment   string
	MongoURI      string
	MongoDatabase string
	RedisAddress  string
	RedisPassword string
	RedisDB       int
	JWTSecret     string
	FrontendURL   string
}

func Load() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found; using system environment variables")
	}

	redisDB := 0
	if rawDB := os.Getenv("REDIS_DB"); rawDB != "" {
		if parsed, err := strconv.Atoi(rawDB); err == nil && parsed >= 0 {
			redisDB = parsed
		}
	}

	env := strings.ToLower(strings.TrimSpace(getEnv("APP_ENV", "development")))
	isProd := env == "production"

	mongoFallback := "mongodb://localhost:27017"
	redisFallback := "localhost:6379"
	frontendFallback := "http://localhost:5173"
	if isProd {
		mongoFallback = ""
		redisFallback = ""
		frontendFallback = ""
	}

	return &Config{
		Port:          getEnv("PORT", "8080"),
		Environment:   env,
		MongoURI:      getEnv("MONGODB_URI", mongoFallback),
		MongoDatabase: getEnv("MONGODB_DATABASE", "voxpop"),
		RedisAddress:  getEnv("REDIS_ADDR", redisFallback),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		RedisDB:       redisDB,
		JWTSecret:     getEnv("JWT_SECRET", ""),
		FrontendURL:   strings.TrimRight(getEnv("FRONTEND_URL", frontendFallback), "/"),
	}
}

func isLocalhostTarget(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))
	return strings.Contains(lower, "localhost") || strings.Contains(lower, "127.0.0.1")
}

// Validate checks that required security configuration is present and valid.
func (c *Config) Validate() error {
	secret := strings.TrimSpace(c.JWTSecret)
	if secret == "" {
		return fmt.Errorf("JWT_SECRET is required")
	}
	if len(secret) < MinJWTSecretLength {
		return fmt.Errorf("JWT_SECRET must be at least %d characters long", MinJWTSecretLength)
	}

	if c.Environment == "production" {
		if strings.TrimSpace(c.MongoURI) == "" {
			return fmt.Errorf("MONGODB_URI is required in production")
		}
		if isLocalhostTarget(c.MongoURI) {
			return fmt.Errorf("MONGODB_URI must not point to localhost in production")
		}
		if strings.TrimSpace(c.RedisAddress) == "" {
			return fmt.Errorf("REDIS_ADDR is required in production")
		}
		if isLocalhostTarget(c.RedisAddress) {
			return fmt.Errorf("REDIS_ADDR must not point to localhost in production")
		}
		if strings.TrimSpace(c.FrontendURL) == "" {
			return fmt.Errorf("FRONTEND_URL is required in production")
		}
		if !strings.HasPrefix(strings.ToLower(c.FrontendURL), "https://") {
			return fmt.Errorf("FRONTEND_URL must use https:// in production")
		}
		if isLocalhostTarget(c.FrontendURL) {
			return fmt.Errorf("FRONTEND_URL must not point to localhost in production")
		}
	}
	return nil
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
