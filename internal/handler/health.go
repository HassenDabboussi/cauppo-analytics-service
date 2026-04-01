package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// CheckFn probes a single dependency and returns its status string.
type CheckFn func(ctx context.Context) string

// HealthResponse is the canonical shared service health payload.
type HealthResponse struct {
	Status    string            `json:"status"`
	Service   string            `json:"service"`
	Version   string            `json:"version"`
	Checks    map[string]string `json:"checks"`
	Timestamp string            `json:"timestamp"`
}

// Health returns the canonical health endpoint handler for a service.
func Health(service string, version string, checks map[string]CheckFn) gin.HandlerFunc {
	return func(c *gin.Context) {
		results := make(map[string]string, len(checks))
		overallStatus := "ok"
		ctx := c.Request.Context()
		if ctx == nil {
			ctx = context.Background()
		}

		for name, check := range checks {
			status := "error: check unavailable"
			if check != nil {
				status = check(ctx)
			}

			results[name] = status
			if status != "ok" {
				overallStatus = "degraded"
			}
		}

		c.JSON(http.StatusOK, HealthResponse{
			Status:    overallStatus,
			Service:   service,
			Version:   version,
			Checks:    results,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		})
	}
}
