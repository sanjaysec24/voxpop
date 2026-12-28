package handlers

import (
	"log"
	"net/http"
	"strings"
	"time"

	"voxpop/backend/internal/models"
	"voxpop/backend/internal/services"
	"voxpop/backend/internal/ws"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

// WSHandler handles public real-time WebSocket connections for poll results.
type WSHandler struct {
	hub            *ws.Hub
	pollRepo       services.PollLookupRepository
	voteService    *services.VoteService
	allowedOrigins map[string]struct{}
	isProduction   bool
}

func NewWSHandler(
	hub *ws.Hub,
	pollRepo services.PollLookupRepository,
	voteService *services.VoteService,
	allowedOrigins []string,
	isProduction bool,
) *WSHandler {
	originSet := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		clean := strings.TrimRight(strings.TrimSpace(o), "/")
		if clean != "" {
			originSet[clean] = struct{}{}
		}
	}

	return &WSHandler{
		hub:            hub,
		pollRepo:       pollRepo,
		voteService:    voteService,
		allowedOrigins: originSet,
		isProduction:   isProduction,
	}
}

func (h *WSHandler) CheckOrigin(r *http.Request) bool {
	origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
	if origin == "" {
		return !h.isProduction
	}
	_, ok := h.allowedOrigins[origin]
	return ok
}

// ServePollWS handles GET /ws/polls/:slug.
func (h *WSHandler) ServePollWS(c *gin.Context) {
	slug := strings.TrimSpace(c.Param("slug"))
	if slug == "" {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": services.ErrPollUnavailable.Error(),
		})
		return
	}

	poll, err := h.pollRepo.FindBySlugForPublic(c.Request.Context(), slug)
	if err != nil {
		log.Printf("ServePollWS FindBySlugForPublic error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Internal server error",
		})
		return
	}
	if poll == nil {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": services.ErrPollUnavailable.Error(),
		})
		return
	}

	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     h.CheckOrigin,
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("ServePollWS upgrade failed: %v", err)
		return
	}

	client, err := h.hub.RegisterClient(c.Request.Context(), poll.ID.Hex(), poll.Slug, conn)
	if err != nil {
		_ = conn.Close()
		return
	}

	snapshot, err := h.voteService.GetResults(c.Request.Context(), poll.Slug)
	if err != nil {
		log.Printf("ServePollWS GetResults error: %v", err)
		h.hub.Unregister(client)
		_ = conn.Close()
		return
	}

	var extra []models.WSMessage
	if poll.ExpiresAt != nil && !poll.ExpiresAt.UTC().After(time.Now().UTC()) {
		extra = append(extra, models.WSMessage{
			Type: models.WSMessagePollExpired,
			Data: gin.H{"pollId": poll.ID.Hex()},
		})
	} else if poll.Status == models.PollStatusClosed {
		extra = append(extra, models.WSMessage{
			Type: models.WSMessagePollClosed,
			Data: gin.H{"pollId": poll.ID.Hex()},
		})
	}

	h.hub.CompleteSnapshot(client, snapshot, extra...)

	go client.WritePump()
	go client.ReadPump()
}
