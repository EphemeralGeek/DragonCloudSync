package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// newTestServer spins up a JSON-RPC test server backed by the given handler.
func newTestServer(t *testing.T, h *Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(&Server{handler: h})
	t.Cleanup(srv.Close)
	return srv
}

// postJSON sends a JSON-RPC request and returns the raw response envelope.
func postJSON(t *testing.T, url string, body interface{}) (Response, error) {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, json.NewEncoder(&buf).Encode(body))
	resp, err := http.Post(url, "application/json", &buf)
	require.NoError(t, err)
	defer resp.Body.Close()
	var env Response
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	return env, nil
}

// TestHandleMethodNotFound verifies unknown methods map to a JSON-RPC error.
func TestHandleMethodNotFound(t *testing.T) {
	h := NewHandler()
	_, err := h.Handle(context.Background(), "nope.not.a.method", json.RawMessage(`{}`))
	var jerr *Error
	require.ErrorAs(t, err, &jerr)
	require.Equal(t, ErrMethodNotFound, jerr.Code)
}

// TestServeHTTPMethodNotAllowed verifies non-POST requests are rejected.
func TestServeHTTPMethodNotAllowed(t *testing.T) {
	srv := newTestServer(t, NewHandler())
	resp, err := http.Get(srv.URL)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
}

// TestServeHTTPOkResult verifies a successful method invocation round-trips.
func TestServeHTTPOkResult(t *testing.T) {
	h := NewHandler()
	h.Register("test.echo", func(ctx context.Context, params json.RawMessage) (json.RawMessage, error) {
		var p struct {
			Message string `json:"message"`
		}
		require.NoError(t, json.Unmarshal(params, &p))
		out, err := json.Marshal(map[string]string{"echo": p.Message})
		if err != nil {
			return nil, err
		}
		return out, nil
	})
	srv := newTestServer(t, h)

	env, err := postJSON(t, srv.URL, map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      7,
		"method":  "test.echo",
		"params":  map[string]string{"message": "hello"},
	})
	require.NoError(t, err)
	require.Nil(t, env.Error)
	require.Equal(t, json.RawMessage(`7`), env.ID)
	var result map[string]string
	require.NoError(t, json.Unmarshal(env.Result, &result))
	require.Equal(t, "hello", result["echo"])
}

// TestServeHTTPParseError verifies malformed JSON yields a parse error.
func TestServeHTTPParseError(t *testing.T) {
	srv := newTestServer(t, NewHandler())
	resp, err := http.Post(srv.URL, "application/json", bytes.NewReader([]byte(`{not json`)))
	require.NoError(t, err)
	defer resp.Body.Close()
	var env Response
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	require.NotNil(t, env.Error)
	require.Equal(t, ErrParseError, env.Error.Code)
}

// TestServeHTTPInvalidEnvelope verifies a bad JSONRPC version is rejected.
func TestServeHTTPInvalidEnvelope(t *testing.T) {
	srv := newTestServer(t, NewHandler())
	env, err := postJSON(t, srv.URL, map[string]interface{}{
		"jsonrpc": "1.0",
		"id":      1,
		"method":  "status",
		"params":  map[string]interface{}{},
	})
	require.NoError(t, err)
	require.NotNil(t, env.Error)
	require.Equal(t, ErrInvalidRequest, env.Error.Code)
}

// TestServeHTTPHandlerError verifies handler failures surface as RPC errors.
func TestServeHTTPHandlerError(t *testing.T) {
	h := NewHandler()
	h.Register("test.fail", func(ctx context.Context, params json.RawMessage) (json.RawMessage, error) {
		return nil, &Error{Code: ErrInternalError, Message: "boom"}
	})
	srv := newTestServer(t, h)
	env, err := postJSON(t, srv.URL, map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "test.fail",
		"params":  map[string]interface{}{},
	})
	require.NoError(t, err)
	require.NotNil(t, env.Error)
	require.Equal(t, ErrInternalError, env.Error.Code)
	require.Contains(t, env.Error.Message, "boom")
}
