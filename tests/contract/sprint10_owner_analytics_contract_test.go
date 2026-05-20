package contract_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cauppo/analytics-service/internal/middleware"
)

func TestSprint10OwnerAnalyticsOverview_SuccessContract(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"owner-token": ownerClaims("org-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/overview", "owner-token")
	payload := assertSuccessPayloadFields(t, response, []string{
		"date",
		"organizationId",
		"organizationName",
		"totalRestaurants",
		"activeRestaurants",
		"aggregated",
		"byRestaurant",
		"recentActivity",
		"freshness",
	})

	assertJSONStringFieldEquals(t, payload, "organizationId", "org-001")
	assertJSONObjectFields(t, payload["aggregated"], []string{
		"todayRevenue",
		"todayOrdersCount",
		"todayAverageOrderValue",
		"activeOrdersCount",
		"servedOrdersCount",
		"totalStaff",
		"activeStaffCount",
		"averageRating",
		"revenueTrend",
	})
	rows := decodeJSONArrayObjects(t, payload["byRestaurant"])
	if len(rows) == 0 {
		t.Fatalf("byRestaurant is empty on success response; body = %s", response.Body.String())
	}
	assertJSONObjectFieldSet(t, rows[0], []string{
		"restaurantId",
		"name",
		"todayRevenue",
		"todayOrdersCount",
		"todayAverageOrderValue",
		"activeOrdersCount",
		"activeStaffCount",
		"averageRating",
	})
	assertJSONArrayLength(t, payload["recentActivity"], 0)
	assertFreshnessContract(t, decodeFreshnessPayload(t, response))
}

