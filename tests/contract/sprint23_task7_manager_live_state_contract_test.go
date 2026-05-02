package contract_test

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
	ws "github.com/gorilla/websocket"
)

type managerLiveStatusEnvelope struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Data      struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	} `json:"data"`
}

func TestSprint23Task7ManagerLiveContract_SendsExplicitDegradedStatusEvent(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(newAnalyticsContractRouterWithConfig(config.Config{}, map[string]middleware.AuthClaims{
		"analytics-manager-token": managerClaims("rest-001"),
	}))
	defer server.Close()

	dialer := ws.Dialer{
		Subprotocols: analyticsLiveDualCarrierProtocols("analytics-manager-token", "analytics-session-ref-manager"),
	}

	connection, response, err := dialer.Dial(strings.Replace(server.URL, "http", "ws", 1)+"/v1/manager/analytics/live", nil)
	if err != nil {
		if response != nil {
			t.Fatalf("dial manager live websocket: %v (status=%d)", err, response.StatusCode)
		}
		t.Fatalf("dial manager live websocket: %v", err)
	}
	defer func() { _ = connection.Close() }()

	if got := response.Header.Get("Sec-WebSocket-Protocol"); got != analyticsActiveRoleWebSocketProtocol {
		t.Fatalf("selected subprotocol = %q, want %q", got, analyticsActiveRoleWebSocketProtocol)
	}

	if err := connection.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("set websocket read deadline: %v", err)
	}

	var envelope managerLiveStatusEnvelope
	if err := connection.ReadJSON(&envelope); err != nil {
		t.Fatalf("read manager live status envelope: %v", err)
	}

	if envelope.Type != "analytics.live_status" {
		t.Fatalf("type = %q, want %q", envelope.Type, "analytics.live_status")
	}

	if envelope.Data.Status != "degraded" {
		t.Fatalf("data.status = %q, want %q", envelope.Data.Status, "degraded")
	}

	if envelope.Data.Reason != "REST_SNAPSHOT_ONLY" {
		t.Fatalf("data.reason = %q, want %q", envelope.Data.Reason, "REST_SNAPSHOT_ONLY")
	}

	if _, err := time.Parse(time.RFC3339, envelope.Timestamp); err != nil {
		t.Fatalf("timestamp = %q, want RFC3339: %v", envelope.Timestamp, err)
	}
}
