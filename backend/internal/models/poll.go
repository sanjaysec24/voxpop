package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type PollStatus string

const (
	PollStatusDraft     PollStatus = "draft"
	PollStatusPublished PollStatus = "published"
	PollStatusClosed    PollStatus = "closed"
	PollStatusDeleted   PollStatus = "deleted"
)

type PollOption struct {
	ID   string `bson:"id" json:"id"`
	Text string `bson:"text" json:"text"`
}

type Poll struct {
	ID                      bson.ObjectID `bson:"_id,omitempty" json:"id"`
	OwnerID                 bson.ObjectID `bson:"owner_id" json:"ownerId"`
	Question                string        `bson:"question" json:"question"`
	Description             string        `bson:"description,omitempty" json:"description"`
	Options                 []PollOption  `bson:"options" json:"options"`
	Slug                    string        `bson:"slug" json:"slug"`
	Status                  PollStatus    `bson:"status" json:"status"`
	AllowMultipleSelections bool          `bson:"allow_multiple_selections" json:"allowMultipleSelections"`
	ExpiresAt               *time.Time    `bson:"expires_at,omitempty" json:"expiresAt"`
	CreatedAt               time.Time     `bson:"created_at" json:"createdAt"`
	UpdatedAt               time.Time     `bson:"updated_at" json:"updatedAt"`
	PublishedAt             *time.Time    `bson:"published_at,omitempty" json:"publishedAt"`
}

type PollOptionInput struct {
	Text string `json:"text"`
}

type CreatePollRequest struct {
	Question                string            `json:"question"`
	Description             string            `json:"description"`
	Options                 []PollOptionInput `json:"options"`
	AllowMultipleSelections bool              `json:"allowMultipleSelections"`
	ExpiresAt               *time.Time        `json:"expiresAt"`
}

type UpdatePollRequest struct {
	Question                string            `json:"question"`
	Description             string            `json:"description"`
	Options                 []PollOptionInput `json:"options"`
	AllowMultipleSelections bool              `json:"allowMultipleSelections"`
	ExpiresAt               *time.Time        `json:"expiresAt"`
}

type PaginationMeta struct {
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"totalPages"`
}

type PollListResponse struct {
	Polls      []Poll         `json:"polls"`
	Pagination PaginationMeta `json:"pagination"`
}

type PublishPollResponse struct {
	Message   string `json:"message"`
	Slug      string `json:"slug"`
	PublicURL string `json:"publicUrl"`
}

type PublicPollResponse struct {
	Slug                    string       `json:"slug"`
	Question                string       `json:"question"`
	Description             string       `json:"description"`
	Options                 []PollOption `json:"options"`
	AllowMultipleSelections bool         `json:"allowMultipleSelections"`
	Status                  PollStatus   `json:"status"`
	IsExpired               bool         `json:"isExpired"`
	ExpiresAt               *time.Time   `json:"expiresAt"`
	PublishedAt             *time.Time   `json:"publishedAt"`
}

type PublicPollDirectoryItem struct {
	ID                      string       `json:"id"`
	Slug                    string       `json:"slug"`
	Question                string       `json:"question"`
	Description             string       `json:"description"`
	OptionsCount            int          `json:"optionsCount"`
	Options                 []PollOption `json:"options"`
	Status                  PollStatus   `json:"status"`
	IsExpired               bool         `json:"isExpired"`
	AllowMultipleSelections bool         `json:"allowMultipleSelections"`
	TotalVotes              int64        `json:"totalVotes"`
	CreatorName             string       `json:"creatorName"`
	ExpiresAt               *time.Time   `json:"expiresAt"`
	PublishedAt             *time.Time   `json:"publishedAt"`
}

type PublicPollDirectoryResponse struct {
	Polls      []PublicPollDirectoryItem `json:"polls"`
	Pagination PaginationMeta            `json:"pagination"`
}
