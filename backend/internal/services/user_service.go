package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"voxpop/backend/internal/models"
	"voxpop/backend/internal/repositories"
	"voxpop/backend/internal/validators"

	"go.mongodb.org/mongo-driver/v2/bson"
)

var ErrUserNotFound = errors.New("User not found")

// UserProfileRepository defines persistence operations required by UserService.
type UserProfileRepository interface {
	FindByID(ctx context.Context, id bson.ObjectID) (*models.User, error)
	UpdateProfile(ctx context.Context, id bson.ObjectID, req models.UpdateProfileRequest) (*models.User, error)
}

// UserService implements authenticated creator profile retrieval and updates.
type UserService struct {
	userRepo UserProfileRepository
}

func NewUserService(userRepo UserProfileRepository) *UserService {
	return &UserService{userRepo: userRepo}
}

func (s *UserService) GetProfile(ctx context.Context, userIDHex string) (*models.UserProfileResponse, error) {
	userID, err := parseObjectID(userIDHex, "Invalid user ID")
	if err != nil {
		return nil, err
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user profile: %w", err)
	}
	if user == nil {
		return nil, ErrUserNotFound
	}

	normalizeUserDefaults(user)
	return &models.UserProfileResponse{
		User:         *user,
		Completeness: CalculateProfileCompleteness(user),
	}, nil
}

func (s *UserService) UpdateProfile(
	ctx context.Context,
	userIDHex string,
	req models.UpdateProfileRequest,
) (*models.UserProfileResponse, error) {
	userID, err := parseObjectID(userIDHex, "Invalid user ID")
	if err != nil {
		return nil, err
	}

	if err := validators.ValidateUpdateProfileRequest(&req); err != nil {
		return nil, err
	}

	updated, err := s.userRepo.UpdateProfile(ctx, userID, req)
	if err != nil {
		if errors.Is(err, repositories.ErrUserNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("failed to update user profile: %w", err)
	}

	normalizeUserDefaults(updated)
	return &models.UserProfileResponse{
		User:         *updated,
		Completeness: CalculateProfileCompleteness(updated),
	}, nil
}

// CalculateProfileCompleteness computes profile completion using a deterministic 8-field formula.
func CalculateProfileCompleteness(user *models.User) models.ProfileCompleteness {
	const total = 8
	completed := 0

	if strings.TrimSpace(user.Name) != "" {
		completed++
	}
	if strings.TrimSpace(user.RegistrationNumber) != "" {
		completed++
	}
	if strings.TrimSpace(user.Department) != "" && strings.TrimSpace(user.AcademicYear) != "" {
		completed++
	}
	if res := strings.TrimSpace(user.ResidentialStatus); res != "" && !strings.EqualFold(res, "Not specified") {
		completed++
	}
	if strings.TrimSpace(user.Bio) != "" {
		completed++
	}
	if len(user.Skills) > 0 {
		completed++
	}
	if strings.TrimSpace(user.AvatarURL) != "" {
		completed++
	}
	if strings.TrimSpace(user.CoverURL) != "" || strings.TrimSpace(user.Headline) != "" {
		completed++
	}

	return models.ProfileCompleteness{
		Completed:  completed,
		Total:      total,
		Percentage: int(math.Round((float64(completed) / float64(total)) * 100)),
	}
}

func normalizeUserDefaults(user *models.User) {
	if strings.TrimSpace(user.Role) == "" {
		user.Role = "Poll Creator"
	}
	if user.Skills == nil {
		user.Skills = []string{}
	}
}
