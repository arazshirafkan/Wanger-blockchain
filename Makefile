# Needs Go 1.26, and Docker for the devnet targets. "make help" lists the targets.
SHELL := /bin/bash
export GOTOOLCHAIN ?= go1.26.12

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --verify -q HEAD 2>/dev/null || echo unknown)
SDK     := github.com/cosmos/cosmos-sdk/version
LDFLAGS := -s -w -buildid= -X $(SDK).Name=wanger -X $(SDK).AppName=wangerd -X $(SDK).Version=$(VERSION) -X $(SDK).Commit=$(COMMIT)
GOBUILD := CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false
# The last commit before upgrade "v2". Test networks start with it and are upgraded to the current version.
V1_COMMIT := a2a1ea1685199ba50fb789342eebcffcadef9fc9
DEFECT  := github.com/arazshirafkan/Wanger-blockchain/chain/app.rehearsalDefect=yes
E2E     := WANGERD=$(CURDIR)/build/wangerd SIGNER=$(CURDIR)/build/wanger-signer WANGERD_V1=$(CURDIR)/build/wangerd-v1 WANGERD_V2=$(CURDIR)/build/wangerd-v2 \
	WANGERD_V2_DEFECT=$(CURDIR)/build/wangerd-v2-defect go test -tags e2e -count=1 -timeout 15m -v ./tests/e2e
COMPOSE := docker compose -f devnet/docker-compose.yml
TESTNET := docker compose -f deploy/testnet/compose.yml
MONITOR := docker compose --project-directory monitoring -f devnet/docker-compose.yml -f monitoring/docker-compose.yml
MONITORING := prometheus alertmanager grafana blackbox host sizes
# Example: DOCKER_BUILD_FLAGS="--network host --secret id=extra_ca,src=ca.crt"
DOCKER_BUILD_FLAGS ?=
SIM_BLOCKS ?= 40
SIM_GROUPS ?= TestFullAppSimulation TestAppImportExport TestAppStateDeterminism
CRASH_TESTS := ^(TestCrash|TestLossOfPower|TestTheRepair)
FUZZTIME ?= 30s
LOAD ?= TestLoad(Rates|RPC|Faults|Limits)
LOAD_SOAK ?= 1h
RATES := 100,200,400,800,1600
LOADTEST := WANGERD=$(CURDIR)/build/wangerd go test -tags "e2e load" -count=1 -v
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.11.0
GOLANGCI := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0

.PHONY: test-power-loss test-reliability test-integration test-hosts scan-images test-distance test-genesis test-disk help build build-v1 proto proto-check build-rehearsal test test-race test-sim test-fuzz test-e2e test-upgrade test-operations test-ibc test-sdk sdk-tools test-gateway test-web test-load test-soak lint fmt vuln verify docker \
	monitoring-check monitoring-up monitoring-down monitoring-verify devnet-up devnet-down devnet-reset devnet-status devnet-logs devnet-verify docker-rehearsal devnet-upgrade \
	docker-services testnet-up testnet-verify testnet-monitoring-up testnet-drill testnet-restart testnet-down

help: ## Show this list
	@grep -hE '^[a-z0-9-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-15s %s\n", $$1, $$2}'

build: ## Build build/wangerd and build/wanger-signer
	cd chain && $(GOBUILD) -ldflags '$(LDFLAGS)' -o ../build/ ./cmd/wangerd ./cmd/wanger-signer

build-v1: build/wangerd-v1-$(V1_COMMIT)

build/wangerd-v1-$(V1_COMMIT):
	rm -rf build/v1-src && mkdir -p build/v1-src
	git archive $(V1_COMMIT) chain | tar -x -C build/v1-src
	cd build/v1-src/chain && $(GOBUILD) -ldflags '-s -w -buildid= -X $(SDK).Name=wanger -X $(SDK).AppName=wangerd -X $(SDK).Version=v1 -X $(SDK).Commit=$(V1_COMMIT)' \
		-o ../../wangerd-v1 ./cmd/wangerd
	rm -rf build/v1-src
	touch $@

build-rehearsal: build build-v1 ## Build the other versions for the upgrade tests
	cd chain && $(GOBUILD) -tags rehearsal -ldflags '$(LDFLAGS) -X $(SDK).Version=$(VERSION)-rehearsal-v2' \
		-o ../build/wangerd-v2 ./cmd/wangerd
	cd chain && $(GOBUILD) -tags rehearsal -ldflags '$(LDFLAGS) -X $(SDK).Version=$(VERSION)-rehearsal-v2-defect -X $(DEFECT)' \
		-o ../build/wangerd-v2-defect ./cmd/wangerd

test: ## Unit and state machine tests
	cd chain && go test ./...

