package config

import (
	"fmt"
	"net/url"
	"os"
	"sort"
	"strconv"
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

var allowedTestEnvProvenances = map[string]struct{}{
	"isolated-test": {},
}

// Config holds the runtime configuration required by analytics-service.
type Config struct {
	Environment                         string
	Port                                string
	DatabaseURL                         string
	AnalyticsReadReplicaURL             string
	RedisURL                            string
	RabbitMQURL                         string
	ZitadelIssuer                       string
	ZitadelJWKSURL                      string
	JWTAudience                         string
	UserServiceInternalURL              string
	ProofOnlyRESTActiveRoleEnabled      bool
	ProofOnlyWebSocketActiveRoleEnabled bool
	RedisOptions                        *redis.Options
	OptionalHeaders                     amqp.Table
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
	environment, err := validateCauppoEnv()
	if err != nil {
		return Config{}, err
	}

	if err := validateApprovedTestRuntime(environment); err != nil {
		return Config{}, err
	}

	var missing []string

	port := requiredEnvForMode(&missing, environment, "PORT", "ANALYTICS_SERVICE_PORT")
	databaseURL := requiredEnvForMode(&missing, environment, "DATABASE_URL", "ANALYTICS_SERVICE_DATABASE_URL")
	readReplicaURL := requiredEnvForMode(&missing, environment, "ANALYTICS_READ_REPLICA_URL", "ANALYTICS_SERVICE_ANALYTICS_READ_REPLICA_URL")
	redisURL := requiredEnvForMode(&missing, environment, "REDIS_URL", "ANALYTICS_SERVICE_REDIS_URL")
	rabbitMQURL := requiredEnvForMode(&missing, environment, "RABBITMQ_URL", "ANALYTICS_SERVICE_RABBITMQ_URL")
	userServiceInternalURL := requiredEnvForMode(&missing, environment, "USER_SERVICE_INTERNAL_URL", "ANALYTICS_SERVICE_USER_SERVICE_INTERNAL_URL")
	zitadelIssuer := firstNonEmptyForMode(environment,
		[]string{"ANALYTICS_SERVICE_ZITADEL_ISSUER", "ANALYTICS_SERVICE_ZITADEL_ISSUER_URL"},
		[]string{"ZITADEL_ISSUER", "ZITADEL_ISSUER_URL"},
	)
	if zitadelIssuer == "" {
		missing = append(missing, "ZITADEL_ISSUER")
	}
	zitadelJWKSURL := firstNonEmptyForMode(environment,
		[]string{"ANALYTICS_SERVICE_ZITADEL_JWKS_URL"},
		[]string{"ZITADEL_JWKS_URL"},
	)
	if zitadelJWKSURL == "" {
		missing = append(missing, "ZITADEL_JWKS_URL")
	}
	jwtAudience := firstNonEmptyForMode(environment,
		[]string{"ANALYTICS_SERVICE_JWT_AUDIENCE", "ANALYTICS_SERVICE_ZITADEL_AUDIENCE"},
		[]string{"JWT_AUDIENCE", "ZITADEL_AUDIENCE"},
	)
	if jwtAudience == "" {
		missing = append(missing, "JWT_AUDIENCE")
	}

	if len(missing) > 0 {
		sort.Strings(missing)
		return Config{}, &MissingEnvError{Missing: missing}
	}

	redisOptions, err := redis.ParseURL(redisURL)
	if err != nil {
		return Config{}, fmt.Errorf("parse REDIS_URL: %w", err)
	}

	if _, err := url.ParseRequestURI(databaseURL); err != nil {
		return Config{}, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	if err := validateTestDatabaseURL(environment, "DATABASE_URL", databaseURL); err != nil {
		return Config{}, err
	}

	if _, err := url.ParseRequestURI(readReplicaURL); err != nil {
		return Config{}, fmt.Errorf("parse ANALYTICS_READ_REPLICA_URL: %w", err)
	}
	if err := validateTestDatabaseURL(environment, "ANALYTICS_READ_REPLICA_URL", readReplicaURL); err != nil {
		return Config{}, err
	}

	if _, err := url.ParseRequestURI(rabbitMQURL); err != nil {
		return Config{}, fmt.Errorf("parse RABBITMQ_URL: %w", err)
	}

	if _, err := url.ParseRequestURI(userServiceInternalURL); err != nil {
		return Config{}, fmt.Errorf("parse USER_SERVICE_INTERNAL_URL: %w", err)
	}

	if _, err := url.ParseRequestURI(zitadelIssuer); err != nil {
		return Config{}, fmt.Errorf("parse ZITADEL_ISSUER: %w", err)
	}

	if _, err := url.ParseRequestURI(zitadelJWKSURL); err != nil {
		return Config{}, fmt.Errorf("parse ZITADEL_JWKS_URL: %w", err)
	}

	proofOnlyRESTActiveRoleEnabled, err := optionalBoolEnv(
		"ANALYTICS_SERVICE_PROOF_ONLY_ACTIVE_ROLE_REST_ENABLED",
		"PROOF_ONLY_ACTIVE_ROLE_REST_ENABLED",
	)
	if err != nil {
		return Config{}, err
	}

	proofOnlyWebSocketActiveRoleEnabled, err := optionalBoolEnv(
		"ANALYTICS_SERVICE_PROOF_ONLY_ACTIVE_ROLE_WEBSOCKET_ENABLED",
		"PROOF_ONLY_ACTIVE_ROLE_WEBSOCKET_ENABLED",
	)
	if err != nil {
		return Config{}, err
	}

	return Config{
		Environment:                         environment,
		Port:                                port,
		DatabaseURL:                         databaseURL,
		AnalyticsReadReplicaURL:             readReplicaURL,
		RedisURL:                            redisURL,
		RabbitMQURL:                         rabbitMQURL,
		UserServiceInternalURL:              userServiceInternalURL,
		ZitadelIssuer:                       zitadelIssuer,
		ZitadelJWKSURL:                      zitadelJWKSURL,
		JWTAudience:                         jwtAudience,
		RedisOptions:                        redisOptions,
		ProofOnlyRESTActiveRoleEnabled:      proofOnlyRESTActiveRoleEnabled,
		ProofOnlyWebSocketActiveRoleEnabled: proofOnlyWebSocketActiveRoleEnabled,
		OptionalHeaders: amqp.Table{
			"service": "analytics-service",
		},
	}, nil
}

func firstNonEmpty(names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			return value
		}
	}

	return ""
}

