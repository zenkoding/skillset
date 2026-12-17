# Local development tasks for skillset: install the binary from this checkout,
# and build, lint and test the code. The binary itself installs and manages
# sets; end users start from the README.

SHELL := /bin/bash
.DEFAULT_GOAL := help

# Colors for output. Real escape bytes, because macOS bash's builtin echo
# prints \033 literally.
BLUE := $(shell printf '\033[0;34m')
GREEN := $(shell printf '\033[0;32m')
YELLOW := $(shell printf '\033[1;33m')
NC := $(shell printf '\033[0m')

.PHONY: help install git-setup shared repo-skills check-docs check-versions build lint test test/go test/json validate

# Sandboxed tool binaries (version-pinned, never pollutes system PATH)
BIN_DIR := target
GOLANGCI_LINT_VERSION := 2.15.0
GOLANGCI_LINT_BINARY  := $(BIN_DIR)/golangci-lint-$(GOLANGCI_LINT_VERSION)

$(GOLANGCI_LINT_BINARY):
	@mkdir -p $(BIN_DIR)
	curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/v$(GOLANGCI_LINT_VERSION)/install.sh | sh -s -- -b $(BIN_DIR) v$(GOLANGCI_LINT_VERSION)
	@mv $(BIN_DIR)/golangci-lint $@

help: ## Show this help message
	@echo "$(BLUE)skillset - Available Targets$(NC)"
	@echo ""
	@grep -E '^[a-zA-Z/_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  $(GREEN)%-20s$(NC) %s\n", $$1, $$2}'
	@echo ""
	@echo "Local development:"
	@echo "  $(YELLOW)Install binary:$(NC)  make install"
	@echo "  $(YELLOW)Try the catalog:$(NC) see docs/contributing/local-dev.md"
	@echo "  $(YELLOW)Before a PR:$(NC)     make validate"
	@echo ""

install: ## Install the skillset binary from this checkout
	@go install ./cmd/skillset
	@gobin="$$(go env GOBIN)"; echo "$(GREEN)✓$(NC) Installed $${gobin:-$$(go env GOPATH)/bin}/skillset"

git-setup: ## Use the repo's commit template and commit-msg hook in this clone
	@root="$$(dirname "$$(git rev-parse --path-format=absolute --git-common-dir)")"; \
	git config commit.template "$$root/.gitmessage"; \
	git config core.hooksPath "$$root/.githooks"
	@echo "$(GREEN)✓$(NC) Commit template and hooks configured"

build: ## Build all Go packages
	@echo "$(BLUE)Building Go packages...$(NC)"
	@go build ./...
	@echo "$(GREEN)✓$(NC) Go build passed"

lint: $(GOLANGCI_LINT_BINARY) ## Run golangci-lint (sandboxed install)
	@echo "$(BLUE)Running golangci-lint...$(NC)"
	@$(GOLANGCI_LINT_BINARY) run ./...
	@echo "$(GREEN)✓$(NC) Lint passed"

test: test/go test/json ## Run all tests

test/go: ## Run all Go tests
	@echo "$(BLUE)Running Go tests...$(NC)"
	@go test ./...
	@echo "$(GREEN)✓$(NC) Go tests passed"

test/json: ## Validate all JSON config files
	@echo "$(BLUE)Validating JSON configs...$(NC)"
	@failed=0; \
	for f in $$(find config/ -name '*.json' -type f 2>/dev/null); do \
		if ! jq empty "$$f" 2>/dev/null; then \
			echo "Error: Invalid JSON: $$f"; \
			failed=1; \
		fi; \
	done; \
	if [ "$$failed" -eq 1 ]; then exit 1; fi
	@echo "$(GREEN)✓$(NC) JSON validation passed"

shared: ## Copy each config/shared reference into the skills that link it
	@go test ./internal/catalog -run TestSharedCopiesCurrent -count=1 -update
	@echo "$(GREEN)✓$(NC) Shared reference copies written"

# Keep Go's build cache and local telemetry counters out of HOME too.
repo-skills: ## Regenerate committed skills, instructions and hooks from the working tree
	@GOCACHE="$(abspath $(BIN_DIR)/go-build)" TEST_TELEMETRY_DIR="$(abspath $(BIN_DIR)/go-telemetry)" \
		GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local go test ./internal/catalog -run '^TestRepoSkillsCurrent$$' -count=1 -update
	@echo "$(GREEN)✓$(NC) Repo-scoped skills regenerated"

check-versions: ## Fail when a set changed since origin/main without a version bump
	@go run ./scripts/check-set-versions
	@echo "$(GREEN)✓$(NC) Set versions bumped where needed"

check-docs: ## Verify harness docs are free of drift-prone counts/stamps
	@./scripts/check-doc-rot.sh

validate: lint build test check-docs check-versions ## Run full verification pipeline (lint + build + test + doc-rot guard + set versions)
	@echo "$(GREEN)✓ All checks passed$(NC)"
