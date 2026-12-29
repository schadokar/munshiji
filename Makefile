VERSION ?= $(shell git describe --tags --always --dirty)
export VERSION
PKG := github.com/schadokar/munshiji
LDFLAGS := -X $(PKG)/internal/version.Version=$(VERSION)

.PHONY: up down test gen build cross release-local install-test brew-test e2e e2e-fast demo-export docs-capture catalogue demo clean-db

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

# The six release targets (D-013). Static binaries: no cgo.
TARGETS := darwin/arm64 darwin/amd64 windows/amd64 windows/arm64 linux/amd64 linux/arm64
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
	# Git Bash on Windows has sha256sum but no shasum, and marks files "*name" (binary mode); install.ps1 wants "hash  name".
	cd dist && if command -v sha256sum >/dev/null 2>&1; then sha256sum *.tar.gz *.zip; else shasum -a 256 *.tar.gz *.zip; fi | sed 's/ \*/  /' > checksums.txt

# Install script check (D-096) on macOS/Linux; CI runs tests/install/test.ps1 on Windows.
install-test:
	$(MAKE) release-local VERSION=v0.0.0-ci
	sh tests/install/test.sh

# Homebrew formula (D-098; parked until phase 3, D-100): render checks, then a real brew install from a local tap. macOS or Linux with brew.
brew-test:
	sh tests/homebrew/test.sh
	$(MAKE) release-local VERSION=v0.0.0-ci
	sh tests/homebrew/brew-test.sh

# Browser and visual tests (D-056): Playwright in Chromium, Firefox and WebKit against the real binary.
# Node is a dev-only tool; nothing under tests/e2e is embedded. "make e2e UPDATE=1" rewrites the screenshot baselines.
e2e:
	cd tests/e2e && npm ci && npx playwright install --with-deps chromium firefox webkit && npx playwright test $(if $(UPDATE),--update-snapshots)

# Iteration loop: Chromium only, failures only, stop at the first one. "make e2e-fast SPEC=specs/<page>.spec.ts".
# No UPDATE here: baselines are rewritten once, for all three browsers, with "make e2e UPDATE=1".
e2e-fast:
	cd tests/e2e && { [ -d node_modules ] || npm ci; } && npx playwright install chromium >/dev/null && npx playwright test $(SPEC) --project=chromium --reporter=line -x

# Static /demo copy of the app running as `munshiji demo` (D-107): crawls it, writes build/docs/demo/, then checks it.
demo-export:
	cd tests/e2e && { [ -d node_modules ] || npm ci; } && npx playwright install chromium >/dev/null && npx playwright test -c docs/docs.config.ts export.spec.ts verify.spec.ts

# Docs screenshots and the check-in clip: build/docs/media/.
docs-capture:
	cd tests/e2e && { [ -d node_modules ] || npm ci; } && npx playwright install chromium >/dev/null && npx playwright test -c docs/docs.config.ts capture.spec.ts

# Dev-time: rebuild catalogue/in/*.csv from live AMFI + catalogue/in/src. Commit the result.
catalogue:
	go run ./tools/catalogue

# Local run preloaded with the dummy workbook (local/munshiji-import.xlsx, git-ignored; D-061 import tool).
# Wipes $(DEMO_DATA) on every run, serves on $(DEMO_ADDR), signs in as $(DEMO_USER) / $(DEMO_PASS). Ctrl-C stops.
DEMO_DATA ?= data/demo
DEMO_ADDR ?= 127.0.0.1:7071
DEMO_USER ?= demo
DEMO_PASS ?= demo1234
DEMO_XLSX ?= local/munshiji-import.xlsx

demo: build
	@[ -f $(DEMO_XLSX) ] || { echo "missing $(DEMO_XLSX)"; exit 1; }
	rm -rf $(DEMO_DATA) && mkdir -p $(DEMO_DATA)
	@MUNSHIJI_DATA_DIR=$(DEMO_DATA) MUNSHIJI_ADDR=$(DEMO_ADDR) MUNSHIJI_NO_BROWSER=1 bin/munshiji serve & pid=$$!; \
	  trap 'kill $$pid 2>/dev/null; wait $$pid 2>/dev/null' EXIT INT TERM; \
	  for i in $$(seq 50); do curl -sf -o /dev/null http://$(DEMO_ADDR)/setup && break; sleep 0.2; done; \
	  xlsx=$$(cd $(dir $(DEMO_XLSX)) && pwd)/$(notdir $(DEMO_XLSX)); \
	  (cd local/import && echo '$(DEMO_PASS)' | go run . import -url http://$(DEMO_ADDR) -user $(DEMO_USER) $$xlsx) || exit 1; \
	  echo "demo ready: http://$(DEMO_ADDR)  login $(DEMO_USER) / $(DEMO_PASS)"; \
	  open http://$(DEMO_ADDR) 2>/dev/null || xdg-open http://$(DEMO_ADDR) 2>/dev/null || true; \
	  wait $$pid

# Clean slate after the demo: deletes data/demo and the app's own data, so the next start shows setup again.
# DATA_DIR is where `bin/munshiji serve` keeps data (internal/config): MUNSHIJI_DATA_DIR, else the OS config dir.
# For the docker data: `make down`, then `make clean-db DATA_DIR=~/munshiji-data`.
# backups/ are kept. Asks first (YES=1 skips); refuses while an app has the data open.
OS_CONFIG_DIR := $(if $(filter Darwin,$(shell uname -s)),$(HOME)/Library/Application Support,$(or $(XDG_CONFIG_HOME),$(HOME)/.config))
DATA_DIR ?= $(or $(MUNSHIJI_DATA_DIR),$(OS_CONFIG_DIR)/munshiji)

clean-db:
	@for d in "$(DEMO_DATA)" "$(DATA_DIR)"; do \
	  if [ -e "$$d/munshiji.lock" ] && lsof -t "$$d/munshiji.lock" >/dev/null 2>&1; then \
	    echo "an app is running on $$d; stop it first (Ctrl-C, or make down)"; exit 1; fi; \
	done
	@echo "This deletes all data in:"; echo "  $(DEMO_DATA)"; echo "  $(DATA_DIR)  (backups/ kept)"
	@[ "$(YES)" = 1 ] || { printf 'Type yes to continue: '; read a; [ "$$a" = yes ] || { echo aborted; exit 1; }; }
	rm -rf "$(DEMO_DATA)"
	@if [ -d "$(DATA_DIR)" ]; then find "$(DATA_DIR)" -mindepth 1 -maxdepth 1 ! -name backups -exec rm -rf {} +; fi
	@echo "clean. Start with: bin/munshiji serve (or make up); the first visit shows setup."
