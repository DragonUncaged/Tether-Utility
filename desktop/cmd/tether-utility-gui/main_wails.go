//go:build wails

package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/brand"
)

//go:embed all:frontend
var assets embed.FS

func platformName() string { return platformOS() }

func main() {
	app, err := NewApp()
	if err != nil {
		log.Fatal(err)
	}
	err = wails.Run(&options.App{
		Title:            brand.Name,
		Width:            980,
		Height:           720,
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		Bind:             []any{app},
		BackgroundColour: &options.RGBA{R: 18, G: 18, B: 20, A: 255},
	})
	if err != nil {
		log.Fatal(err)
	}
}
