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
	"bytes"
	"context"
	"log/slog"
	"mime"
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
		// size; downloadInterceptJS reroutes <a download> clicks so the native
		// Save dialog works. AllowSimpleEventEmit lets the zoom handler reach Go
		// via the postMessage event bridge — safe here because the window only
		// ever loads our own first-party SPA (CSP script-src 'self').
		JS:                   titleBarZoomJS + downloadInterceptJS,
		AllowSimpleEventEmit: true,
	})

	registerHideOnClose(win)
	registerTitleBarZoom(app, win)
	desktopUI.app = app
	desktopUI.win = win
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

// downloadInterceptJS reroutes "<a download>" clicks so file downloads work in
// the webview. WKWebView drops such clicks because Wails registers no
// WKDownloadDelegate, so the request never reaches the Go handler. This catches
// the click in the capture phase, cancels the dropped default, and re-issues
// the same URL through a hidden iframe — an ordinary scheme-handler request the
// desktop middleware intercepts and routes to a native Save dialog (see
// desktopRW.saveIfDownload). Kept in JS (not the shared SPA) so the web build,
// where <a download> works natively, is untouched.
const downloadInterceptJS = `
(function () {
  document.addEventListener('click', function (e) {
    var a = e.target && e.target.closest && e.target.closest('a[download]');
    if (!a || !a.getAttribute('href')) return;
    e.preventDefault();
    var f = document.createElement('iframe');
    f.style.display = 'none';
    f.src = a.href;
    document.body.appendChild(f);
    setTimeout(function () { f.remove(); }, 60000);
  }, true);
})();
`

// desktopUI holds references the download interceptor needs. They are assigned
// once during startup (before app.Run) and only read from the per-request
// middleware goroutines that fire after the window loads, so no locking is
// needed.
var desktopUI struct {
	app *application.App
	win *application.WebviewWindow
}

// desktopMiddleware adapts the Wails webview ResponseWriter for the BFF handler.
//
// The macOS webview ResponseWriter pushes every Write to the page immediately
// but does not implement http.Flusher, and its request context is not
// cancelled when the page navigates away. We add a no-op Flush so the SSE
// layer (which requires http.Flusher) streams, and we cancel the request
// context on a failed write so streams and their upstream Talos calls stop
// once the EventSource closes.
//
// It also intercepts file downloads: WKWebView has no WKDownloadDelegate, so
// `<a download>` links (kubeconfig, etcd snapshot) silently do nothing. Any
// response the BFF marks with `Content-Disposition: attachment` is buffered and
// offered through a native Save dialog instead — see desktopRW.saveIfDownload.
func desktopMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		rw := &desktopRW{ResponseWriter: w, cancel: cancel}
		next.ServeHTTP(rw, r.WithContext(ctx))
		rw.saveIfDownload()
	})
}

type desktopRW struct {
	http.ResponseWriter
	cancel context.CancelFunc

	// Download capture. Set once the response headers reveal a
	// Content-Disposition: attachment; thereafter the body is buffered for the
	// native Save dialog instead of being sent to the webview.
	sniffed    bool
	isDownload bool
	filename   string
	buf        bytes.Buffer
}

// sniff inspects the response headers (populated by the handler before the
// first write) exactly once to decide whether this is a file download.
func (w *desktopRW) sniff() {
	if w.sniffed {
		return
	}
	w.sniffed = true
	mediatype, params, err := mime.ParseMediaType(w.Header().Get("Content-Disposition"))
	if err == nil && mediatype == "attachment" {
		w.isDownload = true
		w.filename = params["filename"]
	}
}

// Flush satisfies http.Flusher. The macOS webview already delivers each Write
// to the page, so there is nothing extra to flush.
func (w *desktopRW) Flush() {}

// WriteHeader suppresses the status for downloads (handled via the Save dialog)
// and otherwise passes through.
func (w *desktopRW) WriteHeader(code int) {
	w.sniff()
	if w.isDownload {
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

// Write buffers download bodies; for everything else it passes through and
// cancels the request once the webview has gone away so the SSE pump and its
// upstream Talos stream are released.
func (w *desktopRW) Write(b []byte) (int, error) {
	w.sniff()
	if w.isDownload {
		return w.buf.Write(b)
	}
	n, err := w.ResponseWriter.Write(b)
	if err != nil {
		w.cancel()
	}
	return n, err
}

// saveIfDownload, called after the handler returns, presents a native Save
// dialog for any response the BFF marked as a file attachment and writes the
// buffered bytes to the chosen path. A user cancel is a silent no-op; a write
// error is surfaced in a dialog.
//
// The download request is issued by the injected downloadInterceptJS via a
// hidden iframe (WKWebView drops <a download> clicks because Wails registers no
// WKDownloadDelegate). We answer that iframe with an empty 204 — stripping the
// attachment headers so WebKit doesn't itself try to download it — and run the
// native Save asynchronously so the request completes immediately.
//
// Note: the whole body is buffered in memory. That is fine for kubeconfig and
// typical etcd snapshots; revisit if much larger attachments are ever added.
func (w *desktopRW) saveIfDownload() {
	if !w.isDownload || desktopUI.app == nil {
		return
	}
	// Answer the iframe request with a clean 204 (no attachment headers) so it
	// completes as a no-op instead of WebKit attempting its own download.
	h := w.ResponseWriter.Header()
	h.Del("Content-Disposition")
	h.Del("Content-Type")
	h.Del("Content-Length")
	w.ResponseWriter.WriteHeader(http.StatusNoContent)

	name := w.filename
	if name == "" {
		name = "download"
	}
	data := make([]byte, w.buf.Len())
	copy(data, w.buf.Bytes())

	go func() {
		dlg := desktopUI.app.Dialog.SaveFile().SetFilename(name)
		if desktopUI.win != nil {
			dlg = dlg.AttachToWindow(desktopUI.win)
		}
		path, err := dlg.PromptForSingleSelection()
		if err != nil || path == "" {
			return // cancelled or dismissed
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			desktopUI.app.Dialog.Error().
				SetTitle("Save failed").
				SetMessage(err.Error()).
				Show()
		}
	}()
}
