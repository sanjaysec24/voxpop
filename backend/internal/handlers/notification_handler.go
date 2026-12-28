package handlers

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"voxpop/backend/internal/services"
	"voxpop/backend/internal/validators"

	"github.com/gin-gonic/gin"
)

type NotificationHandler struct {
	service *services.NotificationService
}

func NewNotificationHandler(service *services.NotificationService) *NotificationHandler {
	return &NotificationHandler{service: service}
}

// List handles GET /api/notifications.
func (h *NotificationHandler) List(c *gin.Context) {
	userID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	page, err := parseOptionalIntQuery(c, "page", services.DefaultPage)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Invalid page query parameter"})
		return
	}
	limit, err := parseOptionalIntQuery(c, "limit", services.DefaultLimit)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Invalid limit query parameter"})
		return
	}

	unreadOnly := strings.EqualFold(strings.TrimSpace(c.Query("unread")), "true")
	resp, err := h.service.ListNotifications(c.Request.Context(), userID, unreadOnly, page, limit)
	if err != nil {
		handleNotificationError(c, err, "ListNotifications")
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "data": resp})
}

// UnreadCount handles GET /api/notifications/unread-count.
func (h *NotificationHandler) UnreadCount(c *gin.Context) {
	userID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	count, err := h.service.GetUnreadCount(c.Request.Context(), userID)
	if err != nil {
		handleNotificationError(c, err, "UnreadCount")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    gin.H{"unreadCount": count},
	})
}

// MarkRead handles PATCH /api/notifications/:id/read.
func (h *NotificationHandler) MarkRead(c *gin.Context) {
	userID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	updated, err := h.service.MarkAsRead(c.Request.Context(), userID, c.Param("id"))
	if err != nil {
		handleNotificationError(c, err, "MarkRead")
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "data": updated})
}

// MarkAllRead handles PATCH /api/notifications/read-all.
func (h *NotificationHandler) MarkAllRead(c *gin.Context) {
	userID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	modified, err := h.service.MarkAllAsRead(c.Request.Context(), userID)
	if err != nil {
		handleNotificationError(c, err, "MarkAllRead")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"message":      "All notifications marked as read",
			"updatedCount": modified,
		},
	})
}

// Delete handles DELETE /api/notifications/:id.
func (h *NotificationHandler) Delete(c *gin.Context) {
	userID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	if err := h.service.DeleteNotification(c.Request.Context(), userID, c.Param("id")); err != nil {
		handleNotificationError(c, err, "DeleteNotification")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    gin.H{"message": "Notification deleted"},
	})
}

func handleNotificationError(c *gin.Context, err error, op string) {
	var valErr *validators.ValidationError
	switch {
	case errors.As(err, &valErr):
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": valErr.Message})
	case errors.Is(err, services.ErrNotificationNotFound):
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": services.ErrNotificationNotFound.Error()})
	default:
		log.Printf("%s error: %v", op, err)
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "Internal server error"})
	}
}