func TestSprint10OwnerAnalyticsOverview_EmptyDataContract(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"owner-empty-token": ownerClaims("org-empty"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/overview", "owner-empty-token")
	payload := assertSuccessPayloadFields(t, response, []string{
		"organizationId",
		"aggregated",
		"byRestaurant",
		"recentActivity",
		"freshness",
	})

	assertJSONStringFieldEquals(t, payload, "organizationId", "org-empty")
	assertJSONNumberFieldEquals(t, payload, "totalRestaurants", 0)
	assertJSONNumberFieldEquals(t, payload, "activeRestaurants", 0)

	aggregated := assertJSONObjectFields(t, payload["aggregated"], []string{
		"todayRevenue",
		"todayOrdersCount",
		"todayAverageOrderValue",
		"activeOrdersCount",
		"servedOrdersCount",
		"totalStaff",
		"activeStaffCount",
		"averageRating",
		"revenueTrend",
	})
	assertJSONNumberFieldEquals(t, aggregated, "todayRevenue", 0)
	assertJSONNumberFieldEquals(t, aggregated, "todayOrdersCount", 0)
	assertJSONNumberFieldEquals(t, aggregated, "todayAverageOrderValue", 0)
	assertJSONNumberFieldEquals(t, aggregated, "activeOrdersCount", 0)
	assertJSONNumberFieldEquals(t, aggregated, "servedOrdersCount", 0)
	assertJSONNumberFieldEquals(t, aggregated, "totalStaff", 0)
	assertJSONNumberFieldEquals(t, aggregated, "activeStaffCount", 0)
	assertJSONNumberFieldEquals(t, aggregated, "averageRating", 0)
	assertJSONArrayLength(t, aggregated["revenueTrend"], 0)
	assertJSONArrayLength(t, payload["byRestaurant"], 0)
	assertJSONArrayLength(t, payload["recentActivity"], 0)
	assertFreshnessStatus(t, response, "unavailable")
}

func TestSprint10OwnerAnalyticsOverview_FilteredRestaurantContract(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"owner-token": ownerClaims("org-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/overview?restaurantId=rest-001", "owner-token")
	payload := assertSuccessPayloadFields(t, response, []string{
		"organizationId",
		"byRestaurant",
		"recentActivity",
		"freshness",
	})

	assertJSONStringFieldEquals(t, payload, "organizationId", "org-001")
	rows := decodeJSONArrayObjects(t, payload["byRestaurant"])
	if len(rows) != 1 {
		t.Fatalf("filtered byRestaurant length = %d, want 1; body = %s", len(rows), response.Body.String())
	}
	assertJSONStringFieldEquals(t, rows[0], "restaurantId", "rest-001")
	assertJSONArrayLength(t, payload["recentActivity"], 0)
	assertFreshnessContract(t, decodeFreshnessPayload(t, response))
}

func TestSprint10OwnerAnalyticsStats_AggregateSuccessContract(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"owner-token": ownerClaims("org-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/stats?period=week", "owner-token")
	payload := assertSuccessPayloadFields(t, response, []string{
		"period",
		"startDate",
		"endDate",
		"organizationId",
		"organizationName",
		"aggregated",
		"revenueTrend",
		"byRestaurant",
		"freshness",
	})

	assertJSONStringFieldEquals(t, payload, "organizationId", "org-001")
	assertJSONObjectFields(t, payload["aggregated"], []string{
		"totalRevenue",
		"totalOrders",
		"averageOrderValue",
		"activeRestaurants",
		"averageRating",
	})
	rows := decodeJSONArrayObjects(t, payload["byRestaurant"])
	if len(rows) == 0 {
		t.Fatalf("byRestaurant is empty on aggregate stats success; body = %s", response.Body.String())
	}
	assertJSONObjectFieldSet(t, rows[0], []string{
		"restaurantId",
		"name",
		"totalRevenue",
		"totalOrders",
		"averageOrderValue",
		"activeStaffCount",
		"averageRating",
	})
	assertFreshnessContract(t, decodeFreshnessPayload(t, response))
}

func TestSprint10OwnerAnalyticsStats_EmptyDataContract(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"owner-empty-token": ownerClaims("org-empty"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/stats?period=week", "owner-empty-token")
	payload := assertSuccessPayloadFields(t, response, []string{
		"organizationId",
		"aggregated",
		"revenueTrend",
		"byRestaurant",
		"freshness",
	})

	assertJSONStringFieldEquals(t, payload, "organizationId", "org-empty")
	aggregated := assertJSONObjectFields(t, payload["aggregated"], []string{
		"totalRevenue",
		"totalOrders",
		"averageOrderValue",
		"activeRestaurants",
		"averageRating",
	})
	assertJSONNumberFieldEquals(t, aggregated, "totalRevenue", 0)
	assertJSONNumberFieldEquals(t, aggregated, "totalOrders", 0)
	assertJSONNumberFieldEquals(t, aggregated, "averageOrderValue", 0)
	assertJSONNumberFieldEquals(t, aggregated, "activeRestaurants", 0)
	assertJSONNumberFieldEquals(t, aggregated, "averageRating", 0)
	assertJSONArrayLength(t, payload["revenueTrend"], 0)
	assertJSONArrayLength(t, payload["byRestaurant"], 0)
	assertFreshnessStatus(t, response, "unavailable")
}

func TestSprint10OwnerAnalyticsStats_FilteredRestaurantContract(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"owner-token": ownerClaims("org-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/stats?period=week&restaurantId=rest-001", "owner-token")
	payload := assertSuccessPayloadFields(t, response, []string{
		"period",
		"startDate",
		"endDate",
		"restaurantId",
		"summary",
		"revenueByDay",
		"ordersByStatus",
		"topItems",
		"topRevenueItems",
		"revenueByCategory",
		"ordersByHour",
		"peakHours",
		"peakDays",
		"extrasRevenue",
		"freshness",
	})

	if _, ok := payload["aggregated"]; ok {
		t.Fatalf("filtered restaurant stats unexpectedly returned aggregate payload; body = %s", response.Body.String())
	}
	if _, ok := payload["byRestaurant"]; ok {
		t.Fatalf("filtered restaurant stats unexpectedly returned byRestaurant; body = %s", response.Body.String())
	}
	assertJSONStringFieldEquals(t, payload, "restaurantId", "rest-001")
	assertJSONObjectFields(t, payload["ordersByStatus"], []string{"SERVED", "CANCELLED"})
	assertFreshnessContract(t, decodeFreshnessPayload(t, response))
}

func TestSprint10OwnerAnalyticsByRestaurantAlias_AggregateSuccessContract(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"owner-token": ownerClaims("org-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/by-restaurant?period=week", "owner-token")
	assertContractSuccessResponse(t, response, []string{
		"period",
		"startDate",
		"endDate",
		"organizationId",
		"organizationName",
		"aggregated",
		"revenueTrend",
		"byRestaurant",
		"freshness",
	})
}

func TestSprint10OwnerRestaurantAnalyticsAlias_FilteredSuccessContract(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"owner-token": ownerClaims("org-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/restaurants/rest-001/analytics?period=week", "owner-token")
	assertContractSuccessResponse(t, response, []string{
		"period",
		"startDate",
		"endDate",
		"restaurantId",
		"restaurantName",
		"summary",
		"revenueByDay",
		"ordersByStatus",
		"topItems",
		"topRevenueItems",
		"revenueByCategory",
		"ordersByHour",
		"peakHours",
		"peakDays",
		"extrasRevenue",
		"freshness",
	})
}

func TestSprint10OwnerAnalyticsFeedbackGlobal_SuccessContract(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"owner-token": ownerClaims("org-001"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/feedback/global", "owner-token")
	payload := assertSuccessPayloadFields(t, response, []string{
		"organizationId",
		"averageRating",
		"totalReviews",
		"ratingDistribution",
		"restaurantRankings",
		"freshness",
	})

	assertJSONStringFieldEquals(t, payload, "organizationId", "org-001")
	assertRatingDistributionFields(t, payload["ratingDistribution"])
	rankings := decodeJSONArrayObjects(t, payload["restaurantRankings"])
	if len(rankings) == 0 {
		t.Fatalf("restaurantRankings is empty on success response; body = %s", response.Body.String())
	}
	assertJSONObjectFieldSet(t, rankings[0], []string{"restaurantId", "name", "rating", "trend"})
	assertFreshnessContract(t, decodeFreshnessPayload(t, response))
}

func TestSprint10OwnerAnalyticsFeedbackGlobal_EmptyDataContract(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"owner-empty-token": ownerClaims("org-empty"),
	})

	response := performAnalyticsRequest(engine, http.MethodGet, "/v1/owner/analytics/feedback/global", "owner-empty-token")
	payload := assertSuccessPayloadFields(t, response, []string{
		"organizationId",
		"averageRating",
		"totalReviews",
		"ratingDistribution",
		"restaurantRankings",
		"freshness",
	})

	assertJSONStringFieldEquals(t, payload, "organizationId", "org-empty")
	assertJSONNumberFieldEquals(t, payload, "averageRating", 0)
	assertJSONNumberFieldEquals(t, payload, "totalReviews", 0)
	assertZeroRatingDistribution(t, payload["ratingDistribution"])
	assertJSONArrayLength(t, payload["restaurantRankings"], 0)
	assertFreshnessStatus(t, response, "unavailable")
}

func TestSprint10OwnerAnalytics_ForbiddenContractCases(t *testing.T) {
	engine := newAnalyticsContractRouter(map[string]middleware.AuthClaims{
		"manager-token": managerClaims("rest-001"),
	})

	testCases := []struct {
		name string
		path string
	}{
		{name: "overview", path: "/v1/owner/analytics/overview"},
		{name: "stats", path: "/v1/owner/analytics/stats?period=week"},
		{name: "feedback-global", path: "/v1/owner/analytics/feedback/global"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			response := performAnalyticsRequest(engine, http.MethodGet, testCase.path, "manager-token")
			assertErrorResponseCode(t, response, http.StatusForbidden, "FORBIDDEN")
		})
	}
}

