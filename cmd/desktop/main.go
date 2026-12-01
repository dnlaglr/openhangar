package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/dnlaglr/openhangar/internal/engine"
	"github.com/dnlaglr/openhangar/internal/shell"
)

func main() {
	dataDir, err := dataDir()
	if err != nil {
		log.Fatal(err)
	}

	bin, err := engineBin()
	if err != nil {
		log.Fatal(err)
	}

	var window *application.WebviewWindow
	app := application.New(application.Options{
		Name:     "Hangar",
		Services: []application.Service{application.NewService(shell.NewService(dataDir, bin))},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(assets())},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "dev.openhangar.hangar",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				window.Restore()
				window.Focus()
			},
		},
		Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Hangar",
		Width:  1024,
		Height: 600,
		URL:    "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func dataDir() (string, error) {
	if dir := os.Getenv("HANGAR_DATA_DIR"); dir != "" {
		return filepath.Abs(dir)
	}
	return engine.DefaultDataDir()
}

func engineBin() (string, error) {
	if bin := os.Getenv("HANGAR_ENGINE_BIN"); bin != "" {
		return filepath.Abs(bin)
	}

	exe, err := os.Executable()
	if err != nil {
		return "", err
	}

	name := "hangar"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}

	return filepath.Join(filepath.Dir(exe), name), nil
}
