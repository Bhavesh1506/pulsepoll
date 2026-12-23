package handlers

import (
	"errors"
	"net/http"

	"pulsepoll-backend/internal/models"

	"github.com/gin-gonic/gin"
)

func writeError(c *gin.Context, err error) {
	var appErr *models.AppError
	if errors.As(err, &appErr) {
		c.JSON(appErr.Status, models.ErrorResponse{
			Error: models.ErrorBody{
				Code:    appErr.Code,
				Message: appErr.Message,
				Details: appErr.Details,
			},
		})
		return
	}

	c.JSON(http.StatusInternalServerError, models.ErrorResponse{
		Error: models.ErrorBody{
			Code:    "INTERNAL_ERROR",
			Message: "An unexpected error occurred.",
		},
	})
}

func writeBindingError(c *gin.Context, message string) {
	c.JSON(http.StatusBadRequest, models.ErrorResponse{
		Error: models.ErrorBody{
			Code:    "INVALID_PAYLOAD",
			Message: message,
		},
	})
}
