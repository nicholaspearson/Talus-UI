//go:build darwin

package main

import (
	"encoding/base64"
	"log/slog"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

// Build-time update configuration. These are baked into the binary via
// -ldflags "-X main.<name>=..." (see the Makefile) because a Finder-launched
// .app does NOT inherit shell environment variables — so env vars only work
// for `make desktop-run` during development, never in a distributed bundle.
var (
	// updateRepo is the GitHub "owner/repo" that publishes release assets.
	// Empty disables auto-updates entirely.
	updateRepo = "nicholaspearson/Talos-UI"

	// updatePubKey is an optional base64-encoded ed25519 public key. When set,
	// release signatures are verified against it. When empty, integrity rests
	// on the checksums sidecar (digest check) plus the Developer ID signature
	// and HTTPS transport.
	updatePubKey = ""
)

// updateChecksumsAsset is the sibling asset the GitHub provider fetches to
// verify the downloaded artifact's SHA-256. Published by `make desktop-release`.
const updateChecksumsAsset = "checksums.txt"

// setupUpdater wires GitHub-Releases-backed auto-updates. The repo defaults to
// the baked-in value but can be overridden at dev time with TALOS_UI_UPDATE_REPO
// (e.g. to test against a fork). With no repo configured, updates stay disabled
// and the app runs normally.
func setupUpdater(app *application.App, log *slog.Logger) {
	repo := env("TALOS_UI_UPDATE_REPO", updateRepo)
	if repo == "" {
		return
	}

	provider, err := github.New(github.Config{
		Repository:    repo,
		ChecksumAsset: updateChecksumsAsset,
	})
	if err != nil {
		log.Warn("updater disabled: invalid GitHub provider config", slog.Any("err", err))
		return
	}

	cfg := updater.Config{
		CurrentVersion: appVersion,
		Providers:      []updater.Provider{provider},
		CheckInterval:  6 * time.Hour,
	}
	if updatePubKey != "" {
		raw, err := base64.StdEncoding.DecodeString(updatePubKey)
		if err != nil {
			log.Warn("ignoring updatePubKey: not valid base64", slog.Any("err", err))
		} else {
			cfg.PublicKey = raw
		}
	}

	if err := app.Updater.Init(cfg); err != nil {
		log.Warn("updater init failed", slog.Any("err", err))
	}
}

