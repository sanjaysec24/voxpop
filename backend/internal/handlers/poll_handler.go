package handlers

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"voxpop/backend/internal/middleware"
	"voxpop/backend/internal/models"
	"voxpop/backend/internal/services"
	"voxpop/backend/internal/validators"

	"github.com/gin-gonic/gin"
)

// PollHandler handles creator and public poll HTTP endpoints.
type PollHandler struct {
	pollService *services.PollService
}

// NewPollHandler creates a new PollHandler.
func NewPollHandler(pollService *services.PollService) *PollHandler {
	return &PollHandler{
		pollService: pollService,
	}
}

// CreatePoll handles POST /api/polls.
func (h *PollHandler) CreatePoll(c *gin.Context) {
	ownerID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	var req models.CreatePollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid request payload",
		})
		return
	}

	poll, err := h.pollService.CreatePoll(c.Request.Context(), ownerID, req)
	if err != nil {
		handlePollError(c, err, "CreatePoll")
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"success": true,
		"data": gin.H{
			"message": "Poll created successfully",
			"poll":    poll,
		},
	})
}

// GetCreatorPolls handles GET /api/polls.
func (h *PollHandler) GetCreatorPolls(c *gin.Context) {
	ownerID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	page, err := parseOptionalIntQuery(c, "page", services.DefaultPage)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid page query parameter",
		})
		return
	}

	limit, err := parseOptionalIntQuery(c, "limit", services.DefaultLimit)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid limit query parameter",
		})
		return
	}

	status := c.Query("status")
	resp, err := h.pollService.GetCreatorPolls(c.Request.Context(), ownerID, status, page, limit)
	if err != nil {
		handlePollError(c, err, "GetCreatorPolls")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    resp,
	})
}

// GetPollByID handles GET /api/polls/:id.
func (h *PollHandler) GetPollByID(c *gin.Context) {
	ownerID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	poll, err := h.pollService.GetPollByID(c.Request.Context(), ownerID, c.Param("id"))
	if err != nil {
		handlePollError(c, err, "GetPollByID")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    poll,
	})
}

// UpdatePoll handles PUT /api/polls/:id.
func (h *PollHandler) UpdatePoll(c *gin.Context) {
	ownerID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	var req models.UpdatePollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid request payload",
		})
		return
	}

	poll, err := h.pollService.UpdatePoll(c.Request.Context(), ownerID, c.Param("id"), req)
	if err != nil {
		handlePollError(c, err, "UpdatePoll")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"message": "Poll updated successfully",
			"poll":    poll,
		},
	})
}

// DeletePoll handles DELETE /api/polls/:id.
func (h *PollHandler) DeletePoll(c *gin.Context) {
	ownerID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	if err := h.pollService.DeletePoll(c.Request.Context(), ownerID, c.Param("id")); err != nil {
		handlePollError(c, err, "DeletePoll")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"message": "Poll deleted successfully",
		},
	})
}

// PublishPoll handles POST /api/polls/:id/publish.
func (h *PollHandler) PublishPoll(c *gin.Context) {
	ownerID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	resp, err := h.pollService.PublishPoll(c.Request.Context(), ownerID, c.Param("id"))
	if err != nil {
		handlePollError(c, err, "PublishPoll")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    resp,
	})
}

// GetPublicPoll handles GET /api/public/polls/:slug.
func (h *PollHandler) GetPublicPoll(c *gin.Context) {
	resp, err := h.pollService.GetPublicPollBySlug(c.Request.Context(), c.Param("slug"))
	if err != nil {
		handlePollError(c, err, "GetPublicPoll")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    resp,
	})
}

// GetPublicPolls handles GET /api/public/polls.
func (h *PollHandler) GetPublicPolls(c *gin.Context) {
	page, err := parseOptionalIntQuery(c, "page", services.DefaultPage)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid page query parameter",
		})
		return
	}

	limit, err := parseOptionalIntQuery(c, "limit", 12)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid limit query parameter",
		})
		return
	}

	resp, err := h.pollService.GetPublicPollsDirectory(
		c.Request.Context(),
		page,
		limit,
		c.Query("search"),
		c.Query("status"),
		c.Query("sort"),
	)
	if err != nil {
		handlePollError(c, err, "GetPublicPolls")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    resp,
	})
}

func requireCreatorID(c *gin.Context) (string, bool) {
	ownerID, ok := middleware.GetAuthenticatedUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": "Unauthorized",
		})
		return "", false
	}
	return ownerID, true
}

func parseOptionalIntQuery(c *gin.Context, key string, fallback int) (int, error) {
	raw := c.Query(key)
	if raw == "" {
		return fallback, nil
	}
	return strconv.Atoi(raw)
}

func handlePollError(c *gin.Context, err error, op string) {
	var valErr *validators.ValidationError
	switch {
	case errors.As(err, &valErr):
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": valErr.Message,
		})
	case errors.Is(err, services.ErrPollNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": services.ErrPollNotFound.Error(),
		})
	case errors.Is(err, services.ErrPollConflict):
		c.JSON(http.StatusConflict, gin.H{
			"success": false,
			"message": services.ErrPollConflict.Error(),
		})
	default:
		log.Printf("%s error: %v", op, err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Internal server error",
		})
	}
}
