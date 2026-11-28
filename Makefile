# Fedora/Ubuntu 24+ ship WebKitGTK 4.1, which Wails v2 selects with this tag.
TAGS ?= webkit2_41

# Version info shown in Help › About. BUILD is the git commit count when
# building from a git checkout, otherwise a UTC timestamp.
VERSION := $(shell cat VERSION)
BUILD   ?= $(shell git rev-list --count HEAD 2>/dev/null || date -u +%Y%m%d.%H%M)
COMMIT  := $(shell git rev-parse --short=12 HEAD 2>/dev/null)
DATE    := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -X main.version=$(VERSION) -X main.buildNumber=$(BUILD) -X main.commit=$(COMMIT) -X main.buildDate=$(DATE)

APP_ID  := io.github.mr0xb.Sheetsmith
NFPM    ?= go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.0

.PHONY: dev build test check browserdev deps packages flatpak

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

packages: build  ## .rpm and .deb in build/bin/ (build/linux/nfpm.yaml)
	sh build/linux/stamp-metainfo.sh build/linux/$(APP_ID).metainfo.xml build/bin/$(APP_ID).metainfo.xml $(VERSION)
	VERSION=$(VERSION) $(NFPM) package -f build/linux/nfpm.yaml -p rpm -t build/bin/
	VERSION=$(VERSION) $(NFPM) package -f build/linux/nfpm.yaml -p deb -t build/bin/

flatpak:      ## Flatpak bundle build/bin/sheetsmith.flatpak (needs flatpak-builder)
	printf 'BUILD=%s\nCOMMIT=%s\nDATE=%s\n' "$(BUILD)" "$(COMMIT)" "$(DATE)" > build/flatpak/buildinfo.env
	flatpak-builder --user --install-deps-from=flathub --force-clean --repo=build/flatpak/repo \
		build/flatpak/app build/flatpak/$(APP_ID).yml
	mkdir -p build/bin
	flatpak build-bundle --runtime-repo=https://flathub.org/repo/flathub.flatpakrepo \
		build/flatpak/repo build/bin/sheetsmith.flatpak $(APP_ID)
