# Needs Go 1.26, and Docker for the devnet targets. "make help" lists the targets.
SHELL := /bin/bash
export GOTOOLCHAIN ?= go1.26.12

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --verify -q HEAD 2>/dev/null || echo unknown)
SDK     := github.com/cosmos/cosmos-sdk/version
LDFLAGS := -s -w -buildid= -X $(SDK).Name=wanger -X $(SDK).AppName=wangerd -X $(SDK).Version=$(VERSION) -X $(SDK).Commit=$(COMMIT)
COMPOSE := docker compose -f devnet/docker-compose.yml
# Example: DOCKER_BUILD_FLAGS="--network host --secret id=extra_ca,src=ca.crt"
DOCKER_BUILD_FLAGS ?=
SIM_BLOCKS ?= 40
FUZZTIME ?= 30s
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.11.0
GOLANGCI := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0

.PHONY: help build test test-race test-sim test-fuzz test-e2e lint fmt vuln verify docker \
	devnet-up devnet-down devnet-reset devnet-status devnet-logs devnet-verify

help: ## Show this list
	@grep -hE '^[a-z0-9-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-15s %s\n", $$1, $$2}'

build: ## Build build/wangerd
	cd chain && CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -ldflags '$(LDFLAGS)' -o ../build/wangerd ./cmd/wangerd

test: ## Unit and state machine tests
	cd chain && go test ./...

test-race: ## The same tests with the race detector
	cd chain && go test -race ./...

test-sim: ## Random operations on all modules: invariants, export/import, determinism
	cd chain && go test -tags sims -timeout 20m ./app -run 'TestFullAppSimulation|TestAppImportExport|TestAppStateDeterminism' \
		-NumBlocks=$(SIM_BLOCKS) -BlockSize=50 -Commit=true

test-fuzz: ## Arbitrary bytes as transactions
	cd chain && go test ./app -run '^$$' -fuzz FuzzTransactionBytes -fuzztime $(FUZZTIME) -fuzzminimizetime 5x

test-e2e: build ## Real processes: use, faults, validator lifecycle (3 to 4 minutes)
	cd chain && WANGERD=$(CURDIR)/build/wangerd go test -tags e2e -count=1 -timeout 10m -v ./tests/e2e

lint: ## Formatting, go vet and static analysis
	cd chain && go mod tidy -diff && go run $(GOLANGCI) run ./...

fmt: ## Format the code
	cd chain && go run $(GOLANGCI) fmt ./...

vuln: ## Known vulnerabilities in code that is reachable
	python3 scripts/check_vulnerabilities.py $(GOVULNCHECK)

verify: lint build test test-e2e vuln ## Everything a change must pass

docker: ## Build the node and tools images
	docker build $(DOCKER_BUILD_FLAGS) --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --target node -t wanger/wangerd:devnet .
	docker build $(DOCKER_BUILD_FLAGS) --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --target tools -t wanger/wangerd-tools:devnet .

devnet-up: docker ## Start four validators in Docker (keeps existing state)
	$(COMPOSE) up -d --wait node0 node1 node2 node3
	@echo "RPC http://127.0.0.1:26657  REST http://127.0.0.1:1317  gRPC 127.0.0.1:9090"

devnet-down: ## Stop the devnet, keep its state
	$(COMPOSE) down

devnet-reset: ## Delete the state and the test keys of the devnet, then start again
	$(COMPOSE) down --volumes
	$(MAKE) devnet-up

devnet-status: ## Containers and heights
	$(COMPOSE) ps
	@for p in 26657 26667 26677 26687; do curl -fsS http://127.0.0.1:$$p/status | tr -d ' \n' | grep -oE '"(moniker|latest_block_height)":"[^"]*"' | paste -sd' '; done

devnet-logs: ## Follow the logs
	$(COMPOSE) logs -f

devnet-verify: ## Transfer, agreement and network split on the running devnet
	devnet/scripts/verify.sh
