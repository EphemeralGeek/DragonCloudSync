// Package tray provides a system tray applet for controlling the DragonCloudSync
// daemon.
package tray

import (
	"fmt"
	"sync"

	"fyne.io/fyne/v2/app"
	"fyne.io/systray"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
	"github.com/dragon-enterprises/dragoncloudsync/pkg/client"
)

// TrayApp manages the system tray lifecycle.
type TrayApp struct {
	client     *client.Client
	statusText string
	mu         sync.Mutex
}

// New creates a new TrayApp.
func New() (*TrayApp, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	return &TrayApp{
		client: client.New(cfg.DataDirOrDefault()),
	}, nil
}

// Run starts the system tray applet.
func (t *TrayApp) Run() error {
	a := app.New()

	var statusItem *systray.MenuItem

	systray.Run(func() {
		systray.SetTitle("DragonCloudSync")
		systray.SetTooltip("DragonCloudSync")

		statusItem = systray.AddMenuItem("Syncing...", "Sync status")
		devicesItem := systray.AddMenuItem("Devices", "Synced devices")
		conflictsItem := systray.AddMenuItem("Conflicts", "Resolve conflicts")
		settingsItem := systray.AddMenuItem("Settings", "FIPS mode and paths")
		quitItem := systray.AddMenuItem("Quit", "Exit")

		go func() {
			for {
				select {
				case <-statusItem.ClickedCh:
					t.fetchStatus(statusItem)
				case <-devicesItem.ClickedCh:
					// TODO: show devices in a window or toast.
				case <-conflictsItem.ClickedCh:
					// TODO: open conflicts window.
				case <-settingsItem.ClickedCh:
					// TODO: open settings window.
				case <-quitItem.ClickedCh:
					systray.Quit()
				}
			}
		}()

		t.fetchStatus(statusItem)
	}, func() {
		a.Quit()
	})

	return nil
}

// fetchStatus pulls the latest daemon status and updates the tray menu item.
func (t *TrayApp) fetchStatus(item *systray.MenuItem) {
	var result map[string]interface{}
	if err := t.client.Call("status", nil, &result); err != nil {
		t.setStatus("Offline")
		item.SetTooltip(fmt.Sprintf("Error: %v", err))
		return
	}

	if running, ok := result["running"].(bool); ok && running {
		t.setStatus("Running")
		item.SetTooltip("Sync active")
	} else {
		t.setStatus("Stopped")
		item.SetTooltip("Sync inactive")
	}
}

// setStatus records the last known sync status.
func (t *TrayApp) setStatus(text string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.statusText = text
}
