package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"voxpop/backend/internal/models"
	"voxpop/backend/internal/services"
	"voxpop/backend/internal/validators"

	"github.com/gin-gonic/gin"
)

const maxSettingsBodyBytes = 32 * 1024

type SettingsHandler struct {
	service *services.SettingsService
}

func NewSettingsHandler(service *services.SettingsService) *SettingsHandler {
	return &SettingsHandler{service: service}
}

// GetMySettings handles GET /api/users/me/settings.
func (h *SettingsHandler) GetMySettings(c *gin.Context) {
	userID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	settings, err := h.service.GetSettings(c.Request.Context(), userID)
	if err != nil {
		handleSettingsError(c, err, "GetMySettings")
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "data": settings})
}

// UpdateMySettings handles PUT /api/users/me/settings.
func (h *SettingsHandler) UpdateMySettings(c *gin.Context) {
	userID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSettingsBodyBytes)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()

	var req models.UpdateSettingsRequest
	if err := decoder.Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid or unsupported settings fields in request payload",
		})
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid JSON payload",
		})
		return
	}

	updated, err := h.service.UpdateSettings(c.Request.Context(), userID, req)
	if err != nil {
		handleSettingsError(c, err, "UpdateMySettings")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"message":  "Settings saved successfully",
			"settings": updated,
		},
	})
}

// ChangeMyPassword handles POST /api/users/me/password.
func (h *SettingsHandler) ChangeMyPassword(c *gin.Context) {
	userID, ok := requireCreatorID(c)
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8*1024)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()

	var req models.ChangePasswordRequest
	if err := decoder.Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid password change payload",
		})
		return
	}

	if err := h.service.ChangePassword(c.Request.Context(), userID, req); err != nil {
		handleSettingsError(c, err, "ChangeMyPassword")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"message": "Password updated successfully",
		},
	})
}

func handleSettingsError(c *gin.Context, err error, op string) {
	var valErr *validators.ValidationError
	switch {
	case errors.As(err, &valErr):
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": valErr.Message})
	case errors.Is(err, services.ErrIncorrectCurrentPassword):
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": services.ErrIncorrectCurrentPassword.Error()})
	case errors.Is(err, services.ErrUserNotFound):
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": services.ErrUserNotFound.Error()})
	default:
		log.Printf("%s error: %v", op, err)
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "Internal server error"})
	}
}
