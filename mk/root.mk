.PHONY: bootstrap bootstrap-tools \
		bootstrap-go bootstrap-ts bootstrap-py \
		build test lint fmt clean protos proto-generate proto-generated-check agent-doc-check open-source-check release-check release-build verification-plan-contract post-merge-workflow-contract release-verification-contract verify-changed verify-changed-plan verify-fast-all verify-full verify-release controld-postgres-test axern-cli-build axern-cli-install axern-cli-check-architecture gatewayd-check-architecture imagemgr-check-architecture axern-cli-e2e axern-cli-image-ref-e2e bpfnetctl-build \
		hermetic-dns-contract-check cli-e2e-environment-contract native-runtime-build native-runtime-check native-runtime-verify \
		grafana-assets-check \
		build-go test-go go-check-architecture go-check-module-graph lint-go fmt-go sdk-go-test \
		build-ts test-ts lint-ts pack-ts sdk-typescript-verify docs-dev docs-build docs-check docs-verify docs-layout-check docs-assets docs-social-card \
		build-py test-py lint-py sdk-python-verify sdk-go-verify sdk-artifacts sdk-artifact-verify sdk-release-verify sdk-contract-verify \
		imagemgr-build imagemgr-test imagemgr-check-architecture

bootstrap: bootstrap-tools bootstrap-go bootstrap-ts bootstrap-py ## Initialize local development dependencies

bootstrap-tools: ## Verify required local toolchains are available
	@command -v $(GO) >/dev/null 2>&1 || (echo "missing Go toolchain: $(GO)" && exit 1)
	@command -v node >/dev/null 2>&1 || (echo "missing Node.js runtime: node" && exit 1)
	@command -v $(PNPM) >/dev/null 2>&1 || (echo "missing pnpm: $(PNPM)" && exit 1)
	@command -v $(UV) >/dev/null 2>&1 || (echo "missing uv: $(UV)" && exit 1)
	@$(GO) version
	@node --version
	@$(PNPM) --version
	@$(UV) --version

bootstrap-go: ## Download Go module dependencies
	$(GO) -C apps/cli mod download
	$(GO) -C control/controld mod download
	$(GO) -C gateway/gatewayd mod download
	$(GO) -C runtime/imagemgr mod download
	$(GO) -C runtime/egressd mod download
	$(GO) -C sdk/go mod download
	$(GO) -C runtime/axnoded mod download

bootstrap-ts: ## Install TypeScript workspace dependencies
	$(PNPM) install --frozen-lockfile

bootstrap-py: ## Sync Python workspace dependencies
	$(UV) sync --frozen --all-packages

build: build-go build-ts build-py ## Build all root language workspaces

test: test-go test-ts test-py ## Run all root workspace tests

lint: lint-go lint-ts lint-py ## Run non-mutating root workspace checks

verify-changed: ## Run host-safe checks selected from changes against VERIFY_BASE (default: origin/main)
	bash $(ROOTDIR)/scripts/verification/plan.sh --base "$${VERIFY_BASE:-origin/main}"

verify-changed-plan: ## Print change-selected fast and heavyweight verification scopes
	bash $(ROOTDIR)/scripts/verification/plan.sh --base "$${VERIFY_BASE:-origin/main}" --plan

verify-fast-all: ## Run the complete host-safe source gate without Compose, kind, or privileged Linux
	$(MAKE) agent-doc-check
	$(MAKE) -C sdk/proto lint
	$(MAKE) proto-generated-check
	$(MAKE) go-check-architecture
	$(MAKE) lint
	$(MAKE) test
	$(MAKE) -C runtime/axnoded test-host
	$(MAKE) -C runtime/axnoded vet
	$(MAKE) egressd-verify
	$(MAKE) -C network/bpfnet test

verify-full: ## Run the serial full repository gate for broad changes or post-merge validation
	bash $(ROOTDIR)/scripts/verify-all.sh $(ARGS)

verify-release: ## Verify release artifacts, source audit, full regression, SDKs and docs; qualification remains separate
	bash $(ROOTDIR)/scripts/verify-release.sh $(ARGS)

fmt: fmt-go ## Format root Go workspaces

protos: proto-generate ## Regenerate shared protobuf code and runtime-internal protobufs

proto-generate: ## Regenerate committed Go, Python, and runtime-internal protobuf outputs
	bash $(ROOTDIR)/scripts/proto-generate.sh

proto-generated-check: ## Verify committed protobuf outputs match source contracts
	bash $(ROOTDIR)/scripts/verification/proto-generated-check-test.sh
	bash $(ROOTDIR)/scripts/proto-generated-check.sh

