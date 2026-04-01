package handler

import (
	"net/http"
	"strings"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	apihttp "github.com/cauppo/analytics-service/internal/http"
	"github.com/cauppo/analytics-service/internal/middleware"
	"github.com/gin-gonic/gin"
)

type managerOverviewResponse struct {
	todayRevenue      float64
	todayOrdersCount  int64
	todayAverageOrder float64
	activeOrdersCount int64
	servedOrdersCount int64
	recentOrders      []map[string]any
	popularItems      []map[string]any
	freshnessStatus   string
	freshnessAsOf     time.Time
	freshnessSource   string
}

func NewManagerAnalyticsOverview(liveRepo analytics.ManagerLiveRepository, rollupRepo analytics.ManagerRollupRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := middleware.ClaimsFromContext(c)
		if !ok {
			apihttp.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "missing or invalid token")
			return
		}

		now, today := resolveToday()
		overview := loadManagerOverview(c, liveRepo, rollupRepo, claims.RestaurantID, today, now)

		c.JSON(http.StatusOK, buildManagerOverviewResponse(today, claims.RestaurantID, overview))
	}
}

func NewManagerAnalyticsStats(statsRepo analytics.ManagerStatsRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := middleware.ClaimsFromContext(c)
		if !ok {
			apihttp.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "missing or invalid token")
			return
		}

		period, startDate, endDate, ok := resolveStatsRange(c)
		if !ok {
			return
		}

		now := time.Now().UTC()
		freshnessStatus := freshnessStatusFresh
		freshnessSource := freshnessSourceReplica
		freshnessAsOf := now
		statsResult := analytics.StatsResult{
			Period:    period,
			StartDate: startDate,
			EndDate:   endDate,
		}

		if statsRepo != nil {
			result, replicaAsOf, err := statsRepo.GetStats(c.Request.Context(), claims.RestaurantID, period, startDate, endDate)
			if err == nil {
				statsResult = mergeStatsResult(statsResult, result)
				if !replicaAsOf.IsZero() {
					freshnessAsOf = replicaAsOf.UTC()
				}
			}
		} else {
			freshnessSource = freshnessSourceRedis
		}

		c.JSON(http.StatusOK, gin.H{
			"period":    statsResult.Period,
			"startDate": statsResult.StartDate,
			"endDate":   statsResult.EndDate,
			"summary": gin.H{
				"totalRevenue":      statsResult.TotalRevenue,
				"totalOrders":       statsResult.OrdersCount,
				"servedCount":       statsResult.ServedCount,
				"cancelledCount":    statsResult.CancelledCount,
				"averageOrderValue": statsResult.AverageOrderValue,
				"peakHour":          statsResult.PeakHour,
			},
			"revenueByDay":      []map[string]any{},
			"ordersByStatus":    gin.H{},
			"topItems":          []map[string]any{},
			"revenueByCategory": []map[string]any{},
			"ordersByHour":      []map[string]any{},
			"freshness":         freshnessPayload(freshnessStatus, freshnessAsOf, freshnessSource),
		})
	}
}

func NewOwnerAnalyticsOverview(aggregateRepo analytics.OwnerAggregateRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := middleware.ClaimsFromContext(c)
		if !ok {
			apihttp.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "missing or invalid token")
			return
		}

		now, today := resolveToday()

		var (
			totalRestaurants  int
			activeRestaurants int
			aggregated        = gin.H{}
			byRestaurant      = []map[string]any{}
			freshnessAsOf     = now
		)

		if aggregateRepo != nil {
			data, hasFresh, err := aggregateRepo.GetOrgOverview(c.Request.Context(), claims.OrganizationID, today)
			if err == nil && hasFresh {
				totalRestaurants = data.TotalRestaurants
				activeRestaurants = data.ActiveRestaurants
				if !data.CapturedAt.IsZero() {
					freshnessAsOf = data.CapturedAt
				}
				aggregated = mapOrgAggregated(data.Aggregated)
				byRestaurant = mapByRestaurant(data.ByRestaurant)
			}
		}

		c.JSON(http.StatusOK, gin.H{
			"date":              today,
			"organizationId":    claims.OrganizationID,
			"organizationName":  "",
			"totalRestaurants":  totalRestaurants,
			"activeRestaurants": activeRestaurants,
			"aggregated":        aggregated,
			"byRestaurant":      byRestaurant,
			"freshness":         freshnessPayload(freshnessStatusFresh, freshnessAsOf, freshnessSourceRollup),
		})
	}
}

