package handler

import (
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	apihttp "github.com/cauppo/analytics-service/internal/http"
	"github.com/cauppo/analytics-service/internal/middleware"
	"github.com/gin-gonic/gin"
)

type managerOverviewResponse struct {
	restaurantName    string
	todayRevenue      float64
	todayOrdersCount  int64
	todayAverageOrder float64
	activeOrdersCount int64
	servedOrdersCount int64
	paidOrdersCount   int64
	cancelledCount    int64
	recentOrders      []map[string]any
	popularItems      []map[string]any
	revenueTrend      []map[string]any
	revenueDelta      map[string]any
	ordersDelta       map[string]any
	averageDelta      map[string]any
	freshnessStatus   string
	freshnessAsOf     time.Time
	freshnessSource   string
}

type ownerOverviewSnapshot struct {
	date              string
	organizationID    string
	totalRestaurants  int
	activeRestaurants int
	aggregated        analytics.OrgAggregatedMetrics
	byRestaurant      []analytics.RestaurantSummary
	recentActivity    []analytics.RecentActivityEntry
	freshnessStatus   string
	freshnessAsOf     time.Time
	freshnessSource   string
	hasData           bool
}

func NewManagerAnalyticsOverview(
	liveRepo analytics.ManagerLiveRepository,
	rollupRepo analytics.ManagerRollupRepository,
	maintainer analytics.RestaurantAnalyticsMaintainer,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := middleware.ClaimsFromContext(c)
		if !ok {
			apihttp.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "missing or invalid token")
			return
		}

		if maintainer != nil {
			if err := maintainer.EnsureRestaurantScope(c.Request.Context(), claims.RestaurantID); err != nil {
				log.Printf("manager overview maintenance failed for restaurant %s: %v", claims.RestaurantID, err)
				c.Error(err)
			}
		}

		now, today := resolveToday()
		overview := loadManagerOverview(c, liveRepo, rollupRepo, claims.RestaurantID, today, now)

		c.JSON(http.StatusOK, buildManagerOverviewResponse(today, claims.RestaurantID, overview))
	}
}

func NewManagerAnalyticsStats(
	statsRepo analytics.ManagerStatsRepository,
	maintainer analytics.RestaurantAnalyticsMaintainer,
) gin.HandlerFunc {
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

		if maintainer != nil {
			if err := maintainer.RefreshRestaurantAnalytics(c.Request.Context(), claims.RestaurantID, startDate, endDate); err != nil {
				log.Printf(
					"manager stats maintenance failed for restaurant %s range %s..%s: %v",
					claims.RestaurantID,
					startDate,
					endDate,
					err,
				)
				c.Error(err)
			}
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
				freshnessStatus, freshnessAsOf = deriveReplicaFreshness(now, replicaAsOf, statsResultHasAnyData(statsResult))
			}
		} else {
			freshnessSource = freshnessSourceRedis
		}

		c.JSON(http.StatusOK, buildManagerStatsPayload(statsResult, freshnessStatus, freshnessAsOf, freshnessSource))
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
		overview := loadOwnerOverview(c, aggregateRepo, claims.OrganizationID, today, now)
		restaurantID := strings.TrimSpace(c.Query("restaurantId"))

		c.JSON(http.StatusOK, buildOwnerOverviewResponse(today, claims.OrganizationID, overview, restaurantID))
	}
}

func NewOwnerAnalyticsStats(aggregateRepo analytics.OwnerAggregateRepository, statsRepo analytics.ManagerStatsRepository) gin.HandlerFunc {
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
		overview := loadOwnerOverview(c, aggregateRepo, claims.OrganizationID, endDate, now)
		restaurantID := resolveOwnerRestaurantID(c)

		if restaurantID != "" {
			c.JSON(http.StatusOK, buildOwnerRestaurantStatsResponse(c, period, startDate, endDate, restaurantID, overview, statsRepo))
			return
		}

		c.JSON(http.StatusOK, buildOwnerAggregateStatsResponse(period, startDate, endDate, claims.OrganizationID, overview))
	}
}

