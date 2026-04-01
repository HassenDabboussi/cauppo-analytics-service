package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisManagerLiveRepository reads live counter data from Redis.
type RedisManagerLiveRepository struct {
	client *redis.Client
}

func NewRedisManagerLiveRepository(client *redis.Client) *RedisManagerLiveRepository {
	return &RedisManagerLiveRepository{client: client}
}

func (r *RedisManagerLiveRepository) GetTodayOverview(ctx context.Context, restaurantID, date string) (LiveOverview, bool, error) {
	if r == nil || r.client == nil {
		return LiveOverview{}, false, nil
	}

	prefix := "analytics:" + restaurantID + ":" + date

	pipe := r.client.Pipeline()
	revenueCmd := pipe.Get(ctx, prefix+":revenue")
	ordersCmd := pipe.Get(ctx, prefix+":orders")
	servedCmd := pipe.Get(ctx, prefix+":served")
	cancelledCmd := pipe.Get(ctx, prefix+":cancelled")
	activeCmd := pipe.Get(ctx, prefix+":active")

	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return LiveOverview{}, false, err
	}

	revenueStr, err := revenueCmd.Result()
	if errors.Is(err, redis.Nil) {
		return LiveOverview{}, false, nil
	}
	if err != nil {
		return LiveOverview{}, false, err
	}

	var revenue float64
	if err := json.Unmarshal([]byte(revenueStr), &revenue); err != nil {
		return LiveOverview{}, false, err
	}

	parseCounter := func(cmd *redis.StringCmd) (int64, error) {
		value, err := cmd.Result()
		if errors.Is(err, redis.Nil) {
			return 0, nil
		}
		if err != nil {
			return 0, err
		}

		var parsed int64
		if err := json.Unmarshal([]byte(value), &parsed); err != nil {
			return 0, err
		}

		return parsed, nil
	}

	ordersCount, err := parseCounter(ordersCmd)
	if err != nil {
		return LiveOverview{}, false, err
	}

	servedCount, err := parseCounter(servedCmd)
	if err != nil {
		return LiveOverview{}, false, err
	}

	if _, err := parseCounter(cancelledCmd); err != nil {
		return LiveOverview{}, false, err
	}

	activeCount, err := parseCounter(activeCmd)
	if err != nil {
		return LiveOverview{}, false, err
	}

	overview := LiveOverview{
		RestaurantID:      restaurantID,
		Date:              date,
		TodayRevenue:      revenue,
		TodayOrdersCount:  ordersCount,
		ServedOrdersCount: servedCount,
		ActiveOrdersCount: activeCount,
		CapturedAt:        time.Now().UTC(),
	}

	if overview.TodayOrdersCount > 0 {
		overview.TodayAverageOrder = revenue / float64(overview.TodayOrdersCount)
	}

	return overview, true, nil
}
