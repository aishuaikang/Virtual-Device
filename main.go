package main

import (
	"embed"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const appName = "无人机模拟器"

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[string]("close-requested")
	application.RegisterEvent[string]("tracks-mode")
}

// WebView2 normally uses the executable filename for its profile. Reuse an
// existing profile across the rename without moving or copying user data.
func windowsProfile(appData string) string {
	if appData == "" {
		return ""
	}
	if _, err := os.Stat(filepath.Join(appData, appName+".exe")); !os.IsNotExist(err) {
		return ""
	}
	previous := filepath.Join(appData, "virtual-device-ui.exe")
	if info, err := os.Stat(previous); err == nil && info.IsDir() {
		return previous
	}
	return ""
}

func main() {
	service := NewApp()
	app := application.New(application.Options{
		Name:     appName,
		Services: []application.Service{application.NewService(service)},
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(assets),
		},
		Mac:        application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Windows:    application.WindowsOptions{WebviewUserDataPath: windowsProfile(os.Getenv("APPDATA"))},
		Linux:      application.LinuxOptions{ApplicationID: "com.wails.drone-simulator", ProgramName: "drone-simulator"},
		ShouldQuit: service.shouldQuit,
	})
	service.setupWindows(desktopViews{
		ctx: app.Context(), invoke: application.InvokeSync,
		create: func(opts application.WebviewWindowOptions) application.Window {
			return app.Window.NewWithOptions(opts)
		},
	}, app.Quit)
	if err := app.Run(); err != nil {
		appLog.Error("应用运行失败", "err", err)
		os.Exit(1)
	}
}
