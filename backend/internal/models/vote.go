package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Vote struct {
	ID        bson.ObjectID `bson:"_id,omitempty" json:"id"`
	PollID    bson.ObjectID `bson:"poll_id" json:"pollId"`
	OptionIDs []string      `bson:"option_ids" json:"optionIds"`
	VoterID   string        `bson:"voter_id" json:"-"`
	CreatedAt time.Time     `bson:"created_at" json:"createdAt"`
}

type SubmitVoteRequest struct {
	OptionIDs []string `json:"optionIds"`
}

type OptionResult struct {
	ID         string  `json:"id"`
	Text       string  `json:"text"`
	Votes      int64   `json:"votes"`
	Percentage float64 `json:"percentage"`
}

type PollResultsResponse struct {
	PollID     string         `json:"pollId"`
	Question   string         `json:"question"`
	Status     PollStatus     `json:"status"`
	TotalVotes int64          `json:"totalVotes"`
	Options    []OptionResult `json:"options"`
}

// VoteEvent represents a real-time vote update safe for public WebSocket broadcasting.
type VoteEvent struct {
	PollID       string           `json:"pollId"`
	OptionCounts map[string]int64 `json:"optionCounts"`
	TotalVotes   int64            `json:"totalVotes"`
	Timestamp    time.Time        `json:"timestamp"`
}
