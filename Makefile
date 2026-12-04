# Development tasks for Image Review. Run `make help` for the list.

BINARY  := image-review
PKG     := ./cmd/image-review
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

# App metadata for `fyne package`. It lives here rather than in FyneApp.toml
# because fyne rewrites that file (bumping the build number) on every run.
# APP_ID must match appID in cmd/image-review/main.go.
APP_NAME    := Image Review
APP_ID      := io.github.mlindwal.go-image-review
APP_VERSION ?= $(or $(shell git describe --tags --abbrev=0 2>/dev/null | sed -E 's/^v//; s/-.*//'),0.0.1)
APP_BUILD   ?= $(or $(shell git rev-list --count HEAD 2>/dev/null),1)

# Tools are pinned so every machine and CI run behaves the same.
FYNE        := go run fyne.io/tools/cmd/fyne@v1.7.3
STATICCHECK := go run honnef.co/go/tools/cmd/staticcheck@v0.8.2
GOVULNCHECK := go run golang.org/x/vuln/cmd/govulncheck@v1.8.0

.DEFAULT_GOAL := build
.PHONY: help build run test lint fmt screenshots package clean

help: ## Show this list
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "} {printf "  %-12s %s\n", $$1, $$2}'

build: ## Build bin/image-review
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) $(PKG)

run: build ## Build and open a folder: make run DIR=~/Pictures/shoot
	./bin/$(BINARY) $(DIR)

test: ## Run the tests with the race detector
	go test -race ./...

lint: ## Check formatting, go vet, staticcheck and known vulnerabilities
	@test -z "$$(gofmt -l .)" || { echo "Files need gofmt:"; gofmt -l .; exit 1; }
	go vet ./...
	$(STATICCHECK) ./...
	$(GOVULNCHECK) ./...

fmt: ## Format all Go code
	gofmt -w .

screenshots: ## Render the UI into docs/screenshots: make screenshots PHOTOS=dir
	@test -n "$(PHOTOS)" || { echo "usage: make screenshots PHOTOS=path/to/your/jpegs"; exit 1; }
	SCREENSHOT_DIR=$(CURDIR)/docs/screenshots PHOTOS_DIR=$(abspath $(PHOTOS)) \
		go test -run Screenshots -count=1 ./internal/ui

package: ## Build the app for this OS (.app, .exe or .tar.xz) into dist/
	@mkdir -p dist
	cd cmd/image-review && $(FYNE) package --release --name "$(APP_NAME)" --app-id $(APP_ID) \
		--icon ../../assets/Icon.png --app-version $(APP_VERSION) --app-build $(APP_BUILD)
	rm -rf "dist/$(APP_NAME)"*
	mv "cmd/image-review/$(APP_NAME)"* dist/

clean: ## Remove build output
	rm -rf bin dist