func assertSuccessPayloadFields(t *testing.T, response *httptest.ResponseRecorder, requiredFields []string) map[string]json.RawMessage {
	t.Helper()

	assertContractSuccessResponse(t, response, requiredFields)
	return decodeResponsePayload(t, response)
}

func assertJSONObjectFields(t *testing.T, raw json.RawMessage, requiredFields []string) map[string]json.RawMessage {
	t.Helper()

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("decode JSON object: %v", err)
	}

	assertJSONObjectFieldSet(t, payload, requiredFields)
	return payload
}

func assertJSONObjectFieldSet(t *testing.T, payload map[string]json.RawMessage, requiredFields []string) {
	t.Helper()

	for _, field := range requiredFields {
		if _, ok := payload[field]; !ok {
			t.Fatalf("missing field %q", field)
		}
	}
}

func decodeJSONArrayObjects(t *testing.T, raw json.RawMessage) []map[string]json.RawMessage {
	t.Helper()

	var payload []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("decode JSON array: %v", err)
	}

	return payload
}

func assertJSONArrayLength(t *testing.T, raw json.RawMessage, want int) {
	t.Helper()

	payload := decodeJSONArrayObjects(t, raw)
	if len(payload) != want {
		t.Fatalf("array length = %d, want %d", len(payload), want)
	}
}

