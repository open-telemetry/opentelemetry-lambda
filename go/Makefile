GOCMD ?= go

TOOLS_MOD_DIR := ./internal/tools
MODULE_DIR := ./functions/sample

export PATH := $(shell $(GOCMD) env GOPATH)/bin:$(PATH)

.PHONY: install-tools
install-tools:
	GOWORK=off $(GOCMD) -C $(TOOLS_MOD_DIR) install tool

.PHONY: gogenerate
gogenerate:
	GOWORK=off $(GOCMD) -C $(MODULE_DIR) generate ./...

.PHONY: addlicense
addlicense: install-tools
	cd $(TOOLS_MOD_DIR) && git ls-files -z --cached --others --exclude-standard -- '../../*.go' | \
		xargs -0 -r env GOWORK=off $(GOCMD) tool addlicense -c "The OpenTelemetry Authors" -y ""

.PHONY: crosslink
crosslink: install-tools
	crosslink --root=$(CURDIR) --prune

.PHONY: goimports
goimports:
	@tmp=$$(mktemp); trap 'rm -f "$$tmp"' EXIT; \
	$(GOCMD) -C $(TOOLS_MOD_DIR) build -o "$$tmp" golang.org/x/tools/cmd/goimports; \
	git grep --untracked --exclude-standard -zL '^// Code generated .* DO NOT EDIT\.$$' -- '*.go' | \
		xargs -0 -r "$$tmp" -w -local github.com/open-telemetry/opentelemetry-lambda/go

.PHONY: goporto
goporto:
	GOWORK=off $(GOCMD) -C $(TOOLS_MOD_DIR) tool porto -w --include-internal ../..

.PHONY: golint
golint: install-tools
	cd $(MODULE_DIR) && golangci-lint run

.PHONY: gotidy
gotidy:
	GOWORK=off $(GOCMD) -C $(MODULE_DIR) mod tidy -compat=1.21

.PHONY: gotest
gotest:
	GOWORK=off $(GOCMD) -C $(MODULE_DIR) test -race -timeout 120s ./...
