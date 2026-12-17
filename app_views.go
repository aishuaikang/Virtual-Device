package main

import (
	"context"
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Wails runs service calls and close hooks on separate goroutines. Confine the
// tracks window and its mode to the UI thread, without holding an editor lock
// across a synchronous native call.
type desktopViews struct {
	ctx    context.Context
	invoke func(func())
	create func(application.WebviewWindowOptions) application.Window

	tracks application.Window
	mode   string
}

func (v *desktopViews) onUI(fn func()) error {
	if v.ctx == nil {
		return errors.New("桌面窗口尚未初始化")
	}
	if err := v.ctx.Err(); err != nil {
		return err
	}
	v.invoke(func() {
		if v.ctx.Err() == nil {
			fn()
		}
	})
	return v.ctx.Err()
}

func mainWindowOptions() application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Name: "main", Title: appName, URL: "/",
		Width: 1120, Height: 760,
		MinWidth: 760, MinHeight: 520,
		// The default decorations keep native shadows, rounded corners and
		// resize handles. The frontend marks drag regions with --wails-draggable.
		Frameless:        true,
		BackgroundColour: application.NewRGB(8, 15, 30),
	}
}

func tracksWindowOptions(mode string) application.WebviewWindowOptions {
	opts := mainWindowOptions()
	opts.Name, opts.Title = "tracks", appName+" · 实时监看"
	opts.URL = "/?view=tracks&mode=" + mode
	opts.Width, opts.Height = 1000, 700
	opts.MinWidth, opts.MinHeight = 620, 430
	return opts
}

func focusWindow(window application.Window) {
	window.UnMinimise()
	if !window.IsVisible() {
		window.Show()
	}
	window.Focus()
}

func (a *App) setupWindows(views desktopViews, quit func()) {
	a.views, a.quit = views, quit
	a.window = views.create(mainWindowOptions())
	a.emit = func(name, data string) {
		// An application quit can originate from the tracks window. Bring
		// the editor and its unsaved-changes prompt back to the foreground.
		focusWindow(a.window)
		a.window.DispatchWailsEvent(&application.CustomEvent{Name: name, Data: data})
	}
	a.window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if views.ctx.Err() != nil {
			return // Wails is already closing all windows during cleanup.
		}
		// Closing the editor always requests application quit, even if a
		// secondary window is open. ShouldQuit handles the editor flush once.
		event.Cancel()
		a.quit()
	})
}

func (a *App) shouldQuit() bool {
	return !a.beforeClose(a.views.ctx)
}

func (a *App) OpenTracksWindow(mode string) error {
	switch mode {
	case "detection", "analysis", "drones", "orientation", "narrowband", "dhyp":
	default:
		return errors.New("不支持的监看视图")
	}

	v := &a.views
	return v.onUI(func() {
		v.mode = mode
		if v.tracks != nil {
			focusWindow(v.tracks)
			v.sendTracksMode()
			return
		}
		window := v.create(tracksWindowOptions(mode))
		v.tracks = window
		window.RegisterHook(events.Common.WindowClosing, func(_ *application.WindowEvent) {
			_ = v.onUI(func() {
				// A delayed second close must not detach a newly opened window.
				if v.tracks == window {
					v.tracks, v.mode = nil, ""
				}
			})
		})
	})
}

// TracksWindowReady replays the latest request after the webview subscribes.
// Another open can arrive between creation and the first React mount.
func (a *App) TracksWindowReady() {
	_ = a.views.onUI(a.views.sendTracksMode)
}

func (v *desktopViews) sendTracksMode() {
	if v.tracks != nil {
		v.tracks.DispatchWailsEvent(&application.CustomEvent{Name: "tracks-mode", Data: v.mode})
	}
}
