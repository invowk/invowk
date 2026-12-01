# Makefile for invowk
#
# Build targets:
#   make build       - Build stripped binary (default)
#   make build-upx   - Build UPX-compressed binary (smallest size)
#   make build-all   - Build both variants
#   make clean       - Remove build artifacts
#   make test        - Run all tests
#   make install     - Install to GOPATH/bin

# Root dir
ROOT_DIR:=$(shell dirname $(realpath $(firstword $(MAKEFILE_LIST))))

# Binary name
BINARY_NAME := invowk
BINARY_UPX := $(BINARY_NAME)-upx

# Build directory
BUILD_DIR := bin

# Go parameters (override GOCMD if go is not in PATH)
GOCMD ?= go
GOBUILD := $(GOCMD) build
GOTEST := $(GOCMD) test
GOMOD := $(GOCMD) mod
GOLANGCI_LINT := GO_CMD="$(GOCMD)" ./scripts/golangci-lint.sh

# Version info (can be overridden)
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
BUILD_DATE := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

# x86-64 microarchitecture level for amd64 builds
# v3 = Haswell/Excavator+ (2013+): AVX, AVX2, BMI1, BMI2, F16C, FMA, LZCNT, MOVBE
# This provides better performance on modern CPUs while maintaining broad compatibility
# Override with: make build GOAMD64=v2 (or v1 for maximum compatibility)
GOAMD64 ?= v3

# Linker flags for stripping and version info
LDFLAGS := -s -w
LDFLAGS += -X 'github.com/invowk/invowk/cmd/invowk.Version=$(VERSION)'
LDFLAGS += -X 'github.com/invowk/invowk/cmd/invowk.Commit=$(COMMIT)'
LDFLAGS += -X 'github.com/invowk/invowk/cmd/invowk.BuildDate=$(BUILD_DATE)'

# Build flags
BUILD_FLAGS := -trimpath -ldflags="$(LDFLAGS)"

# UPX parameters (--best for maximum compression, --lzma for better ratio)
UPX := upx
UPX_FLAGS := --best --lzma

# Detect host architecture for applying GOAMD64
# GOAMD64 only applies when GOARCH=amd64
HOST_ARCH := $(shell $(GOCMD) env GOARCH)
ifeq ($(HOST_ARCH),amd64)
    AMD64_ENV := GOAMD64=$(GOAMD64)
else
    AMD64_ENV :=
endif

# Detect gotestsum for enhanced test output and rerun-fails support
GOTESTSUM := $(shell command -v gotestsum 2>/dev/null)

# Benchmark defaults (override when needed, e.g. STARTUP_SAMPLES=80 BENCH_COUNT=8)
STARTUP_SAMPLES ?= 40
BENCH_COUNT ?= 5
BENCH_TIME ?= 1s
BENCH_BMF_OUT ?= artifacts/benchmarks/invowk.bmf.json
BENCH_GO_RAW_OUT ?= artifacts/benchmarks/go-bench.txt

# Mutation testing defaults
MUTATION_MODULE ?= root
MUTATION_BASE_REF ?= origin/main
MUTATION_MODE ?= advisory
MUTATION_MUTANT_ID ?=
MUTATION_REPORT_DIR ?= artifacts/mutation
MUTATION_TARGET_SET ?= root

# Default target
.DEFAULT_GOAL := build

# Ensure build directory exists
$(BUILD_DIR):
	mkdir -p $(BUILD_DIR)

# Build stripped binary (no UPX)
# On amd64, targets x86-64-v3 microarchitecture by default
.PHONY: build
build: $(BUILD_DIR)
	@echo "Building $(BINARY_NAME) (stripped)..."
ifeq ($(HOST_ARCH),amd64)
	@echo "  Target: x86-64-$(GOAMD64)"
endif
	$(AMD64_ENV) $(GOBUILD) $(BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME) .
	@echo "Built: $(BUILD_DIR)/$(BINARY_NAME)"
	@ls -lh $(BUILD_DIR)/$(BINARY_NAME) | awk '{print "Size:", $$5}'

# Build UPX-compressed binary
.PHONY: build-upx
build-upx: $(BUILD_DIR)
	@echo "Building $(BINARY_UPX) (stripped + UPX compressed)..."
ifeq ($(HOST_ARCH),amd64)
	@echo "  Target: x86-64-$(GOAMD64)"
endif
	@command -v $(UPX) >/dev/null 2>&1 || { echo "Error: UPX is not installed. Install it with your package manager."; exit 1; }
	$(AMD64_ENV) $(GOBUILD) $(BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_UPX) .
	@echo "Compressing with UPX..."
	$(UPX) $(UPX_FLAGS) $(BUILD_DIR)/$(BINARY_UPX)
	@echo "Built: $(BUILD_DIR)/$(BINARY_UPX)"
	@ls -lh $(BUILD_DIR)/$(BINARY_UPX) | awk '{print "Size:", $$5}'

# Build both variants
.PHONY: build-all
build-all: build build-upx
	@echo ""
	@echo "Build complete. Artifacts:"
	@ls -lh $(BUILD_DIR)/$(BINARY_NAME) $(BUILD_DIR)/$(BINARY_UPX) 2>/dev/null | awk '{print $$9 ":", $$5}'

# Build for development (with debug symbols, faster)
.PHONY: build-dev
build-dev: $(BUILD_DIR)
	@echo "Building $(BINARY_NAME) (development)..."
ifeq ($(HOST_ARCH),amd64)
	@echo "  Target: x86-64-$(GOAMD64)"
endif
	$(AMD64_ENV) $(GOBUILD) -o $(BUILD_DIR)/$(BINARY_NAME) .
	@echo "Built: $(BUILD_DIR)/$(BINARY_NAME)"
	@ls -lh $(BUILD_DIR)/$(BINARY_NAME) | awk '{print "Size:", $$5}'

# Run tests (uses gotestsum with rerun-fails when available, falls back to go test)
.PHONY: test
test:
	@echo "Running tests..."
ifdef GOTESTSUM
	@echo "  (using gotestsum for non-CLI packages, deterministic CLI split)"
	@PACKAGES="$$(go list ./... | grep -v '^github.com/invowk/invowk/tests/cli$$' | tr '\n' ' ')"; \
	gotestsum --format testdox --rerun-fails --rerun-fails-max-failures 5 --packages "$$PACKAGES" -- -v
	@$(MAKE) test-cli
