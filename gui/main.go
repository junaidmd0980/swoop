package main

import (
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	a := NewApp()

	err := wails.Run(&options.App{
		Title:            "Swoop",
		Width:            980,
		Height:           680,
		MinWidth:         760,
		MinHeight:        560,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 238, G: 242, B: 247, A: 1},
		OnStartup:        a.startup,
		OnShutdown:       a.shutdown,
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: true,
		},
		Bind: []interface{}{a},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
