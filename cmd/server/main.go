package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	analytics "github.com/cauppo/analytics-service/internal/analytics"
	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/consumer"
	"github.com/cauppo/analytics-service/internal/db"
	"github.com/cauppo/analytics-service/internal/integrations/userservice"
	"github.com/cauppo/analytics-service/internal/middleware"
	"github.com/cauppo/analytics-service/internal/router"
	amqp "github.com/rabbitmq/amqp091-go"
	redis "github.com/redis/go-redis/v9"
)

const serviceVersion = "0.1.0"

func main() {
	cfg, err := config.Load()
	if err != nil {
		var missingEnvErr *config.MissingEnvError
		if errors.As(err, &missingEnvErr) {
			fmt.Fprintln(os.Stderr, "missing required environment variables:")
			for _, name := range missingEnvErr.Missing {
				fmt.Fprintln(os.Stderr, "-", name)
			}
			os.Exit(1)
		}

		fmt.Fprintf(os.Stderr, "loading config: %v\n", err)
		os.Exit(1)
	}

	tokenVerifier, err := middleware.NewZitadelVerifier(context.Background(), cfg.ZitadelIssuer, cfg.JWTAudience, cfg.ZitadelJWKSURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "initializing JWT verifier: %v\n", err)
		os.Exit(1)
	}

	databasePools, err := db.ConnectAll(context.Background(), cfg.DatabaseURL, cfg.AnalyticsReadReplicaURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connecting database pools: %v\n", err)
		os.Exit(1)
	}

	startupCtx, startupCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer startupCancel()

	if err := databasePools.Primary.Ping(startupCtx); err != nil {
		fmt.Fprintf(os.Stderr, "pinging primary database: %v\n", err)
		os.Exit(1)
	}

	if err := databasePools.ReadReplica.Ping(startupCtx); err != nil {
		fmt.Fprintf(os.Stderr, "pinging analytics read replica: %v\n", err)
		os.Exit(1)
	}

	redisClient := redis.NewClient(cfg.RedisOptions)
	readPool := databasePools.ReadReplica
	if readPool == nil {
		readPool = databasePools.Primary
	}

	managerLiveRepo := analytics.NewRedisManagerLiveRepositoryWithQueryStore(redisClient, databasePools.Primary)
	managerLiveWriter := analytics.NewRedisManagerLiveCounterWriter(redisClient)
	managerRollupRepo := analytics.NewPgxManagerRollupRepository(readPool)
	managerStatsRepo := analytics.NewPgxManagerStatsRepository(readPool)
	ownerAggregateRepo := analytics.NewPgxOwnerAggregateRepository(readPool)
	restaurantContextRepo := analytics.NewPgxRestaurantContextRepository(databasePools.Primary)
	var managerMaintainer analytics.RestaurantAnalyticsMaintainer

	if (cfg.Environment == "development" || cfg.Environment == "test") &&
		cfg.UserServiceInternalURL != "" &&
		cfg.AnalyticsReadReplicaURL != "" {
		projectionRepairClient, repairErr := userservice.NewProjectionRepairClient(cfg.UserServiceInternalURL)
		if repairErr != nil {
			log.Printf("analytics-service: initialize projection repair client: %v", repairErr)
		} else {
			managerMaintainer = analytics.NewMaintenanceService(databasePools.Primary, databasePools.ReadReplica, projectionRepairClient)
		}
	}

	rabbitConnection, err := amqp.Dial(cfg.RabbitMQURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connecting RabbitMQ: %v\n", err)
		os.Exit(1)
	}

	analyticsProcessor := analytics.NewTransactionalEventProcessor(
		databasePools.Primary,
		analytics.DefaultTransactionalEventHandlers(restaurantContextRepo, managerLiveWriter),
	)
	consumerService := consumer.NewService(rabbitConnection, analyticsProcessor)
	consumerCtx, cancelConsumer := context.WithCancel(context.Background())
	defer cancelConsumer()
	if err := consumerService.Start(consumerCtx); err != nil {
		fmt.Fprintf(os.Stderr, "starting analytics consumer: %v\n", err)
		os.Exit(1)
	}

	deps := router.Dependencies{
		Database:           databasePools.Primary,
		RedisClient:        redisClient,
		RabbitMQ:           rabbitConnection,
		TokenVerifier:      tokenVerifier,
		ManagerLiveRepo:    managerLiveRepo,
		OwnerAggregateRepo: ownerAggregateRepo,
		ManagerRollupRepo:  managerRollupRepo,
		ManagerStatsRepo:   managerStatsRepo,
		ManagerMaintainer:  managerMaintainer,
		AnalyticsConsumer:  consumerService,
	}

	cfg.ProofOnlyRESTActiveRoleEnabled = true

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router.New(cfg, serviceVersion, deps),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		if serveErr := server.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			log.Fatalf("starting HTTP server: %v", serveErr)
		}
	}()

	shutdownSignal := make(chan os.Signal, 1)
	signal.Notify(shutdownSignal, syscall.SIGINT, syscall.SIGTERM)
	<-shutdownSignal

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	defer databasePools.Close()
	cancelConsumer()

	if shutdownErr := server.Shutdown(ctx); shutdownErr != nil {
		log.Printf("shutting down HTTP server: %v", shutdownErr)
	}

	if closeErr := redisClient.Close(); closeErr != nil {
		log.Printf("closing Redis client: %v", closeErr)
	}

	if closeErr := rabbitConnection.Close(); closeErr != nil {
		log.Printf("closing RabbitMQ connection: %v", closeErr)
	}
}
