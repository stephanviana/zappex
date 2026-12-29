package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestMainWindowFitsWorkArea(t *testing.T) {
	for _, tc := range []struct {
		name          string
		area          application.Rect
		scale         float32
		width, height int
	}{
		{"large", application.Rect{Width: 1920, Height: 1040}, 1, 1280, 850},
		{"notebook", application.Rect{Width: 1366, Height: 728}, 1, 1280, 680},
		{"125 percent", application.Rect{Width: 1093, Height: 582}, 1.25, 1045, 534},
		{"150 percent", application.Rect{Width: 1280, Height: 680}, 1.5, 1232, 632},
		{"200 percent", application.Rect{Width: 960, Height: 520}, 2, 912, 472},
		{"top taskbar", application.Rect{X: 0, Y: 48, Width: 1366, Height: 720}, 1, 1280, 672},
		{"left display", application.Rect{X: -1280, Y: -200, Width: 1280, Height: 984}, 1, 1232, 850},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen := &application.Screen{WorkArea: tc.area, ScaleFactor: tc.scale}
			got := mainWindowOptions(screen)
			if got.Width != tc.width || got.Height != tc.height {
				t.Fatalf("size = %dx%d, want %dx%d", got.Width, got.Height, tc.width, tc.height)
			}
			if got.Screen != screen || got.InitialPosition != application.WindowCentered {
				t.Fatal("window must be centered in the selected screen work area")
			}
			if got.Frameless || got.DisableResize || got.StartState != application.WindowStateNormal {
				t.Fatal("keep the native title bar and standard window controls")
			}
			if got.MaxWidth != 0 || got.MaxHeight != 0 {
				t.Fatal("initial sizing must not constrain later resizing or maximisation")
			}
		})
	}
}

func TestMainWindowWithoutScreen(t *testing.T) {
	for _, screen := range []*application.Screen{nil, {}, {WorkArea: application.Rect{Width: 1280}}} {
		got := mainWindowOptions(screen)
		if got.Width != 1280 || got.Height != 850 || got.Screen != nil {
			t.Fatalf("invalid fallback options: %+v", got)
		}
	}
}
