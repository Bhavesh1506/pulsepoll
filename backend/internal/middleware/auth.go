package middleware

import (
	"net/http"
	"strings"

	"pulsepoll-backend/internal/models"
	"pulsepoll-backend/internal/service"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const contextUserIDKey = "auth_user_id"

// RequireAuth enforces a valid Bearer JWT and stores the user's ObjectID in the Gin context.
func RequireAuth(authSvc *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := extractBearerToken(c)
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, models.ErrorResponse{
				Error: models.ErrorBody{
					Code:    "UNAUTHORIZED",
					Message: "Authentication required. Please sign in.",
				},
			})
			return
		}

		userID, err := authSvc.ParseToken(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, models.ErrorResponse{
				Error: models.ErrorBody{
					Code:    "INVALID_TOKEN",
					Message: "Your session is invalid or has expired. Please sign in again.",
				},
			})
			return
		}

		c.Set(contextUserIDKey, userID)
		c.Next()
	}
}

// OptionalAuth attaches the user's ObjectID if a valid JWT is present (via header or ?token=),
// without blocking anonymous audience members.
func OptionalAuth(authSvc *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := extractBearerToken(c)
		if token == "" {
			token = strings.TrimSpace(c.Query("token"))
		}
		if token != "" {
			if userID, err := authSvc.ParseToken(token); err == nil {
				c.Set(contextUserIDKey, userID)
			}
		}
		c.Next()
	}
}

// GetUserID retrieves the authenticated user's ObjectID from Gin context.
func GetUserID(c *gin.Context) (primitive.ObjectID, bool) {
	val, exists := c.Get(contextUserIDKey)
	if !exists {
		return primitive.NilObjectID, false
	}
	oid, ok := val.(primitive.ObjectID)
	return oid, ok
}

func extractBearerToken(c *gin.Context) string {
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if header == "" {
		return ""
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}
