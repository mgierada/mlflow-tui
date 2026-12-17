// Package config loads mlflow-tui settings from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds every setting the app needs.
type Config struct {
	TrackingURI string

	// Cognito credentials used for USER_PASSWORD_AUTH.
	Username     string
	Password     string
	ClientID     string
	ClientSecret string
	UserPoolID   string
	Region       string
	// CognitoEndpoint optionally overrides the Cognito IDP URL (e.g. VPC endpoint).
	CognitoEndpoint string

	// TokenType selects which Cognito token is sent as bearer: "id" or "access".
	TokenType string

	// Metrics are the metric keys shown as table columns.
	Metrics []string
	// ModelPath is the artifact path of the logged model, used to build runs:/ URIs.
	ModelPath string
	// PageSize is the number of runs fetched per request.
	PageSize int
}

const (
	defaultMetrics   = "metrics/mAP50-95B,metrics/mAP50B,metrics/precisionB,metrics/recallB"
	defaultModelPath = "a_model"
	defaultPageSize  = 50
	defaultTokenType = "id"
)

// Load reads .env (if present, without overriding the real environment) and
// builds a Config, failing when any required variable is missing.
func Load() (Config, error) {
	_ = godotenv.Load()

	cfg := Config{
		TrackingURI:     strings.TrimRight(os.Getenv("MLFLOW_TRACKING_URI"), "/"),
		Username:        os.Getenv("MLFLOW_COGNITO_USERNAME"),
		Password:        os.Getenv("MLFLOW_COGNITO_PASSWORD"),
		ClientID:        os.Getenv("MLFLOW_CLIENT_ID"),
		ClientSecret:    os.Getenv("MLFLOW_CLIENT_SECRET"),
		UserPoolID:      os.Getenv("MLFLOW_USER_POOL_ID"),
		Region:          os.Getenv("MLFLOW_AWS_REGION"),
		CognitoEndpoint: os.Getenv("MLFLOW_COGNITO_ENDPOINT"),
		TokenType:       envOr("MLFLOW_TUI_TOKEN_TYPE", defaultTokenType),
		Metrics:         splitList(envOr("MLFLOW_TUI_METRICS", defaultMetrics)),
		ModelPath:       envOr("MLFLOW_TUI_MODEL_PATH", defaultModelPath),
		PageSize:        envInt("MLFLOW_TUI_PAGE_SIZE", defaultPageSize),
	}
	return cfg, cfg.validate()
}

func (c Config) validate() error {
	required := map[string]string{
		"MLFLOW_TRACKING_URI":     c.TrackingURI,
		"MLFLOW_COGNITO_USERNAME": c.Username,
		"MLFLOW_COGNITO_PASSWORD": c.Password,
		"MLFLOW_CLIENT_ID":        c.ClientID,
		"MLFLOW_AWS_REGION":       c.Region,
	}
	var missing []string
	for name, value := range required {
		if value == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing env vars: %s", strings.Join(missing, ", "))
	}
	if c.TokenType != "id" && c.TokenType != "access" {
		return fmt.Errorf("MLFLOW_TUI_TOKEN_TYPE must be 'id' or 'access', got %q", c.TokenType)
	}
	return nil
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func envInt(name string, fallback int) int {
	v, err := strconv.Atoi(os.Getenv(name))
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
