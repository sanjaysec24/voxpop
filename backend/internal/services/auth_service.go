package services

import (
	"context"
	"errors"
	"fmt"

	"voxpop/backend/internal/models"
	"voxpop/backend/internal/repositories"
	"voxpop/backend/internal/validators"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("Invalid email or password")
	ErrEmailAlreadyExists = errors.New("An account with this email already exists")
)

// UserRepository defines the persistence operations required by AuthService.
type UserRepository interface {
	Create(ctx context.Context, user *models.User) error
	FindByEmail(ctx context.Context, email string) (*models.User, error)
}

// AuthService implements creator registration and login business logic.
type AuthService struct {
	userRepo   UserRepository
	jwtManager *JWTManager
	notifier   NotificationEmitter
	bcryptCost int
}

// NewAuthService creates a new AuthService.
func NewAuthService(userRepo UserRepository, jwtManager *JWTManager) *AuthService {
	return &AuthService{
		userRepo:   userRepo,
		jwtManager: jwtManager,
		bcryptCost: bcrypt.DefaultCost,
	}
}

func (s *AuthService) WithNotifier(notifier NotificationEmitter) *AuthService {
	s.notifier = notifier
	return s
}

// Signup validates registration input, hashes the password, persists the user, and returns an auth token.
func (s *AuthService) Signup(ctx context.Context, req models.SignupRequest) (*models.AuthResponse, error) {
	if err := validators.ValidateSignupRequest(&req); err != nil {
		return nil, err
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), s.bcryptCost)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	user := &models.User{
		Name:         req.Name,
		Email:        req.Email,
		PasswordHash: string(passwordHash),
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		if errors.Is(err, repositories.ErrDuplicateEmail) {
			return nil, ErrEmailAlreadyExists
		}
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	token, err := s.jwtManager.GenerateToken(user.ID.Hex(), user.Email)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	if s.notifier != nil {
		s.notifier.Notify(
			ctx,
			user.ID,
			models.NotificationAccountWelcome,
			"Welcome to VOXPOP",
			"Your creator account is ready. Create and publish your first poll anytime.",
			"",
			"",
		)
	}

	return &models.AuthResponse{
		Message:     "Account created successfully",
		AccessToken: token,
		User:        *user,
	}, nil
}

// Login validates credentials and returns a new access token upon success.
func (s *AuthService) Login(ctx context.Context, req models.LoginRequest) (*models.AuthResponse, error) {
	if err := validators.ValidateLoginRequest(&req); err != nil {
		return nil, err
	}

	user, err := s.userRepo.FindByEmail(ctx, req.Email)
	if err != nil {
		return nil, fmt.Errorf("failed to find user: %w", err)
	}
	if user == nil {
		return nil, ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	token, err := s.jwtManager.GenerateToken(user.ID.Hex(), user.Email)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	if s.notifier != nil {
		s.notifier.Notify(
			ctx,
			user.ID,
			models.NotificationAccountWelcome,
			"Welcome to VOXPOP",
			"Your creator account is ready. Create and publish your first poll anytime.",
			"",
			"",
		)
	}

	return &models.AuthResponse{
		Message:     "Login successful",
		AccessToken: token,
		User:        *user,
	}, nil
}
