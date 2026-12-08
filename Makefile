VERSION ?= $(shell git describe --tags --always --dirty)
export VERSION
PKG := github.com/schadokar/munshiji
LDFLAGS := -X $(PKG)/internal/version.Version=$(VERSION)

.PHONY: up down test gen build cross catalogue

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

# Dev-time: rebuild catalogue/in/*.csv from live AMFI + catalogue/in/src. Commit the result.
catalogue:
	go run ./tools/catalogue