else
	@echo "  (gotestsum not found, using go test)"
	@PACKAGES="$$(go list ./... | grep -v '^github.com/invowk/invowk/tests/cli$$' | tr '\n' ' ')"; \
	$(GOTEST) -v $$PACKAGES
	@$(MAKE) test-cli
endif

# Run tests (short mode, skip integration tests)
.PHONY: test-short
test-short:
	@echo "Running tests (short mode)..."
ifdef GOTESTSUM
	@echo "  (using gotestsum)"
	gotestsum --format testdox --rerun-fails --rerun-fails-max-failures 3 --packages ./... -- -v -short
else
	@echo "  (gotestsum not found, using go test)"
	$(GOTEST) -v -short ./...
endif

# Run integration tests only
.PHONY: test-integration
test-integration:
	@echo "Running integration tests..."
ifdef GOTESTSUM
	@echo "  (using gotestsum)"
	gotestsum --format testdox --rerun-fails --rerun-fails-max-failures 3 --packages ./... -- -v -run Integration
else
	@echo "  (gotestsum not found, using go test)"
	$(GOTEST) -v -run Integration ./...
endif

# Run CLI integration tests (testscript-based)
.PHONY: test-cli
test-cli:
	@echo "Running CLI integration tests..."
ifdef GOTESTSUM
	@echo "  (using gotestsum without rerun-fails for deterministic CLI execution)"
	gotestsum --format testdox --packages ./tests/cli/... -- -v -race -timeout 10m
else
	@echo "  (gotestsum not found, using go test)"
	$(GOTEST) -v -race -timeout 10m ./tests/cli/...
endif

# Run CLI integration tests with coverage collection.
# Builds invowk with -cover instrumentation and merges coverage data into cli-coverage.out.
# Usage: make test-cli-cover
.PHONY: test-cli-cover
test-cli-cover:
	@echo "Running CLI integration tests with coverage..."
	@COVDIR=$$(mktemp -d); \
	echo "  Coverage dir: $$COVDIR"; \
	GOCOVERDIR="$$COVDIR" $(GOTEST) -v -race -timeout 10m ./tests/cli/...; \
	TEST_EXIT=$$?; \
	echo "  Merging coverage data..."; \
	COVDIRS=$$(find "$$COVDIR" -name 'covcounters.*' -printf '%h\n' 2>/dev/null | sort -u | paste -sd, -); \
	if [ -n "$$COVDIRS" ]; then \
		$(GOCMD) tool covdata textfmt -i="$$COVDIRS" -o=cli-coverage.out; \
		echo "  CLI coverage profile: cli-coverage.out"; \
	else \
		echo "  (no coverage data collected)"; \
	fi; \
	rm -rf "$$COVDIR"; \
	exit $$TEST_EXIT

# Formal verification (Alloy 6 + TLA+/TLC, optional opt-in everystate).
# Requires Java for Alloy and TLC; ordinary build, test, and lint targets do not.
# scripts/formal.py fetches and SHA-256 verifies pinned tools into bin/formal/
# and fails closed on any unexpected verdict.
FORMAL_TLA_ENGINE ?= tlc
FORMAL_RAPID_CHECKS ?= 10000
# Derived, not hand-kept: the formal-binding test files (*_formal_test.go and
# *_rapid_test.go) importing pgregory.net/rapid, their packages, and the tests
# they declare. Standalone property tests (*_prop_test.go) stay outside
# formal-rapid-deep so the deep lane runs only formal-model bindings.
# Recursive (=) so the git grep runs only when the target does.
FORMAL_RAPID_FILES = $(shell git grep -l pgregory.net/rapid -- '*_formal_test.go' '*_rapid_test.go')
FORMAL_RAPID_PACKAGES = $(sort $(addprefix ./,$(dir $(FORMAL_RAPID_FILES))))
FORMAL_RAPID_TESTS = $(shell sed -n 's/^func \(Test[A-Za-z0-9_]*\).*/\1/p' $(FORMAL_RAPID_FILES) | sort -u | paste -sd'|' -)
.PHONY: formal formal-alloy formal-tla formal-tla-fast formal-traces formal-golden formal-rapid-deep formal-reach formal-promotion-gate
formal:
	python3 scripts/formal.py --tla-engine $(FORMAL_TLA_ENGINE) all

formal-alloy:
	python3 scripts/formal.py alloy

formal-tla:
	python3 scripts/formal.py --tla-engine $(FORMAL_TLA_ENGINE) tla

# Local fast iteration without Java (never authoritative for dead_actions or CI).
formal-tla-fast:
	@$(MAKE) formal-tla formal-traces FORMAL_TLA_ENGINE=everystate

formal-traces:
	python3 scripts/formal.py --tla-engine $(FORMAL_TLA_ENGINE) traces

formal-golden:
	python3 scripts/formal.py golden

formal-rapid-deep:
	RAPID_CHECKS=$(FORMAL_RAPID_CHECKS) $(GOCMD) test -count=1 -run '^($(FORMAL_RAPID_TESTS))$$' $(FORMAL_RAPID_PACKAGES)

# Standalone Go-native property tests (*_prop_test.go) importing pgregory.net/rapid,
# kept 100% disjoint from formal-rapid-deep (*_formal_test.go, *_rapid_test.go).
PROP_RAPID_CHECKS ?= 10000
PROP_RAPID_FILES = $(shell git grep -l --untracked pgregory.net/rapid -- '*_prop_test.go')
PROP_RAPID_PACKAGES = $(sort $(addprefix ./,$(dir $(PROP_RAPID_FILES))))
PROP_RAPID_TESTS = $(shell sed -n 's/^func \(Test[A-Za-z0-9_]*\).*/\1/p' $(PROP_RAPID_FILES) | sort -u | paste -sd'|' -)
FUZZ_TIME ?= 5s
FUZZ_TARGET ?= Fuzz
FUZZ_PKG ?= ./...
.PHONY: test-prop-deep test-fuzz
test-prop-deep:
	RAPID_CHECKS=$(PROP_RAPID_CHECKS) $(GOCMD) test -count=1 -run '^($(PROP_RAPID_TESTS))$$' $(PROP_RAPID_PACKAGES)

