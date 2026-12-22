.DEFAULT_GOAL := help
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: help build test lint tidy-check hooks vuln snapshot clean

help: ## List the targets
	@grep -E '^[a-z-]+:.*?## ' $(MAKEFILE_LIST) | awk -F':.*?## ' '{printf "  %-12s %s\n", $$1, $$2}'

build: ## Build the binary into bin/
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/aidome-exporter ./cmd/aidome-exporter

test: ## Run the tests with the race detector
	go test -race -covermode=atomic -coverprofile=coverage.out ./...

lint: ## Run golangci-lint
	golangci-lint run

tidy-check: ## Fail if go.mod or go.sum need `go mod tidy`
	go mod tidy -diff

hooks: ## Run every pre-commit hook on all files
	pre-commit run --all-files

vuln: ## Check for known vulnerabilities
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

snapshot: ## Build every release file into dist/ without publishing
	goreleaser release --snapshot --clean --skip=sign,sbom

clean: ## Remove build output
	rm -rf bin dist coverage.out
