include ./Makefile.Common

BASE_SPACE:=$(shell pwd)
BUILD_SPACE:=$(BASE_SPACE)/build
BUILDTAGS ?= remove_all_resourcedetection_detectors,enable_detector_env,enable_detector_aws_lambda
BUCKET_NAME:=lambda-artifacts-$(shell dd if=/dev/random bs=8 count=1 2>/dev/null | od -An -tx1 | tr -d ' \t\n')
LAYER_NAME:=otel-collector
OTELCOL_VERSION=$(shell cat VERSION)
GIT_SHA=$(shell git rev-parse HEAD)
GOARCH ?= amd64
GOBUILD=GO111MODULE=on CGO_ENABLED=0 installsuffix=cgo go build -trimpath$(if ${BUILDTAGS}, -tags "${BUILDTAGS}",)
BUILD_INFO_IMPORT_PATH=main

LDFLAGS=-ldflags "-s -w -X $(BUILD_INFO_IMPORT_PATH).GitHash=$(GIT_SHA) -X $(BUILD_INFO_IMPORT_PATH).Version=$(OTELCOL_VERSION) \
-X github.com/open-telemetry/opentelemetry-collector-contrib/exporter/awsxrayexporter.collectorDistribution=opentelemetry-collector-lambda"

TOOLS_MOD_DIR := ../go/internal/tools
ALL_GO_MOD_DIRS := $(shell find . -type f -name 'go.mod' -exec dirname {} \; | sort)
OTEL_GO_MOD_DIRS := $(filter-out $(TOOLS_MOD_DIR), $(ALL_GO_MOD_DIRS))
GOMODULES = $(OTEL_GO_MOD_DIRS) $(PWD)

# Define a delegation target for each module
.PHONY: $(GOMODULES)
$(GOMODULES):
	@echo "Running target '$(TARGET)' in module '$@'"
	$(MAKE) -C $@ $(TARGET)

# Triggers each module's delegation target
.PHONY: for-all-target
for-all-target: $(GOMODULES)

.PHONY: clean
clean:
	rm -rf build/

.PHONY: build
build: clean set-otelcol-version
	@echo Building otel collector extension, $(shell go version)
	mkdir -p $(BUILD_SPACE)/extensions
	GOOS=linux GOARCH=$(GOARCH) $(GOBUILD) $(LDFLAGS) -o $(BUILD_SPACE)/extensions .

.PHONY: package
package: build
	@echo Package zip file for collector extension layer
	mkdir -p $(BUILD_SPACE)/collector-config
	cp config* $(BUILD_SPACE)/collector-config
	cd $(BUILD_SPACE) && zip -r opentelemetry-collector-layer-$(GOARCH).zip collector-config extensions

.PHONY: publish
publish:
	aws lambda publish-layer-version --layer-name $(LAYER_NAME) --zip-file fileb://$(BUILD_SPACE)/opentelemetry-collector-layer-$(GOARCH).zip --compatible-runtimes nodejs22.x nodejs24.x nodejs26.x java11 java17 java21 java25 python3.11 python3.12 python3.13 python3.14 python3.15 --query 'LayerVersionArn' --output text

.PHONY: publish-layer
publish-layer: package
	@echo Publishing collector extension layer...
	aws lambda publish-layer-version --layer-name $(LAYER_NAME) --zip-file fileb://$(BUILD_SPACE)/opentelemetry-collector-layer-$(GOARCH).zip --compatible-runtimes nodejs22.x nodejs24.x nodejs26.x java11 java17 java21 java25 python3.11 python3.12 python3.13 python3.14 python3.15 --query 'LayerVersionArn' --output text
	@echo OpenTelemetry Collector layer published.

.PHONY: set-otelcol-version
set-otelcol-version:
	@OTELCOL_VERSION=$$(grep "go.opentelemetry.io/collector/otelcol v" go.mod | awk '{print $$2; exit}'); \
	echo $$OTELCOL_VERSION > VERSION; \

.PHONY: gotidy
gotidy:
	@$(MAKE) for-all-target TARGET="tidy"

.PHONY: gogenerate
gogenerate: TARGET=generate
gogenerate: $(filter-out .,$(GOMODULES))

.PHONY: gotest
gotest:
	@$(MAKE) for-all-target TARGET="test"

.PHONY: addlicense
addlicense: install-tools
	cd $(TOOLS_MOD_DIR) && git ls-files -z --cached --others --exclude-standard -- '../../../collector/*.go' | \
		xargs -0 env GOWORK=off $(GOCMD) tool addlicense -c "The OpenTelemetry Authors" -y ""

