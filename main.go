package main

import (
	"embed"
	"os"

	"short-flow/internal/window"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app, err := NewApp()
	if err != nil {
		window.ShowErrorDialog("ShortFlow — Startup Error", err.Error())
		os.Exit(1)
	}

	err = wails.Run(&options.App{
		Title:     "ShortFlow",
		Width:     1180,
		Height:    760,
		MinWidth:  900,
		MinHeight: 600,
		Frameless: true,
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: app.studioProxyHandler(),
		},
		BackgroundColour: &options.RGBA{R: 0, G: 0, B: 0, A: 1},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "short-flow-astric-0-single-instance",
			OnSecondInstanceLaunch: func(secondInstanceData options.SecondInstanceData) {
				app.ShowAndFocus()
			},
		},
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		window.ShowErrorDialog("ShortFlow — Runtime Error", err.Error())
		os.Exit(1)
	}
}
