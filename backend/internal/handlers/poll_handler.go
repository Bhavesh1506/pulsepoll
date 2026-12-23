package handlers

import (
	"net/http"

	"pulsepoll-backend/internal/middleware"
	"pulsepoll-backend/internal/models"
	"pulsepoll-backend/internal/service"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type PollHandler struct {
	pollSvc *service.PollService
}

func NewPollHandler(pollSvc *service.PollService) *PollHandler {
	return &PollHandler{pollSvc: pollSvc}
}

func (h *PollHandler) CreatePoll(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		writeError(c, models.NewAppError(http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required."))
		return
	}

	var req models.CreatePollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindingError(c, "Invalid poll payload. Please provide a question and 2-10 options.")
		return
	}

	poll, err := h.pollSvc.CreatePoll(c.Request.Context(), userID, req)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"poll": poll})
}

func (h *PollHandler) ListMyPolls(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		writeError(c, models.NewAppError(http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required."))
		return
	}

	polls, err := h.pollSvc.ListCreatorPolls(c.Request.Context(), userID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"polls": polls})
}

func (h *PollHandler) UpdateStatus(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		writeError(c, models.NewAppError(http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required."))
		return
	}

	var req models.UpdatePollStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindingError(c, "Please provide status ('open' or 'closed').")
		return
	}

	poll, err := h.pollSvc.UpdatePollStatus(c.Request.Context(), c.Param("id"), userID, req.Status)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"poll": poll})
}

func (h *PollHandler) DeletePoll(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		writeError(c, models.NewAppError(http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required."))
		return
	}

	if err := h.pollSvc.DeletePoll(c.Request.Context(), c.Param("id"), userID); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (h *PollHandler) GetPublicPoll(c *gin.Context) {
	slug := c.Param("slug")
	voterToken := c.GetHeader("X-Voter-Token")

	var viewerID *primitive.ObjectID
	if uid, ok := middleware.GetUserID(c); ok {
		viewerID = &uid
	}

	resp, err := h.pollSvc.GetPublicPoll(c.Request.Context(), slug, voterToken, viewerID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *PollHandler) CastVote(c *gin.Context) {
	slug := c.Param("slug")
	voterToken := c.GetHeader("X-Voter-Token")

	var req models.VoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindingError(c, "Please select an option to vote.")
		return
	}

	resp, err := h.pollSvc.CastVote(c.Request.Context(), slug, req.OptionID, voterToken, middleware.ExtractClientIP(c))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}
