package handlers

import (
	"context"
	"net/http"
	"time"

	"pulsepoll-backend/internal/realtime"

	"github.com/gin-gonic/gin"
)

type HealthPinger interface {
	Ping(ctx context.Context) error
}

type HealthHandler struct {
	mongoPing func(ctx context.Context) error
	store     realtime.RealtimeStore
}

func NewHealthHandler(mongoPing func(ctx context.Context) error, store realtime.RealtimeStore) *HealthHandler {
	return &HealthHandler{
		mongoPing: mongoPing,
		store:     store,
	}
}

func (h *HealthHandler) Health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	mongoStatus := "up"
	redisStatus := "up"
	httpStatus := http.StatusOK

	if h.mongoPing != nil {
		if err := h.mongoPing(ctx); err != nil {
			mongoStatus = "down"
			httpStatus = http.StatusServiceUnavailable
		}
	}
	if h.store != nil {
		if err := h.store.Ping(ctx); err != nil {
			redisStatus = "down"
			httpStatus = http.StatusServiceUnavailable
		}
	}

	overall := "ok"
	if httpStatus != http.StatusOK {
		overall = "degraded"
	}

	c.JSON(httpStatus, gin.H{
		"status": overall,
		"mongo":  mongoStatus,
		"redis":  redisStatus,
	})
}
