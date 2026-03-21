package router

import (
	"fmt"
	"net/http"

	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/handler"
	"github.com/gin-gonic/gin"
)

type errorEnvelope struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// New constructs the analytics-service HTTP router.
func New(_ config.Config, version string) *gin.Engine {
	engine := gin.New()
	engine.Use(gin.Logger())
	engine.Use(gin.CustomRecovery(func(c *gin.Context, recovered any) {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", fmt.Sprintf("unexpected server error: %v", recovered))
	}))

	engine.GET("/health", handler.Health("analytics-service", version))

	engine.NoRoute(func(c *gin.Context) {
		writeError(c, http.StatusNotFound, "NOT_FOUND", "resource not found")
	})

	engine.NoMethod(func(c *gin.Context) {
		writeError(c, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
	})

	return engine
}

func writeError(c *gin.Context, status int, code string, message string) {
	c.AbortWithStatusJSON(status, errorEnvelope{
		Error: apiError{
			Code:    code,
			Message: message,
		},
	})
}
