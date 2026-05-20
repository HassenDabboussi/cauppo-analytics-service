package router

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/db"
	"github.com/cauppo/analytics-service/internal/handler"
	apihttp "github.com/cauppo/analytics-service/internal/http"
	"github.com/cauppo/analytics-service/internal/integrations/userservice"
	"github.com/cauppo/analytics-service/internal/middleware"
	analyticsws "github.com/cauppo/analytics-service/internal/websocket"
	"github.com/gin-gonic/gin"
	amqp "github.com/rabbitmq/amqp091-go"
	redis "github.com/redis/go-redis/v9"
)

type DatabasePinger interface {
	Ping(context.Context) error
}

type RabbitMQStatusChecker interface {
	IsClosed() bool
}

type AnalyticsConsumerStatusChecker interface {
	BrokerConnected() bool
	ConsumerActive() bool
}

type Dependencies struct {
	Database               DatabasePinger
	RedisClient            *redis.Client
	RabbitMQ               RabbitMQStatusChecker
	TokenVerifier          middleware.TokenVerifier
	ActiveRoleIntrospector middleware.ActiveRoleIntrospector
	ManagerLiveRepo        analytics.ManagerLiveRepository
	OwnerAggregateRepo     analytics.OwnerAggregateRepository
	ManagerRollupRepo      analytics.ManagerRollupRepository
	ManagerStatsRepo       analytics.ManagerStatsRepository
	ManagerMaintainer      analytics.RestaurantAnalyticsMaintainer
	AnalyticsConsumer      AnalyticsConsumerStatusChecker
}