clean: ## Remove root build artifacts
	rm -rf bin dist apps/docs/dist sdk/typescript/dist sdk/python/dist

agent-doc-check: ## Verify Markdown formatting, links, and module contract indexing
	bash $(ROOTDIR)/scripts/agent-doc-check.sh

open-source-check: ## Audit the public source tree, credentials, metadata, and dependency licenses
	bash $(ROOTDIR)/scripts/open-source-check.sh

.PHONY: security-check
security-check: ## Audit all locked Go, npm and Python dependencies; unavailable scans fail
	python3 -m unittest discover -s $(ROOTDIR)/scripts -p test_security_check.py
	GO="$(GO)" PNPM="$(PNPM)" UV="$(UV)" python3 $(ROOTDIR)/scripts/security-check.py $(ARGS)

release-check: ## Verify release versions and package contracts
	@for dependency in postgres registry; do \
		python3 $(ROOTDIR)/deploy/images/$$dependency/build.py --check && \
		python3 -m unittest discover -s $(ROOTDIR)/deploy/images/$$dependency -p 'test_*.py' || exit 1; \
	done
	python3 -m unittest discover -s $(ROOTDIR)/scripts -p test_security_check.py
	$(MAKE) verification-plan-contract
	$(MAKE) native-runtime-check
	bash $(ROOTDIR)/scripts/release/version-check.sh
	bash $(ROOTDIR)/scripts/release/helm-platform-contract-check.sh
	bash $(ROOTDIR)/scripts/release/homebrew-formula-check.sh
	bash $(ROOTDIR)/scripts/dev-env/docker-build-cache-test.sh
	bash $(ROOTDIR)/scripts/dev-env/verify-steps-test.sh
	$(MAKE) cli-e2e-environment-contract
	python3 $(ROOTDIR)/scripts/verification/network-policy-readiness-test.py
	bash $(ROOTDIR)/scripts/verification/architecture-source-test.sh
	bash $(ROOTDIR)/scripts/release/image-build-contract-check.sh
	bash $(ROOTDIR)/scripts/release/build-local-image-lock-test.sh
	bash $(ROOTDIR)/scripts/release/check-public-images-test.sh
	bash $(ROOTDIR)/scripts/proxy-env-contract-check.sh
	bash $(ROOTDIR)/scripts/dev-env/hermetic-dns-contract-check.sh
	bash $(ROOTDIR)/scripts/release/publication-contract-check.sh
	bash $(ROOTDIR)/scripts/release/sdk-data-plane-contract-check.sh
	$(MAKE) helm-lint

verification-plan-contract: ## Verify change classification and heavyweight-gate routing
	bash $(ROOTDIR)/scripts/verification/plan-test.sh
	$(MAKE) post-merge-workflow-contract
	$(MAKE) release-verification-contract

post-merge-workflow-contract: ## Verify unattended post-merge regression workflow invariants
	bash $(ROOTDIR)/scripts/verification/post-merge-workflow-contract-test.sh

release-verification-contract: ## Verify complete, ordered and fail-fast local release orchestration
	bash $(ROOTDIR)/scripts/verification/verify-release-test.sh

hermetic-dns-contract-check: ## Verify local verification uses only the repository DNS fixture
	bash $(ROOTDIR)/scripts/dev-env/hermetic-dns-contract-check.sh

cli-e2e-environment-contract: ## Verify the CLI E2E node can route to host control-plane services
	bash $(ROOTDIR)/scripts/cli-e2e/environment-contract-test.sh

release-build: release-check ## Build CLI archives and the Helm package
	bash $(ROOTDIR)/scripts/release/build-cli.sh
	bash $(ROOTDIR)/scripts/release/package-helm.sh
	bash $(ROOTDIR)/scripts/release/build-sbom.sh
	bash $(ROOTDIR)/scripts/release/finalize-artifacts.sh

native-runtime-build: ## Build a candidate Linux payload; requires clean source and GVISOR_ARCHIVE
	@test -n "$(GVISOR_ARCHIVE)" || (echo "set GVISOR_ARCHIVE to the pinned gvisor.tar.bz2" >&2; exit 1)
	python3 $(ROOTDIR)/scripts/release/native_runtime.py build --gvisor-archive "$(GVISOR_ARCHIVE)"

native-runtime-check: ## Test native payload integrity and packaging boundaries without running services
	python3 $(ROOTDIR)/scripts/release/native_runtime_test.py
	python3 $(ROOTDIR)/scripts/release/native_delivery_notices_test.py
	python3 $(ROOTDIR)/scripts/release/qualification_receipt_test.py
	python3 $(ROOTDIR)/deploy/standalone/native_install_test.py
	python3 $(ROOTDIR)/deploy/standalone/qualify_native_test.py
	python3 $(ROOTDIR)/deploy/standalone/qualify_network_test.py
	python3 $(ROOTDIR)/deploy/standalone/measure_native_test.py

