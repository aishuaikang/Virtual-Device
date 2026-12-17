package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// A native window double. Calling any unrelated API (for example Reload or
// SetURL) fails the test via the nil embedded Window.
type testView struct {
	application.Window
	opts       application.WebviewWindowOptions
	closeHook  func(*application.WindowEvent)
	messages   []*application.CustomEvent
	visible    bool
	minimised  bool
	focusCount int
}

func (w *testView) RegisterHook(kind events.WindowEventType, hook func(*application.WindowEvent)) func() {
	if kind != events.Common.WindowClosing {
		panic("unexpected window hook")
	}
	w.closeHook = hook
	return func() { w.closeHook = nil }
}

func (w *testView) requestClose() bool {
	event := application.NewWindowEvent()
	w.closeHook(event)
	return !event.IsCancelled()
}

func (w *testView) DispatchWailsEvent(event *application.CustomEvent) {
	w.messages = append(w.messages, event)
}

func (w *testView) UnMinimise()     { w.minimised = false }
func (w *testView) IsVisible() bool { return w.visible }
func (w *testView) Show() application.Window {
	w.visible = true
	return w
}
func (w *testView) Focus() { w.focusCount++ }

type testDesktop struct {
	*App
	created []*testView
	quits   int
}

func newTestDesktop(t *testing.T) *testDesktop {
	t.Helper()
	d := &testDesktop{App: NewApp()}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	var ui sync.Mutex
	d.setupWindows(desktopViews{
		ctx: ctx,
		invoke: func(fn func()) {
			ui.Lock()
			defer ui.Unlock()
			fn()
		},
		create: func(opts application.WebviewWindowOptions) application.Window {
			window := &testView{opts: opts, visible: true}
			d.created = append(d.created, window)
			return window
		},
	}, func() {
		if d.shouldQuit() {
			d.quits++
			cancel()
		}
	})
	return d
}

func TestWindowsProfileAfterRename(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, "virtual-device-ui.exe")
	if windowsProfile("") != "" || windowsProfile(root) != "" {
		t.Fatal("new installations should use the default WebView2 profile")
	}
	if err := os.Mkdir(legacy, 0700); err != nil {
		t.Fatal(err)
	}
	if got := windowsProfile(root); got != legacy {
		t.Fatalf("expected the old preferences directory, got %q", got)
	}
	if err := os.Mkdir(filepath.Join(root, "无人机模拟器.exe"), 0700); err != nil {
		t.Fatal(err)
	}
	if windowsProfile(root) != "" {
		t.Fatal("an existing current profile must take priority")
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "virtual-device-ui.exe"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if windowsProfile(other) != "" {
		t.Fatal("a file is not a profile directory")
	}
}

func TestDesktopWindowOptions(t *testing.T) {
	for _, mode := range []string{"detection", "analysis", "drones", "orientation", "narrowband", "dhyp"} {
		t.Run(mode, func(t *testing.T) {
			d := newTestDesktop(t)
			if err := d.OpenTracksWindow(mode); err != nil {
				t.Fatal(err)
			}
			if len(d.created) != 2 {
				t.Fatalf("created %d windows", len(d.created))
			}
			for _, w := range d.created {
				o := w.opts
				if !o.Frameless || o.DisableResize || o.Mac.DisableShadow || o.Mac.CornerType != application.MacWindowCornerTypeRounded ||
					o.Mac.CornerRadius != 0 || o.Windows.DisableFramelessWindowDecorations {
					t.Errorf("%s lost native resize, shadow or corner settings", o.Name)
				}
			}
			main, tracks := d.created[0].opts, d.created[1].opts
			if main.Name != "main" || main.Title != "无人机模拟器" || main.URL != "/" || main.Width != 1120 || main.Height != 760 ||
				main.MinWidth != 760 || main.MinHeight != 520 {
				t.Error("unexpected main window options")
			}
			if tracks.Name != "tracks" || tracks.Title != "无人机模拟器 · 实时监看" || tracks.URL != "/?view=tracks&mode="+mode || tracks.Width != 1000 || tracks.Height != 700 ||
				tracks.MinWidth != 620 || tracks.MinHeight != 430 {
				t.Error("unexpected tracks window options")
			}
		})
	}
}