func NewOwnerAnalyticsFeedbackGlobal(aggregateRepo analytics.OwnerAggregateRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := middleware.ClaimsFromContext(c)
		if !ok {
			apihttp.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "missing or invalid token")
			return
		}

		now, today := resolveToday()
		overview := loadOwnerOverview(c, aggregateRepo, claims.OrganizationID, today, now)

		c.JSON(http.StatusOK, buildOwnerFeedbackGlobalResponse(claims.OrganizationID, overview))
	}
}

const (
	dateLayout                 = "2006-01-02"
	freshnessStatusFresh       = "fresh"
	freshnessStatusStale       = "stale"
	freshnessStatusUnavailable = "unavailable"
	freshnessSourceRedis       = "redis"
	freshnessSourceReplica     = "replica"
	freshnessSourceRollup      = "rollup"
	replicaFreshnessMaxAge     = 15 * time.Minute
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
		revenueTrend:    []map[string]any{},
		freshnessStatus: freshnessStatusFresh,
		freshnessAsOf:   now,
		freshnessSource: freshnessSourceRedis,
		revenueDelta:    analyticsDeltaPayload(0, 0),
		ordersDelta:     analyticsDeltaPayload(0, 0),
		averageDelta:    analyticsDeltaPayload(0, 0),
	}

	if liveRepo == nil {
		populateManagerOverviewDeltas(c, rollupRepo, restaurantID, today, &overview)
		return overview
	}

	data, hasFresh, err := liveRepo.GetTodayOverview(c.Request.Context(), restaurantID, today)
	if err == nil && hasFresh {
		overview.todayRevenue = data.TodayRevenue
		overview.todayOrdersCount = data.TodayOrdersCount
		overview.todayAverageOrder = data.TodayAverageOrder
		overview.activeOrdersCount = data.ActiveOrdersCount
		overview.servedOrdersCount = data.ServedOrdersCount
		overview.paidOrdersCount = data.PaidOrdersCount
		overview.cancelledCount = data.CancelledCount
		overview.restaurantName = data.RestaurantName
		if !data.CapturedAt.IsZero() {
			overview.freshnessAsOf = data.CapturedAt
		}
		overview.recentOrders = mapRecentOrders(data.RecentOrders)
		overview.popularItems = mapPopularItems(data.PopularItems)
		overview.revenueTrend = mapLiveRevenueTrend(data.RevenueTrend)
		populateManagerOverviewDeltas(c, rollupRepo, restaurantID, today, &overview)
		return overview
	}

	if !hasFresh && rollupRepo != nil {
		rollup, hasRollup, rollupErr := rollupRepo.GetDailyRollup(c.Request.Context(), restaurantID, today)
		if rollupErr == nil && hasRollup {
			overview.todayRevenue = rollup.TotalRevenue
			overview.todayOrdersCount = rollup.OrdersCount
			overview.servedOrdersCount = rollup.ServedCount
			overview.cancelledCount = rollup.CancelledCount
			overview.todayAverageOrder = rollup.AverageOrderValue
			if !rollup.UpdatedAt.IsZero() {
				overview.freshnessAsOf = rollup.UpdatedAt
			}
			overview.freshnessStatus = freshnessStatusStale
			overview.freshnessSource = freshnessSourceRollup
			populateManagerOverviewDeltas(c, rollupRepo, restaurantID, today, &overview)
			return overview
		}
	}

	if err != nil {
		overview.freshnessStatus = freshnessStatusUnavailable
		overview.freshnessSource = freshnessSourceRollup
		populateManagerOverviewDeltas(c, rollupRepo, restaurantID, today, &overview)
		return overview
	}

	populateManagerOverviewDeltas(c, rollupRepo, restaurantID, today, &overview)

	return overview
}

