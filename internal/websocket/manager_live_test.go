package websocket

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	ws "github.com/gorilla/websocket"
)

var _ analytics.ManagerLiveRepository = managerLiveSnapshotRepo{}

func TestManagerLiveWriteSnapshot_SendsUpdateAndPopularItemsEnvelopes(t *testing.T) {
	t.Parallel()

	handler := &ManagerLiveHandler{
		liveRepo: managerLiveSnapshotRepo{},
	}

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		connection, err := managerLiveUpgrader.Upgrade(writer, request, nil)
		if err != nil {
			t.Errorf("upgrade websocket: %v", err)
			return
		}
		defer func() { _ = connection.Close() }()

		if err := handler.writeSnapshot(context.Background(), connection, "rest-001"); err != nil {
			t.Errorf("write snapshot: %v", err)
		}
	}))
	defer server.Close()

	dialURL := "ws" + strings.TrimPrefix(server.URL, "http")
	connection, _, err := ws.DefaultDialer.Dial(dialURL, nil)
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	defer func() { _ = connection.Close() }()

	if err := connection.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}

	var updateEnvelope struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	if err := connection.ReadJSON(&updateEnvelope); err != nil {
		t.Fatalf("read live update envelope: %v", err)
	}
	if updateEnvelope.Type != managerLiveUpdateEventType {
		t.Fatalf("type = %q, want %q", updateEnvelope.Type, managerLiveUpdateEventType)
	}

	var update managerLiveUpdateData
	if err := json.Unmarshal(updateEnvelope.Data, &update); err != nil {
		t.Fatalf("decode live update payload: %v", err)
	}
	if update.TodayRevenue != 840.0 {
		t.Fatalf("todayRevenue = %.2f, want %.2f", update.TodayRevenue, 840.0)
	}
	if update.TodayOrdersCount != 11 {
		t.Fatalf("todayOrdersCount = %d, want %d", update.TodayOrdersCount, 11)
	}
	if len(update.RevenueTrend) != 2 {
		t.Fatalf("revenueTrend length = %d, want %d", len(update.RevenueTrend), 2)
	}
	if update.LastOrder == nil || update.LastOrder.ID != "ORD-2042" {
		t.Fatalf("lastOrder = %#v, want most recent order", update.LastOrder)
	}

	var popularEnvelope struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	if err := connection.ReadJSON(&popularEnvelope); err != nil {
		t.Fatalf("read popular items envelope: %v", err)
	}
	if popularEnvelope.Type != managerPopularItemsType {
		t.Fatalf("type = %q, want %q", popularEnvelope.Type, managerPopularItemsType)
	}

	var popular managerPopularItemsData
	if err := json.Unmarshal(popularEnvelope.Data, &popular); err != nil {
		t.Fatalf("decode popular items payload: %v", err)
	}
	if len(popular.PopularItems) != 1 {
		t.Fatalf("popularItems length = %d, want %d", len(popular.PopularItems), 1)
	}
	if popular.PopularItems[0].Name != "Grilled Salmon" {
		t.Fatalf("popularItems[0].name = %q, want %q", popular.PopularItems[0].Name, "Grilled Salmon")
	}
}

type managerLiveSnapshotRepo struct{}

func (managerLiveSnapshotRepo) GetTodayOverview(_ context.Context, restaurantID, date string) (analytics.LiveOverview, bool, error) {
	if restaurantID != "rest-001" {
		return analytics.LiveOverview{}, false, nil
	}

	return analytics.LiveOverview{
		Date:              date,
		RestaurantID:      restaurantID,
		TodayRevenue:      840.0,
		TodayOrdersCount:  11,
		TodayAverageOrder: 76.36,
		ActiveOrdersCount: 3,
		ServedOrdersCount: 8,
		PaidOrdersCount:   7,
		CancelledCount:    1,
		RecentOrders: []analytics.LiveRecentOrder{
			{
				ID:          "ORD-2042",
				TableNumber: "7",
				TotalPrice:  96.5,
				Status:      "READY",
				ItemCount:   2,
				GuestCount:  3,
				CreatedAt:   "2026-05-18T12:40:00Z",
			},
		},
		PopularItems: []analytics.LivePopularItem{
			{
				MenuItemID:   "item-204",
				Name:         "Grilled Salmon",
				OrderedCount: 9,
				Revenue:      612.0,
			},
		},
		RevenueTrend: []analytics.LiveRevenueTrendPoint{
			{BucketStart: "12:00", Label: "12 PM", Revenue: 360.0, OrdersCount: 5},
			{BucketStart: "13:00", Label: "1 PM", Revenue: 480.0, OrdersCount: 6},
		},
		CapturedAt: time.Date(2026, time.May, 18, 12, 41, 0, 0, time.UTC),
	}, true, nil
}
