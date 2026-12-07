package main

import (
	"embed"
	"log"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte

func main() {
	app := NewApp()
	// Open maximised, filling the screen. Width and height (see window.go)
	// are the size it returns to when the user restores it.
	width, height, minW, minH := fitSize(screenRoom())
	err := wails.Run(&options.App{
		Title:            "Policy Watch",
		WindowStartState: options.Maximised,
		Width:            width,
		Height:           height,
		MinWidth:         minW,
		MinHeight:        minH,
		BackgroundColour: &options.RGBA{R: 23, G: 21, B: 19, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		OnDomReady:       app.domReady,
		OnShutdown:       app.shutdown,
		Bind:             []interface{}{app},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: instanceID(),
		},
		Windows: &windows.Options{
			Theme:                windows.Dark,
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			WindowClassName:      windowClass,
			CustomTheme: &windows.ThemeSettings{
				DarkModeTitleBar:   windows.RGB(23, 21, 19),
				DarkModeTitleText:  windows.RGB(245, 241, 236),
				DarkModeBorder:     windows.RGB(52, 48, 44),
				LightModeTitleBar:  windows.RGB(23, 21, 19),
				LightModeTitleText: windows.RGB(245, 241, 236),
				LightModeBorder:    windows.RGB(52, 48, 44),
			},
		},
		Mac: &mac.Options{
			TitleBar:   mac.TitleBarDefault(),
			Appearance: mac.NSAppearanceNameDarkAqua,
			About: &mac.AboutInfo{
				Title:   "Policy Watch",
				Message: "Laws and policies, explained by a model on your own machine.\nThe Digital Commons Project",
				Icon:    icon,
			},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// instanceID lets one copy of the app run at a time. A copy started with its
// own data folder (PW_DATA_DIR, for testing) may run beside the installed one.
func instanceID() string {
	id := "org.digitalcommons.policywatch"
	if os.Getenv("PW_DATA_DIR") != "" {
		id += ".test"
	}
	return id
}