test-fuzz:
	FUZZ_TIME="$(FUZZ_TIME)" FUZZ_TARGET="$(FUZZ_TARGET)" FUZZ_PKG="$(FUZZ_PKG)" GO_CMD="$(GOCMD)" ./scripts/run-fuzz.sh

# Binding reach gate (no Java): every killer test of every bound
# correspondence row must execute its row's function under a coverage profile.
# Reports land in artifacts/formal/reach/.
formal-reach:
	GO_CMD=$(GOCMD) python3 scripts/formal_mutation.py reach

# Read-only (GET-only GitHub API): PASS only after four consecutive first-attempt
# green scheduled runs of the current Formal Verification pipeline on main.
# Extra flags: FORMAL_GATE_ARGS="--since 2026-10-01 --json".
formal-promotion-gate:
	python3 scripts/formal_promotion_gate.py $(FORMAL_GATE_ARGS)

# Mutation testing profiles. These use package-level Go tests with -short by
# default and keep CLI testscript/container/race coverage in the regular gates.
.PHONY: mutation-dry-run mutation-pr mutation-full mutation-baseline-update mutation-rerun
mutation-dry-run:
	@./scripts/mutation.sh dry-run --module "$(MUTATION_MODULE)" --target-set "$(MUTATION_TARGET_SET)" --report-dir "$(MUTATION_REPORT_DIR)"

mutation-pr:
	@./scripts/mutation.sh pr --module "$(MUTATION_MODULE)" --base "$(MUTATION_BASE_REF)" --mode "$(MUTATION_MODE)" --report-dir "$(MUTATION_REPORT_DIR)"

mutation-full:
	@./scripts/mutation.sh full --module "$(MUTATION_MODULE)" --target-set "$(MUTATION_TARGET_SET)" --mode "$(MUTATION_MODE)" --report-dir "$(MUTATION_REPORT_DIR)"

mutation-baseline-update:
	@./scripts/mutation.sh baseline-update --module "$(MUTATION_MODULE)" --target-set "$(MUTATION_TARGET_SET)" --mode "$(MUTATION_MODE)" --report-dir "$(MUTATION_REPORT_DIR)"

mutation-rerun:
	@if [ -z "$(MUTATION_MUTANT_ID)" ]; then \
		echo "MUTATION_MUTANT_ID is required. Usage: make mutation-rerun MUTATION_MODULE=root MUTATION_MUTANT_ID=<id>"; \
		exit 1; \
	fi
	@./scripts/mutation.sh rerun --module "$(MUTATION_MODULE)" --target-set "$(MUTATION_TARGET_SET)" --mode "$(MUTATION_MODE)" --mutant-id "$(MUTATION_MUTANT_ID)" --report-dir "$(MUTATION_REPORT_DIR)"

# Formal-bindings mutation profiles: mutate only the Go functions named by bound
# rows of the formal models' correspondence tables and run only their binding
# tests (no -short, -count=1). Manual and advisory; never part of make test.
# Scope with MUTATION_FORMAL_SYMBOL=<[file:]sym>[,...] and/or
# MUTATION_FORMAL_STALE=1; tune parallelism with MUTATION_FORMAL_JOBS=<n>.
.PHONY: mutation-formal-dry-run mutation-formal mutation-formal-baseline-update mutation-formal-rerun
mutation-formal-dry-run:
	@if [ -n "$(MUTATION_FORMAL_STALE)" ] && [ "$(MUTATION_FORMAL_STALE)" != 1 ]; then \
		echo "MUTATION_FORMAL_STALE must be 1 or unset, not '$(MUTATION_FORMAL_STALE)'"; \
		exit 1; \
	fi
	@./scripts/mutation.sh dry-run --target-set formal-bindings --report-dir "$(MUTATION_REPORT_DIR)" \
		$(if $(MUTATION_FORMAL_SYMBOL),--symbol "$(MUTATION_FORMAL_SYMBOL)") $(if $(filter 1,$(MUTATION_FORMAL_STALE)),--stale) \
		$(if $(MUTATION_FORMAL_JOBS),--jobs "$(MUTATION_FORMAL_JOBS)")

mutation-formal:
	@if [ -n "$(MUTATION_FORMAL_STALE)" ] && [ "$(MUTATION_FORMAL_STALE)" != 1 ]; then \
		echo "MUTATION_FORMAL_STALE must be 1 or unset, not '$(MUTATION_FORMAL_STALE)'"; \
		exit 1; \
	fi
	@./scripts/mutation.sh full --target-set formal-bindings --mode "$(MUTATION_MODE)" --report-dir "$(MUTATION_REPORT_DIR)" \
		$(if $(MUTATION_FORMAL_SYMBOL),--symbol "$(MUTATION_FORMAL_SYMBOL)") $(if $(filter 1,$(MUTATION_FORMAL_STALE)),--stale) \
		$(if $(MUTATION_FORMAL_JOBS),--jobs "$(MUTATION_FORMAL_JOBS)")

mutation-formal-baseline-update:
	@./scripts/mutation.sh baseline-update --target-set formal-bindings --mode "$(MUTATION_MODE)" --report-dir "$(MUTATION_REPORT_DIR)" \
		$(if $(MUTATION_FORMAL_JOBS),--jobs "$(MUTATION_FORMAL_JOBS)")

mutation-formal-rerun:
	@if [ -z "$(MUTATION_MUTANT_ID)" ]; then \
		echo "MUTATION_MUTANT_ID is required. Usage: make mutation-formal-rerun MUTATION_MUTANT_ID=<id>[,<id>...]"; \
		exit 1; \
	fi
	@./scripts/mutation.sh rerun --target-set formal-bindings --mode "$(MUTATION_MODE)" --mutant-id "$(MUTATION_MUTANT_ID)" --report-dir "$(MUTATION_REPORT_DIR)" \
		$(if $(MUTATION_FORMAL_JOBS),--jobs "$(MUTATION_FORMAL_JOBS)")

