package analytics

import (
	"context"
	"time"
)

// LiveOverview holds the aggregated live counters for a restaurant's current day.
type LiveOverview struct {
	Date              string // "YYYY-MM-DD" format
	RestaurantID      string
	RestaurantName    string
	TodayRevenue      float64
	TodayOrdersCount  int64
	TodayAverageOrder float64
	ActiveOrdersCount int64
	ServedOrdersCount int64
	PaidOrdersCount   int64
	CancelledCount    int64
	PopularItems      []LivePopularItem
	RecentOrders      []LiveRecentOrder
	RevenueTrend      []LiveRevenueTrendPoint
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
	GuestCount  int64
	CreatedAt   string
}

type LiveRevenueTrendPoint struct {
	BucketStart string
	Label       string
	Revenue     float64
	OrdersCount int64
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
	RecentActivity    []RecentActivityEntry
	CapturedAt        time.Time
}

type OrgAggregatedMetrics struct {
	TodayRevenue      float64
	TodayOrdersCount  int64
	TodayAverageOrder float64
	ActiveOrdersCount int64
	ServedOrdersCount int64
	TotalStaff        int
	ActiveStaffCount  int64
	AverageRating     float64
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
	ActiveStaffCount  int64
	AverageRating     float64
}

type RecentActivityEntry struct {
	ActivityID     string
	RestaurantID   string
	RestaurantName string
	Type           string
	Description    string
	OccurredAt     time.Time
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
	PeakDay           string
	PeakHour          string
	RevenueByDay      []StatsRevenueByDayPoint
	OrdersByStatus    map[string]int64
	TopItems          []StatsTopItem
	TopRevenueItems   []StatsTopItem
	RevenueByCategory []StatsRevenueByCategoryPoint
	OrdersByHour      []StatsOrdersByHourPoint
	PeakHours         []StatsPeakHourPoint
	PeakDays          []StatsPeakDayPoint
	ExtrasRevenue     []StatsExtraRevenuePoint
}

type StatsRevenueByDayPoint struct {
	Date        string
	Revenue     float64
	OrdersCount int64
}

type StatsTopItem struct {
	MenuItemID         string
	Name               string
	OrderedCount       int64
	Revenue            float64
	PercentageOfOrders float64
}

type StatsRevenueByCategoryPoint struct {
	CategoryID string
	Name       string
	Revenue    float64
	Percentage float64
}

type StatsOrdersByHourPoint struct {
	Hour        string
	OrdersCount int64
}

type StatsPeakHourPoint struct {
	StartHour   string
	EndHour     string
	Revenue     float64
	OrdersCount int64
}

type StatsPeakDayPoint struct {
	Date        string
	Label       string
	Revenue     float64
	OrdersCount int64
}

type StatsExtraRevenuePoint struct {
	ExtraID    string
	Name       string
	Revenue    float64
	Percentage float64
	Quantity   int64
}

// ManagerStatsRepository reads historical period statistics for a restaurant.
// replicaAsOf is the timestamp when the underlying read replica or projection
// was last synchronized. A zero value means the timestamp is unknown.
type ManagerStatsRepository interface {
	GetStats(ctx context.Context, restaurantID, period, startDate, endDate string) (StatsResult, time.Time, error)
}
