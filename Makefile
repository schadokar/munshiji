VERSION ?= $(shell git describe --tags --always --dirty)
export VERSION
PKG := github.com/schadokar/munshiji
LDFLAGS := -X $(PKG)/internal/version.Version=$(VERSION)

.PHONY: up down test gen build cross catalogue e2e

up:
	docker compose up -d --build

down:
	docker compose down

test:
	go test ./...
	go vet ./...

gen:
	go tool sqlc generate

build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/munshiji ./cmd/munshiji

cross:
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o bin/munshiji-darwin-arm64 ./cmd/munshiji
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/munshiji-windows-amd64.exe ./cmd/munshiji
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o bin/munshiji-linux-arm64 ./cmd/munshiji

# Browser and visual tests (D-056): Playwright in Chromium, Firefox and WebKit against the real binary.
# Node is a dev-only tool; nothing under tests/e2e is embedded. "make e2e UPDATE=1" rewrites the screenshot baselines.
e2e:
	cd tests/e2e && npm ci && npx playwright install chromium firefox webkit && npx playwright test $(if $(UPDATE),--update-snapshots)

# Dev-time: rebuild catalogue/in/*.csv from live AMFI + catalogue/in/src. Commit the result.
catalogue:
	go run ./tools/catalogue