# Same-change partial refresh of the formal-bindings ledger from the last
# `make mutation-formal` run: MUTATION_FORMAL_SYMBOL=<[file:]sym>[,...] and/or
# MUTATION_FORMAL_STALE=1. It mutates nothing (reads the reports, runs go list).
.PHONY: mutation-formal-refresh
mutation-formal-refresh:
	@if [ -z "$(MUTATION_FORMAL_SYMBOL)" ] && [ -z "$(MUTATION_FORMAL_STALE)" ]; then \
		echo "MUTATION_FORMAL_SYMBOL or MUTATION_FORMAL_STALE is required. Usage: make mutation-formal-refresh MUTATION_FORMAL_SYMBOL=<[file:]symbol>[,...] [MUTATION_FORMAL_STALE=1]"; \
		exit 1; \
	fi
	@if [ -n "$(MUTATION_FORMAL_STALE)" ] && [ "$(MUTATION_FORMAL_STALE)" != 1 ]; then \
		echo "MUTATION_FORMAL_STALE must be 1 or unset, not '$(MUTATION_FORMAL_STALE)'"; \
		exit 1; \
	fi
	@GO_CMD=$(GOCMD) python3 scripts/formal_mutation.py refresh --report-dir "$(MUTATION_REPORT_DIR)/full/formal-bindings" \
		$(if $(MUTATION_FORMAL_SYMBOL),--symbol "$(MUTATION_FORMAL_SYMBOL)") $(if $(filter 1,$(MUTATION_FORMAL_STALE)),--stale)

# Generate PGO profile from benchmarks (includes container tests).
# The benchmark run forces -pgo=off so training data is not biased by an
# existing profile. The resulting CPU profile is written to default.pgo.
.PHONY: pgo-profile
pgo-profile:
	@echo "Generating PGO profile from benchmarks..."
	@echo "This may take several minutes..."
	$(GOTEST) -pgo=off -run=^$$ -bench=. -benchtime=10s -cpuprofile=cpu.prof ./internal/benchmark/
	@mv cpu.prof default.pgo
	@echo ""
	@echo "PGO profile generated: default.pgo"
	@ls -lh default.pgo | awk '{print "Profile size:", $$5}'
	@echo ""
	@echo "To verify PGO is active during builds:"
	@echo "  GODEBUG=pgoinstall=1 make build 2>&1 | grep -i pgo"

# Generate PGO profile (short mode - no container benchmarks).
# Faster but may result in less comprehensive optimization.
.PHONY: pgo-profile-short
pgo-profile-short:
	@echo "Generating PGO profile (short mode)..."
	$(GOTEST) -pgo=off -run=^$$ -bench=. -benchtime=10s -short -cpuprofile=cpu.prof ./internal/benchmark/
	@mv cpu.prof default.pgo
	@echo ""
	@echo "PGO profile generated: default.pgo"
	@ls -lh default.pgo | awk '{print "Profile size:", $$5}'

# Generate a focused PGO profile for CUE/invowkfile/invowkmod parsing and discovery.
# This target is intended for hot-path tuning in parser/discovery changes.
.PHONY: pgo-profile-parse-discovery
pgo-profile-parse-discovery:
	@echo "Generating focused PGO profile (parse + discovery)..."
	$(GOTEST) -pgo=off -run=^$$ -bench='^Benchmark(CUEParsing|CUEParsingComplex|InvowkmodParsing|Discovery.*|ModuleValidation|FullPipeline)$$' -benchtime=10s -cpuprofile=cpu.prof ./internal/benchmark/
	@mv cpu.prof default.pgo
	@echo ""
	@echo "PGO profile generated: default.pgo"
	@ls -lh default.pgo | awk '{print "Profile size:", $$5}'

# Validate that default.pgo still represents current parser/discovery hot paths.
.PHONY: pgo-audit
pgo-audit:
	./scripts/pgo-audit.sh

# Generate Bencher Metric Format JSON for the stable benchmark suite.
# Default mode is short for reliability on machines without container engines.
.PHONY: bench-bmf
bench-bmf:
	@echo "Generating Bencher Metric Format benchmark data (short mode)..."
	node scripts/bench-bmf.mjs --mode short --startup-samples $(STARTUP_SAMPLES) --bench-count $(BENCH_COUNT) --bench-time $(BENCH_TIME) --output $(BENCH_BMF_OUT) --raw-go-output $(BENCH_GO_RAW_OUT)

# Generate Bencher Metric Format JSON for the full benchmark suite.
.PHONY: bench-bmf-full
bench-bmf-full:
	@echo "Generating Bencher Metric Format benchmark data (full mode)..."
	node scripts/bench-bmf.mjs --mode full --startup-samples $(STARTUP_SAMPLES) --bench-count $(BENCH_COUNT) --bench-time $(BENCH_TIME) --output $(BENCH_BMF_OUT) --raw-go-output $(BENCH_GO_RAW_OUT)

# Clean build artifacts
.PHONY: clean
clean:
	@echo "Cleaning build artifacts..."
	rm -rf $(BUILD_DIR)
	rm -f $(BINARY_NAME) $(BINARY_UPX) cli-coverage.out
	@echo "Clean complete."

# Install to GOPATH/bin
.PHONY: install
install: build
	@echo "Installing $(BINARY_NAME) to $(GOPATH)/bin..."
	cp $(BUILD_DIR)/$(BINARY_NAME) $(GOPATH)/bin/$(BINARY_NAME)
	@echo "Installed: $(GOPATH)/bin/$(BINARY_NAME)"

# Tidy dependencies
.PHONY: tidy
tidy:
	@echo "Tidying dependencies..."
	$(GOMOD) tidy

# Run govulncheck in all tracked Go modules.
.PHONY: vulncheck
vulncheck:
	@GOVULNCHECK_CMD="$${GOVULNCHECK_CMD:-govulncheck}" ./scripts/govulncheck-all.sh

# Check SPDX license headers in all Go files
.PHONY: license-check
license-check:
	@echo "Checking SPDX license headers..."
	@missing=0; \
	for file in $$(find . -name "*.go" -type f); do \
		if ! head -1 "$$file" | grep -q "SPDX-License-Identifier: MPL-2.0"; then \
			echo "Missing SPDX header: $$file"; \
			missing=$$((missing + 1)); \
		fi; \
	done; \
	if [ $$missing -gt 0 ]; then \
		echo ""; \
		echo "ERROR: $$missing file(s) missing SPDX-License-Identifier: MPL-2.0 header"; \
		echo "All Go source files must start with: // SPDX-License-Identifier: MPL-2.0"; \
		exit 1; \
	else \
		echo "All Go files have proper SPDX license headers."; \
	fi

# Run golangci-lint and formatter checks in all Go modules.
.PHONY: lint lint-darwin lint-fmt lint-config-verify lint-linters
lint: lint-config-verify lint-fmt
	$(GOLANGCI_LINT) run

