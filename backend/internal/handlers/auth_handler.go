package handlers

import (
	"net/http"

	"pulsepoll-backend/internal/middleware"
	"pulsepoll-backend/internal/models"
	"pulsepoll-backend/internal/service"

	"github.com/gin-gonic/gin"
)

type AuthHandler struct {
	authSvc *service.AuthService
}

func NewAuthHandler(authSvc *service.AuthService) *AuthHandler {
	return &AuthHandler{authSvc: authSvc}
}

func (h *AuthHandler) Signup(c *gin.Context) {
	var req models.SignupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindingError(c, "Please provide name, email, and password.")
		return
	}

	resp, err := h.authSvc.Signup(c.Request.Context(), req, middleware.ExtractClientIP(c))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, resp)
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req models.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindingError(c, "Please provide email and password.")
		return
	}

	resp, err := h.authSvc.Login(c.Request.Context(), req, middleware.ExtractClientIP(c))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *AuthHandler) Me(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		writeError(c, models.NewAppError(http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required."))
		return
	}

	user, err := h.authSvc.GetMe(c.Request.Context(), userID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}
