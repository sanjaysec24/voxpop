package models

const (
	WSMessageResultsSnapshot = "results_snapshot"
	WSMessageVoteUpdate      = "vote_update"
	WSMessagePollClosed      = "poll_closed"
	WSMessagePollExpired     = "poll_expired"
	WSMessageError           = "error"
)

// WSMessage is the standard envelope for all server-to-client WebSocket messages.
type WSMessage struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// WSErrorPayload represents an error message sent over WebSocket.
type WSErrorPayload struct {
	Message string `json:"message"`
}