func loadOwnerOverview(
	c *gin.Context,
	aggregateRepo analytics.OwnerAggregateRepository,
	organizationID string,
	date string,
	now time.Time,
) ownerOverviewSnapshot {
	overview := ownerOverviewSnapshot{
		date:            date,
		organizationID:  organizationID,
		byRestaurant:    []analytics.RestaurantSummary{},
		freshnessStatus: freshnessStatusUnavailable,
		freshnessAsOf:   now,
		freshnessSource: freshnessSourceRollup,
	}

	if aggregateRepo == nil {
		return overview
	}

	data, hasFresh, err := aggregateRepo.GetOrgOverview(c.Request.Context(), organizationID, date)
	if err != nil || !hasFresh {
		return overview
	}

	overview.date = firstNonEmptyDate(data.Date, date)
	overview.organizationID = firstNonEmptyString(data.OrganizationID, organizationID)
	overview.totalRestaurants = data.TotalRestaurants
	overview.activeRestaurants = data.ActiveRestaurants
	overview.aggregated = data.Aggregated
	overview.byRestaurant = append([]analytics.RestaurantSummary(nil), data.ByRestaurant...)
	overview.recentActivity = append([]analytics.RecentActivityEntry(nil), data.RecentActivity...)
	overview.freshnessSource = freshnessSourceReplica
	overview.hasData = true
	overview.freshnessStatus, overview.freshnessAsOf = deriveReplicaFreshness(now, data.CapturedAt, true)

	return overview
}

func buildManagerOverviewResponse(today string, restaurantID string, overview managerOverviewResponse) gin.H {
	return gin.H{
		"date":                   today,
		"restaurantId":           restaurantID,
		"restaurantName":         overview.restaurantName,
		"todayRevenue":           overview.todayRevenue,
		"todayOrdersCount":       overview.todayOrdersCount,
		"todayAverageOrderValue": overview.todayAverageOrder,
		"activeOrdersCount":      overview.activeOrdersCount,
		"servedOrdersCount":      overview.servedOrdersCount,
		"paidOrdersCount":        overview.paidOrdersCount,
		"cancelledOrdersCount":   overview.cancelledCount,
		"revenueDelta":           overview.revenueDelta,
		"ordersDelta":            overview.ordersDelta,
		"averageOrderValueDelta": overview.averageDelta,
		"recentOrders":           overview.recentOrders,
		"popularItems":           overview.popularItems,
		"revenueTrend":           overview.revenueTrend,
		"freshness":              freshnessPayload(overview.freshnessStatus, overview.freshnessAsOf, overview.freshnessSource),
	}
}

func buildOwnerOverviewResponse(today string, organizationID string, overview ownerOverviewSnapshot, restaurantID string) gin.H {
	rows := filterRestaurantSummaries(overview.byRestaurant, restaurantID)

	return gin.H{
		"date":              today,
		"organizationId":    firstNonEmptyString(overview.organizationID, organizationID),
		"organizationName":  "",
		"totalRestaurants":  overview.totalRestaurants,
		"activeRestaurants": overview.activeRestaurants,
		"aggregated":        mapOrgAggregated(overview.aggregated),
		"byRestaurant":      mapByRestaurant(rows),
		"recentActivity":    mapRecentActivity(overview.recentActivity),
		"freshness":         freshnessPayload(overview.freshnessStatus, overview.freshnessAsOf, overview.freshnessSource),
	}
}

func buildOwnerAggregateStatsResponse(period string, startDate string, endDate string, organizationID string, overview ownerOverviewSnapshot) gin.H {
	return gin.H{
		"period":                period,
		"startDate":             startDate,
		"endDate":               endDate,
		"organizationId":        firstNonEmptyString(overview.organizationID, organizationID),
		"organizationName":      "",
		"aggregated":            mapOwnerStatsAggregated(overview.aggregated, overview.activeRestaurants),
		"performanceHighlights": mapPerformanceHighlights(overview.byRestaurant),
		"revenueTrend":          mapRevenueTrend(overview.aggregated.RevenueTrend),
		"byRestaurant":          mapStatsByRestaurant(overview.byRestaurant),
		"trends": gin.H{
			"revenueChange":  0,
			"ordersChange":   0,
			"avgOrderChange": 0,
		},
		"freshness": freshnessPayload(overview.freshnessStatus, overview.freshnessAsOf, overview.freshnessSource),
	}
}

