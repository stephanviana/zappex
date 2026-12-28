package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/signal"

	"flashflow/internal/desktop"
	"flashflow/internal/materials"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed branding/flashflow.png
var appIcon []byte

func main() {
	if hasCLIMode(os.Args[1:]) {
		prepareCLIConsole()
		log.SetOutput(os.Stderr)
	}
	cliCtx, stopCLI := signal.NotifyContext(context.Background(), os.Interrupt)
	handled, cliErr := runCLI(cliCtx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, "")
	stopCLI()
	if handled {
		if cliErr != nil {
			fmt.Fprintf(os.Stderr, "erro: %v\n", cliErr)
			os.Exit(1)
		}
		return
	}

	service, err := desktop.New()
	if err != nil {
		log.Fatal(err)
	}
	service.StartLocalAPI()
	defer func() { _ = service.StopLocalAPI() }()
	frontend, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	materialService := materials.NewHTTPService(service.DatabasePath(), service.MaterialsDir())
	options := application.Options{
		Name: "FlashFlow",
		Icon: appIcon,
		Services: []application.Service{
			application.NewService(service),
			application.NewServiceWithOptions(materialService, application.ServiceOptions{
				Name:  "LocalMaterials",
				Route: "/local-materials",
			}),
		},
		Assets: application.AssetOptions{Handler: application.BundledAssetFileServer(frontend)},
		Mac:    application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	}
	configureDevelopment(&options)
	app := application.New(options)
	app.Window.NewWithOptions(application.WebviewWindowOptions{Title: "FlashFlow", Width: 1280, Height: 850, URL: "/"})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
