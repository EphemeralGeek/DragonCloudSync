package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"fyne.io/fyne/v2/widget"
	"github.com/dragon-enterprises/dragoncloudsync/pkg/client"
	"github.com/stretchr/testify/require"
)

// TestNewReturnsGUI verifies GUI construction succeeds with a client and version.
func TestNewReturnsGUI(t *testing.T) {
	g := New(client.NewTestClient("127.0.0.1:1"), "1.2.3")
	require.NotNil(t, g)
}

// TestBuildUIAssemblesMainWindow verifies the main window layout object is
// assembled without error.
func TestBuildUIAssemblesMainWindow(t *testing.T) {
	g := New(client.NewTestClient("127.0.0.1:1"), "1.2.3")
	require.NotNil(t, g.buildUI())
}

// TestRefreshStatusUpdatesLabels verifies status refresh propagates daemon
// data into the plugin and sync labels.
func TestRefreshStatusUpdatesLabels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var result interface{}
		if req.Method == "plugins.list" {
			result = []map[string]string{{"name": "notes", "id": "notes", "version": "1.0.0"}}
		} else {
			result = map[string]interface{}{"enabled": true, "interval": 30}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": result})
	}))
	defer srv.Close()

	g := New(client.NewTestClient(srv.Listener.Addr().String()), "1.2.3")
	pluginLabel := widget.NewLabel("Fetching plugins...")
	syncLabel := widget.NewLabel("Fetching sync status...")
	g.refreshStatus(pluginLabel, syncLabel)

	require.Contains(t, pluginLabel.Text, "notes")
	require.Contains(t, syncLabel.Text, "Enabled")
}
