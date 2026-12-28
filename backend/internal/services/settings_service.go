package services

import (
	"context"
	"errors"
	"fmt"

	"voxpop/backend/internal/models"
	"voxpop/backend/internal/repositories"
	"voxpop/backend/internal/validators"

	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"
)

var ErrIncorrectCurrentPassword = errors.New("Current password is incorrect")

type SettingsRepository interface {
	FindByUserID(ctx context.Context, userID bson.ObjectID) (*models.UserSettings, error)
	Upsert(ctx context.Context, userID bson.ObjectID, req models.UpdateSettingsRequest) (*models.UserSettings, error)
}

type UserPasswordRepository interface {
	FindByID(ctx context.Context, id bson.ObjectID) (*models.User, error)
	UpdatePasswordHash(ctx context.Context, id bson.ObjectID, passwordHash string) error
}

type SettingsService struct {
	settingsRepo SettingsRepository
	userRepo     UserPasswordRepository
	notifier     NotificationEmitter
}

func NewSettingsService(
	settingsRepo SettingsRepository,
	userRepo UserPasswordRepository,
	notifier NotificationEmitter,
) *SettingsService {
	return &SettingsService{
		settingsRepo: settingsRepo,
		userRepo:     userRepo,
		notifier:     notifier,
	}
}

func (s *SettingsService) GetSettings(ctx context.Context, userIDHex string) (*models.UserSettings, error) {
	userID, err := parseObjectID(userIDHex, "Invalid user ID")
	if err != nil {
		return nil, err
	}

	settings, err := s.settingsRepo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch settings: %w", err)
	}
	if settings == nil {
		defaults := models.DefaultUserSettings(userID)
		return &defaults, nil
	}
	return settings, nil
}

func (s *SettingsService) UpdateSettings(
	ctx context.Context,
	userIDHex string,
	req models.UpdateSettingsRequest,
) (*models.UserSettings, error) {
	userID, err := parseObjectID(userIDHex, "Invalid user ID")
	if err != nil {
		return nil, err
	}

	if err := validators.ValidateUpdateSettingsRequest(&req); err != nil {
		return nil, err
	}

	updated, err := s.settingsRepo.Upsert(ctx, userID, req)
	if err != nil {
		return nil, fmt.Errorf("failed to save settings: %w", err)
	}
	return updated, nil
}

func (s *SettingsService) ChangePassword(
	ctx context.Context,
	userIDHex string,
	req models.ChangePasswordRequest,
) error {
	userID, err := parseObjectID(userIDHex, "Invalid user ID")
	if err != nil {
		return err
	}

	if err := validators.ValidateChangePasswordRequest(&req); err != nil {
		return err
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to load user: %w", err)
	}
	if user == nil {
		return ErrUserNotFound
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.CurrentPassword)); err != nil {
		return ErrIncorrectCurrentPassword
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash new password: %w", err)
	}

	if err := s.userRepo.UpdatePasswordHash(ctx, userID, string(newHash)); err != nil {
		if errors.Is(err, repositories.ErrUserNotFound) {
			return ErrUserNotFound
		}
		return fmt.Errorf("failed to update password: %w", err)
	}

	if s.notifier != nil {
		s.notifier.Notify(
			ctx,
			userID,
			models.NotificationPasswordChanged,
			"Password Updated",
			"Your VOXPOP account password was changed.",
			"",
			"",
		)
	}

	return nil
}
