package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	redis "github.com/redis/go-redis/v9"
)

const analyticsLiveCounterTTL = 7 * 24 * time.Hour

type RedisManagerLiveCounterWriter struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRedisManagerLiveCounterWriter(client *redis.Client) *RedisManagerLiveCounterWriter {
	return &RedisManagerLiveCounterWriter{
		client: client,
		ttl:    analyticsLiveCounterTTL,
	}
}

func (w *RedisManagerLiveCounterWriter) ApplyOrderCreated(ctx context.Context, record LiveCounterOrderCreatedRecord) error {
	if w == nil || w.client == nil {
		return nil
	}

	prefix := analyticsLiveKeyPrefix(record.RestaurantID, record.ServiceDate)
	return w.execWithTTL(ctx, record.RestaurantID, prefix,
		func(pipe redis.Pipeliner) {
			pipe.IncrByFloat(ctx, prefix+":revenue", record.TotalAmount)
			pipe.IncrBy(ctx, prefix+":orders", 1)
			pipe.IncrBy(ctx, prefix+":active", 1)
		},
	)
}

func (w *RedisManagerLiveCounterWriter) ApplyOrderStatusChanged(ctx context.Context, record LiveCounterOrderStatusChangedRecord) error {
	if w == nil || w.client == nil {
		return nil
	}

	prefix := analyticsLiveKeyPrefix(record.RestaurantID, record.ServiceDate)
	return w.execWithTTL(ctx, record.RestaurantID, prefix,
		func(pipe redis.Pipeliner) {
			if wasActive := isActiveStatus(record.PreviousStatus); wasActive != isActiveStatus(record.NewStatus) {
				delta := int64(-1)
				if isActiveStatus(record.NewStatus) {
					delta = 1
				}
				pipe.IncrBy(ctx, prefix+":active", delta)
			}
			if !isServedStatus(record.PreviousStatus) && isServedStatus(record.NewStatus) {
				pipe.IncrBy(ctx, prefix+":served", 1)
			}
			if !isCancelledStatus(record.PreviousStatus) && isCancelledStatus(record.NewStatus) {
				pipe.IncrBy(ctx, prefix+":cancelled", 1)
			}
		},
	)
}

func (w *RedisManagerLiveCounterWriter) ApplyOrderCancelled(ctx context.Context, record LiveCounterOrderCancelledRecord) error {
	if w == nil || w.client == nil {
		return nil
	}

	prefix := analyticsLiveKeyPrefix(record.RestaurantID, record.ServiceDate)
	return w.execWithTTL(ctx, record.RestaurantID, prefix,
		func(pipe redis.Pipeliner) {
			pipe.IncrBy(ctx, prefix+":active", -1)
			pipe.IncrBy(ctx, prefix+":cancelled", 1)
		},
	)
}

func (w *RedisManagerLiveCounterWriter) ApplyOrderPaid(ctx context.Context, record LiveCounterOrderPaidRecord) error {
	if w == nil || w.client == nil {
		return nil
	}

	prefix := analyticsLiveKeyPrefix(record.RestaurantID, record.ServiceDate)
	return w.execWithTTL(ctx, record.RestaurantID, prefix,
		func(pipe redis.Pipeliner) {
			pipe.IncrBy(ctx, prefix+":paid", 1)
			if isSelfServiceMode(record.ServiceMode) {
				pipe.IncrBy(ctx, prefix+":active", -1)
			}
		},
	)
}

func (w *RedisManagerLiveCounterWriter) execWithTTL(ctx context.Context, restaurantID string, prefix string, mutate func(pipe redis.Pipeliner)) error {
	pipe := w.client.TxPipeline()
	mutate(pipe)

	for _, key := range []string{
		prefix + ":revenue",
		prefix + ":orders",
		prefix + ":active",
		prefix + ":served",
		prefix + ":cancelled",
		prefix + ":paid",
	} {
		pipe.Expire(ctx, key, w.ttl)
	}

	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("update analytics live counters: %w", err)
	}

	return w.publishRefreshSignal(ctx, restaurantID)
}

func (w *RedisManagerLiveCounterWriter) publishRefreshSignal(ctx context.Context, restaurantID string) error {
	channel := analyticsLiveEventsChannel(restaurantID)
	payload, err := json.Marshal(map[string]any{
		"type":      "refresh",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return nil
	}

	return w.client.Publish(ctx, channel, payload).Err()
}

func analyticsLiveKeyPrefix(restaurantID string, serviceDate string) string {
	return "analytics:" + restaurantID + ":" + serviceDate
}

func analyticsLiveEventsChannel(restaurantID string) string {
	return "analytics:live:events:" + restaurantID
}

func isSelfServiceMode(serviceMode string) bool {
	return normalizeRollupStatus(serviceMode) == "SELF_SERVICE"
}
