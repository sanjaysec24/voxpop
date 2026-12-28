package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type NotificationType string

const (
	NotificationAccountWelcome  NotificationType = "account_welcome"
	NotificationPollPublished   NotificationType = "poll_published"
	NotificationPollDeleted     NotificationType = "poll_deleted"
	NotificationPasswordChanged NotificationType = "password_changed"
)

type Notification struct {
	ID        bson.ObjectID    `bson:"_id,omitempty" json:"id"`
	UserID    bson.ObjectID    `bson:"user_id" json:"-"`
	EventKey  string           `bson:"event_key,omitempty" json:"-"`
	Type      NotificationType `bson:"type" json:"type"`
	Title     string           `bson:"title" json:"title"`
	Message   string           `bson:"message" json:"message"`
	PollID    string           `bson:"poll_id,omitempty" json:"pollId,omitempty"`
	PollSlug  string           `bson:"poll_slug,omitempty" json:"pollSlug,omitempty"`
	IsRead    bool             `bson:"is_read" json:"isRead"`
	CreatedAt time.Time        `bson:"created_at" json:"createdAt"`
}

type NotificationListResponse struct {
	Notifications []Notification `json:"notifications"`
	UnreadCount   int64          `json:"unreadCount"`
	Pagination    PaginationMeta `json:"pagination"`
}