lint-darwin:
	$(GOLANGCI_LINT) run-darwin

lint-fmt:
	$(GOLANGCI_LINT) fmt

lint-config-verify:
	$(GOLANGCI_LINT) config-verify

lint-linters:
	$(GOLANGCI_LINT) linters

# Build the goplint analyzer from the pinned github.com/invowk/goplint module
# (root go.mod tool directive; version verified via go version -m).
.PHONY: build-goplint
build-goplint: $(BUILD_DIR)
	@echo "Building goplint..."
	./scripts/goplint.sh build

GOPLINT_BASELINE := .goplint/baseline.toml
GOPLINT_EXCEPTIONS := .goplint/exceptions.toml
GOPLINT_CONSUMER_MANIFEST := .goplint/consumer-gate.v1.json
GOPLINT_PACKAGES := ./cmd/... ./internal/... ./pkg/...
GOPLINT_AUDIT_ARGS := -root . -analyzer bin/goplint -baseline $(GOPLINT_BASELINE) -exceptions $(GOPLINT_EXCEPTIONS) -semantic-manifest $(GOPLINT_CONSUMER_MANIFEST) -packages "./cmd/...,./internal/...,./pkg/..."

# Run DDD primitive type checking
.PHONY: check-types
check-types: build-goplint
	@echo "Checking primitive type usage..."
	./$(BUILD_DIR)/goplint -config=$(GOPLINT_EXCEPTIONS) $(GOPLINT_PACKAGES)

# Run DDD primitive type checking with JSON output (for agent consumption)
.PHONY: check-types-json
check-types-json: build-goplint
	./$(BUILD_DIR)/goplint -json -config=$(GOPLINT_EXCEPTIONS) $(GOPLINT_PACKAGES) 2>/dev/null || true

# Run all DDD checks (primitives + isvalid + stringer + constructors)
.PHONY: check-types-all
check-types-all: build-goplint
	@echo "Checking DDD type compliance (all modes)..."
	./$(BUILD_DIR)/goplint -check-all -config=$(GOPLINT_EXCEPTIONS) $(GOPLINT_PACKAGES)

# Run all DDD checks with JSON output (for agent consumption)
.PHONY: check-types-all-json
check-types-all-json: build-goplint
	./$(BUILD_DIR)/goplint -check-all -json -config=$(GOPLINT_EXCEPTIONS) $(GOPLINT_PACKAGES) 2>/dev/null || true

# Consumer-side goplint gates against the pinned analyzer. Set
# GOPLINT_REPOSITORY_AUDIT_PATH to share one canonical scan across targets.
.PHONY: check-goplint-consumer-routed check-goplint-repository-audit check-goplint-full-scan check-goplint-performance-smoke
check-goplint-consumer-routed:
	./scripts/goplint-consumer-routed.sh

check-goplint-repository-audit: build-goplint
	go tool repository-audit -mode produce $(GOPLINT_AUDIT_ARGS)

check-goplint-full-scan: build-goplint
	go tool repository-audit -mode full-scan $(GOPLINT_AUDIT_ARGS)

check-goplint-performance-smoke:
	./scripts/goplint-consumer-smoke.sh

# Check for goplint regressions against the committed baseline.
# Reports only NEW findings not present in the baseline. Exit code 0 = clean.
.PHONY: check-baseline
check-baseline: build-goplint
	@echo "Checking goplint baseline..."
	go tool repository-audit -mode baseline $(GOPLINT_AUDIT_ARGS)

# Audit goplint exception governance.
.PHONY: check-goplint-exceptions
check-goplint-exceptions: build-goplint
	@echo "Auditing goplint stale exceptions..."
	go tool repository-audit -mode exceptions $(GOPLINT_AUDIT_ARGS)
	@echo "Auditing goplint exception review dates..."
	go tool repository-audit -mode review-dates $(GOPLINT_AUDIT_ARGS)

# Update the goplint baseline from the current codebase state.
# Run this after type improvements or new exceptions to shrink the baseline.
.PHONY: update-baseline
update-baseline: build-goplint
	@echo "Updating goplint baseline..."
	./$(BUILD_DIR)/goplint -test=false -check-all -check-enum-sync -update-baseline=$(GOPLINT_BASELINE) -config=$(GOPLINT_EXCEPTIONS) $(GOPLINT_PACKAGES)
	@echo "Baseline updated: $(GOPLINT_BASELINE)"

# Cross-compile for Windows to catch build-time regressions (Linux-only imports,
# wrong build tags, missing platform shims) without leaving Linux/macOS.
.PHONY: check-windows-build
check-windows-build:
	@./scripts/check-windows-build.sh

# Lint shell scripts with shellcheck (optional tool, like gotestsum)
SHELLCHECK := $(shell command -v shellcheck 2>/dev/null)

.PHONY: lint-scripts
lint-scripts:
	@echo "Linting shell scripts..."
ifdef SHELLCHECK
	@echo "  (using shellcheck)"
	shellcheck -x -P SCRIPTDIR scripts/install.sh scripts/release.sh scripts/release-notes.sh scripts/version-docs.sh scripts/render-diagrams.sh scripts/experiment-tala-seeds.sh scripts/check-diagram-readability.sh scripts/check-diagram-renders.sh scripts/check-agent-docs.sh scripts/check-file-length.sh scripts/check-windows-build.sh scripts/pgo-audit.sh scripts/sonar-local.sh scripts/golangci-lint.sh scripts/test_golangci_lint.sh scripts/govulncheck-all.sh scripts/test_govulncheck_all.sh scripts/run-fuzz.sh scripts/test_run_fuzz.sh scripts/mutation.sh scripts/mutation-formal-exec.sh scripts/test_mutation.sh scripts/script-tests.sh scripts/check-script-tests-worktree-safety.sh scripts/test_check_script_tests_worktree_safety.sh scripts/bencher-registry-login.sh scripts/test_bencher_registry_login.sh scripts/ci-website-build.sh scripts/test_ci_website_build.sh scripts/test_release.sh scripts/goplint.sh scripts/goplint-consumer-smoke.sh scripts/goplint-consumer-routed.sh
else
	@echo "  (shellcheck not found, skipping shell script linting)"
endif

# Fetch SonarCloud quality gate status and fail on unresolved issues via REST API.
.PHONY: sonar-local
sonar-local:
	@./scripts/sonar-local.sh

