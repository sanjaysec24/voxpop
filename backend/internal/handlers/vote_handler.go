package handlers

import (
	"errors"
	"log"
	"net/http"

	"voxpop/backend/internal/middleware"
	"voxpop/backend/internal/models"
	"voxpop/backend/internal/services"
	"voxpop/backend/internal/validators"

	"github.com/gin-gonic/gin"
)

const maxVoteBodyBytes = 16 * 1024

// VoteHandler handles public vote submission and results retrieval endpoints.
type VoteHandler struct {
	voteService   *services.VoteService
	voterIdentity *services.VoterIdentityManager
	isProduction  bool
}

func NewVoteHandler(
	voteService *services.VoteService,
	voterIdentity *services.VoterIdentityManager,
	isProduction bool,
) *VoteHandler {
	return &VoteHandler{
		voteService:   voteService,
		voterIdentity: voterIdentity,
		isProduction:  isProduction,
	}
}

// SubmitVote handles POST /api/public/polls/:slug/vote.
func (h *VoteHandler) SubmitVote(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxVoteBodyBytes)

	var req models.SubmitVoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid vote request payload",
		})
		return
	}

	voterID, err := middleware.ResolveVoterID(c, h.voterIdentity, h.isProduction)
	if err != nil {
		log.Printf("ResolveVoterID error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Internal server error",
		})
		return
	}

	if err := h.voteService.SubmitVote(c.Request.Context(), c.Param("slug"), voterID, req); err != nil {
		handleVoteError(c, err, "SubmitVote")
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"success": true,
		"data": gin.H{
			"message": "Vote submitted successfully",
		},
	})
}

// GetResults handles GET /api/public/polls/:slug/results.
func (h *VoteHandler) GetResults(c *gin.Context) {
	resp, err := h.voteService.GetResults(c.Request.Context(), c.Param("slug"))
	if err != nil {
		handleVoteError(c, err, "GetResults")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    resp,
	})
}

func handleVoteError(c *gin.Context, err error, op string) {
	var valErr *validators.ValidationError
	switch {
	case errors.As(err, &valErr):
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": valErr.Message,
		})
	case errors.Is(err, services.ErrPollUnavailable):
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": services.ErrPollUnavailable.Error(),
		})
	case errors.Is(err, services.ErrPollClosed):
		c.JSON(http.StatusConflict, gin.H{
			"success": false,
			"message": services.ErrPollClosed.Error(),
		})
	case errors.Is(err, services.ErrAlreadyVoted):
		c.JSON(http.StatusConflict, gin.H{
			"success": false,
			"message": services.ErrAlreadyVoted.Error(),
		})
	default:
		log.Printf("%s error: %v", op, err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Internal server error",
		})
	}
}
