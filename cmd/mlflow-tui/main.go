// Command mlflow-tui is a read-only terminal UI for browsing MLflow runs.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/mgierada/mlflow-tui/internal/auth"
	"github.com/mgierada/mlflow-tui/internal/config"
	"github.com/mgierada/mlflow-tui/internal/mlflow"
	"github.com/mgierada/mlflow-tui/internal/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "mlflow-tui:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	tokens := auth.NewCognito(auth.CognitoConfig{
		Region:       cfg.Region,
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		Username:     cfg.Username,
		Password:     cfg.Password,
		UseAccess:    cfg.TokenType == "access",
		Endpoint:     cfg.CognitoEndpoint,
	})
	client := mlflow.NewClient(cfg.TrackingURI, tokens)

	_, err = tea.NewProgram(ui.New(cfg, client, tokens)).Run()
	return err
}
