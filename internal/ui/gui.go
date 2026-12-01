// Package ui provides the Fyne-based graphical interface for the
// DragonCloudSync control plane.
package ui

import (
	"fmt"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/dragon-enterprises/dragoncloudsync/pkg/client"
)

// GUI wraps the Fyne application.
type GUI struct {
	mu      sync.Mutex
	fyneApp fyne.App
	client  *client.Client
	version string
}

// New creates a new GUI instance that communicates with the daemon via RPC.
func New(c *client.Client, version string) *GUI {
	return &GUI{
		client:  c,
		version: version,
	}
}

// Run initializes Fyne and blocks until the window is closed.
func (g *GUI) Run() error {
	a := app.New()
	g.fyneApp = a

	w := a.NewWindow(fmt.Sprintf("DragonCloudSync v%s", g.version))
	w.Resize(fyne.NewSize(960, 640))

	w.SetContent(g.buildUI())
	w.ShowAndRun()

	return nil
}

// buildUI assembles the main window layout.
func (g *GUI) buildUI() fyne.CanvasObject {
	header := widget.NewLabel(fmt.Sprintf("DragonCloudSync v%s", g.version))
	header.Importance = widget.HighImportance

	pluginLabel := widget.NewLabel("Fetching plugins...")
	pluginContent := widget.NewCard(
		"Plugins",
		"Manage your installed plugins",
		pluginLabel,
	)

	syncLabel := widget.NewLabel("Fetching sync status...")
	syncContent := widget.NewCard(
		"Sync",
		"Background synchronization status",
		syncLabel,
	)

	settingsContent := widget.NewCard(
		"Settings",
		"Application configuration",
		widget.NewLabel("Settings panel coming soon."),
	)

	refreshBtn := widget.NewButton("Refresh", func() {
		g.refreshStatus(pluginLabel, syncLabel)
	})

	g.refreshStatus(pluginLabel, syncLabel)

	tabs := container.NewAppTabs(
		container.NewTabItem("Plugins", pluginContent),
		container.NewTabItem("Sync", syncContent),
		container.NewTabItem("Settings", settingsContent),
	)

	return container.NewBorder(
		header,
		refreshBtn,
		nil,
		nil,
		tabs,
	)
}

// refreshStatus pulls latest status from the daemon and updates the UI.
func (g *GUI) refreshStatus(pluginLabel *widget.Label, syncLabel *widget.Label) {
	var plugins []map[string]string
	if err := g.client.Call("plugins.list", nil, &plugins); err != nil {
		pluginLabel.SetText(fmt.Sprintf("Error fetching plugins: %v", err))
	} else {
		if len(plugins) == 0 {
			pluginLabel.SetText("No plugins loaded yet.")
		} else {
			lines := make([]string, 0, len(plugins))
			for _, p := range plugins {
				lines = append(lines, fmt.Sprintf("  • %s (%s) v%s", p["name"], p["id"], p["version"]))
			}
			pluginLabel.SetText("Loaded plugins:\n" + strings.Join(lines, "\n"))
		}
	}

	var syncStatus map[string]interface{}
	if err := g.client.Call("sync.status", nil, &syncStatus); err != nil {
		syncLabel.SetText(fmt.Sprintf("Error fetching sync status: %v", err))
	} else {
		enabled := syncStatus["enabled"]
		interval := syncStatus["interval"]
		syncLabel.SetText(fmt.Sprintf("Enabled: %v\nInterval: %v seconds", enabled, interval))
	}
}
