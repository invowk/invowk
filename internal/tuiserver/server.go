// SPDX-License-Identifier: MPL-2.0

package tuiserver

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/invowk/invowk/internal/core/serverbase"
	"github.com/invowk/invowk/pkg/types"
)

const (
	// maxBindAttempts bounds how often Start retries binding every plan address
	// at one shared port.
	maxBindAttempts = 5

	// shutdownTimeout bounds graceful HTTP shutdown waiting for active handlers.
	shutdownTimeout = 5 * time.Second

	// headerContentType is the HTTP Content-Type response header name.
	headerContentType = "Content-Type"

	// errMsgServerShuttingDown is the HTTP error body returned when a request
	// arrives or is in flight during server shutdown.
	errMsgServerShuttingDown = "server shutting down"
)

// errServerStoppedDuringStart is returned by Start when Stop ran before the
// server became ready.
var errServerStoppedDuringStart = errors.New("TUI server stopped during start")

type (
	// TUIRequest represents a request for a TUI component to be rendered.
	// The HTTP handler sends these to the parent Bubbletea program via a channel.
	TUIRequest struct {
		// Component is the type of TUI component to render.
		Component Component
		// Options contains the component-specific options as raw JSON.
		Options json.RawMessage
		// ResponseCh is where the result should be sent.
		ResponseCh chan<- Response
	}

	// Server is an HTTP server that handles TUI rendering requests from child processes.
	// It listens on the addresses of its BindPlan (127.0.0.1 by default; never a
	// wildcard address unless the plan is the explicit wildcard opt-in), all at
	// one port, and every request must carry the session bearer token.
	//
	// Instead of rendering TUI components directly, the server sends requests
	// to a channel that the parent Bubbletea program reads from. This allows
	// TUI components to be rendered as overlays within the parent's alt-screen.
	//
	// A Server instance is single-use: once stopped or failed, create a new instance.
	Server struct {
		// base provides private state machine and lifecycle management.
		base *serverbase.Base

		// Immutable configuration (set at creation, never modified)
		plan       BindPlan
		httpServer *http.Server
		token      AuthToken

		// Lifecycle synchronization (mirrors sshserver):
		// - stopMu serializes Stop() and Start() failure teardown so every Stop()
		//   returns only after shutdown and WaitForShutdown() have completed.
		// - srvMu guards listeners, port, and tornDown across Start/publish,
		//   Stop/teardown, ListenAddrs, Port, and URLWithHost.
		stopMu      sync.Mutex
		srvMu       sync.Mutex
		listeners   []net.Listener
		port        types.ListenPort
		tornDown    bool
		activeServe atomic.Int32

		// Shutdown coordination (TUI-specific: used to signal HTTP handlers)
		shutdownCh       chan struct{}
		shutdownOnce     sync.Once
		requestChMu      sync.RWMutex
		requestChClosed  bool
		requestCloseOnce sync.Once

		// Request handling - mu protects concurrent access during TUI rendering.
		// Only one TUI component can be rendered at a time.
		mu sync.Mutex

		// requestCh receives TUI component requests from HTTP handlers.
		// The parent Bubbletea program should read from this channel.
		requestCh chan TUIRequest
	}
)

// New creates a new TUI server that listens on 127.0.0.1 only.
// The server uses token-based authentication for security.
// The server is not started until Start() is called.
func New() (*Server, error) {
	return NewWithBindPlan(LoopbackBindPlan())
}

