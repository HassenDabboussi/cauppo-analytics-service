package middleware

import (
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type requestLogEntry struct {
	Timestamp string `json:"timestamp"`
	Service   string `json:"service"`
	Level     string `json:"level"`
	Message   string `json:"message"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	Status    int    `json:"status"`
	LatencyMS int64  `json:"latency_ms"`
	ClientIP  string `json:"clientIp"`
	TraceID   string `json:"traceId"`
}

// RequestLogger returns a Gin middleware that emits structured JSON request logs.
func RequestLogger(service string) gin.HandlerFunc {
	return func(c *gin.Context) {
		startedAt := time.Now().UTC()

		c.Next()

		traceID := strings.TrimSpace(c.Writer.Header().Get("X-Trace-ID"))
		if traceID == "" {
			traceID = strings.TrimSpace(c.GetHeader("X-Trace-ID"))
		}

		entry := requestLogEntry{
			Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
			Service:   service,
			Level:     "info",
			Message:   "http request completed",
			Method:    c.Request.Method,
			Path:      c.Request.URL.Path,
			Status:    c.Writer.Status(),
			LatencyMS: time.Since(startedAt).Milliseconds(),
			ClientIP:  c.ClientIP(),
			TraceID:   traceID,
		}

		payload, err := json.Marshal(entry)
		if err != nil {
			log.Printf(`{"timestamp":%q,"service":%q,"level":"error","message":"marshal request log","traceId":%q}`,
				time.Now().UTC().Format(time.RFC3339Nano), service, traceID)
			return
		}

		log.Print(string(payload))
	}
}
