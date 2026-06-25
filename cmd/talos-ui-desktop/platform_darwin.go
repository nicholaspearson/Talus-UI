//go:build darwin

package main

import (
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// configurePlatformApp sets the macOS-specific application options.
func configurePlatformApp(opts *application.Options) {
	opts.Mac = application.MacOptions{
		// Keep running in the tray when the window is closed; the
		// window hides instead of closing (see registerHideOnClose).
		ApplicationShouldTerminateAfterLastWindowClosed: false,
	}
}

// configurePlatformWindow sets the macOS-specific window options: the
// hidden-inset titlebar, the sidebar padding that clears the traffic-light
// buttons, and the injected JS/CSS plus the event bridge the title-bar zoom
// handler needs.
func configurePlatformWindow(win *application.WebviewWindowOptions) {
	win.Mac = application.MacWindow{
		TitleBar:                application.MacTitleBarHiddenInset,
		InvisibleTitleBarHeight: 28,
	}
	// The hidden-inset titlebar lets the webview fill the window, so the macOS
	// traffic-light buttons sit over the sidebar header. Push the sidebar
	// content down to clear them. Injected here so the shared stylesheet (also
	// used by the web build) stays untouched. NOTE: Wails injects this CSS
	// inside a single-quoted JS string, so it MUST stay on one line — a raw
	// newline makes the injected script a syntax error that silently no-ops.
	win.CSS = `.sidebar{padding-top:40px}`
	// titleBarZoomJS double-clicks the title-bar strip to toggle the window
	// size; downloadInterceptJS reroutes <a download> clicks so the native
	// Save dialog works. AllowSimpleEventEmit lets the zoom handler reach Go
	// via the postMessage event bridge — safe here because the window only
	// ever loads our own first-party SPA (CSP script-src 'self').
	win.JS = titleBarZoomJS + downloadInterceptJS
	win.AllowSimpleEventEmit = true
}

// setupPlatformChrome wires the macOS native chrome: hide-on-close, the
// title-bar zoom bridge, the application menu, the menu-bar system tray, and
// the GitHub-backed auto-updater.
func setupPlatformChrome(app *application.App, win *application.WebviewWindow, log *slog.Logger) {
	registerHideOnClose(win)
	registerTitleBarZoom(app, win)
	app.Menu.Set(buildAppMenu(app, win))
	newTray(app, win)
	setupUpdater(app, log)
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
