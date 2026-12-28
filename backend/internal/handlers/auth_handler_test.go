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
	"voxpop/backend/internal/repositories"
	"voxpop/backend/internal/routes"
	"voxpop/backend/internal/services"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type inMemoryUserRepo struct {
	mu    sync.Mutex
	users map[string]*models.User
}

func newInMemoryUserRepo() *inMemoryUserRepo {
	return &inMemoryUserRepo{
		users: make(map[string]*models.User),
	}
}

func (r *inMemoryUserRepo) Create(_ context.Context, user *models.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.users[user.Email]; exists {
		return repositories.ErrDuplicateEmail
	}

	now := time.Now().UTC()
	user.ID = bson.NewObjectID()
	user.CreatedAt = now
	user.UpdatedAt = now

	stored := *user
	r.users[user.Email] = &stored
	return nil
}

func (r *inMemoryUserRepo) FindByEmail(_ context.Context, email string) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	user, exists := r.users[email]
	if !exists {
		return nil, nil
	}
	copyUser := *user
	return &copyUser, nil
}

func setupTestRouter(t *testing.T) (*gin.Engine, *services.JWTManager) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	jwtManager, err := services.NewJWTManager("handler-test-secret-at-least-32-chars", 24*time.Hour)
	if err != nil {
		t.Fatalf("NewJWTManager failed: %v", err)
	}

	repo := newInMemoryUserRepo()
	authService := services.NewAuthService(repo, jwtManager)
	authHandler := handlers.NewAuthHandler(authService)

	router := gin.New()
	routes.RegisterRoutes(router, authHandler, nil, nil, nil, nil, nil, nil)
	return router, jwtManager
}

func performJSONRequest(router *gin.Engine, method, path string, payload any) *httptest.ResponseRecorder {
	bodyBytes, _ := json.Marshal(payload)
	req := httptest.NewRequest(method, path, bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestAuthHandlers(t *testing.T) {
	router, jwtManager := setupTestRouter(t)

	t.Run("successful signup returns 201 and omits password hash", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/api/auth/signup", map[string]string{
			"name":     "  Test Creator  ",
			"email":    "  Creator@Example.com ",
			"password": "VoxpopTest@123",
		})

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}

		rawBody := rec.Body.String()
		if strings.Contains(rawBody, "passwordHash") || strings.Contains(rawBody, "password_hash") || strings.Contains(rawBody, "$2a$") || strings.Contains(rawBody, "$2b$") {
			t.Fatalf("response must not expose password hash: %s", rawBody)
		}

		var resp struct {
			Success bool `json:"success"`
			Data    struct {
				Message     string      `json:"message"`
				AccessToken string      `json:"accessToken"`
				User        models.User `json:"user"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal failed: %v", err)
		}
		if !resp.Success {
			t.Fatal("expected success=true")
		}
		if resp.Data.User.Email != "creator@example.com" {
			t.Errorf("expected normalized email creator@example.com, got %s", resp.Data.User.Email)
		}
		if resp.Data.User.Name != "Test Creator" {
			t.Errorf("expected trimmed name Test Creator, got %s", resp.Data.User.Name)
		}
		if resp.Data.AccessToken == "" {
			t.Fatal("expected non-empty accessToken")
		}
		claims, err := jwtManager.VerifyToken(resp.Data.AccessToken)
		if err != nil {
			t.Fatalf("returned token failed verification: %v", err)
		}
		if claims.Email != "creator@example.com" {
			t.Errorf("expected token email creator@example.com, got %s", claims.Email)
		}
	})

	t.Run("duplicate signup returns 409", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/api/auth/signup", map[string]string{
			"name":     "Another Creator",
			"email":    "creator@example.com",
			"password": "VoxpopTest@123",
		})

		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("successful login returns 200 and omits password hash", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/api/auth/login", map[string]string{
			"email":    " CREATOR@EXAMPLE.COM ",
			"password": "VoxpopTest@123",
		})

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}

		rawBody := rec.Body.String()
		if strings.Contains(rawBody, "passwordHash") || strings.Contains(rawBody, "password_hash") || strings.Contains(rawBody, "$2a$") {
			t.Fatalf("login response must not expose password hash: %s", rawBody)
		}
	})

	t.Run("incorrect password returns 401 with generic message", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/api/auth/login", map[string]string{
			"email":    "creator@example.com",
			"password": "WrongPassword@123",
		})

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
		}

		var resp struct {
			Success bool   `json:"success"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal failed: %v", err)
		}
		if resp.Message != "Invalid email or password" {
			t.Errorf("expected generic error message, got %q", resp.Message)
		}
	})

	t.Run("invalid email returns 400", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/api/auth/signup", map[string]string{
			"name":     "Test Creator",
			"email":    "not-an-email",
			"password": "VoxpopTest@123",
		})

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing required fields returns 400", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/api/auth/signup", map[string]string{
			"email": "missing@example.com",
		})

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("short password returns 400", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/api/auth/signup", map[string]string{
			"name":     "Test Creator",
			"email":    "shortpw@example.com",
			"password": "short",
		})

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("password over 72 bytes returns 400", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/api/auth/signup", map[string]string{
			"name":     "Test Creator",
			"email":    "longpw@example.com",
			"password": strings.Repeat("a", 73),
		})

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}