// NewWithBindPlan creates a new TUI server that listens on the plan's
// addresses. The plan is validated, so an unspecified address is accepted only
// through WildcardBindPlan.
func NewWithBindPlan(plan BindPlan) (*Server, error) {
	if err := plan.Validate(); err != nil {
		return nil, err
	}
	token, err := generateToken(32)
	if err != nil {
		return nil, fmt.Errorf("failed to generate token: %w", err)
	}
	authToken := AuthToken(token)
	if err := authToken.Validate(); err != nil {
		return nil, fmt.Errorf("validate generated token: %w", err)
	}

	s := &Server{
		base:       serverbase.NewBase(),
		plan:       plan,
		token:      authToken,
		shutdownCh: make(chan struct{}),
		requestCh:  make(chan TUIRequest),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/tui", s.handleTUI)
	mux.HandleFunc("/health", s.handleHealth)

	s.httpServer = &http.Server{
		Handler: s.requireToken(mux),
		// Without this, net/http answers "OPTIONS *" itself, before the
		// handler, so the token check would never see it (D5).
		DisableGeneralOptionsHandler: true,
		ReadTimeout:                  30 * time.Second,
		WriteTimeout:                 5 * time.Minute, // Long timeout for user interaction
		IdleTimeout:                  60 * time.Second,
	}

	return s, nil
}

// Start binds every plan address and begins accepting connections. It returns
// once the server is Running, or with the error that prevented it.
//
// Every plan address is bound before any serve goroutine starts. For a
// restricted plan the server binds 127.0.0.1 on an ephemeral port first and
// then every other address at that port; if a later bind fails, all listeners
// are closed and the sequence starts over, at most maxBindAttempts times. The
// retry covers every error, not only EADDRINUSE, because Windows reports
// WSAEADDRINUSE, which errors.Is does not map to syscall.EADDRINUSE.
func (s *Server) Start(ctx context.Context) error {
	if err := s.base.TransitionToStarting(ctx); err != nil {
		return err
	}
	if s.base.State().IsTerminal() {
		return s.failStart(ctx, errServerStoppedDuringStart)
	}

	listeners, err := s.bindAll(ctx)
	if err != nil {
		return s.failStart(ctx, err)
	}
	return s.serveListeners(ctx, listeners)
}

// Stop gracefully shuts down the server. Safe to call multiple times and
// concurrently; every caller waits until HTTP handlers and serve goroutines
// have drained before returning.
func (s *Server) Stop() error {
	// Signal shutdown to handlers before taking stopMu so any in-flight
	// handleTUI waiting on requestCh or responseCh unblocks immediately.
	s.signalShutdown()

	s.stopMu.Lock()
	defer s.stopMu.Unlock()

	if !s.base.TransitionToStopping() {
		// Already stopped, stopping, failed, or transitioned Created -> Stopped.
		// Run idempotent teardown and wait for active goroutines before closing
		// requestCh so concurrent Stop calls serialize completion.
		err := s.teardown(context.Background())
		s.base.WaitForShutdown()
		s.closeRequestChannel()
		return err
	}

	err := s.teardown(context.Background())

	// Wait for serve goroutines to exit before marking Stopped or closing requestCh.
	s.base.WaitForShutdown()
	s.base.TransitionToStopped()
	s.closeRequestChannel()

	return err
}

// ListenAddrs returns the addresses the server is listening on, in plan
// order. It is empty before Start and after Stop.
func (s *Server) ListenAddrs() []net.Addr {
	s.srvMu.Lock()
	listeners := s.listeners
	s.srvMu.Unlock()

	addrs := make([]net.Addr, 0, len(listeners))
	for _, listener := range listeners {
		addrs = append(addrs, listener.Addr())
	}
	return addrs
}

// Port returns the port number the server is listening on.
func (s *Server) Port() types.ListenPort {
	s.srvMu.Lock()
	port := s.port
	s.srvMu.Unlock()
	return port
}

// URL returns the full server URL for localhost access (e.g., "http://127.0.0.1:54321").
// For container access, use URLWithHost() with the appropriate host address.
func (s *Server) URL() URL {
	return s.URLWithHost(types.HostServiceAddress("127.0.0.1")) //goplint:ignore -- localhost literal for loopback server URL
}

// URLWithHost returns the full server URL with a custom host (e.g., "http://host.docker.internal:54321").
// This is useful for containers that need to access the server via a different hostname.
func (s *Server) URLWithHost(host types.HostServiceAddress) URL {
	if err := host.Validate(); err != nil {
		return ""
	}
	return URL("http://" + net.JoinHostPort(host.String(), s.Port().String()))
}

// Token returns the authentication token.
func (s *Server) Token() AuthToken {
	return s.token
}

// RequestChannel returns the channel that receives TUI rendering requests.
// The parent Bubbletea program should read from this channel and render
// the requested components as overlays.
func (s *Server) RequestChannel() <-chan TUIRequest {
	return s.requestCh
}

// State returns the current server state.
func (s *Server) State() serverbase.State {
	return s.base.State()
}

// IsRunning returns whether the server is currently running and accepting connections.
func (s *Server) IsRunning() bool {
	return s.base.IsRunning()
}

// LastError returns the error that caused the Failed state, or nil.
func (s *Server) LastError() error {
	return s.base.LastError()
}

// Err returns a channel for receiving async errors.
func (s *Server) Err() <-chan error {
	return s.base.Err()
}

// serveListeners publishes the bound listeners and port, registers every serve
// goroutine before TransitionToRunning, and spawns one Serve goroutine per
// listener. Holding srvMu around WaitGroup registration and readiness
// guarantees Stop's teardown (which also acquires srvMu before WaitForShutdown)
// never runs WaitForShutdown concurrently with AddGoroutine.
func (s *Server) serveListeners(ctx context.Context, listeners []net.Listener) error {
	port, err := listenerPort(listeners[0])
	if err != nil {
		closeListeners(listeners)
		return s.failStart(ctx, err)
	}

	s.srvMu.Lock()
	if s.tornDown {
		s.srvMu.Unlock()
		closeListeners(listeners)
		return s.failStart(ctx, errServerStoppedDuringStart)
	}

	for range listeners {
		s.base.AddGoroutine()
	}
	s.base.TransitionToRunning()
	if !s.base.IsRunning() {
		// Stop (or another terminal transition) won before TransitionToRunning.
		// Undo WaitGroup registration before releasing srvMu so WaitForShutdown
		// cannot observe a mismatched count or concurrent Add/Done.
		for range listeners {
			s.base.DoneGoroutine()
		}
		s.srvMu.Unlock()
		closeListeners(listeners)
		if lastErr := s.base.LastError(); lastErr != nil {
			return s.failStart(ctx, lastErr)
		}
		return s.failStart(ctx, errServerStoppedDuringStart)
	}

	s.listeners = listeners
	s.port = port
	s.activeServe.Store(int32(len(listeners)))
	s.srvMu.Unlock()

	// One http.Server serves every listener. A Serve error on any listener
	// signals shutdown, fails the server once, and drains the HTTP server.
	for _, listener := range listeners {
		go s.serveListener(ctx, listener)
	}
	return nil
}

func (s *Server) serveListener(ctx context.Context, l net.Listener) {
	defer s.base.DoneGoroutine()
	defer func() {
		if s.activeServe.Add(-1) == 0 && s.base.State() == serverbase.StateFailed {
			s.closeRequestChannel()
		}
	}()

	if serveErr := s.httpServer.Serve(l); !errors.Is(serveErr, http.ErrServerClosed) {
		s.signalShutdown()
		if s.base.TransitionToFailed(fmt.Errorf("serve error: %w", serveErr)) != nil {
			// Drain active HTTP handlers before activeServe can reach 0 and close requestCh.
			shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
			if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
				_ = s.httpServer.Close()
			}
			cancel()
		}
	}
}

