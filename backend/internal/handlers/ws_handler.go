package handlers

import (
	"log"
	"net/http"
	"time"

	"pulsepoll-backend/internal/config"
	"pulsepoll-backend/internal/middleware"
	"pulsepoll-backend/internal/realtime"
	"pulsepoll-backend/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type WSHandler struct {
	pollSvc  *service.PollService
	hub      *realtime.Hub
	upgrader websocket.Upgrader
}

func NewWSHandler(pollSvc *service.PollService, hub *realtime.Hub, cfg *config.Config) *WSHandler {
	return &WSHandler{
		pollSvc: pollSvc,
		hub:     hub,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			// Strictly validate Origin against env-configured FRONTEND_URL(s).
			CheckOrigin: func(r *http.Request) bool {
				origin := r.Header.Get("Origin")
				return cfg.IsOriginAllowed(origin)
			},
		},
	}
}

func (h *WSHandler) HandlePollWS(c *gin.Context) {
	slug := c.Param("slug")
	voterToken := c.Query("voter_token")
	if voterToken == "" {
		voterToken = c.GetHeader("X-Voter-Token")
	}

	var viewerID *primitive.ObjectID
	if uid, ok := middleware.GetUserID(c); ok {
		viewerID = &uid
	}

	session, err := h.pollSvc.PrepareWebSocketSession(c.Request.Context(), slug, voterToken, viewerID)
	if err != nil {
		writeError(c, err)
		return
	}

	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("[WARN] websocket upgrade failed for slug %s: %v", slug, err)
		return
	}

	connID := uuid.NewString()
	client := h.hub.RegisterClient(
		conn,
		session.Poll,
		connID,
		session.VoterHash,
		session.IsCreator,
		session.HasVoted,
		session.LiveCounts,
		time.Now().UTC(),
	)

	go client.WritePump()
	go client.ReadPump()
}