func buildOwnerRestaurantStatsResponse(
	c *gin.Context,
	period string,
	startDate string,
	endDate string,
	restaurantID string,
	overview ownerOverviewSnapshot,
	statsRepo analytics.ManagerStatsRepository,
) gin.H {
	summary, found := findRestaurantSummary(overview.byRestaurant, restaurantID)
	freshnessStatus := overview.freshnessStatus
	freshnessAsOf := overview.freshnessAsOf
	freshnessSource := overview.freshnessSource
	statsResult := analytics.StatsResult{
		Period:         period,
		StartDate:      startDate,
		EndDate:        endDate,
		OrdersByStatus: map[string]int64{},
	}

	if found && statsRepo != nil {
		result, replicaAsOf, err := statsRepo.GetStats(c.Request.Context(), restaurantID, period, startDate, endDate)
		if err == nil {
			statsResult = mergeStatsResult(statsResult, result)
			freshnessStatus, freshnessAsOf = deriveReplicaFreshness(time.Now().UTC(), replicaAsOf, statsResultHasAnyData(statsResult))
		} else {
			freshnessStatus = freshnessStatusUnavailable
		}
	} else if !found {
		freshnessStatus = freshnessStatusUnavailable
	}

	if len(statsResult.OrdersByStatus) == 0 {
		statsResult.OrdersByStatus = map[string]int64{
			"SERVED":    0,
			"CANCELLED": 0,
		}
	}

	payload := buildManagerStatsPayload(statsResult, freshnessStatus, freshnessAsOf, freshnessSource)
	payload["restaurantId"] = restaurantID
	payload["restaurantName"] = summary.Name

	return payload
}

func buildOwnerFeedbackGlobalResponse(organizationID string, overview ownerOverviewSnapshot) gin.H {
	ratingDistribution := buildRatingDistribution(overview.byRestaurant)
	totalReviews := 0
	for _, count := range ratingDistribution {
		totalReviews += count
	}

	return gin.H{
		"organizationId":     firstNonEmptyString(overview.organizationID, organizationID),
		"organizationName":   "",
		"averageRating":      calculateAverageRating(overview.byRestaurant),
		"totalReviews":       totalReviews,
		"ratingDistribution": ratingDistribution,
		"restaurantRankings": mapFeedbackRankings(overview.byRestaurant),
		"freshness":          freshnessPayload(overview.freshnessStatus, overview.freshnessAsOf, overview.freshnessSource),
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
	base.PeakDay = override.PeakDay
	base.RevenueByDay = append([]analytics.StatsRevenueByDayPoint(nil), override.RevenueByDay...)
	base.OrdersByStatus = cloneOrdersByStatus(override.OrdersByStatus)
	base.TopItems = append([]analytics.StatsTopItem(nil), override.TopItems...)
	base.TopRevenueItems = append([]analytics.StatsTopItem(nil), override.TopRevenueItems...)
	base.RevenueByCategory = append([]analytics.StatsRevenueByCategoryPoint(nil), override.RevenueByCategory...)
	base.OrdersByHour = append([]analytics.StatsOrdersByHourPoint(nil), override.OrdersByHour...)
	base.PeakHours = append([]analytics.StatsPeakHourPoint(nil), override.PeakHours...)
	base.PeakDays = append([]analytics.StatsPeakDayPoint(nil), override.PeakDays...)
	base.ExtrasRevenue = append([]analytics.StatsExtraRevenuePoint(nil), override.ExtrasRevenue...)

	return base
}

func buildManagerStatsPayload(statsResult analytics.StatsResult, freshnessStatus string, freshnessAsOf time.Time, freshnessSource string) gin.H {
	return gin.H{
		"period":    statsResult.Period,
		"startDate": statsResult.StartDate,
		"endDate":   statsResult.EndDate,
		"summary": gin.H{
			"totalRevenue":      statsResult.TotalRevenue,
			"totalOrders":       statsResult.OrdersCount,
			"averageOrderValue": statsResult.AverageOrderValue,
			"peakHour":          statsResult.PeakHour,
			"peakDay":           statsResult.PeakDay,
		},
		"revenueByDay":      mapManagerRevenueByDay(statsResult.RevenueByDay),
		"ordersByStatus":    mapOrdersByStatus(statsResult.OrdersByStatus),
		"topItems":          mapManagerTopItems(statsResult.TopItems),
		"topRevenueItems":   mapManagerTopItems(statsResult.TopRevenueItems),
		"revenueByCategory": mapManagerRevenueByCategory(statsResult.RevenueByCategory),
		"ordersByHour":      mapManagerOrdersByHour(statsResult.OrdersByHour),
		"peakHours":         mapManagerPeakHours(statsResult.PeakHours),
		"peakDays":          mapManagerPeakDays(statsResult.PeakDays),
		"extrasRevenue":     mapManagerExtrasRevenue(statsResult.ExtrasRevenue),
		"freshness":         freshnessPayload(freshnessStatus, freshnessAsOf, freshnessSource),
	}
}

func resolveOwnerRestaurantID(c *gin.Context) string {
	if c == nil {
		return ""
	}

	if restaurantID := strings.TrimSpace(c.Param("restaurantId")); restaurantID != "" {
		return restaurantID
	}

	return strings.TrimSpace(c.Query("restaurantId"))
}

func cloneOrdersByStatus(source map[string]int64) map[string]int64 {
	if len(source) == 0 {
		return map[string]int64{}
	}

	cloned := make(map[string]int64, len(source))
	for key, value := range source {
		cloned[key] = value
	}

	return cloned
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
			"guestCount":  order.GuestCount,
			"createdAt":   order.CreatedAt,
		})
	}

	return result
}

