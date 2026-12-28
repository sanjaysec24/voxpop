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
	"voxpop/backend/internal/middleware"
	"voxpop/backend/internal/models"
	"voxpop/backend/internal/repositories"
	"voxpop/backend/internal/routes"
	"voxpop/backend/internal/services"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type inMemoryUserProfileRepo struct {
	mu    sync.Mutex
	users map[bson.ObjectID]*models.User
}

func newInMemoryUserProfileRepo() *inMemoryUserProfileRepo {
	return &inMemoryUserProfileRepo{
		users: make(map[bson.ObjectID]*models.User),
	}
}

func (r *inMemoryUserProfileRepo) FindByID(_ context.Context, id bson.ObjectID) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return nil, nil
	}
	cp := *u
	cp.Skills = append([]string(nil), u.Skills...)
	return &cp, nil
}

func (r *inMemoryUserProfileRepo) UpdateProfile(_ context.Context, id bson.ObjectID, req models.UpdateProfileRequest) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return nil, repositories.ErrUserNotFound
	}
	u.Name = req.Name
	u.Role = req.Role
	u.Headline = req.Headline
	u.RegistrationNumber = req.RegistrationNumber
	u.Department = req.Department
	u.AcademicYear = req.AcademicYear
	u.ResidentialStatus = req.ResidentialStatus
	u.Gender = req.Gender
	u.Bio = req.Bio
	u.Skills = append([]string(nil), req.Skills...)
	u.AvatarURL = req.AvatarURL
	u.CoverURL = req.CoverURL
	u.UpdatedAt = time.Now().UTC()

	cp := *u
	cp.Skills = append([]string(nil), u.Skills...)
	return &cp, nil
}

func TestUserProfileHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)

	jwtManager, err := services.NewJWTManager("user-profile-test-secret-at-least-32-chars", 24*time.Hour)
	if err != nil {
		t.Fatalf("NewJWTManager failed: %v", err)
	}

	repo := newInMemoryUserProfileRepo()
	userA := &models.User{
		ID:    bson.NewObjectID(),
		Name:  "Creator A",
		Email: "creatora@example.com",
	}
	userB := &models.User{
		ID:    bson.NewObjectID(),
		Name:  "Creator B",
		Email: "creatorb@example.com",
	}
	repo.users[userA.ID] = userA
	repo.users[userB.ID] = userB

	tokenA, _ := jwtManager.GenerateToken(userA.ID.Hex(), userA.Email)
	tokenB, _ := jwtManager.GenerateToken(userB.ID.Hex(), userB.Email)

	userService := services.NewUserService(repo)
	userHandler := handlers.NewUserHandler(userService)

	router := gin.New()
	routes.RegisterUserRoutes(router, userHandler, nil, middleware.RequireAuth(jwtManager))

	t.Run("requires authentication", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodGet, "/api/users/me", "", nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("reads own profile with completeness", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodGet, "/api/users/me", tokenA, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			Success bool                       `json:"success"`
			Data    models.UserProfileResponse `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.Data.Email != "creatora@example.com" || resp.Data.Completeness.Total != 8 {
			t.Fatalf("unexpected profile response: %+v", resp.Data)
		}
	})

	t.Run("updates profile and recalculates completeness", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodPut, "/api/users/me", tokenA, map[string]any{
			"name":               "Creator A Updated",
			"role":               "Student Lead",
			"headline":           "Building real-time polls",
			"registrationNumber": "212224230242",
			"department":         "AI & DS",
			"academicYear":       "3rd Year",
			"residentialStatus":  "Day Scholar",
			"gender":             "Male",
			"bio":                "Testing bio persistence",
			"skills":             []string{"Go", "React"},
			"avatarUrl":          "https://example.com/avatar.jpg",
			"coverUrl":           "https://example.com/cover.jpg",
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			Data struct {
				Profile models.UserProfileResponse `json:"profile"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.Data.Profile.Completeness.Completed != 8 || resp.Data.Profile.Completeness.Percentage != 100 {
			t.Fatalf("expected 8/8 (100%%) completeness, got %+v", resp.Data.Profile.Completeness)
		}
	})

	t.Run("creator B profile remains isolated from creator A", func(t *testing.T) {
		rec := performAuthJSONRequest(router, http.MethodGet, "/api/users/me", tokenB, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if strings.Contains(rec.Body.String(), "212224230242") || strings.Contains(rec.Body.String(), "creatora@example.com") {
			t.Fatalf("creator B must not see creator A data: %s", rec.Body.String())
		}
	})

	t.Run("rejects unknown or privileged fields and invalid inputs", func(t *testing.T) {
		badCases := []struct {
			name string
			body any
		}{
			{
				name: "privileged email field",
				body: map[string]any{"name": "Test", "email": "hacked@example.com"},
			},
			{
				name: "bio over 500 chars",
				body: map[string]any{"name": "Test", "bio": strings.Repeat("a", 501)},
			},
			{
				name: "duplicate skills",
				body: map[string]any{"name": "Test", "skills": []string{"Go", "go"}},
			},
			{
				name: "invalid avatar url",
				body: map[string]any{"name": "Test", "avatarUrl": "data:image/png;base64,abc"},
			},
			{
				name: "invalid academic year",
				body: map[string]any{"name": "Test", "academicYear": "10th Year"},
			},
		}

		for _, tc := range badCases {
			t.Run(tc.name, func(t *testing.T) {
				b, _ := json.Marshal(tc.body)
				req := httptest.NewRequest(http.MethodPut, "/api/users/me", bytes.NewReader(b))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", "Bearer "+tokenA)
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("%s: expected 400, got %d (%s)", tc.name, rec.Code, rec.Body.String())
				}
			})
		}
	})
}