func OwnerAnalyticsStats(c *gin.Context) {
	claims, ok := middleware.ClaimsFromContext(c)
	if !ok {
		apihttp.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "missing or invalid token")
		return
	}

	period, startDate, endDate, ok := resolveStatsRange(c)
	if !ok {
		return
	}

	now := time.Now().UTC()

	c.JSON(http.StatusOK, gin.H{
		"period":                period,
		"startDate":             startDate,
		"endDate":               endDate,
		"organizationId":        claims.OrganizationID,
		"aggregated":            gin.H{},
		"performanceHighlights": gin.H{},
		"revenueTrend":          []map[string]any{},
		"byRestaurant":          []map[string]any{},
		"trends":                gin.H{},
		"freshness":             freshnessPayload(freshnessStatusFresh, now, freshnessSourceRollup),
	})
}

const (
	dateLayout             = "2006-01-02"
	freshnessStatusFresh   = "fresh"
	freshnessStatusStale   = "stale"
	freshnessSourceRedis   = "redis"
	freshnessSourceReplica = "replica"
	freshnessSourceRollup  = "rollup"
)

var validStatsPeriods = map[string]int{
	"today": 0,
	"week":  6,
	"month": 29,
	"year":  364,
}

func resolveStatsRange(c *gin.Context) (string, string, string, bool) {
	startDate := strings.TrimSpace(c.Query("startDate"))
	endDate := strings.TrimSpace(c.Query("endDate"))
	period := strings.TrimSpace(c.Query("period"))

	if startDate != "" || endDate != "" {
		if startDate == "" || endDate == "" {
			apihttp.WriteError(c, http.StatusBadRequest, "INVALID_DATE_RANGE", "startDate and endDate must be provided together")
			return "", "", "", false
		}

		start, err := time.Parse(dateLayout, startDate)
		if err != nil {
			apihttp.WriteError(c, http.StatusBadRequest, "INVALID_DATE_RANGE", "startDate must be a valid ISO 8601 date")
			return "", "", "", false
		}

		end, err := time.Parse(dateLayout, endDate)
		if err != nil {
			apihttp.WriteError(c, http.StatusBadRequest, "INVALID_DATE_RANGE", "endDate must be a valid ISO 8601 date")
			return "", "", "", false
		}

		if start.After(end) {
			apihttp.WriteError(c, http.StatusBadRequest, "INVALID_DATE_RANGE", "startDate cannot be after endDate")
			return "", "", "", false
		}

		return period, start.Format(dateLayout), end.Format(dateLayout), true
	}

	daysBack, ok := validStatsPeriods[period]
	if !ok {
		apihttp.WriteError(c, http.StatusBadRequest, "INVALID_PERIOD", "period must be one of today, week, month, or year")
		return "", "", "", false
	}

	today, todayValue := resolveToday()
	start := today.AddDate(0, 0, -daysBack)

	return period, start.Format(dateLayout), todayValue, true
}

func resolveToday() (time.Time, string) {
	now := time.Now().UTC()
	return now, now.Format(dateLayout)
}

func freshnessPayload(status string, asOf time.Time, source string) gin.H {
	return gin.H{
		"status": status,
		"asOf":   asOf.UTC().Format(time.RFC3339),
		"source": source,
	}
}

func loadManagerOverview(
	c *gin.Context,
	liveRepo analytics.ManagerLiveRepository,
	rollupRepo analytics.ManagerRollupRepository,
	restaurantID string,
	today string,
	now time.Time,
) managerOverviewResponse {
	overview := managerOverviewResponse{
		recentOrders:    []map[string]any{},
		popularItems:    []map[string]any{},
		freshnessStatus: freshnessStatusFresh,
		freshnessAsOf:   now,
		freshnessSource: freshnessSourceRedis,
	}

	if liveRepo == nil {
		return overview
	}

	data, hasFresh, err := liveRepo.GetTodayOverview(c.Request.Context(), restaurantID, today)
	if err == nil && hasFresh {
		overview.todayRevenue = data.TodayRevenue
		overview.todayOrdersCount = data.TodayOrdersCount
		overview.todayAverageOrder = data.TodayAverageOrder
		overview.activeOrdersCount = data.ActiveOrdersCount
		overview.servedOrdersCount = data.ServedOrdersCount
		if !data.CapturedAt.IsZero() {
			overview.freshnessAsOf = data.CapturedAt
		}
		overview.recentOrders = mapRecentOrders(data.RecentOrders)
		overview.popularItems = mapPopularItems(data.PopularItems)
		return overview
	}

	if !hasFresh && rollupRepo != nil {
		rollup, hasRollup, rollupErr := rollupRepo.GetDailyRollup(c.Request.Context(), restaurantID, today)
		if rollupErr == nil && hasRollup {
			overview.todayRevenue = rollup.TotalRevenue
			overview.todayOrdersCount = rollup.OrdersCount
			overview.servedOrdersCount = rollup.ServedCount
			overview.todayAverageOrder = rollup.AverageOrderValue
			if !rollup.UpdatedAt.IsZero() {
				overview.freshnessAsOf = rollup.UpdatedAt
			}
			overview.freshnessStatus = freshnessStatusStale
			overview.freshnessSource = freshnessSourceRollup
		}
	}

	return overview
}