func (s *Server) failStart(ctx context.Context, cause error) error {
	s.stopMu.Lock()
	defer s.stopMu.Unlock()

	recorded := s.base.TransitionToFailed(cause)
	if teardownErr := s.teardown(context.WithoutCancel(ctx)); teardownErr != nil && recorded == nil {
		return errors.Join(cause, teardownErr)
	}
	s.base.WaitForShutdown()
	s.closeRequestChannel()

	if recorded != nil {
		return recorded
	}
	return cause
}

func (s *Server) teardown(parent context.Context) error {
	s.srvMu.Lock()
	if s.tornDown {
		s.srvMu.Unlock()
		return nil
	}
	s.tornDown = true
	listeners := s.listeners
	s.listeners = nil
	s.srvMu.Unlock()

	// Shutdown before closing listeners directly so http.Server sets inShutdown
	// before Serve observes closed listeners and returns ErrServerClosed cleanly.
	shutdownCtx, cancel := context.WithTimeout(parent, shutdownTimeout)
	defer cancel()
	err := s.httpServer.Shutdown(shutdownCtx)
	if err != nil {
		_ = s.httpServer.Close()
	}
	closeListeners(listeners)
	return err
}

func (s *Server) signalShutdown() {
	s.shutdownOnce.Do(func() { close(s.shutdownCh) })
}

func (s *Server) closeRequestChannel() {
	s.requestCloseOnce.Do(func() {
		s.requestChMu.Lock()
		s.requestChClosed = true
		close(s.requestCh)
		s.requestChMu.Unlock()
	})
}

