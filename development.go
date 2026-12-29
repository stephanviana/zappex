//go:build !production

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"os"
	"strconv"

	"zappex/internal/appenv"
)

func configureDevelopment(options *application.Options) {
	if os.Getenv("FRONTEND_DEVSERVER_URL") == "" {
		return
	}
	options.Windows.WebviewUserDataPath = appenv.Get("ZAPPEX_DEV_WEBVIEW_PROFILE")
	port, err := strconv.Atoi(appenv.Get("ZAPPEX_DEV_DEBUG_PORT"))
	if err == nil && port >= 1024 && port <= 65535 {
		options.Windows.AdditionalBrowserArgs = []string{"--remote-debugging-address=127.0.0.1", "--remote-debugging-port=" + strconv.Itoa(port)}
	}
}
