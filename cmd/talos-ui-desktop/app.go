//go:build darwin

package main

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
)

// buildAppMenu builds the macOS application menu: the standard app/edit/view/
// window roles plus a "Talos UI" submenu for app-specific actions.
func buildAppMenu(app *application.App, win *application.WebviewWindow) *application.Menu {
	menu := application.NewMenu()
	menu.AddRole(application.AppMenu)

	tu := menu.AddSubmenu("Talos UI")
	tu.Add("Reload").SetAccelerator("CmdOrCtrl+R").OnClick(func(_ *application.Context) {
		win.SetURL("/")
	})
	tu.Add("Check for Updates…").OnClick(func(_ *application.Context) {
		go checkForUpdatesInteractive(app)
	})

	menu.AddRole(application.EditMenu)
	menu.AddRole(application.ViewMenu)
	menu.AddRole(application.WindowMenu)
	return menu
}

// newTray adds a menu-bar system tray with quick actions. It lets the app stay
// resident after the window is hidden (see registerHideOnClose).
func newTray(app *application.App, win *application.WebviewWindow) {
	tray := app.SystemTray.New()
	tray.SetLabel("Talos UI")
	tray.SetTooltip("Talos UI")

	menu := application.NewMenu()
	menu.Add("Show Talos UI").OnClick(func(_ *application.Context) {
		win.Show().Focus()
	})
	menu.Add("Check for Updates…").OnClick(func(_ *application.Context) {
		go checkForUpdatesInteractive(app)
	})
	menu.AddSeparator()
	menu.Add("Quit Talos UI").SetAccelerator("CmdOrCtrl+Q").OnClick(func(_ *application.Context) {
		app.Quit()
	})
	tray.SetMenu(menu)
}

// checkForUpdatesInteractive runs a foreground update check via the framework's
// built-in updater window. That window presents the available release, downloads
// and verifies it, then exposes the Restart action that swaps the bundle in
// place and relaunches — i.e. it drives the update through to completion. It is
// the same path the periodic background check uses, so manual and automatic
// updates behave identically. Safe to call when updates are not configured.
func checkForUpdatesInteractive(app *application.App) {
	if app.Updater == nil || app.Updater.State() == updater.StateUnconfigured {
		app.Dialog.Info().
			SetTitle("Updates").
			SetMessage("Automatic updates are not configured for this build.").
			Show()
		return
	}

	// CheckAndInstall opens the updater window and runs check → download →
	// verify → install, then (via the window's Restart button) performs the
	// swap-and-relaunch. Restart calls app.Quit(), which goes through
	// impl.destroy rather than the window-close path, so the hide-on-close hook
	// in main.go does not block the relaunch.
	if err := app.Updater.CheckAndInstall(context.Background()); err != nil {
		app.Dialog.Error().
			SetTitle("Update check failed").
			SetMessage(err.Error()).
			Show()
	}
}
