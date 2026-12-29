//go:build !windows || server

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func createMainWindow(app *application.App) {
	app.Window.NewWithOptions(mainWindowOptions(nil))
}
