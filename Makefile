# Fedora/Ubuntu 24+ ship WebKitGTK 4.1, which Wails v2 selects with this tag.
TAGS ?= webkit2_41

# Version info shown in Help › About. BUILD is the git commit count when
# building from a git checkout, otherwise a UTC timestamp.
VERSION := $(shell cat VERSION)
BUILD   ?= $(shell git rev-list --count HEAD 2>/dev/null || date -u +%Y%m%d.%H%M)
COMMIT  := $(shell git rev-parse --short=12 HEAD 2>/dev/null)
DATE    := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -X main.version=$(VERSION) -X main.buildNumber=$(BUILD) -X main.commit=$(COMMIT) -X main.buildDate=$(DATE)

.PHONY: dev build test check browserdev deps

dev:          ## Run the desktop app with hot reload
	wails dev -tags $(TAGS) -ldflags "$(LDFLAGS)"

build:        ## Build a release binary into build/bin/
	wails build -tags $(TAGS) -clean -trimpath -ldflags "$(LDFLAGS)"

test:         ## Go unit tests (no WebKit needed)
	go test ./internal/...

check: test   ## Tests + vet + frontend type-check
	go vet ./internal/...
	GOOS=windows go vet .
	cd frontend && npm run check

browserdev:   ## Run the UI in a normal browser at http://127.0.0.1:34115 (no WebKit needed)
	cd frontend && npm install && npm run build
	go run -tags browserdev -ldflags "$(LDFLAGS)" .

deps:         ## Fedora system packages for building the desktop app
	sudo apt update && sudo apt install -y libwebkit2gtk-4.1-dev libgtk-3-dev pkg-config gcc