native-runtime-verify: ## Verify RUNTIME_ARCHIVE against the trusted RUNTIME_SHA256 without extracting
	@test -n "$(RUNTIME_ARCHIVE)" -a -n "$(RUNTIME_SHA256)" || (echo "set RUNTIME_ARCHIVE and RUNTIME_SHA256" >&2; exit 1)
	python3 $(ROOTDIR)/scripts/release/native_runtime.py verify "$(RUNTIME_ARCHIVE)" --sha256 "$(RUNTIME_SHA256)"

build-go: ## Build the root Go binaries
	mkdir -p bin
	$(GO) build -o bin/axern ./apps/cli
	$(GO) -C control/controld build -o ../../bin/controld ./cmd/controld
	$(GO) -C control/controld build -o ../../bin/controld-migrate ./cmd/migrate
	$(GO) -C control/controld build -o ../../bin/controld-access-bootstrap ./cmd/access-bootstrap
	$(GO) -C control/controld build -o ../../bin/controld-maintenance ./cmd/maintenance
	$(GO) -C gateway/gatewayd build -o ../../bin/gatewayd ./
	$(GO) -C runtime/imagemgr build -o ../../bin/imagemgr ./cmd/imagemgr
	$(GO) -C runtime/egressd build -o ../../bin/egressd ./cmd/egressd
	$(GO) -C runtime/tunneld build -o ../../bin/tunneld ./cmd/tunneld
	$(GO) -C runtime/tunneld build -o ../../bin/node-tunneld ./cmd/node-tunneld
	$(GO) -C runtime/tunneld build -o ../../bin/tunnel-agent ./cmd/tunnel-agent

axern-cli-build: ## Build the product CLI binary
	mkdir -p bin
	$(GO) build -o bin/axern ./apps/cli

bpfnetctl-build: ## Build the bpfnet diagnostic CLI
	mkdir -p bin
	$(GO) -C network/bpfnet build -o ../../bin/bpfnetctl ./cmd/bpfnetctl

axern-cli-install: ## Build and install the product CLI into the active Go bin directory
	bash $(ROOTDIR)/scripts/install-axern-cli.sh

go-check-architecture: go-check-module-graph axern-cli-check-architecture controld-check-architecture gatewayd-check-architecture imagemgr-check-architecture axnoded-check-architecture ## Verify Go component package boundaries

go-check-module-graph: ## Verify acyclic production imports between Go workspace modules
	python3 $(ROOTDIR)/scripts/verification/go-module-graph.py "$(GO)"

axern-cli-check-architecture: ## Verify product CLI package boundary constraints
	bash $(ROOTDIR)/scripts/cli-architecture-check.sh

gatewayd-check-architecture: ## Verify gatewayd package boundary constraints
	bash $(ROOTDIR)/scripts/gatewayd-architecture-check.sh

imagemgr-check-architecture: ## Verify imagemgr package boundary constraints
	bash $(ROOTDIR)/scripts/imagemgr-architecture-check.sh

axern-cli-e2e: build-go ## Run the product CLI end-to-end verification
	bash $(ROOTDIR)/scripts/cli-e2e/axern-cli-e2e.sh

axern-cli-image-ref-e2e: build-go ## Run the product CLI external image-ref smoke verification
	bash $(ROOTDIR)/scripts/cli-e2e/axern-cli-image-ref-e2e.sh

grafana-assets-check: ## Verify provisioned Grafana dashboards, mount paths, and metric queries
	bash $(ROOTDIR)/scripts/grafana-assets-check.sh

test-go: sdk-go-test ## Run root Go tests
	$(GO) test -tags=axern_contract ./apps/cli/... github.com/cofy-x/axern/lib/go/... ./internal/proto/...
	$(GO) -C control/controld test ./...
	$(GO) -C gateway/gatewayd test ./...
	$(MAKE) imagemgr-test
	$(GO) -C runtime/egressd test ./...
	$(GO) -C runtime/tunneld test ./...

ROOT_GO_FORMAT_DIRS := apps/cli control/controld gateway/gatewayd internal/proto lib/go runtime/egressd runtime/imagemgr runtime/tunneld sdk/go

fmt-go: ## Format root Go files
	find $(ROOT_GO_FORMAT_DIRS) -name '*.go' -print | xargs gofmt -w

imagemgr-build: ## Build the imagemgr daemon
	mkdir -p bin
	$(GO) -C runtime/imagemgr build -o ../../bin/imagemgr ./cmd/imagemgr

