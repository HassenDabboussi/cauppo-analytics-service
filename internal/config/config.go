package config

import (
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"

	amqp "github.com/rabbitmq/amqp091-go"
	redis "github.com/redis/go-redis/v9"
)

var allowedCauppoEnvironments = map[string]struct{}{
	"development": {},
	"test":        {},
	"staging":     {},
	"production":  {},
}

// Config holds the runtime configuration required by analytics-service.
type Config struct {
	Port                    string
	DatabaseURL             string
	AnalyticsReadReplicaURL string
	RedisURL                string
	RabbitMQURL             string
	ZitadelIssuer           string
	ZitadelJWKSURL          string
	JWTAudience             string
	RedisOptions            *redis.Options
	OptionalHeaders         amqp.Table
}

// MissingEnvError reports any required environment variables that were not set.
type MissingEnvError struct {
	Missing []string
}

// Error formats the missing environment variable list.
func (err *MissingEnvError) Error() string {
	return fmt.Sprintf("missing required environment variables: %v", err.Missing)
}

// Load reads and validates analytics-service configuration from environment variables.
func Load() (Config, error) {
	var missing []string

	port := requiredEnv(&missing, "PORT")
	databaseURL := requiredEnv(&missing, "DATABASE_URL")
	readReplicaURL := requiredEnv(&missing, "ANALYTICS_READ_REPLICA_URL")
	redisURL := requiredEnv(&missing, "REDIS_URL")
	rabbitMQURL := requiredEnv(&missing, "RABBITMQ_URL")
	zitadelIssuer := firstNonEmpty("ZITADEL_ISSUER", "ZITADEL_ISSUER_URL")
	if zitadelIssuer == "" {
		missing = append(missing, "ZITADEL_ISSUER")
	}
	zitadelJWKSURL := requiredEnv(&missing, "ZITADEL_JWKS_URL")
	jwtAudience := firstNonEmpty("JWT_AUDIENCE", "ZITADEL_AUDIENCE")
	if jwtAudience == "" {
		missing = append(missing, "JWT_AUDIENCE")
	}

	if len(missing) > 0 {
		sort.Strings(missing)
		return Config{}, &MissingEnvError{Missing: missing}
	}

	if _, err := validateCauppoEnv(); err != nil {
		return Config{}, err
	}

	redisOptions, err := redis.ParseURL(redisURL)
	if err != nil {
		return Config{}, fmt.Errorf("parse REDIS_URL: %w", err)
	}

	if _, err := url.ParseRequestURI(databaseURL); err != nil {
		return Config{}, fmt.Errorf("parse DATABASE_URL: %w", err)
	}

	if _, err := url.ParseRequestURI(readReplicaURL); err != nil {
		return Config{}, fmt.Errorf("parse ANALYTICS_READ_REPLICA_URL: %w", err)
	}

	if _, err := url.ParseRequestURI(rabbitMQURL); err != nil {
		return Config{}, fmt.Errorf("parse RABBITMQ_URL: %w", err)
	}

	if _, err := url.ParseRequestURI(zitadelIssuer); err != nil {
		return Config{}, fmt.Errorf("parse ZITADEL_ISSUER: %w", err)
	}

	if _, err := url.ParseRequestURI(zitadelJWKSURL); err != nil {
		return Config{}, fmt.Errorf("parse ZITADEL_JWKS_URL: %w", err)
	}

	return Config{
		Port:                    port,
		DatabaseURL:             databaseURL,
		AnalyticsReadReplicaURL: readReplicaURL,
		RedisURL:                redisURL,
		RabbitMQURL:             rabbitMQURL,
		ZitadelIssuer:           zitadelIssuer,
		ZitadelJWKSURL:          zitadelJWKSURL,
		JWTAudience:             jwtAudience,
		RedisOptions:            redisOptions,
		OptionalHeaders: amqp.Table{
			"service": "analytics-service",
		},
	}, nil
}

func requiredEnv(missing *[]string, name string) string {
	value := os.Getenv(name)
	if value == "" {
		*missing = append(*missing, name)
	}

	return value
}

func firstNonEmpty(names ...string) string {
	for _, name := range names {
		if value := os.Getenv(name); value != "" {
			return value
		}
	}

	return ""
}

func validateCauppoEnv() (string, error) {
	environment := strings.TrimSpace(os.Getenv("CAUPPO_ENV"))
	if environment == "" {
		return "development", nil
	}

	if _, ok := allowedCauppoEnvironments[environment]; !ok {
		return "", fmt.Errorf("invalid CAUPPO_ENV %q: must be one of development, test, staging, production", environment)
	}

	return environment, nil
}
