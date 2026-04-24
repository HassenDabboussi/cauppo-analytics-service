package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/middleware"
	analyticsrouter "github.com/cauppo/analytics-service/internal/router"
)

var _ analytics.ManagerStatsRepository = fakeManagerStatsRepo{}

type fakeManagerStatsRepo struct{ replicaAsOf time.Time }

func (f fakeManagerStatsRepo) GetStats(_ context.Context, _, _, _, _ string) (analytics.StatsResult, time.Time, error) {
	return analytics.StatsResult{
		Period:       "week",
		TotalRevenue: 3200.00,
		OrdersCount:  120,
	}, f.replicaAsOf, nil
}

type statsResponse struct {
	Freshness overviewStatus `json:"freshness"`
}

func TestManagerAnalyticsStats_ReplicaLagExists_FreshnessReflectsReplicaTimestamp(t *testing.T) {
	replicaAt := time.Now().UTC().Add(-3 * time.Minute).Truncate(time.Second)

	engine := analyticsrouter.New(
		config.Config{ProofOnlyRESTActiveRoleEnabled: true},
		"0.1.0",
		analyticsrouter.Dependencies{
			TokenVerifier:          fakeVerifier{tokens: map[string]middleware.AuthClaims{"manager-token": managerClaims("rest-001")}},
			ActiveRoleIntrospector: fakeActiveRoleIntrospector{},
			ManagerStatsRepo:       fakeManagerStatsRepo{replicaAsOf: replicaAt},
		},
	)

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/manager/analytics/stats?period=week", "manager-token")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload statsResponse
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode stats response: %v; body = %s", err, response.Body.String())
	}

	if payload.Freshness.Source != "replica" {
		t.Fatalf("freshness.source = %q, want %q", payload.Freshness.Source, "replica")
	}

	if payload.Freshness.AsOf == "" {
		t.Fatal("freshness.asOf is empty")
	}

	asOf, err := time.Parse(time.RFC3339, payload.Freshness.AsOf)
	if err != nil {
		t.Fatalf("freshness.asOf = %q, not RFC3339: %v", payload.Freshness.AsOf, err)
	}

	if asOf.Before(replicaAt.Add(-5*time.Second)) || asOf.After(replicaAt.Add(5*time.Second)) {
		t.Fatalf("freshness.asOf = %s, want ≈ %s", asOf.Format(time.RFC3339), replicaAt.Format(time.RFC3339))
	}
}
