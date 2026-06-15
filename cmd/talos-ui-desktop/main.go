//go:build darwin

// Command talos-ui-desktop runs Talos UI as a native macOS application on
// Wails v3.
//
// It reuses the exact same backend-for-frontend (REST + SSE) handler as the
// web server in cmd/talos-ui, served to a WKWebView through the Wails asset
// server. A small middleware adapts the webview ResponseWriter so that
// Server-Sent Events keep working (see desktopRW), and native chrome (menu,
// system tray, auto-update) is wired in app.go / updater.go.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/nickpearson/talos-ui/internal/api"
	"github.com/nickpearson/talos-ui/internal/auth"
	"github.com/nickpearson/talos-ui/internal/store"
	"github.com/nickpearson/talos-ui/internal/talos"
	"github.com/nickpearson/talos-ui/web"
)

// appVersion is the running version; the updater compares it against the
// latest published release. Set at build time via -ldflags "-X main.appVersion"
// (see the Makefile's VERSION); keep the fallback in sync with build/darwin/Info.plist.
var appVersion = "0.1.0"

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func defaultDataDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".talos-ui")
	}
	return "./data"
}

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	st, err := store.New(env("TALOS_UI_DATA_DIR", defaultDataDir()), os.Getenv("TALOSCONFIG"))
	if err != nil {
		log.Error("opening store", slog.Any("err", err))
		os.Exit(1)
	}

	am, err := auth.NewFromEnv(log)
	if err != nil {
		log.Error("configuring auth", slog.Any("err", err))
		os.Exit(1)
	}

	real := talos.NewReal(st)
	handler := api.New(real, st, am, log, web.Dist()).Handler()

	app := application.New(application.Options{
		Name:        "Talos UI",
		Description: "Manage Talos Linux clusters",
		Assets: application.AssetOptions{
			Handler:    handler,
			Middleware: desktopMiddleware,
		},
		Mac: application.MacOptions{
			// Keep running in the tray when the window is closed; the
			// window hides instead of closing (see registerHideOnClose).
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		OnShutdown: func() {
			real.Close()
			_ = st.Close()
		},
		LogLevel: slog.LevelError,
	})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Talos UI",
		Width:            1280,
		Height:           860,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: application.NewRGB(18, 18, 18),
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 28,
		},
		// Desktop-only: the hidden-inset titlebar lets the webview fill the
		// window, so the macOS traffic-light buttons sit over the sidebar
		// header. Push the sidebar content down to clear them. Injected here
		// so the shared stylesheet (also used by the web build) stays
		// untouched. NOTE: Wails injects this CSS inside a single-quoted JS
		// string, so it MUST stay on one line — a raw newline makes the
		// injected script a syntax error that silently no-ops.
		CSS: `.sidebar{padding-top:40px}`,
		// titleBarZoomJS double-clicks the title-bar strip to toggle the window
		// size. AllowSimpleEventEmit lets that injected handler reach Go via the
		// postMessage event bridge — safe here because the window only ever
		// loads our own first-party SPA (CSP script-src 'self').
		JS:                   titleBarZoomJS,
		AllowSimpleEventEmit: true,
	})

	registerHideOnClose(win)
	registerTitleBarZoom(app, win)
	app.Menu.Set(buildAppMenu(app, win))
	newTray(app, win)
	setupUpdater(app, log)

	if err := app.Run(); err != nil {
		log.Error("running desktop app", slog.Any("err", err))
		os.Exit(1)
	}
}

// registerHideOnClose makes the window hide rather than terminate the app when
// the user clicks the red close button, so the system tray can reopen it.
// Real quit happens via app.Quit() (Cmd+Q or the tray's Quit item).
func registerHideOnClose(win *application.WebviewWindow) {
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		win.Hide()
	})
}

// titleBarZoomEvent is the custom event the injected title-bar handler emits.
const titleBarZoomEvent = "talos:toggle-zoom"

// titleBarZoomJS restores the standard macOS "double-click the title bar to
// zoom" behaviour. With MacTitleBarHiddenInset the webview covers the title
// bar, and Wails' native handler turns any click there into a window drag
// without detecting a double-click. This listens for a double-click in the top
// strip (matching InvisibleTitleBarHeight) over non-interactive content and
// asks Go to toggle the window size via the simple event-emit bridge.
//
// Must stay valid as an injected script; the emit goes through
// window._wails.invoke, the only runtime channel available alongside our custom
// asset handler.
const titleBarZoomJS = `
(function () {
  var TITLEBAR_H = 28;
  document.addEventListener('dblclick', function (e) {
    if (e.clientY > TITLEBAR_H) return;
    // Ignore double-clicks on interactive elements that live in the strip.
    if (e.target.closest('a,button,input,select,textarea,[role="button"]')) return;
    if (window._wails && typeof window._wails.invoke === 'function') {
      window._wails.invoke('wails:event:emit:` + titleBarZoomEvent + `');
    }
  });
})();
`

// registerTitleBarZoom toggles the window between maximised and normal when the
// injected title-bar handler fires titleBarZoomEvent. ToggleMaximise marshals
// onto the main thread itself, so calling it from the event callback is safe.
func registerTitleBarZoom(app *application.App, win *application.WebviewWindow) {
	app.Event.On(titleBarZoomEvent, func(_ *application.CustomEvent) {
		win.ToggleMaximise()
	})
}

// desktopMiddleware adapts the Wails webview ResponseWriter for the BFF handler.
//
// The macOS webview ResponseWriter pushes every Write to the page immediately
// but does not implement http.Flusher, and its request context is not
// cancelled when the page navigates away. We add a no-op Flush so the SSE
// layer (which requires http.Flusher) streams, and we cancel the request
// context on a failed write so streams and their upstream Talos calls stop
// once the EventSource closes.
func desktopMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		next.ServeHTTP(&desktopRW{ResponseWriter: w, cancel: cancel}, r.WithContext(ctx))
	})
}

type desktopRW struct {
	http.ResponseWriter
	cancel context.CancelFunc
}

// Flush satisfies http.Flusher. The macOS webview already delivers each Write
// to the page, so there is nothing extra to flush.
func (w *desktopRW) Flush() {}

// Write cancels the request once the webview has gone away so the SSE pump and
// its upstream Talos stream are released.
func (w *desktopRW) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b)
	if err != nil {
		w.cancel()
	}
	return n, err
}
