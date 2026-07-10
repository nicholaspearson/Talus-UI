//go:build linux && gtk3

package main

import (
	_ "embed"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// linuxIcon is the window/taskbar icon, embedded so the binary is
// self-describing in docks and switchers. macOS uses build/darwin/icon.icns via
// Info.plist instead; go:embed can't reach build/darwin from here, so the PNG is
// kept package-local under assets/.
//
//go:embed assets/icon.png
var linuxIcon []byte

// configurePlatformApp sets the Linux-specific application options.
func configurePlatformApp(opts *application.Options) {
	// opts.Icon is the effective icon path for this Wails fork's GTK3 backend:
	// window creation applies the app-level cached icon populated from
	// Options.Icon, not WebviewWindowOptions.Linux.Icon. Do not "simplify" this
	// onto win.Linux.Icon — that field is unused in the GTK3 path.
	opts.Icon = linuxIcon
	opts.Linux = application.LinuxOptions{
		// ProgramName sets the WM program name (GTK g_set_prgname), which helps
		// window grouping and desktop-icon matching.
		ProgramName: "Talos UI",
	}
}

// configurePlatformWindow sets the Linux-specific window options. Linux uses
// standard window decorations, so there is no hidden-inset titlebar and none of
// the macOS title-bar zoom JS/CSS. The download interceptor is still injected so
// kubeconfig / etcd-snapshot downloads route through the native Save dialog (see
// desktopRW.saveIfDownload).
func configurePlatformWindow(win *application.WebviewWindowOptions) {
	win.Linux = application.LinuxWindow{}
	win.JS = downloadInterceptJS
}

// setupPlatformChrome wires the minimal Linux chrome: a small window menu set
// explicitly via win.SetMenu. There is intentionally no system tray and no
// hide-on-close (closing the last window quits the app, the standard Linux
// behaviour) and no auto-updater (Linux auto-update is out of scope).
func setupPlatformChrome(app *application.App, win *application.WebviewWindow, _ *slog.Logger) {
	win.SetMenu(buildLinuxMenu(app, win))
}

// buildLinuxMenu builds a minimal window menu. It deliberately avoids the macOS
// AppMenu role; Reload mirrors the macOS menu's reload action and Quit gives an
// explicit way to exit.
func buildLinuxMenu(app *application.App, win *application.WebviewWindow) *application.Menu {
	menu := application.NewMenu()

	tu := menu.AddSubmenu("Talos UI")
	tu.Add("Reload").SetAccelerator("CmdOrCtrl+R").OnClick(func(_ *application.Context) {
		win.SetURL("/")
	})
	tu.AddSeparator()
	tu.Add("Quit Talos UI").SetAccelerator("CmdOrCtrl+Q").OnClick(func(_ *application.Context) {
		app.Quit()
	})

	menu.AddRole(application.EditMenu)
	menu.AddRole(application.ViewMenu)
	return menu
}