test-race: ## The same tests with the race detector
	@# The crash tests hold many nodes in one process to save time. Each new node writes the same value into a global variable of the SDK
	@# (x/auth/ante.FeeRecipientModule), which the detector reports. A real process has one node. So they run completely, but without it.
	cd chain && go test -race -timeout 30m -skip '$(CRASH_TESTS)' ./...
	cd chain && set -o pipefail && go test -v -timeout 30m -run '$(CRASH_TESTS)' ./app 2>&1 | ../scripts/count_tests.py 229

test-sim: ## Random operations on all modules: invariants, export/import, determinism
	@# One process for each group: the framework frees no memory before the process ends. A skipped seed is a failure.
	cd chain && set -o pipefail && for group in $(SIM_GROUPS); do go test -v -tags sims -timeout 30m ./app -run "^$$group$$" \
		-NumBlocks=$(SIM_BLOCKS) -BlockSize=50 -Commit=true 2>&1 | ../scripts/count_tests.py $$([ $$group = TestAppStateDeterminism ] && echo 9 || echo 38) || exit 1; done

test-fuzz: ## Arbitrary bytes as transactions and as key files
	cd chain && go test ./app -run '^$$' -fuzz FuzzTransactionBytes -fuzztime $(FUZZTIME) -fuzzminimizetime 5x
	cd chain && go test ./tests/keyfiles -run '^$$' -fuzz FuzzKeyFile -fuzztime $(FUZZTIME) -fuzzminimizetime 5x
	cd chain && go test ./signer -run '^$$' -fuzz FuzzRequests -fuzztime $(FUZZTIME) -fuzzminimizetime 5x

test-e2e: build ## Real processes: use, faults, validator lifecycle (3 to 4 minutes)
	cd chain && $(E2E) -run 'TestUse|TestFaults|TestValidatorLifecycle'

test-distance: build ## Real processes: delay, split network, false peers, wrong clocks (about 3 minutes)
	cd chain && $(E2E) -run 'TestDistance|TestClockDrift'

test-hosts: build ## deploy/hosts on eight containers with systemd and SSH: set up, break, replace, join, upgrade, go back (about 6 minutes)
	docker build $(DOCKER_BUILD_FLAGS) -f deploy/hosts/Dockerfile.test -t wanger/machine:test deploy/hosts
	python3 deploy/hosts/test.py

scan-images: ## Known vulnerabilities and secrets in the images
	scripts/scan_images.sh $(foreach i,wangerd signer gateway faucet web proxy,wanger/$(i):devnet)

test-genesis: build ## The ceremony for a genesis file of several operators, with a signed manifest
	scripts/test_genesis.sh build/wangerd

test-disk: ## A full disk under a validator. Needs "make docker"
	scripts/test_disk_full.sh

test-upgrade: build-rehearsal ## Real processes: a rehearsed, a failed and an abandoned upgrade (about 3 minutes)
	cd chain && $(E2E) -run 'TestUpgrade'

test-operations: build ## Real processes: remote signer, backup, recovery, key rotation (about 3 minutes)
	cd chain && $(E2E) -run 'TestSigner|TestRecovery'

build/tools/relayer: ## A relayer of another project, for the test only
	GOBIN=$(CURDIR)/build/tools go install github.com/cosmos/relayer/v2@v2.6.0

test-ibc: build build/tools/relayer ## Real processes: two networks and a relayer (about 3 minutes)
	cd chain && RELAYER=$(CURDIR)/build/tools/relayer $(E2E) -run 'TestIBC'

test-sdk: build sdk-tools ## The three SDKs against a real network
	cd sdk/go && ../../scripts/with_network.sh go test -count=1 ./...
	cd sdk/typescript && npm run check && ../../scripts/with_network.sh npm test
	cd sdk/python && .venv/bin/ruff check . && .venv/bin/ruff format --check . && .venv/bin/mypy && ../../scripts/with_network.sh .venv/bin/pytest -q

sdk-tools: ## Install the packages of the TypeScript and Python parts
	npm ci --ignore-scripts
	cd sdk/python && python3 -m venv .venv && .venv/bin/pip install -q -r requirements.lock && .venv/bin/pip install -q --no-deps -e .

test-gateway: build ## Gateway and faucet against a real network
	cd gateway && go vet ./... && go test ./internal/... && ../scripts/with_network.sh go test -count=1 .

test-web: build ## Explorer and wallet in a browser against a real network (needs: npm ci, Chromium of Playwright)
	scripts/test_web.sh

test-load: build ## Measure rates, RPC clients, faults and limits on this computer (about 15 minutes)
	cd chain && $(LOADTEST) -timeout 60m -run '$(LOAD)' ./tests/e2e

test-reliability: build ## Clients pay far above the capacity; every transaction needs a true end (about 6 minutes)
	cd sdk/go && RELIABILITY=$(or $(RELIABILITY),$(RATES)) ../../scripts/with_network.sh go test -count=1 -v -timeout 60m -run TestReliability .

