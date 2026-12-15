package main

import (
	"context"
	"os/exec"
	"strings"

	"github.com/junaidmd0980/swoop/internal/app"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Version is shown on the About page.
const Version = "0.2.0"

type App struct {
	ctx context.Context
	svc *app.Service
}

func NewApp() *App { return &App{svc: app.New()} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.svc.SetEmitter(func(event string, data any) {
		runtime.EventsEmit(ctx, event, data)
	})
}

func (a *App) shutdown(ctx context.Context) {
	a.svc.StopReceiving()
	a.svc.Cancel()
}

// ----- methods below become JavaScript functions -----

// settings
func (a *App) GetConfig() app.Config                           { return a.svc.LoadConfig() }
func (a *App) GetSettings() app.Config                         { return a.svc.LoadConfig() }
func (a *App) SaveSettings(cfg app.Config) (app.Config, error) { return a.svc.SaveSettings(cfg) }

func (a *App) ChooseOutDir() (string, error) {
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Where should received files be saved?",
	})
	if err != nil || dir == "" {
		return "", err
	}
	cfg := a.svc.LoadConfig()
	cfg.OutDir = dir
	return dir, a.svc.SaveConfig(cfg)
}

// PickSaveFolder only chooses a folder; the Settings page saves it.
func (a *App) PickSaveFolder() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose where received files are saved",
	})
}

// receiving
func (a *App) CancelIncoming() { a.svc.CancelIncoming() }
func (a *App) StartReceiving() (app.ReceiveInfo, error) {
	return a.svc.StartReceiving(a.svc.LoadConfig().OutDir)
}
func (a *App) StopReceiving()                        { a.svc.StopReceiving() }
func (a *App) RespondToOffer(id string, accept bool) { a.svc.RespondToOffer(id, accept) }

// sending
func (a *App) FindPeers() ([]app.PeerView, error) { return a.svc.FindPeers() }
func (a *App) Cancel()                            { a.svc.Cancel() }

func (a *App) Preview(paths []string) (app.PreviewInfo, error) {
	return a.svc.Preview(paths)
}

func (a *App) Send(ip string, port int, fingerprint, pin string, paths []string, peerName string) error {
	return a.svc.Send(ip, port, fingerprint, pin, paths, peerName)
}

// history and help
func (a *App) GetHistory() []app.HistoryItem  { return a.svc.GetHistory() }
func (a *App) ClearHistory() error            { return a.svc.ClearHistory() }
func (a *App) DiagnoseNetwork() app.Diagnosis { return a.svc.DiagnoseNetwork() }
func (a *App) AppVersion() string             { return Version }

// dialogs and the system
func (a *App) PickFiles() ([]string, error) {
	return runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose files to send"})
}

func (a *App) PickFolder() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a folder to send"})
}

func (a *App) OpenFolder(path string) {
	_ = exec.Command("explorer", path).Start()
}

// OpenURL only opens this project's own GitHub pages.
func (a *App) OpenURL(url string) {
	if strings.HasPrefix(url, "https://github.com/junaidmd0980/swoop") {
		runtime.BrowserOpenURL(a.ctx, url)
	}
}