func mapLiveRevenueTrend(points []analytics.LiveRevenueTrendPoint) []map[string]any {
	result := make([]map[string]any, 0, len(points))
	for _, point := range points {
		result = append(result, map[string]any{
			"bucketStart": point.BucketStart,
			"label":       point.Label,
			"revenue":     point.Revenue,
			"ordersCount": point.OrdersCount,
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

func mapManagerRevenueByDay(points []analytics.StatsRevenueByDayPoint) []map[string]any {
	result := make([]map[string]any, 0, len(points))
	for _, point := range points {
		result = append(result, map[string]any{
			"date":        point.Date,
			"revenue":     point.Revenue,
			"ordersCount": point.OrdersCount,
		})
	}

	return result
}

func mapOrdersByStatus(statuses map[string]int64) gin.H {
	result := gin.H{}
	for key, value := range statuses {
		result[key] = value
	}

	return result
}

func mapManagerTopItems(items []analytics.StatsTopItem) []map[string]any {
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		result = append(result, map[string]any{
			"menuItemId":         item.MenuItemID,
			"name":               item.Name,
			"orderedCount":       item.OrderedCount,
			"revenue":            item.Revenue,
			"percentageOfOrders": item.PercentageOfOrders,
		})
	}

	return result
}

func mapManagerRevenueByCategory(points []analytics.StatsRevenueByCategoryPoint) []map[string]any {
	result := make([]map[string]any, 0, len(points))
	for _, point := range points {
		result = append(result, map[string]any{
			"categoryId": point.CategoryID,
			"name":       point.Name,
			"revenue":    point.Revenue,
			"percentage": point.Percentage,
		})
	}

	return result
}

func mapManagerOrdersByHour(points []analytics.StatsOrdersByHourPoint) []map[string]any {
	result := make([]map[string]any, 0, len(points))
	for _, point := range points {
		result = append(result, map[string]any{
			"hour":        point.Hour,
			"ordersCount": point.OrdersCount,
		})
	}

	return result
}

func mapManagerPeakHours(points []analytics.StatsPeakHourPoint) []map[string]any {
	result := make([]map[string]any, 0, len(points))
	for _, point := range points {
		result = append(result, map[string]any{
			"startHour":   point.StartHour,
			"endHour":     point.EndHour,
			"revenue":     point.Revenue,
			"ordersCount": point.OrdersCount,
		})
	}

	return result
}

func mapManagerPeakDays(points []analytics.StatsPeakDayPoint) []map[string]any {
	result := make([]map[string]any, 0, len(points))
	for _, point := range points {
		result = append(result, map[string]any{
			"date":        point.Date,
			"label":       point.Label,
			"revenue":     point.Revenue,
			"ordersCount": point.OrdersCount,
		})
	}

	return result
}

func mapManagerExtrasRevenue(points []analytics.StatsExtraRevenuePoint) []map[string]any {
	result := make([]map[string]any, 0, len(points))
	for _, point := range points {
		result = append(result, map[string]any{
			"extraId":    point.ExtraID,
			"name":       point.Name,
			"revenue":    point.Revenue,
			"percentage": point.Percentage,
			"quantity":   point.Quantity,
		})
	}

	return result
}

func mapOrgAggregated(agg analytics.OrgAggregatedMetrics) gin.H {
	return gin.H{
		"todayRevenue":           agg.TodayRevenue,
		"todayOrdersCount":       agg.TodayOrdersCount,
		"todayAverageOrderValue": agg.TodayAverageOrder,
		"activeOrdersCount":      agg.ActiveOrdersCount,
		"servedOrdersCount":      agg.ServedOrdersCount,
		"totalStaff":             agg.TotalStaff,
		"activeStaffCount":       agg.ActiveStaffCount,
		"averageRating":          agg.AverageRating,
		"revenueTrend":           mapRevenueTrend(agg.RevenueTrend),
	}
}

func mapByRestaurant(summaries []analytics.RestaurantSummary) []map[string]any {
	result := make([]map[string]any, 0, len(summaries))
	for _, summary := range summaries {
		todayAverageOrderValue := 0.0
		if summary.TodayOrdersCount > 0 {
			todayAverageOrderValue = summary.TodayRevenue / float64(summary.TodayOrdersCount)
		}

		result = append(result, map[string]any{
			"restaurantId":           summary.RestaurantID,
			"name":                   summary.Name,
			"todayRevenue":           summary.TodayRevenue,
			"todayOrdersCount":       summary.TodayOrdersCount,
			"todayAverageOrderValue": todayAverageOrderValue,
			"activeOrdersCount":      summary.ActiveOrdersCount,
			"activeStaffCount":       summary.ActiveStaffCount,
			"averageRating":          summary.AverageRating,
		})
	}

	return result
}

func mapOwnerStatsAggregated(agg analytics.OrgAggregatedMetrics, activeRestaurants int) gin.H {
	return gin.H{
		"totalRevenue":      agg.TodayRevenue,
		"totalOrders":       agg.TodayOrdersCount,
		"averageOrderValue": agg.TodayAverageOrder,
		"activeRestaurants": activeRestaurants,
		"averageRating":     agg.AverageRating,
	}
}

func mapRevenueTrend(trend []analytics.RevenueTrendPoint) []map[string]any {
	result := make([]map[string]any, 0, len(trend))
	for _, point := range trend {
		result = append(result, map[string]any{
			"date":    point.Date,
			"revenue": point.Revenue,
		})
	}

	return result
}

func mapRevenueByDay(trend []analytics.RevenueTrendPoint) []map[string]any {
	result := make([]map[string]any, 0, len(trend))
	for _, point := range trend {
		result = append(result, map[string]any{
			"date":        point.Date,
			"revenue":     point.Revenue,
			"ordersCount": 0,
		})
	}

	return result
}

func mapStatsByRestaurant(summaries []analytics.RestaurantSummary) []map[string]any {
	result := make([]map[string]any, 0, len(summaries))
	for _, summary := range summaries {
		averageOrderValue := 0.0
		if summary.TodayOrdersCount > 0 {
			averageOrderValue = summary.TodayRevenue / float64(summary.TodayOrdersCount)
		}

		result = append(result, map[string]any{
			"restaurantId":      summary.RestaurantID,
			"name":              summary.Name,
			"totalRevenue":      summary.TodayRevenue,
			"totalOrders":       summary.TodayOrdersCount,
			"averageOrderValue": averageOrderValue,
			"activeStaffCount":  summary.ActiveStaffCount,
			"averageRating":     summary.AverageRating,
		})
	}

	return result
}

func mapPerformanceHighlights(summaries []analytics.RestaurantSummary) gin.H {
	if len(summaries) == 0 {
		return gin.H{}
	}

	sorted := append([]analytics.RestaurantSummary(nil), summaries...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].TodayRevenue > sorted[j].TodayRevenue
	})

	highlights := gin.H{
		"topPerformer": gin.H{
			"restaurantId": sorted[0].RestaurantID,
			"name":         sorted[0].Name,
			"revenue":      sorted[0].TodayRevenue,
			"growth":       0,
		},
	}

	if len(sorted) > 1 {
		last := sorted[len(sorted)-1]
		highlights["bottomPerformer"] = gin.H{
			"restaurantId": last.RestaurantID,
			"name":         last.Name,
			"revenue":      last.TodayRevenue,
			"growth":       0,
		}
	}

	return highlights
}

func mapOwnerRestaurantSummary(summary analytics.RestaurantSummary) gin.H {
	averageOrderValue := 0.0
	if summary.TodayOrdersCount > 0 {
		averageOrderValue = summary.TodayRevenue / float64(summary.TodayOrdersCount)
	}

	return gin.H{
		"totalRevenue":      summary.TodayRevenue,
		"totalOrders":       summary.TodayOrdersCount,
		"averageOrderValue": averageOrderValue,
		"peakDay":           "",
		"peakHour":          "",
	}
}

func filterRestaurantSummaries(summaries []analytics.RestaurantSummary, restaurantID string) []analytics.RestaurantSummary {
	if restaurantID == "" {
		return summaries
	}

	filtered := make([]analytics.RestaurantSummary, 0, 1)
	for _, summary := range summaries {
		if summary.RestaurantID == restaurantID {
			filtered = append(filtered, summary)
		}
	}

	return filtered
}

func findRestaurantSummary(summaries []analytics.RestaurantSummary, restaurantID string) (analytics.RestaurantSummary, bool) {
	for _, summary := range summaries {
		if summary.RestaurantID == restaurantID {
			return summary, true
		}
	}

	return analytics.RestaurantSummary{}, false
}

func buildRatingDistribution(summaries []analytics.RestaurantSummary) map[string]int {
	distribution := map[string]int{"1": 0, "2": 0, "3": 0, "4": 0, "5": 0}
	for _, summary := range summaries {
		if summary.AverageRating <= 0 {
			continue
		}

		bucket := int(math.Round(summary.AverageRating))
		if bucket < 1 {
			bucket = 1
		}
		if bucket > 5 {
			bucket = 5
		}
		distribution[strconv.Itoa(bucket)]++
	}

	return distribution
}

func calculateAverageRating(summaries []analytics.RestaurantSummary) float64 {
	total := 0.0
	count := 0
	for _, summary := range summaries {
		if summary.AverageRating <= 0 {
			continue
		}

		total += summary.AverageRating
		count++
	}

	if count == 0 {
		return 0
	}

	return math.Round((total/float64(count))*10) / 10
}

func mapFeedbackRankings(summaries []analytics.RestaurantSummary) []map[string]any {
	if len(summaries) == 0 {
		return []map[string]any{}
	}

	sorted := append([]analytics.RestaurantSummary(nil), summaries...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].AverageRating > sorted[j].AverageRating
	})

	result := make([]map[string]any, 0, len(sorted))
	for index, summary := range sorted {
		trend := "STABLE"
		if len(sorted) > 1 {
			switch index {
			case 0:
				trend = "UP"
			case len(sorted) - 1:
				trend = "DOWN"
			}
		}

		result = append(result, map[string]any{
			"restaurantId": summary.RestaurantID,
			"name":         summary.Name,
			"rating":       summary.AverageRating,
			"trend":        trend,
		})
	}

	return result
}

