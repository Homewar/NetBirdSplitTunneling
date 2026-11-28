//go:build desktop

package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"golang.org/x/sys/windows"
)

//go:embed all:frontend/dist
var dist embed.FS

func main() {
	if len(os.Args) > 1 {
		if err := runElevated(os.Args[1:]); err != nil {
			showError(err)
			os.Exit(1)
		}
		return
	}
	assets, _ := fs.Sub(dist, "frontend/dist")
	app := &App{}
	if err := wails.Run(&options.App{
		Title: "NetBird Split Tunnel", Width: 1120, Height: 760, MinWidth: 760, MinHeight: 560,
		BackgroundColour: options.NewRGB(15, 21, 26),
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        func(ctx context.Context) { app.ctx = ctx },
		DragAndDrop:      &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: true},
		Bind:             []any{app},
	}); err != nil {
		showError(err)
	}
}

func showError(err error) {
	msg, _ := windows.UTF16PtrFromString(fmt.Sprint(err))
	title, _ := windows.UTF16PtrFromString("NetBird Split Tunnel")
	windows.MessageBox(0, msg, title, windows.MB_OK|windows.MB_ICONERROR)
}