// New constructs the analytics-service HTTP router.
func New(cfg config.Config, version string, overrides ...Dependencies) *gin.Engine {
	deps := resolveDependencies(cfg, overrides...)

	engine := gin.New()
	engine.Use(middleware.RequestLogger("analytics-service"))
	engine.Use(traceMiddleware("X-Trace-ID"))
	engine.Use(gin.CustomRecovery(func(c *gin.Context, recovered any) {
		apihttp.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", fmt.Sprintf("unexpected server error: %v", recovered))
	}))

	engine.GET("/health", handler.Health("analytics-service", version, buildHealthChecks(deps)))
	engine.GET("/ready", handler.Health("analytics-service", version, buildReadinessChecks(deps)))

	protected := engine.Group("/")
	protected.Use(middleware.JWTAuth(deps.TokenVerifier))
	restActiveRoleMiddleware := middleware.ActiveRoleRESTDualModeAuth(deps.ActiveRoleIntrospector)
	if cfg.ProofOnlyRESTActiveRoleEnabled {
		restActiveRoleMiddleware = middleware.ActiveRoleRESTAuth(deps.ActiveRoleIntrospector)
	}

	manager := protected.Group("/v1/manager")
	manager.Use(restActiveRoleMiddleware)
	manager.Use(middleware.RequireRole(middleware.RoleManager))
	manager.GET("/analytics/overview", handler.NewManagerAnalyticsOverview(deps.ManagerLiveRepo, deps.ManagerRollupRepo, deps.ManagerMaintainer))
	manager.GET("/analytics/stats", handler.NewManagerAnalyticsStats(deps.ManagerStatsRepo, deps.ManagerMaintainer))
	engine.GET(
		"/v1/manager/analytics/live",
		middleware.ActiveRoleWebSocketAuth(deps.TokenVerifier, deps.ActiveRoleIntrospector, cfg.ProofOnlyWebSocketActiveRoleEnabled),
		analyticsws.NewManagerLiveHandler(deps.RedisClient, deps.ManagerLiveRepo).Handle,
	)

	owner := protected.Group("/v1/owner")
	owner.Use(restActiveRoleMiddleware)
	owner.Use(middleware.RequireRole(middleware.RoleOwner))
	owner.GET("/analytics/overview", handler.NewOwnerAnalyticsOverview(deps.OwnerAggregateRepo))
	owner.GET("/analytics/stats", handler.NewOwnerAnalyticsStats(deps.OwnerAggregateRepo, deps.ManagerStatsRepo))
	owner.GET("/analytics/by-restaurant", handler.NewOwnerAnalyticsStats(deps.OwnerAggregateRepo, deps.ManagerStatsRepo))
	owner.GET("/restaurants/:restaurantId/analytics", handler.NewOwnerAnalyticsStats(deps.OwnerAggregateRepo, deps.ManagerStatsRepo))
	owner.GET("/analytics/feedback/global", handler.NewOwnerAnalyticsFeedbackGlobal(deps.OwnerAggregateRepo))

	engine.NoRoute(func(c *gin.Context) {
		apihttp.WriteError(c, http.StatusNotFound, "NOT_FOUND", "resource not found")
	})

	engine.NoMethod(func(c *gin.Context) {
		apihttp.WriteError(c, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
	})

	return engine
}

func resolveDependencies(cfg config.Config, overrides ...Dependencies) Dependencies {
	deps := Dependencies{}
	if len(overrides) > 0 {
		deps = overrides[0]
	}

	if deps.Database == nil && strings.TrimSpace(cfg.DatabaseURL) != "" {
		primaryDatabase, err := db.Connect(context.Background(), cfg.DatabaseURL)
		if err != nil {
			log.Printf("analytics-service: connect postgres: %v", err)
		} else {
			deps.Database = primaryDatabase
		}
	}

	if deps.RedisClient == nil && cfg.RedisOptions != nil {
		deps.RedisClient = redis.NewClient(cfg.RedisOptions)
	}

	if deps.RabbitMQ == nil && strings.TrimSpace(cfg.RabbitMQURL) != "" {
		connection, err := amqp.Dial(cfg.RabbitMQURL)
		if err != nil {
			log.Printf("analytics-service: connect rabbitmq: %v", err)
		} else {
			deps.RabbitMQ = connection
		}
	}

	if deps.TokenVerifier == nil && strings.TrimSpace(cfg.ZitadelIssuer) != "" && strings.TrimSpace(cfg.JWTAudience) != "" {
		verifier, err := middleware.NewZitadelVerifier(context.Background(), cfg.ZitadelIssuer, cfg.JWTAudience, cfg.ZitadelJWKSURL)
		if err != nil {
			log.Printf("analytics-service: initialize JWT verifier: %v", err)
		} else {
			deps.TokenVerifier = verifier
		}
	}

	if deps.ActiveRoleIntrospector == nil && strings.TrimSpace(cfg.UserServiceInternalURL) != "" {
		client, err := userservice.NewActiveRoleIntrospectionClient(cfg.UserServiceInternalURL)
		if err != nil {
			log.Printf("analytics-service: initialize active-role introspection client: %v", err)
		} else {
			deps.ActiveRoleIntrospector = client
		}
	}

	return deps
}

func buildHealthChecks(deps Dependencies) map[string]handler.CheckFn {
	return map[string]handler.CheckFn{
		"postgres": func(ctx context.Context) string {
			if deps.Database == nil {
				return "error: dependency unavailable"
			}

			if err := deps.Database.Ping(ctx); err != nil {
				return fmt.Sprintf("error: %s", err.Error())
			}

			return "ok"
		},
		"redis": func(ctx context.Context) string {
			if deps.RedisClient == nil {
				return "error: dependency unavailable"
			}

			if err := deps.RedisClient.Ping(ctx).Err(); err != nil {
				return fmt.Sprintf("error: %s", err.Error())
			}

			return "ok"
		},
		"rabbitmq": func(context.Context) string {
			if deps.RabbitMQ == nil || deps.RabbitMQ.IsClosed() {
				return "error: dependency unavailable"
			}

			return "ok"
		},
	}
}

func buildReadinessChecks(deps Dependencies) map[string]handler.CheckFn {
	checks := buildHealthChecks(deps)
	checks["analytics_consumer"] = func(context.Context) string {
		if deps.AnalyticsConsumer == nil {
			return "error: consumer unavailable"
		}
		if !deps.AnalyticsConsumer.BrokerConnected() {
			return "error: broker disconnected"
		}
		if !deps.AnalyticsConsumer.ConsumerActive() {
			return "error: consumer inactive"
		}

		return "ok"
	}

	return checks
}

func traceMiddleware(headerName string) gin.HandlerFunc {
	traceHeader := strings.TrimSpace(headerName)
	if traceHeader == "" {
		traceHeader = "X-Trace-ID"
	}

	return func(c *gin.Context) {
		traceID := strings.TrimSpace(c.GetHeader(traceHeader))
		if traceID == "" {
			traceID = newTraceID()
		}

		c.Set(apihttp.ContextKeyTraceID, traceID)
		c.Writer.Header().Set(traceHeader, traceID)
		c.Next()
	}
}

func newTraceID() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("trace-%d", time.Now().UTC().UnixNano())
	}

	return hex.EncodeToString(buffer)
}
