//go:build windows && !server

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func createMainWindow(app *application.App) {
	// Screens and their DPI are populated by the native platform during Run.
	// Create the window afterwards so the first visible frame already fits.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		app.Window.NewWithOptions(mainWindowOptions(app.Screen.GetPrimary()))
	})
}