func TestTracksWindowModeAndReopen(t *testing.T) {
	d := newTestDesktop(t)
	for _, mode := range []string{"", "fpv", "Analysis", "drones&view=main", " detection"} {
		if err := d.OpenTracksWindow(mode); err == nil {
			t.Fatalf("invalid mode %q accepted", mode)
		}
	}
	d.TracksWindowReady()
	if len(d.created) != 1 {
		t.Fatal("invalid request created a window")
	}

	draft := d.GetEditorState().Config
	draft.MinPushSpeed++
	d.setCurrentConfig(&draft)
	before := d.GetEditorState()
	if err := d.OpenTracksWindow("analysis"); err != nil {
		t.Fatal(err)
	}
	tracks := d.created[1]
	tracks.minimised, tracks.visible = true, false
	if err := d.OpenTracksWindow("detection"); err != nil {
		t.Fatal(err)
	}
	if len(d.created) != 2 || tracks.focusCount != 1 || tracks.minimised || !tracks.visible {
		t.Fatal("second open did not restore and focus the existing window")
	}
	// The first change happened while the frontend was loading. A newly
	// attached listener must be able to recover the current mode.
	tracks.messages = nil
	d.TracksWindowReady()
	if err := d.OpenTracksWindow("drones"); err != nil {
		t.Fatal(err)
	}
	if len(tracks.messages) != 2 || len(d.created[0].messages) != 0 {
		t.Fatal("mode changes were lost or leaked to the editor")
	}
	for i, mode := range []string{"detection", "drones"} {
		if got := tracks.messages[i]; got.Name != "tracks-mode" || got.Data != mode {
			t.Fatalf("received %s(%v), want tracks-mode(%s)", got.Name, got.Data, mode)
		}
	}

	if !tracks.requestClose() || d.quits != 0 {
		t.Fatal("closing tracks affected the entire application")
	}
	if err := d.OpenTracksWindow("analysis"); err != nil {
		t.Fatal(err)
	}
	tracks.requestClose() // A delayed notification from the previous window.
	if err := d.OpenTracksWindow("detection"); err != nil {
		t.Fatal(err)
	}
	if len(d.created) != 3 || d.created[2].focusCount != 1 {
		t.Fatal("stale close detached the replacement window")
	}
	if !reflect.DeepEqual(before, d.GetEditorState()) {
		t.Fatal("tracks window changed the draft")
	}
}

func TestConcurrentTracksWindowRequests(t *testing.T) {
	d := newTestDesktop(t)
	var group sync.WaitGroup
	for i := range 48 {
		group.Go(func() {
			mode := []string{"detection", "analysis", "drones", "orientation", "narrowband"}[i%5]
			if err := d.OpenTracksWindow(mode); err != nil {
				t.Error(err)
			}
			d.TracksWindowReady()
		})
	}
	group.Wait()
	if len(d.created) != 2 || d.created[1].focusCount != 47 {
		t.Fatal("concurrent requests did not share a single tracks window")
	}
}

func TestQuitWithTracksWindowOpen(t *testing.T) {
	for _, origin := range []string{"main", "application"} {
		t.Run(origin, func(t *testing.T) {
			d := newTestDesktop(t)
			d.EditorReady()
			if err := d.OpenTracksWindow("drones"); err != nil {
				t.Fatal(err)
			}
			main := d.created[0]
			main.visible, main.minimised = false, true
			if origin == "application" {
				d.quit()
			} else if main.requestClose() {
				t.Fatal("main window closed before the editor flushed")
			}
			if d.quits != 0 || !main.visible || main.minimised || main.focusCount != 1 ||
				len(main.messages) != 1 || main.messages[0].Name != "close-requested" || len(d.created[1].messages) != 0 {
				t.Fatal("quit did not target the main editor exactly once")
			}
			draft := d.GetEditorState().Config
			draft.MinPushSpeed++
			d.setCurrentConfig(&draft)
			if !d.CheckClose() || d.quits != 0 {
				t.Fatal("the editor did not get a chance to save its draft")
			}
			if err := d.ConfirmClose(false); err != nil {
				t.Fatal(err)
			}
			if d.quits != 1 || !main.requestClose() || d.quits != 1 {
				t.Fatal("cleanup was cancelled or restarted quit")
			}
			if err := d.OpenTracksWindow("analysis"); !errors.Is(err, context.Canceled) {
				t.Fatalf("open after shutdown returned %v", err)
			}
		})
	}
}

func TestMainCloseBeforeEditorReadyQuitsWithTracksOpen(t *testing.T) {
	d := newTestDesktop(t)
	if err := d.OpenTracksWindow("analysis"); err != nil {
		t.Fatal(err)
	}
	d.created[0].requestClose()
	if d.quits != 1 || len(d.created[0].messages) != 0 {
		t.Fatal("unmounted editor left the application running")
	}
}
