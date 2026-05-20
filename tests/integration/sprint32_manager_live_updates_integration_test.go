//go:build compose
// +build compose

package integration_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
	analyticsrouter "github.com/cauppo/analytics-service/internal/router"
	ws "github.com/gorilla/websocket"
)

func TestSprint32ManagerLiveWebSocket_EmitsHealthySnapshotAndRefreshAfterRedisSignal(t *testing.T) {
	repoRoot := composeBootstrapRepoRoot(t)
	composeEnvFile := filepath.Join(repoRoot, "envs", ".env.test")
	composeBootstrapAssertApprovedIsolatedTestEnvFile(t, composeEnvFile)

	runner := newComposeBootstrapRunner(repoRoot, composeEnvFile)
	runner.runCompose(t, "up", "-d", "--wait", "--wait-timeout", "60", "redis")

	values := sprint32ReadEnvValues(t, composeEnvFile)
	redisClient := sprint32OpenRedisClient(t, values["ANALYTICS_SERVICE_REDIS_URL"])
	defer func() { _ = redisClient.Close() }()

	serviceDate := time.Now().UTC().Format("2006-01-02")
	restaurantID := "rest-sprint32-live-001"
	sprint32DeleteRedisPattern(t, redisClient, "analytics:"+restaurantID+":*")

	liveWriter := analytics.NewRedisManagerLiveCounterWriter(redisClient)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := liveWriter.ApplyOrderCreated(ctx, analytics.LiveCounterOrderCreatedRecord{
		RestaurantID: restaurantID,
		ServiceDate:  serviceDate,
		TotalAmount:  84.25,
	}); err != nil {
		t.Fatalf("seed initial live counters: %v", err)
	}

	engine := analyticsrouter.New(
		config.Config{
			ProofOnlyRESTActiveRoleEnabled:      true,
			ProofOnlyWebSocketActiveRoleEnabled: true,
		},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"manager-token": managerClaims(restaurantID)}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			RedisClient:            redisClient,
			ManagerLiveRepo:        analytics.NewRedisManagerLiveRepository(redisClient),
		},
	)

	server := httptest.NewServer(engine)
	defer server.Close()

	dialer := ws.Dialer{
		Subprotocols: []string{
			middleware.ActiveRoleWebSocketProtocol,
			"cauppo.ws.proof-only.v1",
			"cauppo.bearer.manager-token",
			"cauppo.active-role.analytics-session-ref-manager",
		},
	}

	connection, response, err := dialer.Dial(strings.Replace(server.URL, "http", "ws", 1)+"/v1/manager/analytics/live", nil)
	if err != nil {
		if response != nil {
			t.Fatalf("dial manager live websocket: %v (status=%d)", err, response.StatusCode)
		}
		t.Fatalf("dial manager live websocket: %v", err)
	}
	defer func() { _ = connection.Close() }()

	if got := response.Header.Get("Sec-WebSocket-Protocol"); got != middleware.ActiveRoleWebSocketProtocol {
		t.Fatalf("selected subprotocol = %q, want %q", got, middleware.ActiveRoleWebSocketProtocol)
	}
	if err := connection.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("set websocket read deadline: %v", err)
	}

	initialUpdate := sprint32ReadManagerLiveEnvelope(t, connection)
	if initialUpdate.Type != "analytics.live_update" {
		t.Fatalf("initial type = %q, want %q", initialUpdate.Type, "analytics.live_update")
	}

	var initialData struct {
		TodayRevenue         float64 `json:"todayRevenue"`
		TodayOrdersCount     int64   `json:"todayOrdersCount"`
		ActiveOrdersCount    int64   `json:"activeOrdersCount"`
		PaidOrdersCount      int64   `json:"paidOrdersCount"`
		CancelledOrdersCount int64   `json:"cancelledOrdersCount"`
	}
	if err := json.Unmarshal(initialUpdate.Data, &initialData); err != nil {
		t.Fatalf("decode initial update payload: %v", err)
	}
	if initialData.TodayRevenue != 84.25 {
		t.Fatalf("initial todayRevenue = %.2f, want %.2f", initialData.TodayRevenue, 84.25)
	}
	if initialData.TodayOrdersCount != 1 {
		t.Fatalf("initial todayOrdersCount = %d, want %d", initialData.TodayOrdersCount, 1)
	}
	if initialData.ActiveOrdersCount != 1 {
		t.Fatalf("initial activeOrdersCount = %d, want %d", initialData.ActiveOrdersCount, 1)
	}

	initialPopular := sprint32ReadManagerLiveEnvelope(t, connection)
	if initialPopular.Type != "analytics.popular_items" {
		t.Fatalf("second type = %q, want %q", initialPopular.Type, "analytics.popular_items")
	}

	initialStatus := sprint32ReadManagerLiveEnvelope(t, connection)
	if initialStatus.Type != "analytics.live_status" {
		t.Fatalf("third type = %q, want %q", initialStatus.Type, "analytics.live_status")
	}

	var statusPayload struct {
		Status string `json:"status"`
		Code   string `json:"code"`
	}
	if err := json.Unmarshal(initialStatus.Data, &statusPayload); err != nil {
		t.Fatalf("decode status payload: %v", err)
	}
	if statusPayload.Status != "healthy" || statusPayload.Code != "LIVE_STREAM_ACTIVE" {
		t.Fatalf("status payload = %#v, want healthy active stream", statusPayload)
	}

	time.Sleep(300 * time.Millisecond)
	if err := connection.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("refresh websocket read deadline: %v", err)
	}

	if err := liveWriter.ApplyOrderPaid(ctx, analytics.LiveCounterOrderPaidRecord{
		RestaurantID: restaurantID,
		ServiceDate:  serviceDate,
		ServiceMode:  "SELF_SERVICE",
	}); err != nil {
		t.Fatalf("apply live payment update: %v", err)
	}

	refreshedUpdate := sprint32ReadManagerLiveEnvelope(t, connection)
	if refreshedUpdate.Type != "analytics.live_update" {
		t.Fatalf("refresh type = %q, want %q", refreshedUpdate.Type, "analytics.live_update")
	}

	var refreshedData struct {
		TodayRevenue      float64 `json:"todayRevenue"`
		TodayOrdersCount  int64   `json:"todayOrdersCount"`
		ActiveOrdersCount int64   `json:"activeOrdersCount"`
		PaidOrdersCount   int64   `json:"paidOrdersCount"`
	}
	if err := json.Unmarshal(refreshedUpdate.Data, &refreshedData); err != nil {
		t.Fatalf("decode refreshed update payload: %v", err)
	}
	if refreshedData.TodayRevenue != 84.25 {
		t.Fatalf("refreshed todayRevenue = %.2f, want %.2f", refreshedData.TodayRevenue, 84.25)
	}
	if refreshedData.TodayOrdersCount != 1 {
		t.Fatalf("refreshed todayOrdersCount = %d, want %d", refreshedData.TodayOrdersCount, 1)
	}
	if refreshedData.ActiveOrdersCount != 0 {
		t.Fatalf("refreshed activeOrdersCount = %d, want %d", refreshedData.ActiveOrdersCount, 0)
	}
	if refreshedData.PaidOrdersCount != 1 {
		t.Fatalf("refreshed paidOrdersCount = %d, want %d", refreshedData.PaidOrdersCount, 1)
	}

	refreshedPopular := sprint32ReadManagerLiveEnvelope(t, connection)
	if refreshedPopular.Type != "analytics.popular_items" {
		t.Fatalf("refresh follow-up type = %q, want %q", refreshedPopular.Type, "analytics.popular_items")
	}
}

type sprint32ManagerLiveEnvelope struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

func sprint32ReadManagerLiveEnvelope(t *testing.T, connection *ws.Conn) sprint32ManagerLiveEnvelope {
	t.Helper()

	var envelope sprint32ManagerLiveEnvelope
	if err := connection.ReadJSON(&envelope); err != nil {
		t.Fatalf("read manager live envelope: %v", err)
	}

	return envelope
}
