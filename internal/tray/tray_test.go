package tray

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"fyne.io/systray"
	"github.com/dragon-enterprises/dragoncloudsync/pkg/client"
	"github.com/stretchr/testify/require"
)

// newTestTray builds a TrayApp wired to a fake JSON-RPC daemon endpoint.
func newTestTray(t *testing.T, result map[string]interface{}) *TrayApp {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": result})
	}))
	t.Cleanup(srv.Close)
	return &TrayApp{
		client:     client.NewTestClient(srv.Listener.Addr().String()),
		statusText: "",
		mu:         sync.Mutex{},
	}
}

// newFakeMenuItem builds a systray MenuItem that can be observed by tests.
func newFakeMenuItem() *systray.MenuItem {
	return &systray.MenuItem{ClickedCh: make(chan struct{})}
}

// TestNewReturnsTrayApp verifies tray construction succeeds with defaults.
func TestNewReturnsTrayApp(t *testing.T) {
	ta, err := New()
	require.NoError(t, err)
	require.NotNil(t, ta)
}

// TestSetStatusStoresText verifies status text is recorded under lock.
func TestSetStatusStoresText(t *testing.T) {
	ta := &TrayApp{client: client.NewTestClient("127.0.0.1:1"), statusText: "", mu: sync.Mutex{}}
	ta.setStatus("Running")
	require.Equal(t, "Running", ta.statusText)
}

// TestFetchStatusRunning verifies a running daemon flips tray status.
func TestFetchStatusRunning(t *testing.T) {
	ta := newTestTray(t, map[string]interface{}{"running": true})
	item := newFakeMenuItem()
	ta.fetchStatus(item)
	require.Eventually(t, func() bool { return ta.statusText == "Running" }, 2*time.Second, 10*time.Millisecond)
}

// TestFetchStatusStopped verifies a stopped daemon flips tray status.
func TestFetchStatusStopped(t *testing.T) {
	ta := newTestTray(t, map[string]interface{}{"running": false})
	item := newFakeMenuItem()
	ta.fetchStatus(item)
	require.Eventually(t, func() bool { return ta.statusText == "Stopped" }, 2*time.Second, 10*time.Millisecond)
}

// TestFetchStatusOfflineWhenDaemonUnreachable verifies a failed status call
// degrades to the Offline state instead of panicking.
func TestFetchStatusOfflineWhenDaemonUnreachable(t *testing.T) {
	ta := &TrayApp{client: client.NewTestClient("127.0.0.1:1"), statusText: "", mu: sync.Mutex{}}
	item := newFakeMenuItem()
	ta.fetchStatus(item)
	require.Equal(t, "Offline", ta.statusText)
}
