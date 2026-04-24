package contract_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cauppo/analytics-service/internal/config"
	analyticsrouter "github.com/cauppo/analytics-service/internal/router"
	"github.com/gin-gonic/gin"
)

func TestNoRoute_ReturnsCanonicalErrorEnvelope(t *testing.T) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	engine := analyticsrouter.New(config.Config{}, "0.1.0")

	request := httptest.NewRequest(http.MethodGet, "/v1/missing", nil)
	request.Header.Set("X-Trace-ID", "trace-analytics-not-found")
	response := httptest.NewRecorder()

	engine.ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("GET /v1/missing status = %d, want %d; body = %s", response.Code, http.StatusNotFound, response.Body.String())
	}

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode JSON response: %v; body = %s", err, response.Body.String())
	}

	if len(payload) != 4 {
		t.Fatalf("top-level field count = %d, want %d; body = %s", len(payload), 4, response.Body.String())
	}

	errorRaw, ok := payload["error"]
	if !ok {
		t.Fatalf("response is missing error; body = %s", response.Body.String())
	}

	var apiError struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Details []json.RawMessage `json:"details"`
	}
	if err := json.Unmarshal(errorRaw, &apiError); err != nil {
		t.Fatalf("decode error object: %v; body = %s", err, response.Body.String())
	}

	if apiError.Code != "NOT_FOUND" {
		t.Fatalf("error.code = %q, want %q", apiError.Code, "NOT_FOUND")
	}
	if apiError.Message != "resource not found" {
		t.Fatalf("error.message = %q, want %q", apiError.Message, "resource not found")
	}
	if apiError.Details == nil {
		t.Fatalf("error.details is null or missing; body = %s", response.Body.String())
	}
	if len(apiError.Details) != 0 {
		t.Fatalf("error.details length = %d, want %d; body = %s", len(apiError.Details), 0, response.Body.String())
	}

	traceID := decodeJSONStringField(t, payload, "traceId")
	if traceID != "trace-analytics-not-found" {
		t.Fatalf("traceId = %q, want %q", traceID, "trace-analytics-not-found")
	}

	timestamp := decodeJSONStringField(t, payload, "timestamp")
	if strings.TrimSpace(timestamp) == "" {
		t.Fatal("timestamp is empty")
	}
	if !strings.HasSuffix(timestamp, "Z") {
		t.Fatalf("timestamp = %q, want UTC RFC3339 with Z suffix", timestamp)
	}
	if _, err := time.Parse(time.RFC3339, timestamp); err != nil {
		t.Fatalf("timestamp = %q, want valid RFC3339 time: %v", timestamp, err)
	}

	path := decodeJSONStringField(t, payload, "path")
	if path != "/v1/missing" {
		t.Fatalf("path = %q, want %q", path, "/v1/missing")
	}
	if response.Header().Get("X-Trace-ID") != traceID {
		t.Fatalf("response X-Trace-ID = %q, want %q", response.Header().Get("X-Trace-ID"), traceID)
	}
}