func optionalBoolEnv(names ...string) (bool, error) {
	rawValue := firstNonEmpty(names...)
	if rawValue == "" {
		return false, nil
	}

	value, err := strconv.ParseBool(rawValue)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", names[0], err)
	}

	return value, nil
}

func requiredEnvForMode(missing *[]string, environment string, runtimeName string, testAlias string) string {
	names := []string{runtimeName}
	if environment == "test" && testAlias != "" {
		names = []string{testAlias, runtimeName}
	}

	value := firstNonEmpty(names...)
	if value == "" {
		*missing = append(*missing, runtimeName)
	}

	return value
}

func firstNonEmptyForMode(environment string, testNames []string, runtimeNames []string) string {
	if environment == "test" {
		return firstNonEmpty(testNames...)
	}

	return firstNonEmpty(runtimeNames...)
}

func validateApprovedTestRuntime(environment string) error {
	if environment != "test" {
		return nil
	}

	if strings.TrimSpace(os.Getenv("CAUPPO_TEST_ENV_APPROVED")) != "true" {
		return fmt.Errorf("test runtime requires CAUPPO_TEST_ENV_APPROVED=true")
	}

	provenance := strings.TrimSpace(os.Getenv("CAUPPO_ENV_PROVENANCE"))
	if _, ok := allowedTestEnvProvenances[provenance]; !ok {
		return fmt.Errorf("test runtime requires CAUPPO_ENV_PROVENANCE=isolated-test")
	}

	return nil
}

func validateTestDatabaseURL(environment string, name string, rawURL string) error {
	if environment != "test" {
		return nil
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}

	databaseName := strings.TrimSpace(strings.TrimPrefix(parsed.Path, "/"))
	if databaseName == "" {
		return fmt.Errorf("%s must include a database name when CAUPPO_ENV=test", name)
	}

	if !strings.HasSuffix(databaseName, "_test") {
		return fmt.Errorf("%s must target a _test database when CAUPPO_ENV=test", name)
	}

	return nil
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