func mapRecentActivity(entries []analytics.RecentActivityEntry) []map[string]any {
	result := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		activityType, ok := normalizeOwnerRecentActivityType(entry.Type)
		if !ok {
			continue
		}

		result = append(result, map[string]any{
			"activityId":     entry.ActivityID,
			"restaurantId":   entry.RestaurantID,
			"restaurantName": entry.RestaurantName,
			"type":           activityType,
			"description":    entry.Description,
			"occurredAt":     entry.OccurredAt.UTC().Format(time.RFC3339),
		})
	}

	return result
}

func normalizeOwnerRecentActivityType(activityType string) (string, bool) {
	switch strings.TrimSpace(activityType) {
	case "order_created", "order_cancelled":
		return "order_created", true
	case "order_paid", "promotion_redeemed":
		return "order_paid", true
	case "feedback_received", "feedback_submitted":
		return "feedback_received", true
	case "staff_changed", "staff_created", "staff_updated", "staff_deactivated", "staff_reactivated", "staff_deleted":
		return "staff_changed", true
	default:
		return "", false
	}
}

func firstNonEmptyString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}

	return value
}

func firstNonEmptyDate(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}

	return value
}

func deriveReplicaFreshness(now time.Time, replicaAsOf time.Time, hasData bool) (string, time.Time) {
	if now.IsZero() {
		now = time.Now().UTC()
	}

	if replicaAsOf.IsZero() {
		if hasData {
			return freshnessStatusStale, now
		}
		return freshnessStatusUnavailable, now
	}

	asOf := replicaAsOf.UTC()
	if !hasData {
		return freshnessStatusUnavailable, asOf
	}

	if now.UTC().Sub(asOf) > replicaFreshnessMaxAge {
		return freshnessStatusStale, asOf
	}

	return freshnessStatusFresh, asOf
}

