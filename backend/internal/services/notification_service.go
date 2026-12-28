package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"

	"voxpop/backend/internal/models"
	"voxpop/backend/internal/repositories"

	"go.mongodb.org/mongo-driver/v2/bson"
)

var ErrNotificationNotFound = errors.New("Notification not found")

type NotificationRepository interface {
	Create(ctx context.Context, notification *models.Notification) error
	FindByUser(ctx context.Context, userID bson.ObjectID, unreadOnly bool, page, limit int) ([]models.Notification, error)
	CountByUser(ctx context.Context, userID bson.ObjectID, unreadOnly bool) (int64, error)
	CountUnreadByUser(ctx context.Context, userID bson.ObjectID) (int64, error)
	MarkRead(ctx context.Context, id, userID bson.ObjectID) (*models.Notification, error)
	MarkAllRead(ctx context.Context, userID bson.ObjectID) (int64, error)
	Delete(ctx context.Context, id, userID bson.ObjectID) error
}

// NotificationSettingsLookup reads saved notification preferences for a creator.
type NotificationSettingsLookup interface {
	FindByUserID(ctx context.Context, userID bson.ObjectID) (*models.UserSettings, error)
}

// NotificationEmitter allows domain services to emit creator notifications safely.
type NotificationEmitter interface {
	Notify(ctx context.Context, userID bson.ObjectID, nType models.NotificationType, title, message, pollID, pollSlug string)
}

type NotificationService struct {
	repo         NotificationRepository
	settingsRepo NotificationSettingsLookup
}

func NewNotificationService(repo NotificationRepository) *NotificationService {
	return &NotificationService{repo: repo}
}

func (s *NotificationService) WithSettingsRepo(settingsRepo NotificationSettingsLookup) *NotificationService {
	s.settingsRepo = settingsRepo
	return s
}

func (s *NotificationService) shouldNotify(ctx context.Context, userID bson.ObjectID, nType models.NotificationType) bool {
	if s.settingsRepo == nil || nType == models.NotificationAccountWelcome {
		return true
	}
	settings, err := s.settingsRepo.FindByUserID(ctx, userID)
	if err != nil || settings == nil {
		return true
	}
	if !settings.Notifications.Delivery.InApp {
		return false
	}
	switch nType {
	case models.NotificationPollPublished:
		return settings.Notifications.PollActivity.PollResultsAvailable
	case models.NotificationPollDeleted:
		return settings.Notifications.AccountActivity.AccountChanges
	case models.NotificationPasswordChanged:
		return settings.Notifications.AccountActivity.SecurityAlerts
	default:
		return true
	}
}

func buildNotificationEventKey(userID bson.ObjectID, nType models.NotificationType, pollID string) string {
	switch nType {
	case models.NotificationAccountWelcome:
		return "account_welcome:" + userID.Hex()
	case models.NotificationPollPublished:
		if pollID != "" {
			return "poll_published:" + pollID
		}
	case models.NotificationPollDeleted:
		if pollID != "" {
			return "poll_deleted:" + pollID
		}
	}
	return ""
}

func (s *NotificationService) Notify(
	ctx context.Context,
	userID bson.ObjectID,
	nType models.NotificationType,
	title, message, pollID, pollSlug string,
) {
	if s == nil || s.repo == nil || userID.IsZero() {
		return
	}
	if !s.shouldNotify(ctx, userID, nType) {
		return
	}
	item := &models.Notification{
		UserID:   userID,
		EventKey: buildNotificationEventKey(userID, nType, pollID),
		Type:     nType,
		Title:    title,
		Message:  message,
		PollID:   pollID,
		PollSlug: pollSlug,
		IsRead:   false,
	}
	if err := s.repo.Create(ctx, item); err != nil {
		log.Printf("Failed to create notification (%s): %v", nType, err)
	}
}

func (s *NotificationService) ListNotifications(
	ctx context.Context,
	userIDHex string,
	unreadOnly bool,
	page, limit int,
) (*models.NotificationListResponse, error) {
	userID, err := parseObjectID(userIDHex, "Invalid user ID")
	if err != nil {
		return nil, err
	}

	if page < 1 {
		page = DefaultPage
	}
	if limit < 1 {
		limit = DefaultLimit
	} else if limit > MaxLimit {
		limit = MaxLimit
	}

	total, err := s.repo.CountByUser(ctx, userID, unreadOnly)
	if err != nil {
		return nil, fmt.Errorf("failed to count notifications: %w", err)
	}

	unreadCount, err := s.repo.CountUnreadByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to count unread notifications: %w", err)
	}

	items, err := s.repo.FindByUser(ctx, userID, unreadOnly, page, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to list notifications: %w", err)
	}

	totalPages := int(math.Ceil(float64(total) / float64(limit)))
	return &models.NotificationListResponse{
		Notifications: items,
		UnreadCount:   unreadCount,
		Pagination: models.PaginationMeta{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages,
		},
	}, nil
}

func (s *NotificationService) GetUnreadCount(ctx context.Context, userIDHex string) (int64, error) {
	userID, err := parseObjectID(userIDHex, "Invalid user ID")
	if err != nil {
		return 0, err
	}
	count, err := s.repo.CountUnreadByUser(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("failed to count unread notifications: %w", err)
	}
	return count, nil
}

func (s *NotificationService) MarkAsRead(ctx context.Context, userIDHex, notifIDHex string) (*models.Notification, error) {
	userID, err := parseObjectID(userIDHex, "Invalid user ID")
	if err != nil {
		return nil, err
	}
	notifID, err := parseObjectID(notifIDHex, "Invalid notification ID")
	if err != nil {
		return nil, err
	}

	updated, err := s.repo.MarkRead(ctx, notifID, userID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotificationNotFound) {
			return nil, ErrNotificationNotFound
		}
		return nil, fmt.Errorf("failed to mark notification read: %w", err)
	}
	return updated, nil
}

func (s *NotificationService) MarkAllAsRead(ctx context.Context, userIDHex string) (int64, error) {
	userID, err := parseObjectID(userIDHex, "Invalid user ID")
	if err != nil {
		return 0, err
	}
	modified, err := s.repo.MarkAllRead(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("failed to mark all notifications read: %w", err)
	}
	return modified, nil
}

func (s *NotificationService) DeleteNotification(ctx context.Context, userIDHex, notifIDHex string) error {
	userID, err := parseObjectID(userIDHex, "Invalid user ID")
	if err != nil {
		return err
	}
	notifID, err := parseObjectID(notifIDHex, "Invalid notification ID")
	if err != nil {
		return err
	}

	if err := s.repo.Delete(ctx, notifID, userID); err != nil {
		if errors.Is(err, repositories.ErrNotificationNotFound) {
			return ErrNotificationNotFound
		}
		return fmt.Errorf("failed to delete notification: %w", err)
	}
	return nil
}
