// Command mlflow-tui is a read-only terminal UI for browsing MLflow runs.
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/debug"

	tea "charm.land/bubbletea/v2"

	"github.com/mgierada/mlflow-tui/internal/auth"
	"github.com/mgierada/mlflow-tui/internal/config"
	"github.com/mgierada/mlflow-tui/internal/mlflow"
	"github.com/mgierada/mlflow-tui/internal/ui"
)

// version is set at release time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("mlflow-tui", resolvedVersion())
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "mlflow-tui:", err)
		os.Exit(1)
	}
}

// resolvedVersion prefers the linker-set version and falls back to the module
// version recorded by `go install`.
func resolvedVersion() string {
	if version != "dev" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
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

	_, err = tea.NewProgram(ui.New(cfg, client, tokens, resolvedVersion())).Run()
	return err
}
