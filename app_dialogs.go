package main

import (
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func dialogDirectory(path string) string {
	if path == "" {
		return ""
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return path
	}
	dir := filepath.Dir(path)
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir
	}
	return ""
}

func (a *App) openDialog(title string) *application.OpenFileDialogStruct {
	return application.Get().Dialog.OpenFile().
		AttachToWindow(a.window).
		SetTitle(title).
		SetMessage(title)
}

func (a *App) saveDialog(title, filename, label, pattern string) (string, error) {
	return application.Get().Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title: title, Message: title, Filename: filename,
		CanCreateDirectories: true,
		Window:               a.window,
		Filters:              []application.FileFilter{{DisplayName: label, Pattern: pattern}},
	}).PromptForSingleSelection()
}

func (a *App) SelectDirectory(currentPath, title string) (string, error) {
	return a.openDialog(title).
		CanChooseFiles(false).
		CanChooseDirectories(true).
		SetDirectory(dialogDirectory(currentPath)).
		PromptForSingleSelection()
}

func (a *App) SelectFPVVideo(currentPath, title string) (string, error) {
	return a.openDialog(title).
		CanChooseFiles(true).
		CanChooseDirectories(false).
		SetDirectory(dialogDirectory(currentPath)).
		AddFilter(title, "*.mp4;*.mov;*.m4v;*.mkv;*.avi;*.webm;*.ts;*.mts;*.m2ts").
		PromptForSingleSelection()
}

func (a *App) ImportScene() (string, error) {
	if a.sceneManager == nil {
		return "", errScenesUnavailable
	}
	text := a.dialogMessages()
	path, err := a.openDialog(text.importTitle).AddFilter(text.jsonFiles, "*.json").PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	a.editMu.Lock()
	defer a.editMu.Unlock()
	return a.sceneManager.Import(path)
}

func (a *App) ExportScene(name string) (string, error) {
	if a.sceneManager == nil {
		return "", errScenesUnavailable
	}
	text := a.dialogMessages()
	path, err := a.saveDialog(text.exportTitle, name+".json", text.jsonFiles, "*.json")
	if err != nil || path == "" {
		return "", err
	}
	return a.sceneManager.Export(name, path)
}