.PHONY: goporto
goporto:
	GOWORK=off $(GOCMD) -C $(TOOLS_MOD_DIR) tool porto -w --include-internal ../../../collector

.PHONY: checkapi
checkapi:
	GOWORK=off $(GOCMD) -C $(TOOLS_MOD_DIR) tool checkapi -folder $(BASE_SPACE) -config $(BASE_SPACE)/.checkapi.yaml

APIDIFF_BASE ?= origin/main
APIDIFF_MODULE := confmap/converter/disablequeuedretryconverter
APIDIFF := $(GOCMD) tool -modfile="$(BASE_SPACE)/$(TOOLS_MOD_DIR)/go.mod" apidiff -m

.PHONY: apidiff
apidiff:
	@set -e; \
	export GOWORK=off; \
	tmp=$$(mktemp -d); \
	trap 'rm -rf "$$tmp"' EXIT; \
	git archive "$(APIDIFF_BASE)" $(APIDIFF_MODULE) | tar -x -C "$$tmp"; \
	(cd "$$tmp/$(APIDIFF_MODULE)" && $(APIDIFF) -w "$$tmp/base.api" .); \
	$(GOCMD) -C "$$tmp/$(APIDIFF_MODULE)" list -f '{{.ImportPath}} {{.Name}}' . > "$$tmp/base.pkg"; \
	cd $(APIDIFF_MODULE); \
	$(GOCMD) list -f '{{.ImportPath}} {{.Name}}' . > "$$tmp/current.pkg"; \
	diff -u "$$tmp/base.pkg" "$$tmp/current.pkg"; \
	$(APIDIFF) -incompatible "$$tmp/base.api" . > "$$tmp/changes"; \
	cat "$$tmp/changes"; \
	test ! -s "$$tmp/changes"

.PHONY: crosslink
crosslink: install-tools
	crosslink --root=$(BASE_SPACE) --prune

.PHONY: golint
golint: install-tools
	@$(MAKE) for-all-target TARGET="lint"

.PHONY: goimports
goimports:
	cd $(TOOLS_MOD_DIR) && $(GOCMD) build -o "$(BUILD_SPACE)/goimports" golang.org/x/tools/cmd/goimports
	# Leave generated files as emitted by mdatagen.
	git grep --untracked --exclude-standard -zL '^// Code generated .* DO NOT EDIT\.$$' -- '*.go' | \
		xargs -0 "$(BUILD_SPACE)/goimports" -w -local github.com/open-telemetry/opentelemetry-lambda/collector

.PHONY: gofmt
gofmt:
	@$(MAKE) for-all-target TARGET="fmt"

.PHONY: govulncheck
govulncheck:
	# Build the scanner for the host, then scan the collector for the target architecture.
	govulncheck="$$(GOOS=$(shell $(GOCMD) env GOHOSTOS) GOARCH=$(shell $(GOCMD) env GOHOSTARCH) \
		GOWORK=off $(GOCMD) -C $(TOOLS_MOD_DIR) tool -n govulncheck)" && \
		GOOS=linux GOARCH=$(GOARCH) "$$govulncheck"$(if ${BUILDTAGS}, -tags "${BUILDTAGS}",) ./...

# Generates go.mod and go.sum from ocb-manifest.yaml. The builder always writes main.go and
# the other Go files of a distribution too, so they are discarded afterwards. Remove that
# cleanup once the builder can skip generating them. The go and toolchain versions of go.mod
# are kept.
.PHONY: ocbgenerate
ocbgenerate: GO_DIRECTIVE := $(shell sed -n 's/^go //p' go.mod)
ocbgenerate: GO_TOOLCHAIN := $(shell sed -n 's/^toolchain //p' go.mod)
ocbgenerate: install-tools
	GOOS=linux GOWORK=off GOARCH=$(GOARCH) $(shell go env GOPATH)/bin/builder --config=ocb-manifest.yaml --skip-compilation
	git checkout -- main.go
	rm -f components.go main_others.go main_windows.go
	go mod edit -go=$(GO_DIRECTIVE) $(if $(GO_TOOLCHAIN),-toolchain=$(GO_TOOLCHAIN))
	$(MAKE) tidy

.PHONY: install-tools
install-tools:
	GOWORK=off $(GOCMD) -C $(TOOLS_MOD_DIR) install tool
