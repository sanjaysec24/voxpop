package routes

import (
	"voxpop/backend/internal/handlers"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes configures all API route groups.
func RegisterRoutes(
	router *gin.Engine,
	authHandler *handlers.AuthHandler,
	pollHandler *handlers.PollHandler,
	voteHandler *handlers.VoteHandler,
	authMiddleware gin.HandlerFunc,
	authRateLimiter gin.HandlerFunc,
	voteRateLimiter gin.HandlerFunc,
	resultsRateLimiter gin.HandlerFunc,
) {
	api := router.Group("/api")
	if authHandler != nil {
		RegisterAuthRoutes(api, authHandler, authRateLimiter)
	}
	if pollHandler != nil {
		RegisterPollRoutes(api, pollHandler, authMiddleware)
	}
	if voteHandler != nil {
		RegisterVoteRoutes(api, voteHandler, voteRateLimiter, resultsRateLimiter)
	}
}

// RegisterAuthRoutes registers public creator authentication routes under /api/auth.
func RegisterAuthRoutes(
	api *gin.RouterGroup,
	authHandler *handlers.AuthHandler,
	rateLimiter gin.HandlerFunc,
) {
	authGroup := api.Group("/auth")
	if rateLimiter != nil {
		authGroup.Use(rateLimiter)
	}

	authGroup.POST("/signup", authHandler.Signup)
	authGroup.POST("/login", authHandler.Login)
}

// RegisterPollRoutes registers creator-protected poll routes and public poll endpoints.
func RegisterPollRoutes(
	api *gin.RouterGroup,
	pollHandler *handlers.PollHandler,
	authMiddleware gin.HandlerFunc,
) {
	pollsGroup := api.Group("/polls")
	if authMiddleware != nil {
		pollsGroup.Use(authMiddleware)
	}
	pollsGroup.POST("", pollHandler.CreatePoll)
	pollsGroup.GET("", pollHandler.GetCreatorPolls)
	pollsGroup.GET("/:id", pollHandler.GetPollByID)
	pollsGroup.PUT("/:id", pollHandler.UpdatePoll)
	pollsGroup.DELETE("/:id", pollHandler.DeletePoll)
	pollsGroup.POST("/:id/publish", pollHandler.PublishPoll)

	publicGroup := api.Group("/public")
	publicGroup.GET("/polls", pollHandler.GetPublicPolls)
	publicGroup.GET("/polls/:slug", pollHandler.GetPublicPoll)
}

// RegisterVoteRoutes registers public audience voting and results routes.
func RegisterVoteRoutes(
	api *gin.RouterGroup,
	voteHandler *handlers.VoteHandler,
	voteRateLimiter gin.HandlerFunc,
	resultsRateLimiter gin.HandlerFunc,
) {
	publicGroup := api.Group("/public")
	if voteRateLimiter != nil {
		publicGroup.POST("/polls/:slug/vote", voteRateLimiter, voteHandler.SubmitVote)
	} else {
		publicGroup.POST("/polls/:slug/vote", voteHandler.SubmitVote)
	}

	if resultsRateLimiter != nil {
		publicGroup.GET("/polls/:slug/results", resultsRateLimiter, voteHandler.GetResults)
	} else {
		publicGroup.GET("/polls/:slug/results", voteHandler.GetResults)
	}
}

// RegisterUserRoutes registers authenticated creator profile routes under /api/users.
func RegisterUserRoutes(
	router *gin.Engine,
	userHandler *handlers.UserHandler,
	settingsHandler *handlers.SettingsHandler,
	authMiddleware gin.HandlerFunc,
) {
	usersGroup := router.Group("/api/users")
	if authMiddleware != nil {
		usersGroup.Use(authMiddleware)
	}
	if userHandler != nil {
		usersGroup.GET("/me", userHandler.GetMe)
		usersGroup.PUT("/me", userHandler.UpdateMe)
	}
	if settingsHandler != nil {
		usersGroup.GET("/me/settings", settingsHandler.GetMySettings)
		usersGroup.PUT("/me/settings", settingsHandler.UpdateMySettings)
		usersGroup.POST("/me/password", settingsHandler.ChangeMyPassword)
	}
}

// RegisterNotificationRoutes registers authenticated creator notification endpoints.
func RegisterNotificationRoutes(
	router *gin.Engine,
	notifHandler *handlers.NotificationHandler,
	authMiddleware gin.HandlerFunc,
) {
	if notifHandler == nil {
		return
	}
	notifGroup := router.Group("/api/notifications")
	if authMiddleware != nil {
		notifGroup.Use(authMiddleware)
	}
	notifGroup.GET("", notifHandler.List)
	notifGroup.GET("/unread-count", notifHandler.UnreadCount)
	notifGroup.PATCH("/read-all", notifHandler.MarkAllRead)
	notifGroup.PATCH("/:id/read", notifHandler.MarkRead)
	notifGroup.DELETE("/:id", notifHandler.Delete)
}

// RegisterWSRoutes registers the public WebSocket endpoint for live poll updates.
func RegisterWSRoutes(
	router *gin.Engine,
	wsHandler *handlers.WSHandler,
	wsRateLimiter gin.HandlerFunc,
) {
	if wsHandler == nil {
		return
	}
	if wsRateLimiter != nil {
		router.GET("/ws/polls/:slug", wsRateLimiter, wsHandler.ServePollWS)
	} else {
		router.GET("/ws/polls/:slug", wsHandler.ServePollWS)
	}
}
