package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/dragon-enterprises/dragoncloudsync/pkg/client"
	"github.com/stretchr/testify/require"
)

// newTestRunner builds a Runner whose client talks to a local fake JSON-RPC
// daemon endpoint.
func newTestRunner(t *testing.T, result json.RawMessage, rpcErr string) *Runner {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var env struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&env); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		resp := map[string]interface{}{"jsonrpc": "2.0", "id": 1}
		if rpcErr != "" {
			resp["error"] = map[string]interface{}{"code": -32000, "message": rpcErr}
		} else {
			resp["result"] = result
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	return &Runner{client: client.NewTestClient(srv.Listener.Addr().String())}
}

// captureStdout runs fn while capturing everything written to os.Stdout.
func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	rp, wp, err := os.Pipe()
	require.NoError(t, err)
	os.Stdout = wp
	fnErr := fn()
	wp.Close()
	os.Stdout = old
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, rp)
	return buf.String(), fnErr
}

// TestRunWithoutArgsReturnsUsageError verifies the CLI rejects missing commands.
func TestRunWithoutArgsReturnsUsageError(t *testing.T) {
	r := &Runner{client: client.NewTestClient("127.0.0.1:1")}
	err := r.Run([]string{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "usage: drcl <command> [args]")
}

// TestRunUnknownCommandReturnsError verifies unknown subcommands are rejected.
func TestRunUnknownCommandReturnsError(t *testing.T) {
	r := &Runner{client: client.NewTestClient("127.0.0.1:1")}
	err := r.Run([]string{"bogus"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "unknown command")
}

// TestRunStatusPrintsDaemonStatus verifies the status subcommand prints the
// daemon status as JSON on stdout.
func TestRunStatusPrintsDaemonStatus(t *testing.T) {
	r := newTestRunner(t, json.RawMessage(`{"running":true,"enabled":true}`), "")
	out, err := captureStdout(t, func() error { return r.Run([]string{"status"}) })
	require.NoError(t, err)
	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(out), &parsed))
	require.Equal(t, true, parsed["running"])
}

// TestRunVersionPrintsVersion verifies the version subcommand prints the
// daemon version as JSON on stdout.
func TestRunVersionPrintsVersion(t *testing.T) {
	r := newTestRunner(t, json.RawMessage(`{"version":"1.2.3"}`), "")
	out, err := captureStdout(t, func() error { return r.Run([]string{"version"}) })
	require.NoError(t, err)
	var parsed map[string]string
	require.NoError(t, json.Unmarshal([]byte(out), &parsed))
	require.Equal(t, "1.2.3", parsed["version"])
}