func assertJSONStringFieldEquals(t *testing.T, payload map[string]json.RawMessage, field string, want string) {
	t.Helper()

	var got string
	if err := json.Unmarshal(payload[field], &got); err != nil {
		t.Fatalf("decode string field %q: %v", field, err)
	}
	if got != want {
		t.Fatalf("%s = %q, want %q", field, got, want)
	}
}

func assertJSONNumberFieldEquals(t *testing.T, payload map[string]json.RawMessage, field string, want float64) {
	t.Helper()

	var got float64
	if err := json.Unmarshal(payload[field], &got); err != nil {
		t.Fatalf("decode numeric field %q: %v", field, err)
	}
	if got != want {
		t.Fatalf("%s = %v, want %v", field, got, want)
	}
}

func assertFreshnessStatus(t *testing.T, response *httptest.ResponseRecorder, want string) {
	t.Helper()

	freshness := decodeFreshnessPayload(t, response)
	if freshness.Status != want {
		t.Fatalf("freshness.status = %q, want %q", freshness.Status, want)
	}
}

func assertRatingDistributionFields(t *testing.T, raw json.RawMessage) {
	t.Helper()

	var distribution map[string]json.RawMessage
	if err := json.Unmarshal(raw, &distribution); err != nil {
		t.Fatalf("decode ratingDistribution: %v", err)
	}

	for _, bucket := range []string{"1", "2", "3", "4", "5"} {
		if _, ok := distribution[bucket]; !ok {
			t.Fatalf("ratingDistribution missing bucket %q", bucket)
		}
	}
}

func assertZeroRatingDistribution(t *testing.T, raw json.RawMessage) {
	t.Helper()

	var distribution map[string]json.RawMessage
	if err := json.Unmarshal(raw, &distribution); err != nil {
		t.Fatalf("decode ratingDistribution: %v", err)
	}

	for _, bucket := range []string{"1", "2", "3", "4", "5"} {
		valueRaw, ok := distribution[bucket]
		if !ok {
			t.Fatalf("ratingDistribution missing bucket %q", bucket)
		}
		var value float64
		if err := json.Unmarshal(valueRaw, &value); err != nil {
			t.Fatalf("decode ratingDistribution[%s]: %v", bucket, err)
		}
		if value != 0 {
			t.Fatalf("ratingDistribution[%s] = %v, want 0", bucket, value)
		}
	}
}
