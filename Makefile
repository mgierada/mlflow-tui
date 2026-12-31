-include .env

BIN     := bin/mlflow-tui
PKG     := ./cmd/mlflow-tui
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.DEFAULT_GOAL := help

.PHONY: help build run vuln test cover vet format release-check snapshot

help: ## list targets
	@grep -hE '^[a-z-]+:.*## ' $(firstword $(MAKEFILE_LIST)) | awk -F ':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

build: ## build the binary into bin/
	go build -ldflags "-X main.version=$(VERSION)" -o $(BIN) $(PKG)

run: build ## build and launch the TUI
	$(BIN)

vuln: ## scan dependencies for known vulnerabilities
	govulncheck $(PKG)

test: ## run every test
	go test ./...

cover: ## run tests with a coverage summary
	go test -cover ./...

vet: ## check formatting and vet
	@unformatted=$$(gofmt -l cmd internal); \
	if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	go vet ./...

format: ## format the code
	gofmt -w cmd internal


release-check: ## validate .goreleaser.yaml
	goreleaser check

snapshot: ## build release archives locally into dist/ without publishing
	goreleaser release --snapshot --clean
