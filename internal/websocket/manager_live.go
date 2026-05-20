package websocket

import (
	"context"
	"net/http"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	"github.com/cauppo/analytics-service/internal/middleware"
	"github.com/gin-gonic/gin"
	ws "github.com/gorilla/websocket"
	redis "github.com/redis/go-redis/v9"
)

const (
	managerLiveStatusEventType = "analytics.live_status"
	managerLiveUpdateEventType = "analytics.live_update"
	managerPopularItemsType    = "analytics.popular_items"

	managerLiveStatusHealthy  = "healthy"
	managerLiveStatusDegraded = "degraded"

	managerLiveCodeActive       = "LIVE_STREAM_ACTIVE"
	managerLiveCodeSnapshotOnly = "REST_SNAPSHOT_ONLY"
)

type managerLiveEnvelope struct {
	Type      string      `json:"type"`
	Timestamp string      `json:"timestamp"`
	Data      interface{} `json:"data"`
}

type managerLiveStatusData struct {
	Status  string `json:"status"`
	Reason  string `json:"reason"`
	State   string `json:"state"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type managerLiveUpdateData struct {
	TodayRevenue           float64                   `json:"todayRevenue"`
	TodayOrdersCount       int64                     `json:"todayOrdersCount"`
	TodayAverageOrderValue float64                   `json:"todayAverageOrderValue"`
	ActiveOrdersCount      int64                     `json:"activeOrdersCount"`
	ServedOrdersCount      int64                     `json:"servedOrdersCount"`
	PaidOrdersCount        int64                     `json:"paidOrdersCount"`
	CancelledOrdersCount   int64                     `json:"cancelledOrdersCount"`
	RevenueTrend           []managerLiveRevenueTrend `json:"revenueTrend,omitempty"`
	LastOrder              *managerLiveRecentOrder   `json:"lastOrder,omitempty"`
}

type managerLiveRevenueTrend struct {
	BucketStart string  `json:"bucketStart"`
	Label       string  `json:"label"`
	Revenue     float64 `json:"revenue"`
	OrdersCount int64   `json:"ordersCount"`
}

type managerLiveRecentOrder struct {
	ID          string  `json:"id"`
	TableNumber string  `json:"tableNumber"`
	TotalPrice  float64 `json:"totalPrice"`
	Status      string  `json:"status"`
	ItemCount   int64   `json:"itemCount"`
	GuestCount  int64   `json:"guestCount,omitempty"`
	CreatedAt   string  `json:"createdAt"`
}

type managerPopularItemsData struct {
	PopularItems []analytics.LivePopularItem `json:"popularItems"`
}

type ManagerLiveHandler struct {
	redisClient *redis.Client
	liveRepo    analytics.ManagerLiveRepository
}

var managerLiveUpgrader = ws.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
	Subprotocols: []string{middleware.ActiveRoleWebSocketProtocol},
}

func NewManagerLiveHandler(redisClient *redis.Client, liveRepo analytics.ManagerLiveRepository) *ManagerLiveHandler {
	return &ManagerLiveHandler{
		redisClient: redisClient,
		liveRepo:    liveRepo,
	}
}

func (handler *ManagerLiveHandler) Handle(c *gin.Context) {
	claims, ok := middleware.ClaimsFromContext(c)
	if !ok {
		c.Status(http.StatusUnauthorized)
		return
	}

	conn, err := managerLiveUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}

	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	defer func() { _ = conn.Close() }()

	if handler == nil || handler.redisClient == nil || handler.liveRepo == nil {
		_ = conn.SetWriteDeadline(time.Now().UTC().Add(5 * time.Second))
		_ = conn.WriteJSON(managerLiveEnvelope{
			Type:      managerLiveStatusEventType,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			Data: managerLiveStatusData{
				Status:  managerLiveStatusDegraded,
				Reason:  managerLiveCodeSnapshotOnly,
				State:   managerLiveStatusDegraded,
				Code:    managerLiveCodeSnapshotOnly,
				Message: "live snapshot dependencies are unavailable",
			},
		})
		return
	}

	if err := handler.writeSnapshot(ctx, conn, claims.RestaurantID); err != nil {
		_ = conn.SetWriteDeadline(time.Now().UTC().Add(5 * time.Second))
		_ = conn.WriteJSON(managerLiveEnvelope{
			Type:      managerLiveStatusEventType,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			Data: managerLiveStatusData{
				Status:  managerLiveStatusDegraded,
				Reason:  managerLiveCodeSnapshotOnly,
				State:   managerLiveStatusDegraded,
				Code:    managerLiveCodeSnapshotOnly,
				Message: "live snapshot fallback only",
			},
		})
		return
	}

	_ = conn.SetWriteDeadline(time.Now().UTC().Add(5 * time.Second))
	if err := conn.WriteJSON(managerLiveEnvelope{
		Type:      managerLiveStatusEventType,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Data: managerLiveStatusData{
			Status:  managerLiveStatusHealthy,
			Reason:  managerLiveCodeActive,
			State:   managerLiveStatusHealthy,
			Code:    managerLiveCodeActive,
			Message: "live analytics stream active",
		},
	}); err != nil {
		return
	}

	pubSub := handler.redisClient.Subscribe(ctx, analyticsLiveEventsChannel(claims.RestaurantID))
	defer func() { _ = pubSub.Close() }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, _, readErr := conn.ReadMessage(); readErr != nil {
				cancel()
				return
			}
		}
	}()

	channel := pubSub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case _, ok := <-channel:
			if !ok {
				return
			}
			if err := handler.writeSnapshot(ctx, conn, claims.RestaurantID); err != nil {
				return
			}
		}
	}
}

func (handler *ManagerLiveHandler) writeSnapshot(ctx context.Context, conn *ws.Conn, restaurantID string) error {
	today := time.Now().UTC().Format("2006-01-02")
	overview, ok, err := handler.liveRepo.GetTodayOverview(ctx, restaurantID, today)
	if err != nil {
		return err
	}
	if !ok {
		overview = analytics.LiveOverview{
			Date:         today,
			RestaurantID: restaurantID,
		}
	}

	var lastOrder *managerLiveRecentOrder
	if len(overview.RecentOrders) > 0 {
		last := overview.RecentOrders[0]
		lastOrder = &managerLiveRecentOrder{
			ID:          last.ID,
			TableNumber: last.TableNumber,
			TotalPrice:  last.TotalPrice,
			Status:      last.Status,
			ItemCount:   last.ItemCount,
			GuestCount:  last.GuestCount,
			CreatedAt:   last.CreatedAt,
		}
	}

	revenueTrend := make([]managerLiveRevenueTrend, 0, len(overview.RevenueTrend))
	for _, point := range overview.RevenueTrend {
		revenueTrend = append(revenueTrend, managerLiveRevenueTrend{
			BucketStart: point.BucketStart,
			Label:       point.Label,
			Revenue:     point.Revenue,
			OrdersCount: point.OrdersCount,
		})
	}

	_ = conn.SetWriteDeadline(time.Now().UTC().Add(5 * time.Second))
	if err := conn.WriteJSON(managerLiveEnvelope{
		Type:      managerLiveUpdateEventType,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Data: managerLiveUpdateData{
			TodayRevenue:           overview.TodayRevenue,
			TodayOrdersCount:       overview.TodayOrdersCount,
			TodayAverageOrderValue: overview.TodayAverageOrder,
			ActiveOrdersCount:      overview.ActiveOrdersCount,
			ServedOrdersCount:      overview.ServedOrdersCount,
			PaidOrdersCount:        overview.PaidOrdersCount,
			CancelledOrdersCount:   overview.CancelledCount,
			RevenueTrend:           revenueTrend,
			LastOrder:              lastOrder,
		},
	}); err != nil {
		return err
	}

	_ = conn.SetWriteDeadline(time.Now().UTC().Add(5 * time.Second))
	return conn.WriteJSON(managerLiveEnvelope{
		Type:      managerPopularItemsType,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Data: managerPopularItemsData{
			PopularItems: overview.PopularItems,
		},
	})
}

func analyticsLiveEventsChannel(restaurantID string) string {
	return "analytics:live:events:" + restaurantID
}