# Enforce 1000-line file length limit on all Go files (production + test).
# Test files (_test.go) are included. Warns at 800 lines.
.PHONY: check-file-length
check-file-length:
	./scripts/check-file-length.sh

# Validate AGENTS/rules/skills index sync and canonical path usage.
.PHONY: check-agent-docs
check-agent-docs:
	./scripts/check-agent-docs.sh

# Run the script tests. The single list is scripts/script-tests.sh (it also
# fails when a script test file anywhere in the repository is missing from it).
# test-scripts runs that list inside a throwaway repository guarded by canaries
# and fails (exit 3) if any test discarded or created work, or changed git
# config, refs or the stash, in a checkout; CI runs this target.
# test-scripts-unguarded runs the same list directly in this checkout, still
# fingerprinted before and after (exit 3 plus recovery commands on a change).
# PowerShell tests (scripts/test_install.ps1) run on Windows CI only.
.PHONY: test-scripts test-scripts-unguarded
test-scripts:
	./scripts/check-script-tests-worktree-safety.sh

test-scripts-unguarded:
	./scripts/check-script-tests-worktree-safety.sh --in-place

# Install pre-commit hooks
.PHONY: install-hooks
install-hooks:
	@echo "Installing pre-commit hooks..."
	@command -v pre-commit >/dev/null 2>&1 || { echo "Error: pre-commit not installed. Run: pip install pre-commit"; exit 1; }
	pre-commit install
	@echo "Pre-commit hooks installed successfully."

# Show binary sizes comparison
.PHONY: size
size: $(BUILD_DIR)
	@echo "Building size comparison..."
ifeq ($(HOST_ARCH),amd64)
	@echo "  Target: x86-64-$(GOAMD64)"
