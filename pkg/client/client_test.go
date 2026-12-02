package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// rpcEnvelope mirrors the JSON-RPC 2.0 response shape the daemon emits: a
// single response object carrying either a `result` or an `error` member.
type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      float64         `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *RPCError       `json:"error"`
}

// newTestServer spins up a fake JSON-RPC daemon endpoint.
func newTestServer(t *testing.T, result json.RawMessage, rpcErr *RPCError) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req RPCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		resp := map[string]interface{}{"jsonrpc": "2.0", "id": 1}
		if rpcErr != nil {
			resp["error"] = map[string]interface{}{
				"code":    rpcErr.Code,
				"message": rpcErr.Message,
			}
		} else {
			resp["result"] = result
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestCallUnmarshalsResult verifies a successful JSON-RPC reply is decoded
// into the caller's target struct.
func TestCallUnmarshalsResult(t *testing.T) {
	srv := newTestServer(t, json.RawMessage(`{"ok":true}`), nil)
	c := NewTestClient(srv.Listener.Addr().String())

	var out struct {
		OK bool `json:"ok"`
	}
	require.NoError(t, c.Call("status", nil, &out))
	require.True(t, out.OK)
}

// TestCallReturnsDaemonError verifies daemon-reported errors surface as Go
// errors instead of being silently swallowed.
func TestCallReturnsDaemonError(t *testing.T) {
	srv := newTestServer(t, nil, &RPCError{Code: -32000, Message: "peer offline"})
	c := NewTestClient(srv.Listener.Addr().String())

	var out struct {
		OK bool `json:"ok"`
	}
	err := c.Call("status", nil, &out)
	require.Error(t, err)
	require.Contains(t, err.Error(), "peer offline")
}

// TestCallTransportError verifies unreachable daemons return an error.
func TestCallTransportError(t *testing.T) {
	c := NewTestClient("127.0.0.1:1")
	var out struct {
		OK bool `json:"ok"`
	}
	err := c.Call("status", nil, &out)
	require.Error(t, err)
}

// TestCallSendsMethodAndParams verifies the JSON-RPC envelope carries the
// requested method and parameters.
func TestCallSendsMethodAndParams(t *testing.T) {
	var gotMethod string
	var gotParams map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req RPCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		gotMethod = req.Method
		_ = json.Unmarshal(req.Params, &gotParams)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": map[string]interface{}{"ok": true}})
	}))
	defer srv.Close()

	c := NewTestClient(srv.Listener.Addr().String())
	var out struct {
		OK bool `json:"ok"`
	}
	require.NoError(t, c.Call("sync.status", map[string]interface{}{"x": 1}, &out))
	require.Equal(t, "sync.status", gotMethod)
	require.Equal(t, map[string]interface{}{"x": float64(1)}, gotParams)
}
