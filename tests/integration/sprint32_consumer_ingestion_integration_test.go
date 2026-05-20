//go:build compose
// +build compose

package integration_test

import (
	"context"
	"encoding/json"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	"github.com/cauppo/analytics-service/internal/consumer"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
	redis "github.com/redis/go-redis/v9"
)

func TestSprint32ConsumerProcessesEventsWithoutDoubleCounting(t *testing.T) {
	repoRoot := composeBootstrapRepoRoot(t)
	composeEnvFile := filepath.Join(repoRoot, "envs", ".env.test")
	composeBootstrapAssertApprovedIsolatedTestEnvFile(t, composeEnvFile)

	runner := newComposeBootstrapRunner(repoRoot, composeEnvFile)
	runner.runCompose(t,
		"up",
		"-d",
		"--wait",
		"--wait-timeout",
		"60",
		"postgres",
		"rabbitmq",
		"redis",
		"analytics-service-db-init",
	)

	values := sprint32ReadEnvValues(t, composeEnvFile)
	primaryPool := sprint32OpenPool(t, values["ANALYTICS_SERVICE_DATABASE_URL"])
	defer primaryPool.Close()

	redisClient := sprint32OpenRedisClient(t, values["ANALYTICS_SERVICE_REDIS_URL"])
	defer func() { _ = redisClient.Close() }()

	rabbitConnection := sprint32OpenRabbitMQConnection(t, values["ANALYTICS_SERVICE_RABBITMQ_URL"])
	defer func() { _ = rabbitConnection.Close() }()

	channel, err := rabbitConnection.Channel()
	if err != nil {
		t.Fatalf("open rabbitmq channel: %v", err)
	}
	defer func() { _ = channel.Close() }()

	if err := consumer.DeclareTopology(channel); err != nil {
		t.Fatalf("declare topology: %v", err)
	}
	if _, err := channel.QueuePurge(consumer.AnalyticsQueueName, false); err != nil {
		t.Fatalf("purge analytics queue: %v", err)
	}
	if _, err := channel.QueuePurge(consumer.AnalyticsDeadLetterQueueName, false); err != nil {
		t.Fatalf("purge analytics dlq: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	sprint32TruncateAnalyticsTables(t, ctx, primaryPool)
	sprint32DeleteRedisPattern(t, redisClient, "analytics:rest-sprint32-001:*")

	restaurantContextRepo := analytics.NewPgxRestaurantContextRepository(primaryPool)
	liveWriter := analytics.NewRedisManagerLiveCounterWriter(redisClient)
	processor := analytics.NewTransactionalEventProcessor(primaryPool, analytics.DefaultTransactionalEventHandlers(restaurantContextRepo, liveWriter))
	service := consumer.NewService(rabbitConnection, processor)

	consumerCtx, stopConsumer := context.WithCancel(context.Background())
	defer stopConsumer()

	if err := service.Start(consumerCtx); err != nil {
		t.Fatalf("start consumer service: %v", err)
	}

	publish := func(exchange, routingKey string, body map[string]any) {
		t.Helper()

		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal %s: %v", routingKey, err)
		}

		if err := channel.PublishWithContext(ctx, exchange, routingKey, false, false, amqp.Publishing{
			ContentType:  "application/json",
			Body:         raw,
			DeliveryMode: amqp.Persistent,
		}); err != nil {
			t.Fatalf("publish %s: %v", routingKey, err)
		}
	}

	publish("cauppo.restaurants", "restaurant.created", map[string]any{
		"eventId":      "evt-rest-sprint32-001",
		"eventType":    "restaurant.created",
		"eventVersion": "2.0.0",
		"source":       "user-service",
		"occurredAt":   "2026-05-18T11:30:00Z",
		"traceId":      "trace-rest-001",
		"tenant": map[string]any{
			"organizationId": "org-sprint32-001",
			"restaurantId":   "rest-sprint32-001",
		},
		"actor": map[string]any{"userId": "owner-001", "role": "OWNER"},
		"payload": map[string]any{
			"organizationId": "org-sprint32-001",
			"restaurantId":   "rest-sprint32-001",
			"name":           "Sprint 32 Branch",
			"timezone":       "Africa/Tunis",
			"serviceMode":    "WAITER",
			"isActive":       true,
		},
	})

	orderCreatedEnvelope := map[string]any{
		"eventId":      "evt-order-sprint32-001",
		"eventType":    "order.created",
		"eventVersion": "2.0.0",
		"source":       "order-service",
		"occurredAt":   "2026-05-18T11:35:00Z",
		"traceId":      "trace-order-001",
		"tenant": map[string]any{
			"organizationId": "org-sprint32-001",
			"restaurantId":   "rest-sprint32-001",
		},
		"actor": map[string]any{"userId": "waiter-001", "role": "WAITER"},
		"payload": map[string]any{
			"orderId":        "ord-sprint32-001",
			"organizationId": "org-sprint32-001",
			"restaurantId":   "rest-sprint32-001",
			"restaurantName": "Sprint 32 Branch",
			"tableId":        "table-12",
			"tableNumber":    "12",
			"customerId":     "cust-001",
			"subtotal":       45.0,
			"totalPrice":     50.0,
			"discountAmount": 5.0,
			"promotionId":    nil,
			"promoCode":      nil,
			"itemCount":      1,
			"guestCount":     2,
			"serviceMode":    "WAITER",
			"items": []map[string]any{
				{
					"menuItemId":     "item-001",
					"name":           "Risotto",
					"categoryId":     "cat-001",
					"categoryName":   "Main",
					"quantity":       1,
					"unitPrice":      45.0,
					"extrasPrice":    5.0,
					"discountAmount": 5.0,
					"lineTotal":      50.0,
					"extras": []map[string]any{
						{
							"extraId":   "extra-001",
							"name":      "Extra Cheese",
							"price":     5.0,
							"quantity":  1,
							"lineTotal": 5.0,
						},
					},
				},
			},
		},
	}
	publish("cauppo.orders", "order.created", orderCreatedEnvelope)
	publish("cauppo.orders", "order.created", orderCreatedEnvelope)

	publish("cauppo.orders", "order.cancelled", map[string]any{
		"eventId":      "evt-order-cancelled-sprint32-001",
		"eventType":    "order.cancelled",
		"eventVersion": "2.0.0",
		"source":       "order-service",
		"occurredAt":   "2026-05-18T11:40:00Z",
		"traceId":      "trace-order-cancelled-001",
		"tenant": map[string]any{
			"organizationId": "org-sprint32-001",
			"restaurantId":   "rest-sprint32-001",
		},
		"actor": map[string]any{"userId": "waiter-001", "role": "WAITER"},
		"payload": map[string]any{
			"orderId":        "ord-sprint32-001",
			"organizationId": "org-sprint32-001",
			"restaurantId":   "rest-sprint32-001",
			"restaurantName": "Sprint 32 Branch",
			"tableNumber":    "12",
			"customerId":     "cust-001",
			"serviceMode":    "WAITER",
			"totalPrice":     50.0,
			"itemCount":      1,
			"cancelReason":   "Customer changed mind",
			"cancelledAt":    "2026-05-18T11:40:00Z",
		},
	})

	publish("cauppo.feedback", "feedback.submitted", map[string]any{
		"eventId":      "evt-feedback-sprint32-001",
		"eventType":    "feedback.submitted",
		"eventVersion": "2.0.0",
		"source":       "feedback-service",
		"occurredAt":   "2026-05-18T11:50:00Z",
		"traceId":      "trace-feedback-001",
		"tenant": map[string]any{
			"organizationId": "org-sprint32-001",
			"restaurantId":   "rest-sprint32-001",
		},
		"actor": map[string]any{"userId": "cust-001", "role": "CUSTOMER"},
		"payload": map[string]any{
			"feedbackId":     "fb-sprint32-001",
			"organizationId": "org-sprint32-001",
			"restaurantId":   "rest-sprint32-001",
			"customerId":     "cust-001",
			"orderId":        "ord-sprint32-001",
			"rating":         5,
			"commentPresent": true,
			"submittedAt":    "2026-05-18T11:50:00Z",
		},
	})

	if err := channel.PublishWithContext(ctx, "cauppo.orders", "order.created", false, false, amqp.Publishing{
		ContentType:  "application/json",
		Body:         []byte(`{"eventType":"order.created","payload":`),
		DeliveryMode: amqp.Persistent,
	}); err != nil {
		t.Fatalf("publish poison message: %v", err)
	}

	sprint32WaitForCondition(t, 10*time.Second, 200*time.Millisecond, func() bool {
		return sprint32QueryInt(t, primaryPool, `SELECT COUNT(*) FROM analytics_order_facts WHERE order_id = 'ord-sprint32-001'`) == 1 &&
			sprint32QueryInt(t, primaryPool, `SELECT COUNT(*) FROM analytics_events_processed WHERE event_id = 'evt-order-sprint32-001'`) == 1 &&
			sprint32QueryInt(t, primaryPool, `SELECT COALESCE((SELECT feedback_count FROM analytics_feedback_daily_rollup WHERE restaurant_id = 'rest-sprint32-001' AND date = '2026-05-18'), 0)`) == 1
	})

	if got := sprint32QueryInt(t, primaryPool, `SELECT COUNT(*) FROM analytics_order_item_facts WHERE order_id = 'ord-sprint32-001'`); got != 1 {
		t.Fatalf("order item facts = %d, want %d", got, 1)
	}

	overview, ok, err := analytics.NewRedisManagerLiveRepository(redisClient).GetTodayOverview(ctx, "rest-sprint32-001", "2026-05-18")
	if err != nil {
		t.Fatalf("read live overview: %v", err)
	}
	if !ok {
		t.Fatal("expected redis live overview to exist after consumed events")
	}
	if overview.TodayRevenue != 50.0 {
		t.Fatalf("today revenue = %.2f, want %.2f", overview.TodayRevenue, 50.0)
	}
	if overview.TodayOrdersCount != 1 {
		t.Fatalf("today orders = %d, want %d", overview.TodayOrdersCount, 1)
	}
	if overview.ActiveOrdersCount != 0 {
		t.Fatalf("active orders = %d, want %d", overview.ActiveOrdersCount, 0)
	}

	sprint32WaitForCondition(t, 10*time.Second, 200*time.Millisecond, func() bool {
		state, err := channel.QueueInspect(consumer.AnalyticsDeadLetterQueueName)
		if err != nil {
			return false
		}
		return state.Messages >= 1
	})

	if !service.ConsumerActive() {
		t.Fatal("consumer service should remain active after poison message")
	}
}

func sprint32OpenRedisClient(t *testing.T, rawURL string) *redis.Client {
	t.Helper()

	normalized, err := sprint32NormalizeRedisURL(rawURL)
	if err != nil {
		t.Fatalf("normalize redis url: %v", err)
	}

	options, err := redis.ParseURL(normalized)
	if err != nil {
		t.Fatalf("parse redis url: %v", err)
	}

	client := redis.NewClient(options)
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("ping redis: %v", err)
	}

	return client
}

