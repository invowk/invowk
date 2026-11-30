// SPDX-License-Identifier: MPL-2.0

package tuiserver

import (
	"bytes"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/invowk/invowk/internal/core/serverbase"
	"github.com/invowk/invowk/internal/testutil"
)

func postInFlightTUIRequest(t *testing.T, server *Server) <-chan int {
	t.Helper()

	body, err := json.Marshal(Request{
		Component: ComponentConfirm,
		Options:   json.RawMessage(`{"title":"Confirm"}`),
	})
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, string(server.URL())+"/tui", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequestWithContext() error = %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+string(server.Token()))

	statusCh := make(chan int, 1)
	client := &http.Client{Timeout: 5 * time.Second}
	go func() {
		resp, doErr := client.Do(req)
		if doErr != nil {
			statusCh <- -1
			return
		}
		defer func() { _ = resp.Body.Close() }()
		statusCh <- resp.StatusCode
	}()

	// Wait until handleTUI has acquired s.mu and entered the requestCh select.
	testutil.RequirePollUntil(t, 5*time.Second, time.Millisecond, "handleTUI did not acquire s.mu", func() bool {
		if server.mu.TryLock() {
			server.mu.Unlock()
			return false
		}
		return true
	})

	return statusCh
}

func assertRequestChannelClosed(t *testing.T, server *Server) {
	t.Helper()

	select {
	case _, ok := <-server.RequestChannel():
		if ok {
			t.Fatal("RequestChannel() yielded unexpected item; expected closed channel")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for RequestChannel() to close")
	}
}

// TestServerConcurrentDoubleStopDuringInFlightTUIRequest verifies that two
// concurrent Stop() calls while handleTUI is blocked sending on requestCh
// serialize cleanly and drain handleTUI before closing requestCh.
func TestServerConcurrentDoubleStopDuringInFlightTUIRequest(t *testing.T) {
	t.Parallel()

	server, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := server.Start(t.Context()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	statusCh := postInFlightTUIRequest(t, server)

	release := make(chan struct{})
	var wg sync.WaitGroup
	stopErrs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-release
			stopErrs[idx] = server.Stop()
		}(i)
	}
	close(release)
	wg.Wait()

	for i, stopErr := range stopErrs {
		if stopErr != nil {
			t.Errorf("Stop() caller %d error = %v, want nil", i, stopErr)
		}
	}

	if status := <-statusCh; status != http.StatusServiceUnavailable {
		t.Errorf("in-flight POST /tui status = %d, want %d", status, http.StatusServiceUnavailable)
	}
	if state := server.State(); state != serverbase.StateStopped {
		t.Errorf("State() = %s, want %s", state, serverbase.StateStopped)
	}
	if addrs := server.ListenAddrs(); len(addrs) != 0 {
		t.Errorf("ListenAddrs() = %v after Stop, want empty", addrs)
	}
	assertRequestChannelClosed(t, server)
}

// TestServerConcurrentStartStop exercises concurrent Start, Stop, ListenAddrs,
// and Port calls under -race to verify WaitGroup registration and listener
// publication ordering.
func TestServerConcurrentStartStop(t *testing.T) {
	t.Parallel()

	for i := range 20 {
		server, err := New()
		if err != nil {
			t.Fatalf("iteration %d: New() error = %v", i, err)
		}

		release := make(chan struct{})
		startCh := make(chan error, 1)
		stopCh := make(chan error, 1)
		inspectDone := make(chan struct{})

		go func() {
			<-release
			startCh <- server.Start(t.Context())
		}()
		go func() {
			<-release
			stopCh <- server.Stop()
		}()
		go func() {
			defer close(inspectDone)
			<-release
			_ = server.ListenAddrs()
			_ = server.Port()
		}()

		close(release)
		startErr, stopErr := <-startCh, <-stopCh
		<-inspectDone

		if stopErr != nil {
			t.Errorf("iteration %d: Stop() error = %v, want nil", i, stopErr)
		}
		if startErr == nil {
			if st := server.State(); st != serverbase.StateStopped {
				t.Errorf("iteration %d: State() = %s after Start=nil and Stop, want %s", i, st, serverbase.StateStopped)
			}
		} else if st := server.State(); st != serverbase.StateFailed && st != serverbase.StateStopped {
			t.Errorf("iteration %d: State() = %s after Start=%v and Stop, want Failed or Stopped", i, st, startErr)
		}
		if addrs := server.ListenAddrs(); len(addrs) != 0 {
			t.Errorf("iteration %d: ListenAddrs() = %v after Stop, want empty", i, addrs)
		}
		assertRequestChannelClosed(t, server)
	}
}

// TestServerServeErrorDrainsHandlersBeforeClosingRequestChannel verifies that a
// listener Serve failure signals shutdown, drains in-flight /tui handlers,
// transitions to Failed, and closes requestCh without racing handleTUI.
func TestServerServeErrorDrainsHandlersBeforeClosingRequestChannel(t *testing.T) {
	t.Parallel()

	server, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := server.Start(t.Context()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	statusCh := postInFlightTUIRequest(t, server)

	server.srvMu.Lock()
	listener := server.listeners[0]
	server.srvMu.Unlock()
	if closeErr := listener.Close(); closeErr != nil {
		t.Fatalf("listener.Close() error = %v", closeErr)
	}

	if status := <-statusCh; status != http.StatusServiceUnavailable {
		t.Errorf("in-flight POST /tui status = %d, want %d", status, http.StatusServiceUnavailable)
	}
	testutil.RequirePollUntil(t, 5*time.Second, time.Millisecond, "server did not transition to Failed", func() bool {
		return server.State() == serverbase.StateFailed
	})
	if server.LastError() == nil {
		t.Fatal("LastError() = nil, want serve error")
	}
	assertRequestChannelClosed(t, server)

	if err := server.Stop(); err != nil {
		t.Fatalf("Stop() after serve error = %v", err)
	}
}
