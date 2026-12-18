//go:build !production

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"testing"
)

func TestDebuggingRequiresDevelopmentServer(t *testing.T) {
	t.Setenv("FRONTEND_DEVSERVER_URL", "")
	t.Setenv("FLASHFLOW_NEXT_DEBUG_PORT", "9338")
	options := application.Options{}
	configureDevelopment(&options)
	if len(options.Windows.AdditionalBrowserArgs) != 0 {
		t.Fatal("debugging enabled outside live development")
	}
	t.Setenv("FRONTEND_DEVSERVER_URL", "http://127.0.0.1:5177")
	t.Setenv("FLASHFLOW_NEXT_WEBVIEW_PROFILE", "isolated-profile")
	configureDevelopment(&options)
	if len(options.Windows.AdditionalBrowserArgs) != 2 || options.Windows.WebviewUserDataPath != "isolated-profile" {
		t.Fatal("development options not applied")
	}
}