test-power-loss: build ## Cut the power of a validator in a virtual machine under load, as root (needs QEMU; about 8 minutes without KVM)
	cd sdk/go && go test -c -o ../../build/reliability.test .
	scripts/with_network.sh sh -c 'RELIABILITY=$(or $(RELIABILITY),20) RELIABILITY_STEP=7m build/reliability.test -test.run TestReliability > build/power-load.log 2>&1 & \
	  scripts/test_power_loss.py $(or $(CUTS),12); result=$$?; kill $$! 2> /dev/null; exit $$result'

test-soak: build ## A steady load for LOAD_SOAK, by default one hour
	cd chain && LOAD_SOAK=$(LOAD_SOAK) $(LOADTEST) -timeout 8h -run TestLoadSoak ./tests/e2e

lint: ## Formatting, go vet and static analysis
	for dir in chain sdk/go gateway; do (cd $$dir && go mod tidy -diff && go run $(GOLANGCI) run ./...) || exit 1; done

proto: ## Generate Go code from chain/proto
	scripts/proto.sh

proto-check: ## Check that the generated code is current
	scripts/proto.sh check

fmt: ## Format the code
	cd chain && go run $(GOLANGCI) fmt ./...

vuln: ## Known vulnerabilities in code that is reachable
	python3 scripts/check_vulnerabilities.py $(GOVULNCHECK)

verify: lint build test test-e2e test-distance test-genesis test-upgrade test-operations test-ibc vuln ## Everything a change must pass

docker: ## Build the node and tools images
	docker build $(DOCKER_BUILD_FLAGS) --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --target node -t wanger/wangerd:devnet .
	docker build $(DOCKER_BUILD_FLAGS) --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --target tools -t wanger/wangerd-tools:devnet .
	docker build $(DOCKER_BUILD_FLAGS) --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --target signer -t wanger/signer:devnet .

docker-services: ## Build the images of gateway, faucet, pages and proxy
	for target in gateway faucet web proxy; do docker build $(DOCKER_BUILD_FLAGS) -f deploy/Dockerfile.services --target $$target -t wanger/$$target:devnet . || exit 1; done

testnet-up: docker docker-services ## Start the rehearsal of a public testnet: validators, sentries, signer, seed, RPC, gateway, pages
	$(TESTNET) up -d --wait
	@echo "Explorer http://127.0.0.1:18081  Wallet http://127.0.0.1:18082  RPC http://127.0.0.1:18080"

testnet-verify: ## Separation, abuse, faults and the way of a user on the running rehearsal
	python3 deploy/testnet/verify.py

testnet-monitoring-up: ## Prometheus, Alertmanager and Grafana for the running rehearsal
	$(TESTNET) -f deploy/testnet/monitoring.yml up -d prometheus alertmanager pager grafana blackbox host sizes proxy-metrics web-metrics
	@echo "Grafana http://127.0.0.1:3000  Prometheus http://127.0.0.1:9095  Alertmanager http://127.0.0.1:9093"

testnet-drill: ## Break the rehearsal and check that the alerts reach the pager and end
	python3 deploy/testnet/drill.py

testnet-restart: ## Cut all containers of the rehearsal at once, start them in the worst order, check that the chain goes on
	python3 deploy/testnet/restart.py

test-integration: docker docker-services docker-rehearsal sdk-tools ## The 24 steps of the whole product on a new rehearsal (about 20 minutes)
	deploy/testnet/integration.sh

testnet-down: ## Stop the rehearsal and delete its state and test keys
	$(TESTNET) -f deploy/testnet/monitoring.yml --profile cli down --volumes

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

docker-rehearsal: ## Build the second version of the node image for the upgrade rehearsal
	docker build $(DOCKER_BUILD_FLAGS) --build-arg VERSION=$(VERSION)-rehearsal-v2 --build-arg COMMIT=$(COMMIT) \
		--build-arg GO_TAGS=rehearsal --target node -t wanger/wangerd:rehearsal-v2 .

devnet-upgrade: docker-rehearsal ## Upgrade the running devnet by vote and check it (about 6 minutes)
	devnet/scripts/upgrade-rehearsal.sh

monitoring-check: ## Validate the monitoring files and test the alert rules
	monitoring/check.sh

monitoring-up: ## Start Prometheus, Alertmanager and Grafana next to the running devnet
	$(MONITOR) up -d --no-deps $(MONITORING)
	@echo "Grafana http://127.0.0.1:3000  Prometheus http://127.0.0.1:9095  Alertmanager http://127.0.0.1:9093"

monitoring-down: ## Stop the monitoring, keep its data
	$(MONITOR) rm --stop --force $(MONITORING)

monitoring-verify: ## Break the running devnet and check that the alerts fire and end (about 3 minutes)
	python3 monitoring/drill.py
