SHELL := /bin/bash
BIN := bin/terraplus
# Providers downloaded by the integration test, kept between runs.
PLUGIN_CACHE ?= $(HOME)/.cache/terraplus-test/plugins

PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.DEFAULT_GOAL := help
.PHONY: help setup build fmt test integration check dist clean

help: ## Show available targets
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  %-12s %s\n", $$1, $$2}'

setup: ## Enable the git hooks (once per clone)
	git config core.hooksPath .githooks

build: ## Build the CLI into bin/
	go build -o $(BIN) ./cmd/terraplus

fmt: ## Format the code
	gofmt -w cmd internal test

test: ## Run the unit tests (no Terraform needed)
	go test ./...

integration: ## Run against a real Terraform and provider (needs terraform in PATH and network)
	@mkdir -p "$(PLUGIN_CACHE)"
	TF_PLUGIN_CACHE_DIR="$(PLUGIN_CACHE)" TF_PLUGIN_CACHE_MAY_BREAK_DEPENDENCY_LOCK_FILE=1 go test -count=1 -tags integration ./test

check: ## What CI runs, except the integration test
	@files=$$(gofmt -l cmd internal test); if [ -n "$$files" ]; then echo "not formatted:"; echo "$$files"; exit 1; fi
	go mod tidy -diff
	go vet -tags integration ./...
	go test -race ./...
	go build -o $(BIN) ./cmd/terraplus
	@echo "All checks passed"

dist: ## Build the release archives into dist/ (needs GNU tar and sha256sum)
	rm -rf dist && mkdir -p dist
	./scripts/third-party-licenses.sh > dist/THIRD_PARTY_LICENSES
	@set -e; for p in $(PLATFORMS); do \
		name=terraplus_$${p%/*}_$${p#*/}; mkdir dist/$$name; \
		CGO_ENABLED=0 GOOS=$${p%/*} GOARCH=$${p#*/} go build -trimpath -ldflags '-s -w' -o dist/$$name/terraplus ./cmd/terraplus; \
		cp LICENSE README.md dist/THIRD_PARTY_LICENSES dist/$$name/; \
		tar -C dist --owner=0 --group=0 --numeric-owner -czf dist/$$name.tar.gz $$name; \
		rm -r dist/$$name; echo "dist/$$name.tar.gz"; \
	done
	rm dist/THIRD_PARTY_LICENSES
	cd dist && sha256sum *.tar.gz > checksums.txt

clean: ## Remove build outputs
	rm -rf bin dist coverage.out
