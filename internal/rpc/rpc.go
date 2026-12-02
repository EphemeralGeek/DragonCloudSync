// Package rpc implements the JSON-RPC 2.0 server used by the DragonCloudSync
// control plane (system tray, CLI, GUI) to talk to the running daemon.
//
// The daemon listens on a local unix socket (see internal/client) and exposes
// a small set of methods:
//
//   - status         -> daemon status snapshot
//   - version        -> daemon version metadata
//   - plugins.list  -> installed plugin list
//   - sync.status   -> background sync configuration / state
//   - sync.now       -> trigger a manual sync pass
//   - conflicts.list-> unresolved merge conflicts
//
// All methods are registered on a Handler and served over HTTP so the same
// implementation can be reused over unix sockets (production) and TCP
// (testing / remote debugging).
package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
)

// JSONRPCVersion is the JSON-RPC protocol version implemented by the daemon.
const JSONRPCVersion = "2.0"

// Error codes used across the JSON-RPC surface.
const (
	// ErrParseError is returned when the request body is not valid JSON.
	ErrParseError = -32700
	// ErrInvalidRequest is returned when the envelope is not a valid request.
	ErrInvalidRequest = -32600
	// ErrMethodNotFound is returned when the method is not registered.
	ErrMethodNotFound = -32601
	// ErrInvalidParams is returned when method parameters are malformed.
	ErrInvalidParams = -32602
	// ErrInternalError is returned when a method handler fails.
	ErrInternalError = -32603
)

// Error is a JSON-RPC error object.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Error implements the error interface so errors can be matched with errors.As.
func (e *Error) Error() string {
	if e == nil {
		return "rpc: nil error"
	}
	return "rpc: " + e.Message
}

// Request is the JSON-RPC 2.0 request envelope.
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Response is the JSON-RPC 2.0 response envelope.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// MethodFunc handles a JSON-RPC method invocation.
type MethodFunc func(ctx context.Context, params json.RawMessage) (json.RawMessage, error)

// Handler is a registry of JSON-RPC method handlers.
type Handler struct {
	methods map[string]MethodFunc
}

// NewHandler returns a new Handler with no methods registered.
func NewHandler() *Handler {
	return &Handler{methods: make(map[string]MethodFunc)}
}

// Register adds or replaces the handler bound to name.
func (h *Handler) Register(name string, fn MethodFunc) {
	h.methods[name] = fn
}

// Handle resolves and invokes the handler registered for method, mapping
// unknown methods to a JSON-RPC method-not-found error.
func (h *Handler) Handle(ctx context.Context, method string, params json.RawMessage) (json.RawMessage, error) {
	fn, ok := h.methods[method]
	if !ok {
		return nil, &Error{Code: ErrMethodNotFound, Message: "method not found: " + method}
	}
	return fn(ctx, params)
}

// Server serves JSON-RPC over HTTP on the given listener.
type Server struct {
	handler    *Handler
	httpServer *http.Server
}

// NewServer returns a JSON-RPC HTTP server backed by handler.
func NewServer(handler *Handler) *Server {
	s := &Server{handler: handler}
	s.httpServer = &http.Server{Handler: http.HandlerFunc(s.ServeHTTP)}
	return s
}

// Serve accepts connections on lis and serves JSON-RPC until ctx is done.
func (s *Server) Serve(ctx context.Context, lis net.Listener) error {
	go func() { _ = http.Serve(lis, s.httpServer.Handler) }()
	<-ctx.Done()
	return nil
}

// Stop shuts the JSON-RPC server down.
func (s *Server) Stop() error { return s.httpServer.Shutdown(context.Background()) }

// ServeHTTP implements the http.Handler interface used for dispatch.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, nil, http.StatusMethodNotAllowed, ErrInvalidRequest, "method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	var req Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, nil, http.StatusBadRequest, ErrParseError, "parse error")
		return
	}
	if req.JSONRPC != JSONRPCVersion || req.Method == "" || req.ID == nil {
		writeError(w, req.ID, http.StatusBadRequest, ErrInvalidRequest, "invalid request envelope")
		return
	}
	result, err := s.handler.Handle(r.Context(), req.Method, req.Params)
	if err != nil {
		var jerr *Error
		if errors.As(err, &jerr) {
			writeError(w, req.ID, http.StatusOK, jerr.Code, jerr.Message)
		} else {
			writeError(w, req.ID, http.StatusOK, ErrInternalError, err.Error())
		}
		return
	}
	writeResult(w, req.ID, result)
}

const maxRequestBytes int64 = 10 << 20 // 10 MiB request body limit.

// writeResult writes a successful JSON-RPC response.
func writeResult(w http.ResponseWriter, id json.RawMessage, result json.RawMessage) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(Response{JSONRPC: JSONRPCVersion, ID: id, Result: result})
}

// writeError writes a JSON-RPC error response.
func writeError(w http.ResponseWriter, id json.RawMessage, status int, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Response{JSONRPC: JSONRPCVersion, ID: id, Error: &Error{Code: code, Message: message}})
}