func buildManagerOverviewResponse(today string, restaurantID string, overview managerOverviewResponse) gin.H {
	return gin.H{
		"date":                   today,
		"restaurantId":           restaurantID,
		"restaurantName":         "",
		"todayRevenue":           overview.todayRevenue,
		"todayOrdersCount":       overview.todayOrdersCount,
		"todayAverageOrderValue": overview.todayAverageOrder,
		"activeOrdersCount":      overview.activeOrdersCount,
		"servedOrdersCount":      overview.servedOrdersCount,
		"recentOrders":           overview.recentOrders,
		"popularItems":           overview.popularItems,
		"freshness":              freshnessPayload(overview.freshnessStatus, overview.freshnessAsOf, overview.freshnessSource),
	}
}

func mergeStatsResult(base analytics.StatsResult, override analytics.StatsResult) analytics.StatsResult {
	if override.Period != "" {
		base.Period = override.Period
	}
	if override.StartDate != "" {
		base.StartDate = override.StartDate
	}
	if override.EndDate != "" {
		base.EndDate = override.EndDate
	}

	base.TotalRevenue = override.TotalRevenue
	base.OrdersCount = override.OrdersCount
	base.ServedCount = override.ServedCount
	base.CancelledCount = override.CancelledCount
	base.AverageOrderValue = override.AverageOrderValue
	base.PeakHour = override.PeakHour

	return base
}

func mapRecentOrders(orders []analytics.LiveRecentOrder) []map[string]any {
	result := make([]map[string]any, 0, len(orders))
	for _, order := range orders {
		result = append(result, map[string]any{
			"id":          order.ID,
			"tableNumber": order.TableNumber,
			"totalPrice":  order.TotalPrice,
			"status":      order.Status,
			"itemCount":   order.ItemCount,
			"createdAt":   order.CreatedAt,
		})
	}

	return result
}

func mapPopularItems(items []analytics.LivePopularItem) []map[string]any {
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		result = append(result, map[string]any{
			"menuItemId":   item.MenuItemID,
			"name":         item.Name,
			"orderedCount": item.OrderedCount,
			"revenue":      item.Revenue,
		})
	}

	return result
}

func mapOrgAggregated(agg analytics.OrgAggregatedMetrics) gin.H {
	trend := make([]map[string]any, 0, len(agg.RevenueTrend))
	for _, pt := range agg.RevenueTrend {
		trend = append(trend, map[string]any{"date": pt.Date, "revenue": pt.Revenue})
	}

	return gin.H{
		"todayRevenue":      agg.TodayRevenue,
		"todayOrdersCount":  agg.TodayOrdersCount,
		"todayAverageOrder": agg.TodayAverageOrder,
		"activeOrdersCount": agg.ActiveOrdersCount,
		"servedOrdersCount": agg.ServedOrdersCount,
		"totalStaff":        agg.TotalStaff,
		"revenueTrend":      trend,
	}
}

func mapByRestaurant(summaries []analytics.RestaurantSummary) []map[string]any {
	result := make([]map[string]any, 0, len(summaries))
	for _, summary := range summaries {
		result = append(result, map[string]any{
			"restaurantId":      summary.RestaurantID,
			"name":              summary.Name,
			"todayRevenue":      summary.TodayRevenue,
			"todayOrdersCount":  summary.TodayOrdersCount,
			"activeOrdersCount": summary.ActiveOrdersCount,
			"averageRating":     summary.AverageRating,
		})
	}

	return result
}
