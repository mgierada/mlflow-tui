-include .env

BIN     := bin/mlflow-tui
PKG     := ./cmd/mlflow-tui

.DEFAULT_GOAL := help

.PHONY: help build run vuln serve test cover vet format 

help: ## list targets
	@grep -hE '^[a-z-]+:.*## ' $(firstword $(MAKEFILE_LIST)) | awk -F ':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

build: ## build the binary into bin/
	go build -o $(BIN) $(PKG)

run: build ##
	$(BIN) ui $(if $(USER_NAME),--user $(USER_NAME))

vuln: ## scan dependencies for known vulnerabilities
	govulncheck $(PKG)

serve: build ## serve the dashboards over ssh on SSH_ADDR
	$(BIN) serve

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

