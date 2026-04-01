package analytics

import (
	"context"
	"time"
)

// LiveOverview holds the aggregated live counters for a restaurant's current day.
type LiveOverview struct {
	Date              string // "YYYY-MM-DD" format
	RestaurantID      string
	TodayRevenue      float64
	TodayOrdersCount  int64
	TodayAverageOrder float64
	ActiveOrdersCount int64
	ServedOrdersCount int64
	PopularItems      []LivePopularItem
	RecentOrders      []LiveRecentOrder
	CapturedAt        time.Time // when the data was last refreshed
}

type LivePopularItem struct {
	MenuItemID   string
	Name         string
	OrderedCount int64
	Revenue      float64
}

type LiveRecentOrder struct {
	ID          string
	TableNumber string
	TotalPrice  float64
	Status      string
	ItemCount   int64
	CreatedAt   string
}

// ManagerLiveRepository reads today's real-time counters for a restaurant.
// ok = true means data was found in the live cache (Redis-backed);
// ok = false means the counter is absent or the cache is unavailable.
type ManagerLiveRepository interface {
	GetTodayOverview(ctx context.Context, restaurantID, date string) (LiveOverview, bool, error)
}

// OrgOverview holds aggregated analytics across all restaurants in an organization.
type OrgOverview struct {
	Date              string // "YYYY-MM-DD"
	OrganizationID    string
	TotalRestaurants  int
	ActiveRestaurants int
	Aggregated        OrgAggregatedMetrics
	ByRestaurant      []RestaurantSummary
	CapturedAt        time.Time
}

type OrgAggregatedMetrics struct {
	TodayRevenue      float64
	TodayOrdersCount  int64
	TodayAverageOrder float64
	ActiveOrdersCount int64
	ServedOrdersCount int64
	TotalStaff        int
	RevenueTrend      []RevenueTrendPoint
}

type RevenueTrendPoint struct {
	Date    string
	Revenue float64
}

type RestaurantSummary struct {
	RestaurantID      string
	Name              string
	TodayRevenue      float64
	TodayOrdersCount  int64
	ActiveOrdersCount int64
	AverageRating     float64
}

// OwnerAggregateRepository reads organization-scoped analytics for an owner.
// ok = true means data was found and is fresh; ok = false means no data.
type OwnerAggregateRepository interface {
	GetOrgOverview(ctx context.Context, organizationID, date string) (OrgOverview, bool, error)
}

// DailyRollup holds precomputed daily aggregates from the analytics_daily_rollup table.
type DailyRollup struct {
	RestaurantID      string
	Date              string
	TotalRevenue      float64
	OrdersCount       int64
	ServedCount       int64
	CancelledCount    int64
	AverageOrderValue float64
	PeakHour          int       // 0-23, -1 if unknown
	UpdatedAt         time.Time // when the rollup was last computed
}

// ManagerRollupRepository reads precomputed daily rollups for a restaurant.
// ok = true means a rollup row exists for the requested date;
// ok = false means no rollup has been generated yet (new restaurant or same-day before midnight job).
type ManagerRollupRepository interface {
	GetDailyRollup(ctx context.Context, restaurantID, date string) (DailyRollup, bool, error)
}

// StatsResult holds aggregated period metrics returned by a stats read.
// Sources can be a read replica or a projection / materialized view.
type StatsResult struct {
	Period            string
	StartDate         string
	EndDate           string
	TotalRevenue      float64
	OrdersCount       int64
	ServedCount       int64
	CancelledCount    int64
	AverageOrderValue float64
	PeakHour          int
}

// ManagerStatsRepository reads historical period statistics for a restaurant.
// replicaAsOf is the timestamp when the underlying read replica or projection
// was last synchronized. A zero value means the timestamp is unknown.
type ManagerStatsRepository interface {
	GetStats(ctx context.Context, restaurantID, period, startDate, endDate string) (StatsResult, time.Time, error)
}
