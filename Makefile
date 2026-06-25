BINARY     := bin/talos-ui
GO         := go
WEB_DIR    := web
APP_BUNDLE := bin/Talos UI.app
DESKTOP_TAGS := production

# Release version (drives the updater's CurrentVersion and the GitHub tag).
# Bump this before building a new release so installed apps detect the update.
VERSION    := 0.1.5

# Auto-update configuration baked into the desktop binary (Finder-launched apps
# don't inherit shell env, so these must be compiled in via -ldflags -X).
UPDATE_REPO   ?= nicholaspearson/Talos-UI
UPDATE_PUBKEY ?=

# --- macOS Developer ID signing / notarization (provide via environment) ---
#   CODESIGN_IDENTITY  "Developer ID Application: Your Name (TEAMID)"
#   NOTARY_PROFILE     notarytool keychain profile name, created once with:
#                        xcrun notarytool store-credentials "<profile>" \
#                          --apple-id you@example.com --team-id TEAMID
CODESIGN_IDENTITY ?=
NOTARY_PROFILE    ?=
ENTITLEMENTS      := build/darwin/entitlements.plist
DIST_ZIP          := bin/Talos-UI-darwin-arm64.zip
CHECKSUMS         := bin/checksums.txt

# Zip command for the distributable bundle. --norsrc --noextattr suppress the
# AppleDouble "._*" entries ditto otherwise embeds for extended attributes.
# Those entries are invisible to Apple's `ditto -x` (manual download) but the
# in-app updater extracts with Go's archive/zip, which materialises them as
# stray files inside the bundle, breaking the code-signature seal → the updated
# app fails Gatekeeper with "is damaged and can't be opened". Stripping them is
# safe: the only xattr present is the incidental com.apple.provenance, and the
# notarization staple lives in the signature, not in xattrs.
DITTO_ZIP         := /usr/bin/ditto --norsrc --noextattr -c -k --keepParent

DESKTOP_LDFLAGS := -s -w -X main.appVersion=$(VERSION) -X main.updateRepo=$(UPDATE_REPO) -X main.updatePubKey=$(UPDATE_PUBKEY)

# --- Linux desktop build (GTK3 + WebKit2GTK 4.1, native amd64) ---
# Requires: build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
# The "gtk3" tag selects Wails' gtk+-3.0/webkit2gtk-4.1 cgo path; without it the
# default path wants gtk4/webkitgtk-6.0. Auto-update is intentionally not wired
# on Linux, so no -X main.updateRepo/updatePubKey ldflags (those vars are
# darwin-only).
DESKTOP_TAGS_LINUX    := production gtk3
DESKTOP_LDFLAGS_LINUX := -s -w -X main.appVersion=$(VERSION)
LINUX_BIN             := bin/talos-ui-desktop-linux-amd64

.PHONY: all dev build web test lint clean docker run-mock desktop desktop-run desktop-run-linux desktop-linux desktop-check-linux desktop-sign desktop-notarize desktop-dist desktop-checksums desktop-release desktop-publish icon

all: build

## build: build the web UI then the single self-contained binary
build: web
	$(GO) build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/talos-ui

## web: install deps (if needed) and build the frontend into web/dist
web:
	cd $(WEB_DIR) && npm install --no-fund --no-audit && npm run build

## dev: run backend (mock mode) and vite dev server with API proxy
dev:
	@trap 'kill 0' EXIT; \
	MOCK_MODE=true TALOS_UI_LISTEN=:8080 $(GO) run ./cmd/talos-ui & \
	cd $(WEB_DIR) && npm run dev

## run-mock: run the built binary against fixture data
run-mock: build
	MOCK_MODE=true ./$(BINARY)

## icon: (re)generate build/darwin/icon.icns from the icon source (icon.png or icon.svg)
icon: build/darwin/icon.icns

build/darwin/icon.icns: build/darwin/icon.png build/darwin/icon.svg build/darwin/make-icns.sh
	bash build/darwin/make-icns.sh

## desktop: build the native macOS .app bundle (single-user, embeds the UI)
desktop: web build/darwin/icon.icns
	CGO_ENABLED=1 $(GO) build -tags "$(DESKTOP_TAGS)" -trimpath -ldflags="$(DESKTOP_LDFLAGS)" \
		-o "$(APP_BUNDLE)/Contents/MacOS/talos-ui-desktop" ./cmd/talos-ui-desktop
	mkdir -p "$(APP_BUNDLE)/Contents/Resources"
	cp build/darwin/Info.plist "$(APP_BUNDLE)/Contents/Info.plist"
	cp build/darwin/icon.icns "$(APP_BUNDLE)/Contents/Resources/icon.icns"
	@echo "built $(APP_BUNDLE) (v$(VERSION), updates: $(UPDATE_REPO))"

## desktop-run: build the frontend and run the desktop app from source (dev, macOS)
desktop-run: web
	CGO_ENABLED=1 $(GO) run ./cmd/talos-ui-desktop

