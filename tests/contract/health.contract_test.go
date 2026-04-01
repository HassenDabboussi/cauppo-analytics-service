package contract_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cauppo/analytics-service/internal/handler"
	"github.com/gin-gonic/gin"
)

type CheckFn func(context.Context) string

func TestHealth_ReturnsCanonicalShapeWithPostgresRedisAndRabbitMQChecksOk(t *testing.T) {
	engine := newHealthContractRouter(t, "analytics-service", "0.1.0", map[string]CheckFn{
		"postgres": func(context.Context) string { return "ok" },
		"redis":    func(context.Context) string { return "ok" },
		"rabbitmq": func(context.Context) string { return "ok" },
	})

	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	response := httptest.NewRecorder()

	engine.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("GET /health status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode JSON response: %v; body = %s", err, response.Body.String())
	}

	if len(payload) != 5 {
		t.Fatalf("top-level field count = %d, want %d; body = %s", len(payload), 5, response.Body.String())
	}

	status := decodeJSONStringField(t, payload, "status")
	if status != "ok" {
		t.Fatalf("status = %q, want %q", status, "ok")
	}

	service := decodeJSONStringField(t, payload, "service")
	if service != "analytics-service" {
		t.Fatalf("service = %q, want %q", service, "analytics-service")
	}

	version := decodeJSONStringField(t, payload, "version")
	if strings.TrimSpace(version) == "" {
		t.Fatal("version is empty")
	}

	checksRaw, ok := payload["checks"]
	if !ok {
		t.Fatalf("response is missing checks; body = %s", response.Body.String())
	}

	var checks map[string]string
	if err := json.Unmarshal(checksRaw, &checks); err != nil {
		t.Fatalf("checks is not a JSON object of string values: %v; body = %s", err, response.Body.String())
	}

	for _, dependency := range []string{"postgres", "redis", "rabbitmq"} {
		value, exists := checks[dependency]
		if !exists {
			t.Fatalf("checks[%q] is missing; checks = %#v", dependency, checks)
		}
		if strings.TrimSpace(value) == "" {
			t.Fatalf("checks[%q] is empty", dependency)
		}
		if value != "ok" {
			t.Fatalf("checks[%q] = %q, want %q", dependency, value, "ok")
		}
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
	if extraFields := unexpectedTopLevelFields(payload); len(extraFields) > 0 {
		t.Fatalf("unexpected top-level fields: %v", extraFields)
	}
	for _, field := range []string{"status", "service", "version", "checks", "timestamp"} {
		if _, exists := payload[field]; !exists {
			t.Fatalf("missing top-level field %q; body = %s", field, response.Body.String())
		}
	}
}

func newHealthContractRouter(t *testing.T, service string, version string, checks map[string]CheckFn) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/health", newHealthHandler(t, service, version, checks))

	return engine
}

func newHealthHandler(t *testing.T, service string, version string, checks map[string]CheckFn) gin.HandlerFunc {
	t.Helper()

	healthFn := reflect.ValueOf(handler.Health)
	signature := healthFn.Type()

	switch signature.NumIn() {
	case 2:
		results := healthFn.Call([]reflect.Value{reflect.ValueOf(service), reflect.ValueOf(version)})
		return results[0].Interface().(gin.HandlerFunc)
	case 3:
		checkerArgument := makeCheckerArgument(t, signature.In(2), checks)
		results := healthFn.Call([]reflect.Value{reflect.ValueOf(service), reflect.ValueOf(version), checkerArgument})
		return results[0].Interface().(gin.HandlerFunc)
	default:
		t.Fatalf("handler.Health argument count = %d, want 2 or 3", signature.NumIn())
		return nil
	}
}

func makeCheckerArgument(t *testing.T, targetType reflect.Type, checks map[string]CheckFn) reflect.Value {
	t.Helper()

	if targetType.Kind() != reflect.Map {
		t.Fatalf("health checker argument kind = %s, want map", targetType.Kind())
	}
	if targetType.Key().Kind() != reflect.String {
		t.Fatalf("health checker map key kind = %s, want string", targetType.Key().Kind())
	}

	elemType := targetType.Elem()
	if elemType.Kind() != reflect.Func {
		t.Fatalf("health checker map element kind = %s, want func", elemType.Kind())
	}
	if elemType.NumIn() != 1 || elemType.NumOut() != 1 {
		t.Fatalf("health checker func signature = %s, want func(context.Context) string", elemType)
	}
	contextType := reflect.TypeOf((*context.Context)(nil)).Elem()
	if !elemType.In(0).Implements(contextType) {
		t.Fatalf("health checker input type = %s, want context.Context", elemType.In(0))
	}
	if elemType.Out(0).Kind() != reflect.String {
		t.Fatalf("health checker output type = %s, want string", elemType.Out(0))
	}

	checkerMap := reflect.MakeMapWithSize(targetType, len(checks))
	for name, check := range checks {
		check := check
		wrapped := reflect.MakeFunc(elemType, func(args []reflect.Value) []reflect.Value {
			ctx, _ := args[0].Interface().(context.Context)
			if ctx == nil {
				ctx = context.Background()
			}
			return []reflect.Value{reflect.ValueOf(check(ctx)).Convert(elemType.Out(0))}
		})
		checkerMap.SetMapIndex(reflect.ValueOf(name), wrapped)
	}

	return checkerMap
}

func decodeJSONStringField(t *testing.T, payload map[string]json.RawMessage, field string) string {
	t.Helper()

	raw, ok := payload[field]
	if !ok {
		t.Fatalf("missing top-level field %q", field)
	}

	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("decode field %q as string: %v", field, err)
	}

	return value
}

func unexpectedTopLevelFields(payload map[string]json.RawMessage) []string {
	allowed := map[string]struct{}{
		"status":    {},
		"service":   {},
		"version":   {},
		"checks":    {},
		"timestamp": {},
	}

	unexpected := make([]string, 0)
	for field := range payload {
		if _, ok := allowed[field]; ok {
			continue
		}
		unexpected = append(unexpected, field)
	}

	return unexpected
}
