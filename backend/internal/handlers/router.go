package handlers

import (
	"pulsepoll-backend/internal/config"
	"pulsepoll-backend/internal/middleware"
	"pulsepoll-backend/internal/realtime"
	"pulsepoll-backend/internal/service"

	"github.com/gin-gonic/gin"
)

func NewRouter(
	cfg *config.Config,
	authSvc *service.AuthService,
	pollSvc *service.PollService,
	hub *realtime.Hub,
	healthHandler *HealthHandler,
) *gin.Engine {
	gin.SetMode(cfg.GinMode)
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	r.Use(middleware.CORS(cfg))

	// Trust cloud proxy headers when resolving client IP via ExtractClientIP.
	r.ForwardedByClientIP = true

	authHandler := NewAuthHandler(authSvc)
	pollHandler := NewPollHandler(pollSvc)
	wsHandler := NewWSHandler(pollSvc, hub, cfg)

	api := r.Group("/api")
	{
		if healthHandler != nil {
			api.GET("/health", healthHandler.Health)
		}

		// Auth routes
		auth := api.Group("/auth")
		{
			auth.POST("/signup", authHandler.Signup)
			auth.POST("/login", authHandler.Login)
			auth.GET("/me", middleware.RequireAuth(authSvc), authHandler.Me)
		}

		// Creator poll management routes (JWT protected)
		polls := api.Group("/polls")
		{
			polls.POST("", middleware.RequireAuth(authSvc), pollHandler.CreatePoll)
			polls.GET("", middleware.RequireAuth(authSvc), pollHandler.ListMyPolls)
			polls.PATCH("/:id/status", middleware.RequireAuth(authSvc), pollHandler.UpdateStatus)
			polls.DELETE("/:id", middleware.RequireAuth(authSvc), pollHandler.DeletePoll)

			// Public audience routes (OptionalAuth so creators viewing their own link are recognized)
			polls.GET("/slug/:slug", middleware.OptionalAuth(authSvc), pollHandler.GetPublicPoll)
			polls.POST("/slug/:slug/vote", pollHandler.CastVote)
		}
	}

	// WebSocket endpoint (OptionalAuth via ?token= or Authorization header)
	r.GET("/ws/polls/:slug", middleware.OptionalAuth(authSvc), wsHandler.HandlePollWS)

	return r
}