imagemgr-test: ## Check the standalone Linux dependency lock and run imagemgr tests
	GOWORK=off GOOS=linux CGO_ENABLED=0 $(GO) -C runtime/imagemgr list -mod=readonly -deps ./cmd/imagemgr >/dev/null
	$(GO) -C runtime/imagemgr test ./...

lint-go: ## Ensure root Go files are formatted
	test -z "$$(find $(ROOT_GO_FORMAT_DIRS) -name '*.go' -print | xargs gofmt -l)" || (echo "gofmt reported unformatted files" && exit 1)

# Tagged SDK tests read shared fixtures outside the module, beyond the Go test cache.
sdk-go-test: ## Test the standalone Go SDK module with its own dependency lock
	GOWORK=off $(GO) -C sdk/go test -count=1 -mod=readonly -tags=axern_contract ./...

sdk-go-verify: sdk-go-test ## Run standalone Go SDK tests, race smoke, vet, and formatting checks
	GOWORK=off $(GO) -C sdk/go test -count=1 -mod=readonly -race -tags=axern_contract .
	GOWORK=off $(GO) -C sdk/go vet -mod=readonly ./...
	test -z "$$(find sdk/go -name '*.go' -print | xargs gofmt -l)" || (echo "gofmt reported unformatted Go SDK files" && exit 1)

build-ts: ## Build the TypeScript SDK and documentation workspaces
	$(PNPM) run build

test-ts: ## Run TypeScript workspace tests
	$(PNPM) run test

lint-ts: ## Run TypeScript and documentation static checks
	$(PNPM) run lint

pack-ts: ## Dry-run pack the TypeScript SDK package
	$(PNPM) --filter @cofy-x/axern-sdk run pack:dry-run

sdk-typescript-verify: ## Run TypeScript SDK tests, lint, and package build
	$(PNPM) --filter @cofy-x/axern-sdk run test
	$(PNPM) --filter @cofy-x/axern-sdk run lint
	$(PNPM) --filter @cofy-x/axern-sdk run build
	$(MAKE) pack-ts

docs-dev: ## Run the Axern documentation development server
	$(PNPM) --filter @cofy-x/axern-docs run dev

docs-build: ## Build the static Axern documentation site and Pagefind index
	$(PNPM) --filter @cofy-x/axern-docs run build

docs-check: ## Check Axern documentation types, Markdown, Mermaid, and static assets
	$(PNPM) --filter @cofy-x/axern-docs run check:content

docs-verify: ## Build and fully verify the publishable Axern documentation site
	$(PNPM) --filter @cofy-x/axern-docs run verify

docs-layout-check: docs-build ## Run headless-Chrome layout smoke checks on the built docs site
	$(PNPM) --filter @cofy-x/axern-docs run check:layout

docs-assets: axern-cli-build ## Regenerate the documentation CLI command reference
	python3 $(ROOTDIR)/apps/docs/scripts/generate-cli-reference.py

docs-social-card: ## Regenerate the public social preview from its SVG source
	$(PNPM) --filter @cofy-x/axern-docs run generate:social-card

build-py: ## Build the Python SDK package
	$(UV) build sdk/python

test-py: ## Run the Python SDK test suite
	$(UV) run --package axern-sdk python -m unittest discover -s sdk/python/tests

lint-py: ## Run Python SDK lint checks
	$(UV) run --package axern-sdk python -m compileall sdk/python/src sdk/python/examples
	$(UV) run --package axern-sdk ruff check sdk/python/src/axern_sdk sdk/python/tests sdk/python/examples
	cd sdk/python && $(UV) run --package axern-sdk pyright .

sdk-python-verify: ## Run Python SDK tests, lint, and package build
	$(MAKE) test-py
	$(MAKE) lint-py
	$(MAKE) build-py

sdk-artifacts: ## Build publishable Python and TypeScript SDK artifacts
	bash $(ROOTDIR)/scripts/release/build-sdk-artifacts.sh

sdk-artifact-verify: sdk-artifacts ## Install SDK artifacts in clean Python, TypeScript, and Go consumers
	bash $(ROOTDIR)/scripts/release/verify-sdk-artifacts.sh

sdk-release-verify: ## Run all SDK release gates and SDK documentation checks
	$(MAKE) sdk-python-verify
	$(MAKE) sdk-go-verify
	$(MAKE) sdk-typescript-verify
	$(MAKE) sdk-artifact-verify
	bash $(ROOTDIR)/scripts/release/sdk-data-plane-contract-check.sh
	$(MAKE) agent-doc-check

sdk-contract-verify: ## Run the shared cross-language SDK contract and release gates
	$(MAKE) sdk-release-verify