## desktop-linux: build the native Linux desktop binary (GTK3 + WebKit2GTK 4.1)
desktop-linux: web
	CGO_ENABLED=1 GOOS=linux GOARCH=amd64 $(GO) build -tags "$(DESKTOP_TAGS_LINUX)" \
		-trimpath -ldflags="$(DESKTOP_LDFLAGS_LINUX)" \
		-o $(LINUX_BIN) ./cmd/talos-ui-desktop
	@echo "built $(LINUX_BIN) (v$(VERSION))"

## desktop-run-linux: build the frontend and run the desktop app from source (dev, Linux)
desktop-run-linux: web
	CGO_ENABLED=1 $(GO) run -tags "gtk3" ./cmd/talos-ui-desktop

## desktop-check-linux: preflight GTK/WebKit deps, then vet the Linux desktop build
desktop-check-linux:
	@pkg-config --exists gtk+-3.0 webkit2gtk-4.1 gdk-3.0 || { \
		echo "error: missing GTK3/WebKit2GTK dev packages — install: build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev"; \
		exit 1; }
	CGO_ENABLED=1 $(GO) vet -tags "$(DESKTOP_TAGS_LINUX)" ./cmd/talos-ui-desktop

## desktop-sign: codesign the .app with Developer ID + hardened runtime
desktop-sign:
	@test -n "$(CODESIGN_IDENTITY)" || { echo "error: CODESIGN_IDENTITY is not set (Developer ID Application identity)"; exit 1; }
	codesign --force --options runtime --timestamp \
		--entitlements "$(ENTITLEMENTS)" \
		--sign "$(CODESIGN_IDENTITY)" "$(APP_BUNDLE)"
	codesign --verify --deep --strict --verbose=2 "$(APP_BUNDLE)"

## desktop-notarize: zip, submit to Apple notary service, then staple the ticket
desktop-notarize:
	@test -n "$(NOTARY_PROFILE)" || { echo "error: NOTARY_PROFILE is not set (notarytool keychain profile)"; exit 1; }
	$(DITTO_ZIP) "$(APP_BUNDLE)" "$(DIST_ZIP)"
	xcrun notarytool submit "$(DIST_ZIP)" --keychain-profile "$(NOTARY_PROFILE)" --wait
	xcrun stapler staple "$(APP_BUNDLE)"
	@# Re-zip so the distributable archive contains the stapled bundle.
	$(DITTO_ZIP) "$(APP_BUNDLE)" "$(DIST_ZIP)"
	@echo "notarized + stapled → $(DIST_ZIP)"

## desktop-dist: full pipeline — build, sign, notarize, staple, and zip for release
desktop-dist: desktop desktop-sign desktop-notarize

## desktop-checksums: write a SHA-256 sidecar the updater verifies downloads against
desktop-checksums:
	cd bin && shasum -a 256 "$(notdir $(DIST_ZIP))" > "$(notdir $(CHECKSUMS))"
	@echo "wrote $(CHECKSUMS)"

## desktop-release: produce signed+notarized artifacts ready to upload to a GitHub release
desktop-release: desktop-dist desktop-checksums
	@echo ""
	@echo "Release v$(VERSION) artifacts ready:"
	@echo "  $(DIST_ZIP)"
	@echo "  $(CHECKSUMS)"

## desktop-publish: full automated release — build, sign, notarize, tag, and
## publish a GitHub release with the artifacts attached. Requires the GitHub CLI
## (`gh`) authenticated (`gh auth login`) plus CODESIGN_IDENTITY + NOTARY_PROFILE.
desktop-publish: desktop-release
	@command -v gh >/dev/null || { echo "error: gh (GitHub CLI) not installed — run: brew install gh"; exit 1; }
	@gh auth status >/dev/null 2>&1 || { echo "error: gh not authenticated — run: gh auth login"; exit 1; }
	@echo "==> tagging v$(VERSION)"
	@git rev-parse "v$(VERSION)" >/dev/null 2>&1 || git tag -a "v$(VERSION)" -m "Talos UI v$(VERSION)"
	git push origin "v$(VERSION)"
	@echo "==> creating GitHub release v$(VERSION) on $(UPDATE_REPO)"
	gh release create "v$(VERSION)" "$(DIST_ZIP)" "$(CHECKSUMS)" \
		--repo "$(UPDATE_REPO)" \
		--title "Talos UI v$(VERSION)" \
		--generate-notes
	@echo ""
	@echo "published v$(VERSION) → https://github.com/$(UPDATE_REPO)/releases/tag/v$(VERSION)"
	@echo "Installed apps with version < $(VERSION) will now auto-update."

## test: run Go tests (race) and the frontend type-check
test:
	$(GO) test -race ./...
	cd $(WEB_DIR) && npx tsc -b --noEmit

## lint: go vet + tsc
lint:
	$(GO) vet ./...
	cd $(WEB_DIR) && npx tsc -b --noEmit

## docker: build the container image
docker:
	docker build -f deploy/Dockerfile -t talos-ui:latest .

clean:
	rm -rf bin $(WEB_DIR)/dist $(WEB_DIR)/node_modules
	git checkout -- $(WEB_DIR)/dist 2>/dev/null || true