func sprint32OpenRabbitMQConnection(t *testing.T, rawURL string) *amqp.Connection {
	t.Helper()

	normalized, err := sprint32NormalizeServiceURLHost(rawURL, "5672")
	if err != nil {
		t.Fatalf("normalize rabbitmq url: %v", err)
	}

	connection, err := amqp.Dial(normalized)
	if err != nil {
		t.Fatalf("dial rabbitmq: %v", err)
	}

	return connection
}

func sprint32NormalizeRedisURL(rawURL string) (string, error) {
	return sprint32NormalizeServiceURLHost(rawURL, "6379")
}

func sprint32NormalizeServiceURLHost(rawURL string, defaultPort string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	host := parsed.Hostname()
	port := parsed.Port()
	if host == "" || host == "postgres" || host == "redis" || host == "rabbitmq" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = defaultPort
	}
	parsed.Host = host + ":" + port

	return parsed.String(), nil
}

func sprint32DeleteRedisPattern(t *testing.T, client *redis.Client, pattern string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var cursor uint64
	for {
		keys, nextCursor, err := client.Scan(ctx, cursor, pattern, 50).Result()
		if err != nil {
			t.Fatalf("scan redis keys: %v", err)
		}
		if len(keys) > 0 {
			if err := client.Del(ctx, keys...).Err(); err != nil {
				t.Fatalf("delete redis keys: %v", err)
			}
		}
		cursor = nextCursor
		if cursor == 0 {
			return
		}
	}
}

func sprint32WaitForCondition(t *testing.T, timeout time.Duration, pollInterval time.Duration, check func() bool) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(pollInterval)
	}

	t.Fatal("condition was not satisfied before timeout")
}

func sprint32QueryInt(t *testing.T, pool *pgxpool.Pool, query string) int {
	t.Helper()

	var value int
	if err := pool.QueryRow(context.Background(), query).Scan(&value); err != nil {
		t.Fatalf("query int %q: %v", query, err)
	}

	return value
}
