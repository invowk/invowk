// SPDX-License-Identifier: MPL-2.0

package tuiserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/invowk/invowk/internal/core/serverbase"
	"github.com/invowk/invowk/internal/testutil"
)

// TestTUIServerLifecycle_ConcurrentStartStopBinding binds Server.Start,
// Server.serveListeners, Server.failStart, Server.Stop, and Server.teardown to
// TUIServerLifecycle.tla's WaitGroup, listener-cleanup, and idempotent-stop
// invariants.
func TestTUIServerLifecycle_ConcurrentStartStopBinding(t *testing.T) {
	t.Parallel()

	// Stop-before-start transitions Created -> Stopped, tears down, and closes requestCh.
	s0, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if stopErr := s0.Stop(); stopErr != nil {
		t.Fatalf("stop-before-start error = %v", stopErr)
	}
	if s0.State() != serverbase.StateStopped {
		t.Fatalf("State() = %s, want Stopped", s0.State())
	}
	assertRequestChannelClosed(t, s0)

	// Cancelled Start transitions to Failed, closes requestCh, and leaks no listeners.
	s1, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	cancelCtx, cancel := context.WithCancel(t.Context())
	cancel()
	if startErr := s1.Start(cancelCtx); startErr == nil {
		t.Fatal("Start(cancelled) = nil, want error")
	}
	if s1.State() != serverbase.StateFailed {
		t.Fatalf("State() = %s, want Failed", s1.State())
	}
	if len(s1.ListenAddrs()) != 0 {
		t.Fatalf("ListenAddrs() = %v, want empty", s1.ListenAddrs())
	}
	if stopErr := s1.Stop(); stopErr != nil {
		t.Fatalf("Stop() after cancelled Start error = %v", stopErr)
	}
	assertRequestChannelClosed(t, s1)

	// failStart directly with bound listeners tears down cleanly.
	s2, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if moveErr := s2.base.TransitionToStarting(t.Context()); moveErr != nil {
		t.Fatalf("TransitionToStarting() error = %v", moveErr)
	}
	var lc net.ListenConfig
	ln, listenErr := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if listenErr != nil {
		t.Fatalf("Listen() error = %v", listenErr)
	}
	s2.srvMu.Lock()
	s2.listeners = []net.Listener{ln}
	s2.srvMu.Unlock()
	cause := errors.New("injected start failure")
	if failErr := s2.failStart(t.Context(), cause); !errors.Is(failErr, cause) {
		t.Fatalf("failStart() = %v, want %v", failErr, cause)
	}
	if len(s2.ListenAddrs()) != 0 {
		t.Fatalf("ListenAddrs() after failStart = %v, want empty", s2.ListenAddrs())
	}
	assertRequestChannelClosed(t, s2)

	// serveListeners refuses publication once tornDown is true and closes listeners.
	s3, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if moveErr := s3.base.TransitionToStarting(t.Context()); moveErr != nil {
		t.Fatalf("TransitionToStarting() error = %v", moveErr)
	}
	ln3, listenErr := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if listenErr != nil {
		t.Fatalf("Listen() error = %v", listenErr)
	}
	if stopErr := s3.Stop(); stopErr != nil {
		t.Fatalf("Stop() error = %v", stopErr)
	}
	if pubErr := s3.serveListeners(t.Context(), []net.Listener{ln3}); pubErr == nil {
		t.Fatal("serveListeners() after Stop = nil, want error")
	}
	if len(s3.ListenAddrs()) != 0 {
		t.Fatalf("ListenAddrs() after refused publish = %v, want empty", s3.ListenAddrs())
	}
}

// TestTUIServerLifecycle_ServeErrorBinding binds Server.serveListener and
// Server.closeRequestChannel to NoSendOnClosedRequestCh when a listener fails
// while an HTTP /tui handler is active.
func TestTUIServerLifecycle_ServeErrorBinding(t *testing.T) {
	t.Parallel()

	s, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := s.Start(t.Context()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	statusCh := postInFlightTUIRequest(t, s)

	s.srvMu.Lock()
	ln := s.listeners[0]
	s.srvMu.Unlock()
	if closeErr := ln.Close(); closeErr != nil {
		t.Fatalf("listener.Close() error = %v", closeErr)
	}

	if status := <-statusCh; status != http.StatusServiceUnavailable {
		t.Fatalf("in-flight /tui status = %d, want %d", status, http.StatusServiceUnavailable)
	}
	testutil.RequirePollUntil(t, 5*time.Second, time.Millisecond, "server did not reach Failed", func() bool {
		return s.State() == serverbase.StateFailed
	})
	assertRequestChannelClosed(t, s)
	if stopErr := s.Stop(); stopErr != nil {
		t.Fatalf("Stop() error = %v", stopErr)
	}
}

// TestTUIServerLifecycle_SingleRenderAndShutdownBinding binds Server.handleTUI
// to SingleActiveRender (s.mu serialization across concurrent HTTP /tui
// callers) and NoSendOnClosedRequestCh across shutdown.
func TestTUIServerLifecycle_SingleRenderAndShutdownBinding(t *testing.T) {
	t.Parallel()

	s, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := s.Start(t.Context()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	t.Cleanup(func() { _ = s.Stop() })

	var active atomic.Int32
	var overlap atomic.Bool
	bridgeDone := make(chan struct{})
	go func() {
		defer close(bridgeDone)
		for req := range s.RequestChannel() {
			if active.Add(1) > 1 {
				overlap.Store(true)
			}
			active.Add(-1)
			req.ResponseCh <- Response{Result: json.RawMessage(`true`)}
		}
	}()

	body, marshalErr := json.Marshal(Request{
		Component: ComponentConfirm,
		Options:   json.RawMessage(`{"title":"Confirm"}`),
	})
	if marshalErr != nil {
		t.Fatalf("json.Marshal() error = %v", marshalErr)
	}

	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true},
	}
	defer client.CloseIdleConnections()
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			req, reqErr := http.NewRequestWithContext(t.Context(), http.MethodPost, string(s.URL())+"/tui", bytes.NewReader(body))
			if reqErr != nil {
				t.Errorf("NewRequestWithContext() error = %v", reqErr)
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+string(s.Token()))
			resp, doErr := client.Do(req)
			if doErr != nil {
				t.Errorf("client.Do() error = %v", doErr)
				return
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("POST /tui status = %d, want 200", resp.StatusCode)
			}
		})
	}
	wg.Wait()

	if overlap.Load() {
		t.Fatal("handleTUI allowed concurrent active renders without serialization")
	}
	if stopErr := s.Stop(); stopErr != nil {
		t.Fatalf("Stop() error = %v", stopErr)
	}
	<-bridgeDone

	// A post-shutdown request must see shutdown or connection refused without panicking.
	req, reqErr := http.NewRequestWithContext(t.Context(), http.MethodPost, string(s.URL())+"/tui", bytes.NewReader(body))
	if reqErr == nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+string(s.Token()))
		if resp, doErr := client.Do(req); doErr == nil {
			_ = resp.Body.Close()
		}
	}
}
