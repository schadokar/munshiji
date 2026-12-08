VERSION ?= $(shell git describe --tags --always --dirty)
export VERSION
PKG := github.com/schadokar/munshiji
LDFLAGS := -X $(PKG)/internal/version.Version=$(VERSION)

.PHONY: up down test gen build cross release-local e2e catalogue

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

# The five release targets (D-013). Static binaries: no cgo.
TARGETS := darwin/arm64 darwin/amd64 windows/amd64 linux/amd64 linux/arm64
REL_LDFLAGS := -s -w $(LDFLAGS)

# bin/munshiji_<version>_<os>_<arch>[.exe]
cross:
	@for t in $(TARGETS); do \
	  os=$${t%/*}; arch=$${t#*/}; ext=; [ $$os = windows ] && ext=.exe; \
	  echo "build $$os/$$arch"; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(REL_LDFLAGS)" -o bin/munshiji_$(VERSION)_$${os}_$${arch}$$ext ./cmd/munshiji || exit 1; \
	done

# Dry run of a release: dist/munshiji_<version>_<os>_<arch>.{tar.gz,zip} (binary, README, LICENSE) and checksums.txt.
release-local: cross
	rm -rf dist
	mkdir -p dist
	@for t in $(TARGETS); do \
	  os=$${t%/*}; arch=$${t#*/}; ext=; [ $$os = windows ] && ext=.exe; \
	  name=munshiji_$(VERSION)_$${os}_$${arch}; stage=dist/stage/$$name; \
	  mkdir -p $$stage; \
	  cp bin/$$name$$ext $$stage/munshiji$$ext; cp README.md LICENSE $$stage/; \
	  if [ $$os = windows ]; then (cd dist/stage && zip -qr ../$$name.zip $$name); \
	  else tar -C dist/stage -czf dist/$$name.tar.gz $$name; fi; \
	done
	rm -rf dist/stage
	cd dist && shasum -a 256 *.tar.gz *.zip > checksums.txt

# Browser suite (D-056); skips itself until tests/e2e exists.
e2e:
	@if [ -f tests/e2e/package.json ]; then cd tests/e2e && npm ci && npx playwright install --with-deps && npx playwright test; \
	else echo "tests/e2e not found: skipping the browser suite"; fi

# Dev-time: rebuild catalogue/in/*.csv from live AMFI + catalogue/in/src. Commit the result.
catalogue:
	go run ./tools/catalogue