endif
	@echo ""
	@echo "=== Debug build (with symbols) ==="
	@$(AMD64_ENV) $(GOBUILD) -o $(BUILD_DIR)/$(BINARY_NAME)-debug . && ls -lh $(BUILD_DIR)/$(BINARY_NAME)-debug | awk '{print "Size:", $$5}'
	@echo ""
	@echo "=== Stripped build ==="
	@$(AMD64_ENV) $(GOBUILD) $(BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-stripped . && ls -lh $(BUILD_DIR)/$(BINARY_NAME)-stripped | awk '{print "Size:", $$5}'
	@echo ""
	@if command -v $(UPX) >/dev/null 2>&1; then \
		echo "=== UPX compressed ==="; \
		cp $(BUILD_DIR)/$(BINARY_NAME)-stripped $(BUILD_DIR)/$(BINARY_NAME)-upx-test; \
		$(UPX) $(UPX_FLAGS) -q $(BUILD_DIR)/$(BINARY_NAME)-upx-test 2>/dev/null; \
		ls -lh $(BUILD_DIR)/$(BINARY_NAME)-upx-test | awk '{print "Size:", $$5}'; \
		rm -f $(BUILD_DIR)/$(BINARY_NAME)-upx-test; \
	else \
		echo "=== UPX compressed (skipped - UPX not installed) ==="; \
	fi
	@rm -f $(BUILD_DIR)/$(BINARY_NAME)-debug $(BUILD_DIR)/$(BINARY_NAME)-stripped

# Cross-compile for multiple platforms
# amd64 targets use x86-64-v3 microarchitecture by default
.PHONY: build-cross
build-cross: $(BUILD_DIR)
	@echo "Cross-compiling for multiple platforms..."
	@echo "  amd64 targets: x86-64-$(GOAMD64)"
	GOOS=linux GOARCH=amd64 GOAMD64=$(GOAMD64) $(GOBUILD) $(BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-amd64 .
	GOOS=linux GOARCH=arm64 $(GOBUILD) $(BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-arm64 .
	GOOS=darwin GOARCH=amd64 GOAMD64=$(GOAMD64) $(GOBUILD) $(BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-darwin-amd64 .
	GOOS=darwin GOARCH=arm64 $(GOBUILD) $(BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-darwin-arm64 .
	GOOS=windows GOARCH=amd64 GOAMD64=$(GOAMD64) $(GOBUILD) $(BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-windows-amd64.exe .
	@echo ""
	@echo "Cross-compilation complete:"
	@ls -lh $(BUILD_DIR)/$(BINARY_NAME)-* | awk '{print $$9 ":", $$5}'

# Render D2 diagrams to SVG (requires D2 + TALA installed locally)
.PHONY: render-diagrams
render-diagrams:
	@echo "Rendering D2 diagrams..."
	./scripts/render-diagrams.sh

# Validate committed SVG manifests and source hashes without rendering
.PHONY: check-diagram-renders
check-diagram-renders:
	@echo "Checking rendered SVG manifests..."
	./scripts/check-diagram-renders.sh

# Validate readability guardrails for flowchart diagrams
.PHONY: check-diagram-readability
check-diagram-readability:
	@echo "Checking flowchart readability guardrails..."
	./scripts/check-diagram-readability.sh

# VHS Demo Generation (not used for CI testing - see test-cli for that)
.PHONY: vhs-demos vhs-validate

# Generate VHS demo recordings
vhs-demos: build
	@echo "Generating VHS demo recordings..."
	@command -v vhs >/dev/null 2>&1 || { echo "Error: VHS is not installed. See vhs/README.md"; exit 1; }
	@command -v ffmpeg >/dev/null 2>&1 || { echo "Error: ffmpeg is not installed. See vhs/README.md"; exit 1; }
	@command -v ttyd >/dev/null 2>&1 || { echo "Error: ttyd is not installed. See vhs/README.md"; exit 1; }
	@cd vhs/demos && for tape in *.tape; do echo "Recording $$tape..."; vhs "$$tape"; done

# Validate VHS tape syntax (only needs vhs, no recording)
vhs-validate:
	@echo "Validating VHS tape syntax..."
	@command -v vhs >/dev/null 2>&1 || { echo "Error: VHS is not installed. See vhs/README.md"; exit 1; }
	@vhs validate vhs/demos/*.tape

# Version docs: snapshot documentation for a release
# Usage: make version-docs VERSION=1.0.0
.PHONY: version-docs
version-docs:
ifndef VERSION
	$(error VERSION is required (without v prefix). Usage: make version-docs VERSION=1.0.0)
endif
	@./scripts/version-docs.sh "$(VERSION)"

# Release: create and push a signed version tag
# Usage: make release VERSION=v0.1.0-alpha.1 RELEASE_NOTES_FILE=release-notes.md [YES=1] [DRY_RUN=1]
.PHONY: release
release:
ifeq ($(filter command line,$(origin VERSION)),)
	$(error VERSION is required. Usage: make release VERSION=v0.1.0-alpha.1 RELEASE_NOTES_FILE=release-notes.md)
endif
ifndef RELEASE_NOTES_FILE
	$(error RELEASE_NOTES_FILE is required. Usage: make release VERSION=v0.1.0-alpha.1 RELEASE_NOTES_FILE=release-notes.md)
endif
	@./scripts/release.sh tag "$(VERSION)" "$(RELEASE_NOTES_FILE)" "$(YES)" "$(DRY_RUN)"

# Release bump: compute next version and create signed tag
# Usage: make release-bump TYPE=minor RELEASE_NOTES_FILE=release-notes.md [PRERELEASE=alpha] [PROMOTE=1] [YES=1] [DRY_RUN=1]
.PHONY: release-bump
release-bump:
ifndef TYPE
	$(error TYPE is required (major, minor, or patch). Usage: make release-bump TYPE=minor RELEASE_NOTES_FILE=release-notes.md)
endif
ifndef RELEASE_NOTES_FILE
	$(error RELEASE_NOTES_FILE is required. Usage: make release-bump TYPE=minor RELEASE_NOTES_FILE=release-notes.md)
endif
	@./scripts/release.sh bump "$(TYPE)" "$(RELEASE_NOTES_FILE)" "$(PRERELEASE)" "$(PROMOTE)" "$(YES)" "$(DRY_RUN)"

# Help
.PHONY: help
help:
	@echo "invowk Makefile"
	@echo ""
	@echo "Usage:"
	@echo "  make [target]"
	@echo ""
	@echo "Targets:"
	@echo "  build            Build stripped binary (default)"
	@echo "  build-upx        Build UPX-compressed binary (requires UPX)"
	@echo "  build-all        Build both stripped and UPX variants"
	@echo "  build-dev        Build with debug symbols (for development)"
	@echo "  build-cross      Cross-compile for Linux, macOS, Windows"
	@echo "  test             Run all tests"
	@echo "  test-short       Run tests in short mode (skip integration)"
	@echo "  test-integration Run integration tests only"
	@echo "  test-cli         Run CLI integration tests (testscript)"
	@echo "  test-prop-deep   Run standalone *_prop_test.go rapid suites with PROP_RAPID_CHECKS=$(PROP_RAPID_CHECKS)"
	@echo "  test-fuzz        Run native Go fuzz targets via scripts/run-fuzz.sh (FUZZ_TIME=$(FUZZ_TIME))"
	@echo "  formal           Run all formal models, golden freshness, and correspondence (needs Java)"
	@echo "  formal-alloy     Check Alloy models against their declared verdicts"
	@echo "  formal-tla       Check TLA+ models (FORMAL_TLA_ENGINE=tlc|everystate|both)"
	@echo "  formal-tla-fast  Check TLA+ models and traces locally with everystate (no Java; dead_actions unchecked)"
	@echo "  formal-traces    Record real-code traces and validate them against the TLA+ models"
	@echo "  formal-golden    Regenerate Alloy golden vectors used by Go tests"
	@echo "  formal-rapid-deep Run property tests with RAPID_CHECKS=$(FORMAL_RAPID_CHECKS)"
	@echo "  formal-reach     Check that every binding test reaches the function its row names (no Java)"
	@echo "  formal-promotion-gate Check the formal lane's weekly-run promotion rule (read-only GitHub API)"
	@echo "  mutation-dry-run Count mutation candidates without executing mutants"
	@echo "  mutation-pr      Run changed-line PR mutation profile"
	@echo "  mutation-full    Run curated full mutation profile"
	@echo "  mutation-baseline-update Update accepted-survivor mutation baselines"
	@echo "  mutation-rerun   Rerun a single escaped mutant by stable ID"
	@echo "  mutation-formal-dry-run Count formal-bindings mutation candidates (supports MUTATION_FORMAL_SYMBOL, MUTATION_FORMAL_STALE)"
	@echo "  mutation-formal  Mutate correspondence-table functions (supports MUTATION_FORMAL_SYMBOL, MUTATION_FORMAL_STALE, MUTATION_FORMAL_JOBS)"
	@echo "  mutation-formal-baseline-update Update the formal-bindings baseline and check the triage ledger"
	@echo "  mutation-formal-rerun Rerun formal-bindings mutants (comma-separated IDs, supports MUTATION_FORMAL_JOBS) and record evidence"
	@echo "  mutation-formal-refresh Refresh chosen symbols' formal-bindings survivors from the last report-only run"
	@echo "  pgo-profile      Generate PGO profile from benchmarks (full)"
	@echo "  pgo-profile-short Generate PGO profile (short, no container benchmarks)"
	@echo "  pgo-profile-parse-discovery Generate focused PGO profile for CUE/discovery hot paths"
	@echo "  pgo-audit        Validate default.pgo symbol freshness and hot-path coverage"
	@echo "  bench-bmf        Generate Bencher BMF metrics (short mode)"
	@echo "  bench-bmf-full   Generate Bencher BMF metrics (full mode)"
	@echo "  vhs-demos        Generate VHS demo recordings (requires VHS)"
	@echo "  vhs-validate     Validate VHS tape syntax"
	@echo "  check-windows-build Cross-compile for GOOS=windows to catch build-time regressions"
	@echo "  render-diagrams  Render D2 diagrams to SVG (requires D2 + TALA)"
	@echo "  check-diagram-renders  Validate committed SVG render manifests"
	@echo "  check-diagram-readability  Validate flowchart readability guardrails"
	@echo "  version-docs     Snapshot docs for a release version"
	@echo "  release          Create and push a signed version tag"
	@echo "  release-bump     Compute next version and create signed tag"
	@echo "  clean            Remove build artifacts"
	@echo "  install          Install to GOPATH/bin"
	@echo "  tidy             Tidy go.mod dependencies"
	@echo "  vulncheck        Run govulncheck in all tracked Go modules"
	@echo "  license-check    Verify SPDX headers in all Go files"
	@echo "  lint             Run normalized lint, config, and formatter gates"
	@echo "  lint-darwin      Run golangci-lint on Darwin build-tagged packages"
	@echo "  lint-fmt         Check golangci-lint formatters"
	@echo "  lint-config-verify Verify golangci-lint config"
	@echo "  lint-linters     Print effective golangci-lint linter JSON for the module"
	@echo "  check-goplint-consumer-routed Route the staged diff (documentation vs consumer tier)"
	@echo "  check-goplint-repository-audit Produce the canonical repository audit"
	@echo "  check-goplint-full-scan Run the blocking canonical production scan"
	@echo "  check-goplint-performance-smoke Run one-sample catastrophic-regression smoke (not certification)"
	@echo "  check-goplint-exceptions Audit stale/overdue goplint exceptions"
	@echo "  lint-scripts     Lint shell scripts (requires shellcheck)"
	@echo "  sonar-local      Fail on SonarCloud quality gate or unresolved issues (API-only)"
	@echo "  check-agent-docs Validate AGENTS/rules/skills governance docs integrity"
	@echo "  test-scripts     Run all script tests in a throwaway repository behind the worktree-safety gate (PS1 on Windows CI)"
	@echo "  test-scripts-unguarded Run the same script tests in this checkout, fingerprinted before and after"
	@echo "  install-hooks    Install pre-commit hooks (requires pre-commit)"
	@echo "  size             Compare binary sizes (debug vs stripped vs UPX)"
	@echo "  help             Show this help message"
	@echo ""
	@echo "Environment variables:"
	@echo "  VERSION        Override version string (default: git describe)"
	@echo "  GOAMD64        x86-64 microarchitecture level (default: v3)"
	@echo "                 v1 = baseline x86-64 (maximum compatibility)"
	@echo "                 v2 = Nehalem+ (2008+): CMPXCHG16B, LAHF, SAHF, POPCNT, SSE3, SSE4.1, SSE4.2, SSSE3"
	@echo "                 v3 = Haswell+ (2013+): AVX, AVX2, BMI1, BMI2, F16C, FMA, LZCNT, MOVBE"
	@echo "                 v4 = Skylake-X+ (2017+): AVX512F, AVX512BW, AVX512CD, AVX512DQ, AVX512VL"
	@echo "  TYPE           Bump type for release-bump: major, minor, or patch"
	@echo "  RELEASE_NOTES_FILE  Required markdown file for release/release-bump"
	@echo "  PRERELEASE     Pre-release label: alpha, beta, or rc (optional)"
	@echo "  PROMOTE        Set to 1 to allow promoting a prerelease stream to stable"
	@echo "  STARTUP_SAMPLES Number of startup samples for bench-bmf targets (default: 40)"
	@echo "  BENCH_COUNT     Go benchmark run count for bench-bmf targets (default: 5)"
	@echo "  BENCH_TIME      Go benchmark benchtime for bench-bmf targets (default: 1s)"
	@echo "  BENCH_BMF_OUT   Output path for BMF JSON (default: artifacts/benchmarks/invowk.bmf.json)"
	@echo "  BENCH_GO_RAW_OUT Output path for raw go benchmark output (default: artifacts/benchmarks/go-bench.txt)"
	@echo "  MUTATION_MODULE  Mutation module: root (default: root)"
	@echo "  MUTATION_BASE_REF Diff base for mutation-pr (default: origin/main)"
	@echo "  MUTATION_MODE    Mutation gate mode: advisory or blocking (default: advisory)"
	@echo "  MUTATION_MUTANT_ID Stable mutant ID for mutation-rerun"
	@echo "  MUTATION_REPORT_DIR Mutation report root (default: artifacts/mutation)"
	@echo "  MUTATION_TARGET_SET Mutation targets: root or formal-bindings (default: root)"
	@echo "  MUTATION_FORMAL_EXEC_TIMEOUT Per-mutant go test timeout (s) for formal-bindings (default: max(10, 5 x clean))"
	@echo "  FORMAL_TLA_ENGINE TLA+ engine for formal/formal-tla/formal-traces: tlc (default), everystate, or both"
	@echo "  PROP_RAPID_CHECKS Rapid check count for test-prop-deep (default: 10000)"
	@echo "  FUZZ_TIME        Per-target fuzzing duration for test-fuzz (default: 5s)"
	@echo "  FUZZ_TARGET      Regex matching fuzz target names for test-fuzz (default: Fuzz)"
	@echo "  FUZZ_PKG         Go package pattern for test-fuzz (default: ./...)"
	@echo "  SONAR_TOKEN      SonarCloud token for sonar-local (optional, for private projects)"
	@echo "  SONAR_HOST_URL   Sonar host URL (default: https://sonarcloud.io)"
	@echo "  SONAR_PROJECT_KEY Sonar project key (default: invowk_invowk)"
	@echo "  SONAR_BRANCH     Branch for quality gate/issues (default: current git branch)"
	@echo "  YES            Set to 1 to skip confirmation prompts"
	@echo "  DRY_RUN        Set to 1 to show actions without executing them"
	@echo ""
	@echo "Examples:"
	@echo "  make build                                  # Build for x86-64-v3 (default)"
	@echo "  make build GOAMD64=v1                       # Build for baseline x86-64 (max compat)"
	@echo "  make build-cross GOAMD64=v2                 # Cross-compile with x86-64-v2"
	@echo "  make release VERSION=v1.0.0 RELEASE_NOTES_FILE=release-notes.md  # Tag and push v1.0.0"
	@echo "  make release-bump TYPE=minor RELEASE_NOTES_FILE=release-notes.md  # Bump minor version"
	@echo "  make release-bump TYPE=minor RELEASE_NOTES_FILE=release-notes.md PRERELEASE=alpha  # Start/continue alpha stream"
	@echo "  make release-bump TYPE=minor RELEASE_NOTES_FILE=release-notes.md PROMOTE=1  # Promote prerelease to stable"
	@echo "  make release-bump TYPE=patch RELEASE_NOTES_FILE=release-notes.md DRY_RUN=1  # Preview next patch version"
	@echo "  make mutation-pr MUTATION_MODULE=root MUTATION_BASE_REF=origin/main  # PR mutation scan"
	@echo "  make mutation-rerun MUTATION_MUTANT_ID=<id>  # Focus one survivor"