func statsResultHasAnyData(result analytics.StatsResult) bool {
	if result.TotalRevenue > 0 ||
		result.OrdersCount > 0 ||
		result.ServedCount > 0 ||
		result.CancelledCount > 0 ||
		result.AverageOrderValue > 0 ||
		result.PeakDay != "" ||
		result.PeakHour != "" {
		return true
	}

	if len(result.RevenueByDay) > 0 ||
		len(result.OrdersByStatus) > 0 ||
		len(result.TopItems) > 0 ||
		len(result.TopRevenueItems) > 0 ||
		len(result.RevenueByCategory) > 0 ||
		len(result.OrdersByHour) > 0 ||
		len(result.PeakHours) > 0 ||
		len(result.PeakDays) > 0 ||
		len(result.ExtrasRevenue) > 0 {
		return true
	}

	return false
}

func populateManagerOverviewDeltas(c *gin.Context, rollupRepo analytics.ManagerRollupRepository, restaurantID string, today string, overview *managerOverviewResponse) {
	if overview == nil {
		return
	}

	if rollupRepo == nil {
		return
	}

	todayDate, err := time.Parse(dateLayout, today)
	if err != nil {
		return
	}

	yesterday := todayDate.AddDate(0, 0, -1).Format(dateLayout)
	rollup, ok, err := rollupRepo.GetDailyRollup(c.Request.Context(), restaurantID, yesterday)
	if err != nil || !ok {
		overview.revenueDelta = analyticsDeltaPayload(overview.todayRevenue, 0)
		overview.ordersDelta = analyticsDeltaPayload(float64(overview.todayOrdersCount), 0)
		overview.averageDelta = analyticsDeltaPayload(overview.todayAverageOrder, 0)
		return
	}

	overview.revenueDelta = analyticsDeltaPayload(overview.todayRevenue, rollup.TotalRevenue)
	overview.ordersDelta = analyticsDeltaPayload(float64(overview.todayOrdersCount), float64(rollup.OrdersCount))
	overview.averageDelta = analyticsDeltaPayload(overview.todayAverageOrder, rollup.AverageOrderValue)
}

func analyticsDeltaPayload(current float64, previous float64) map[string]any {
	value := current - previous
	direction := "flat"
	switch {
	case value > 0:
		direction = "up"
	case value < 0:
		direction = "down"
	}

	var percentage any
	if previous != 0 {
		percentage = (value / previous) * 100
	}

	return map[string]any{
		"value":           value,
		"percentage":      percentage,
		"direction":       direction,
		"comparisonLabel": "vs yesterday",
	}
}