// requireToken wraps every route, so /tui, /health and unknown paths all
// require the session token before routing, the method check or the body.
// The comparison runs in constant time; the only length it can leak is the
// fixed token length.
func (s *Server) requireToken(next http.Handler) http.Handler {
	expected := []byte("Bearer " + string(s.token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), expected) != 1 {
			w.Header().Set(headerContentType, "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("unauthorized"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handleHealth responds with 200 OK for authenticated health checks.
func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

// handleTUI is the main handler for TUI component requests.
// Instead of rendering components directly, it sends requests to the parent
// Bubbletea program via a channel and waits for the response.
func (s *Server) handleTUI(w http.ResponseWriter, r *http.Request) {
	// Only accept POST requests
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	defer func() { _ = r.Body.Close() }() // HTTP handler; close error non-critical

	// Read request body
	body, err := io.ReadAll(r.Body)
	if err != nil {
		s.sendError(w, "failed to read request body", http.StatusBadRequest)
		return
	}

	// Parse the request
	var req Request
	if err := json.Unmarshal(body, &req); err != nil {
		s.sendError(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := req.Component.Validate(); err != nil {
		s.sendError(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Acquire lock - only one TUI component at a time
	s.mu.Lock()
	defer s.mu.Unlock()

	// Create a response channel for this request
	responseCh := make(chan Response, 1)

	// Send the request to the parent Bubbletea program
	tuiReq := TUIRequest{
		Component:  req.Component,
		Options:    req.Options,
		ResponseCh: responseCh,
	}

	// Send request or handle shutdown. Holding requestChMu.RLock across the send
	// prevents any concurrent closeRequestChannel() from racing or panicking;
	// because signalShutdown() always precedes closeRequestChannel(), this select
	// unblocks immediately via <-s.shutdownCh during teardown.
	s.requestChMu.RLock()
	if s.requestChClosed {
		s.requestChMu.RUnlock()
		s.sendError(w, errMsgServerShuttingDown, http.StatusServiceUnavailable)
		return
	}
	select {
	case s.requestCh <- tuiReq:
		s.requestChMu.RUnlock()
	case <-s.shutdownCh:
		s.requestChMu.RUnlock()
		s.sendError(w, errMsgServerShuttingDown, http.StatusServiceUnavailable)
		return
	case <-r.Context().Done():
		s.requestChMu.RUnlock()
		s.sendError(w, "request cancelled", http.StatusRequestTimeout)
		return
	}

	// Wait for the response from the parent Bubbletea program
	select {
	case resp := <-responseCh:
		w.Header().Set(headerContentType, "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	case <-s.shutdownCh:
		s.sendError(w, errMsgServerShuttingDown, http.StatusServiceUnavailable)
	case <-r.Context().Done():
		s.sendError(w, "request cancelled", http.StatusRequestTimeout)
	}
}

// sendError sends an error response.
func (s *Server) sendError(w http.ResponseWriter, msg string, statusCode int) {
	w.Header().Set(headerContentType, "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(Response{Error: msg})
}

// generateToken generates a random hex-encoded token of the specified byte length.
func generateToken(bytes int) (string, error) {
	b := make([]byte, bytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// bindAll opens one listener per plan address, all at the same port.
func (s *Server) bindAll(ctx context.Context) ([]net.Listener, error) {
	var lc net.ListenConfig
	if s.plan.IsWildcard() {
		listener, err := lc.Listen(ctx, "tcp", "0.0.0.0:0")
		if err != nil {
			return nil, fmt.Errorf("failed to create listener: %w", err)
		}
		return []net.Listener{listener}, nil
	}

	addrs := s.plan.Addresses()
	var lastErr error
	for range maxBindAttempts {
		listeners, err := bindAtSharedPort(ctx, &lc, addrs)
		if err == nil {
			return listeners, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, fmt.Errorf("failed to create listeners after %d attempts: %w", maxBindAttempts, lastErr)
}

// bindAtSharedPort binds addrs[0] on an ephemeral port and every other address
// at that port. On any failure it closes what it opened.
func bindAtSharedPort(ctx context.Context, lc *net.ListenConfig, addrs []netip.Addr) ([]net.Listener, error) {
	first, err := lc.Listen(ctx, "tcp", netip.AddrPortFrom(addrs[0], 0).String())
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", addrs[0], err)
	}
	listeners := []net.Listener{first}
	tcpAddr, ok := first.Addr().(*net.TCPAddr)
	if !ok {
		closeListeners(listeners)
		return nil, fmt.Errorf("listener address has unexpected type %T", first.Addr())
	}
	port := strconv.Itoa(tcpAddr.Port)
	for _, addr := range addrs[1:] {
		listener, listenErr := lc.Listen(ctx, "tcp", net.JoinHostPort(addr.String(), port))
		if listenErr != nil {
			closeListeners(listeners)
			return nil, fmt.Errorf("listen on %s:%s: %w", addr, port, listenErr)
		}
		listeners = append(listeners, listener)
	}
	return listeners, nil
}

// listenerPort returns the validated TCP port of listener.
func listenerPort(listener net.Listener) (types.ListenPort, error) {
	tcpAddr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("listener address has unexpected type %T", listener.Addr())
	}
	rawPort := tcpAddr.Port
	port := types.ListenPort(rawPort)
	if err := port.Validate(); err != nil {
		return 0, fmt.Errorf("listener port: %w", err)
	}
	return port, nil
}

func closeListeners(listeners []net.Listener) {
	for _, listener := range listeners {
		_ = listener.Close() // Best-effort cleanup.
	}
}
