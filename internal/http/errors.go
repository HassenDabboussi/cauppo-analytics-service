package apihttp

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const ContextKeyTraceID = "trace.id"

type ErrorEnvelope struct {
	Error     APIError `json:"error"`
	TraceID   string   `json:"traceId"`
	Timestamp string   `json:"timestamp"`
	Path      string   `json:"path"`
}

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details []any  `json:"details"`
}

func TraceID(c *gin.Context) string {
	if c == nil {
		return ""
	}

	if value, ok := c.Get(ContextKeyTraceID); ok {
		if traceID, ok := value.(string); ok {
			traceID = strings.TrimSpace(traceID)
			if traceID != "" {
				return traceID
			}
		}
	}

	traceID := strings.TrimSpace(c.Writer.Header().Get("X-Trace-ID"))
	if traceID != "" {
		return traceID
	}

	return strings.TrimSpace(c.GetHeader("X-Trace-ID"))
}

func WriteError(c *gin.Context, status int, code string, message string) {
	traceID := TraceID(c)
	if traceID != "" {
		c.Writer.Header().Set("X-Trace-ID", traceID)
	}

	c.AbortWithStatusJSON(status, ErrorEnvelope{
		Error: APIError{
			Code:    code,
			Message: message,
			Details: make([]any, 0),
		},
		TraceID:   traceID,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Path:      c.Request.URL.Path,
	})
}
