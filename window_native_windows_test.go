//go:build windows && !server

package main

import (
	"fmt"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Wails must run on the process main thread. TestMain keeps the native
// probe there, while ordinary tests continue to use the Go test runner.
func TestMain(m *testing.M) {
	if os.Getenv("ZAPPEX_TEST_WINDOW") != "1" {
		os.Exit(m.Run())
	}
	if err := probeMainWindow(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func probeMainWindow() error {
	profile, err := os.MkdirTemp("", "zappex-window-test-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(profile)
	app := application.New(application.Options{
		Name:    "Zappex window test",
		Windows: application.WindowsOptions{WebviewUserDataPath: profile},
		Assets: application.AssetOptions{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = fmt.Fprint(w, "<!doctype html><html><head><title>Window test</title></head><body><p>Verificando abertura da janela.</p></body></html>")
		})},
	})
	result := make(chan error, 1)
	var once sync.Once
	finish := func(err error) {
		once.Do(func() {
			result <- err
			app.Quit()
		})
	}
	app.Window.OnCreate(func(window application.Window) {
		w := window.(*application.WebviewWindow)
		w.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
			screen, err := w.GetScreen()
			if err != nil {
				finish(err)
				return
			}
			bounds, area := w.PhysicalBounds(), screen.PhysicalWorkArea
			fmt.Printf("window=%+v, work area=%+v, scale=%g\n", bounds, area, screen.ScaleFactor)
			if bounds.Width <= 0 || bounds.Height <= 0 || bounds.X < area.X || bounds.Y < area.Y ||
				bounds.X+bounds.Width > area.X+area.Width || bounds.Y+bounds.Height > area.Y+area.Height {
				finish(fmt.Errorf("window extends outside the monitor work area"))
				return
			}
			finish(nil)
		})
	})
	createMainWindow(app)
	timer := time.AfterFunc(20*time.Second, func() { finish(fmt.Errorf("window did not become ready")) })
	defer timer.Stop()
	if err := app.Run(); err != nil {
		return err
	}
	return <-result
}
