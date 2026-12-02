// Package client provides a shared RPC client used by the tray, CLI and app
// front-ends to talk to the running sync daemon.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"time"
)

// Client talks to the daemon over its local RPC socket.
type Client struct {
	transport http.RoundTripper
	baseURL   string
}

// New creates a Client connected to the running daemon via its unix socket.
func New(dataDir string) *Client {
	socketPath := filepath.Join(dataDir, "daemon.sock")
	return &Client{
		transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				dialer := &net.Dialer{}
				return dialer.DialContext(ctx, "unix", socketPath)
			},
		},
		baseURL: "http://localhost/rpc",
	}
}

// NewTestClient creates a Client against a TCP address (for testing).
func NewTestClient(addr string) *Client {
	return &Client{
		transport: http.DefaultTransport,
		baseURL:   "http://" + addr + "/rpc",
	}
}

// RPCRequest is a JSON-RPC request.
type RPCRequest struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// RPCError is the JSON-RPC error object carried in a response envelope.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Error implements the error interface so errors can be matched with errors.As.
func (e *RPCError) Error() string {
	if e == nil {
		return "rpc: unknown error"
	}
	return fmt.Sprintf("rpc: error %d: %s", e.Code, e.Message)
}

// RPCResponse is a JSON-RPC reply.
type RPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// Call sends an RPC request and unmarshals the result into v.
func (c *Client) Call(method string, params interface{}, v interface{}) error {
	var paramsJSON json.RawMessage
	if params != nil {
		var err error
		paramsJSON, err = json.Marshal(params)
		if err != nil {
			return err
		}
	}

	req := RPCRequest{Method: method, Params: paramsJSON}
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}

	httpClient := &http.Client{
		Transport: c.transport,
		Timeout:   5 * time.Second,
	}

	resp, err := httpClient.Post(c.baseURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("rpc call failed: %w", err)
	}
	defer resp.Body.Close()

	var rpcResp RPCResponse
	if err := json.NewDecoder(resp.Body).Decode(&rpcResp); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	if rpcResp.Error != nil {
		return rpcResp.Error
	}

	if v != nil && rpcResp.Result != nil {
		return json.Unmarshal(rpcResp.Result, v)
	}

	return nil
}
