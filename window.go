package main

import "github.com/wailsapp/wails/v3/pkg/application"

func mainWindowOptions(screen *application.Screen) application.WebviewWindowOptions {
	options := application.WebviewWindowOptions{
		Title: "Zappex", Width: 1280, Height: 850, URL: "/",
	}
	if screen == nil || screen.WorkArea.Width <= 0 || screen.WorkArea.Height <= 0 {
		return options
	}
	// WorkArea uses logical pixels, including Windows display scaling, and
	// excludes the taskbar. Keep space for the native frame and title bar.
	const margin = 24
	options.Width = min(options.Width, max(1, screen.WorkArea.Width-2*margin))
	options.Height = min(options.Height, max(1, screen.WorkArea.Height-2*margin))
	options.Screen = screen
	options.InitialPosition = application.WindowCentered
	return options
}
