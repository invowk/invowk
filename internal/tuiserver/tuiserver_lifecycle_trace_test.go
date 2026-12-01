// SPDX-License-Identifier: MPL-2.0

package tuiserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/invowk/invowk/internal/core/serverbase"
	"github.com/invowk/invowk/internal/testutil"
	"github.com/invowk/invowk/internal/testutil/tlatrace"
	"github.com/invowk/invowk/internal/tui"
)

type (
	tuiTraceTerminal struct {
		mu     sync.Mutex
		closed bool
		ch     chan struct{}
	}

	tuiTraceState struct {
		t                *testing.T
		mu               sync.Mutex
		srv              *Server
		modelState       string
		pendingResp      bool
		httpStates       [2]string
		shutdownSignaled bool
		rec              tlatrace.Recorder
	}
)

func newTUITraceTerminal() *tuiTraceTerminal {
	return &tuiTraceTerminal{ch: make(chan struct{})}
}

func (m *tuiTraceTerminal) Read([]byte) (int, error) {
	<-m.ch
	return 0, io.EOF
}

func (m *tuiTraceTerminal) Write(p []byte) (int, error) { return len(p), nil }
func (m *tuiTraceTerminal) Resize(int, int) error       { return nil }

func (m *tuiTraceTerminal) close() {
	m.mu.Lock()
	if !m.closed {
		m.closed = true
		close(m.ch)
	}
	m.mu.Unlock()
}

func serverStateName(st serverbase.State) string {
	switch st {
	case serverbase.StateCreated:
		return "Created"
	case serverbase.StateStarting:
		return "Starting"
	case serverbase.StateRunning:
		return "Running"
	case serverbase.StateStopping:
		return "Stopping"
	case serverbase.StateStopped:
		return "Stopped"
	case serverbase.StateFailed:
		return "Failed"
	default:
		return st.String()
	}
}

func newTUITraceState(t *testing.T, srv *Server) *tuiTraceState {
	t.Helper()
	st := &tuiTraceState{
		t:          t,
		srv:        srv,
		modelState: "executing",
		httpStates: [2]string{"idle", "idle"},
	}
	st.observe()
	return st
}

func (s *tuiTraceState) observe() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.observeLocked()
}

func (s *tuiTraceState) observeLocked() {
	s.srv.srvMu.Lock()
	tornDown := s.srv.tornDown
	listenersOpen := len(s.srv.listeners) > 0
	s.srv.srvMu.Unlock()

	s.srv.requestChMu.RLock()
	reqChClosed := s.srv.requestChClosed
	s.srv.requestChMu.RUnlock()

	shutdownSignaled := s.shutdownSignaled
	select {
	case <-s.srv.shutdownCh:
		shutdownSignaled = true
	default:
	}

	str, b := tlatrace.Str, tlatrace.Bool
	s.rec.Observe(tlatrace.Record{
		"srvState":         str(serverStateName(s.srv.State())),
		"tornDown":         b(tornDown),
		"listenersOpen":    b(listenersOpen),
		"shutdownSignaled": b(shutdownSignaled),
		"reqChClosed":      b(reqChClosed),
		"modelState":       str(s.modelState),
		"pendingResp":      b(s.pendingResp),
		"http1":            str(s.httpStates[0]),
		"http2":            str(s.httpStates[1]),
	})
}

func tuiTraceRecord(
	srvState string,
	tornDown, listenersOpen, shutdownSignaled, reqChClosed bool,
	modelState string,
	pendingResp bool,
	http1, http2 string,
) tlatrace.Record {
	str, b := tlatrace.Str, tlatrace.Bool
	return tlatrace.Record{
		"srvState":         str(srvState),
		"tornDown":         b(tornDown),
		"listenersOpen":    b(listenersOpen),
		"shutdownSignaled": b(shutdownSignaled),
		"reqChClosed":      b(reqChClosed),
		"modelState":       str(modelState),
		"pendingResp":      b(pendingResp),
		"http1":            str(http1),
		"http2":            str(http2),
	}
}

func startTraceInteractiveSession(
	t *testing.T,
	waitDone <-chan struct{},
	programReady chan<- *tea.Program,
) (done <-chan error) {
	t.Helper()
	term := newTUITraceTerminal()
	t.Cleanup(term.close)

	sessionDone := make(chan error, 1)
	go func() {
		opts := tui.InteractiveOptions{
			Title:             "Trace",
			StatusClearWriter: io.Discard,
			OnProgramReady: func(p *tea.Program) {
				programReady <- p
			},
			ProgramOptions: []tea.ProgramOption{
				tea.WithInput(nil),
				tea.WithOutput(io.Discard),
				tea.WithWindowSize(80, 24),
			},
		}
		_, err := tui.RunInteractiveSession(t.Context(), opts, term, func(context.Context) tui.InteractiveResult {
			<-waitDone
			term.close()
			return tui.InteractiveResult{}
		})
		sessionDone <- err
	}()
	return sessionDone
}

func quitCompletedSession(t *testing.T, prog *tea.Program, sessionDone <-chan error) {
	t.Helper()
	prog.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case err := <-sessionDone:
			if err != nil {
				t.Fatalf("RunInteractiveSession() error = %v", err)
			}
			return
		case <-ticker.C:
			prog.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
		case <-deadline.C:
			t.Fatal("RunInteractiveSession() did not exit after completion")
		}
	}
}

func postConfirmHTTP(t *testing.T, srv *Server) <-chan int {
	t.Helper()
	body, err := json.Marshal(Request{
		Component: ComponentConfirm,
		Options:   json.RawMessage(`{"title":"Confirm"}`),
	})
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, string(srv.URL())+"/tui", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequestWithContext() error = %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+string(srv.Token()))
	ch := make(chan int, 1)
	go func() {
		client := &http.Client{
			Timeout:   5 * time.Second,
			Transport: &http.Transport{DisableKeepAlives: true},
		}
		defer client.CloseIdleConnections()
		resp, doErr := client.Do(req)
		if doErr != nil {
			ch <- -1
			return
		}
		_ = resp.Body.Close()
		ch <- resp.StatusCode
	}()
	return ch
}

func runTUIServerTraceScenario(t *testing.T, name string) []tlatrace.Record {
	t.Helper()

	switch name {
	case "stop_before_start":
		srv, err := New()
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		st := newTUITraceState(t, srv)
		if err := srv.Stop(); err != nil {
			t.Fatalf("Stop() error = %v", err)
		}
		st.observe()
		return st.rec.Trace()

	case "start_and_double_stop":
		srv, err := New()
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		st := newTUITraceState(t, srv)
		if err := srv.Start(t.Context()); err != nil {
			t.Fatalf("Start() error = %v", err)
		}
		st.observe()
		if err := srv.Stop(); err != nil {
			t.Fatalf("first Stop() error = %v", err)
		}
		st.observe()
		if err := srv.Stop(); err != nil {
			t.Fatalf("second Stop() error = %v", err)
		}
		st.observe()
		return st.rec.Trace()

	case "cancelled_start":
		srv, err := New()
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		st := newTUITraceState(t, srv)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_ = srv.Start(ctx)
		st.observe()
		return st.rec.Trace()

	case "normal_tui_overlay_and_stop":
		srv, err := New()
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		st := newTUITraceState(t, srv)
		if err := srv.Start(t.Context()); err != nil {
			t.Fatalf("Start() error = %v", err)
		}
		st.observe()

		waitDone := make(chan struct{})
		progCh := make(chan *tea.Program, 1)
		sessionDone := startTraceInteractiveSession(t, waitDone, progCh)
		prog := <-progCh

		// Deliver one HTTP /tui request -> interactiveModel -> Confirm -> Enter -> Stop.
		st.mu.Lock()
		st.httpStates[0] = "sending"
		st.observeLocked()
		st.mu.Unlock()

		statusCh := postConfirmHTTP(t, srv)
		req, ok := <-srv.RequestChannel()
		if !ok {
			t.Fatal("RequestChannel closed unexpectedly")
		}
		respCh := make(chan tui.ComponentResponse, 1)
		prog.Send(tui.TUIComponentMsg{
			Component:  tui.ComponentTypeConfirm,
			Options:    tui.ConfirmOptions{Title: "OK?"},
			ResponseCh: respCh,
		})
		st.mu.Lock()
		st.httpStates[0] = "waiting_resp"
		st.modelState = "tui"
		st.pendingResp = true
		st.observeLocked()
		st.mu.Unlock()

		// Complete overlay via Enter key.
		prog.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
		compResp := <-respCh
		st.mu.Lock()
		st.modelState = "executing"
		st.pendingResp = false
		st.observeLocked()
		st.mu.Unlock()

		req.ResponseCh <- Response{Result: json.RawMessage(`true`), Cancelled: compResp.Cancelled}
		if code := <-statusCh; code != http.StatusOK {
			t.Fatalf("HTTP /tui status = %d, want 200", code)
		}
		st.mu.Lock()
		st.httpStates[0] = "done"
		st.observeLocked()
		st.mu.Unlock()

		close(waitDone)
		st.mu.Lock()
		st.modelState = "completed"
		st.observeLocked()
		st.mu.Unlock()

		quitCompletedSession(t, prog, sessionDone)
		if err := srv.Stop(); err != nil {
			t.Fatalf("Stop() error = %v", err)
		}
		st.observe()
		return st.rec.Trace()

	case "inflight_tui_aborted_on_completed":
		srv, err := New()
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		st := newTUITraceState(t, srv)
		if err := srv.Start(t.Context()); err != nil {
			t.Fatalf("Start() error = %v", err)
		}
		st.observe()

		waitDone := make(chan struct{})
		progCh := make(chan *tea.Program, 1)
		sessionDone := startTraceInteractiveSession(t, waitDone, progCh)
		prog := <-progCh

		st.mu.Lock()
		st.httpStates[0] = "sending"
		st.observeLocked()
		st.mu.Unlock()

		statusCh := postConfirmHTTP(t, srv)
		req, ok := <-srv.RequestChannel()
		if !ok {
			t.Fatal("RequestChannel closed unexpectedly")
		}
		respCh := make(chan tui.ComponentResponse, 1)
		prog.Send(tui.TUIComponentMsg{
			Component:  tui.ComponentTypeConfirm,
			Options:    tui.ConfirmOptions{Title: "Race?"},
			ResponseCh: respCh,
		})
		st.mu.Lock()
		st.httpStates[0] = "waiting_resp"
		st.modelState = "tui"
		st.pendingResp = true
		st.observeLocked()
		st.mu.Unlock()

		// Command finishes (doneMsg) while overlay is active: interactiveModel must abort respCh!
		close(waitDone)
		compResp := <-respCh
		if !errors.Is(compResp.Err, tui.ErrCancelled) {
			t.Fatalf("compResp.Err = %v, want ErrCancelled", compResp.Err)
		}
		st.mu.Lock()
		st.modelState = "completed"
		st.pendingResp = false
		st.observeLocked()
		st.mu.Unlock()

		req.ResponseCh <- Response{Cancelled: true}
		if code := <-statusCh; code != http.StatusOK {
			t.Fatalf("HTTP /tui status = %d, want 200", code)
		}
		st.mu.Lock()
		st.httpStates[0] = "done"
		st.observeLocked()
		st.mu.Unlock()

		// Second request arriving while model is in stateCompleted must also abort immediately.
		st.mu.Lock()
		st.httpStates[1] = "sending"
		st.observeLocked()
		st.mu.Unlock()

		statusCh2 := postConfirmHTTP(t, srv)
		req2, ok := <-srv.RequestChannel()
		if !ok {
			t.Fatal("RequestChannel closed unexpectedly")
		}
		respCh2 := make(chan tui.ComponentResponse, 1)
		prog.Send(tui.TUIComponentMsg{
			Component:  tui.ComponentTypeConfirm,
			Options:    tui.ConfirmOptions{Title: "Late?"},
			ResponseCh: respCh2,
		})
		st.mu.Lock()
		st.httpStates[1] = "waiting_resp"
		st.observeLocked()
		st.mu.Unlock()

		compResp2 := <-respCh2
		if !errors.Is(compResp2.Err, tui.ErrCancelled) {
			t.Fatalf("late compResp2.Err = %v, want ErrCancelled", compResp2.Err)
		}
		req2.ResponseCh <- Response{Cancelled: true}
		if code := <-statusCh2; code != http.StatusOK {
			t.Fatalf("late HTTP /tui status = %d, want 200", code)
		}
		st.mu.Lock()
		st.httpStates[1] = "done"
		st.observeLocked()
		st.mu.Unlock()

		quitCompletedSession(t, prog, sessionDone)
		if err := srv.Stop(); err != nil {
			t.Fatalf("Stop() error = %v", err)
		}
		st.observe()
		return st.rec.Trace()

	case "serve_error_drains_inflight":
		srv, err := New()
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		st := newTUITraceState(t, srv)
		if err := srv.Start(t.Context()); err != nil {
			t.Fatalf("Start() error = %v", err)
		}
		st.observe()

		st.mu.Lock()
		st.httpStates[0] = "sending"
		st.observeLocked()
		st.mu.Unlock()

		statusCh := postInFlightTUIRequest(t, srv)

		srv.srvMu.Lock()
		ln := srv.listeners[0]
		srv.srvMu.Unlock()
		_ = ln.Close()

		if code := <-statusCh; code != http.StatusServiceUnavailable {
			t.Fatalf("in-flight /tui status = %d, want 503", code)
		}
		testutil.RequirePollUntil(t, 5*time.Second, time.Millisecond, "server did not reach Failed", func() bool {
			return srv.State() == serverbase.StateFailed
		})
		st.mu.Lock()
		st.httpStates[0] = "done"
		st.observeLocked()
		st.mu.Unlock()

		select {
		case _, ok := <-srv.RequestChannel():
			if ok {
				t.Fatal("unexpected request delivered during serve failure")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("RequestChannel did not close after serve error drain")
		}
		st.observe()

		if err := srv.Stop(); err != nil {
			t.Fatalf("Stop() error = %v", err)
		}
		st.observe()
		return st.rec.Trace()

	default:
		t.Fatalf("unknown tui trace scenario %q", name)
		return nil
	}
}

func tuiTraceMutations(t *testing.T, recorded *tlatrace.Recorded) [][]tlatrace.Record {
	t.Helper()
	baseStop := recorded.Base(t, "stop_before_start")
	baseDouble := recorded.Base(t, "start_and_double_stop")
	baseOverlay := recorded.Base(t, "normal_tui_overlay_and_stop")
	baseAbort := recorded.Base(t, "inflight_tui_aborted_on_completed")
	baseServeErr := recorded.Base(t, "serve_error_drains_inflight")

	return [][]tlatrace.Record{
		// Pre-fix Wave 0: listener leaked open after Stop.
		tlatrace.Edit(baseDouble, -1, tlatrace.Record{"listenersOpen": tlatrace.Bool(true)}),
		// Pre-fix Wave 0: requestCh closed before handler drained.
		tlatrace.Edit(baseServeErr, 2, tlatrace.Record{"reqChClosed": tlatrace.Bool(true), "http1": tlatrace.Str("sending")}),
		// Pre-fix interactiveModel: doneMsg drops pendingResp without completing/cancelling.
		tlatrace.Edit(baseAbort, 4, tlatrace.Record{"modelState": tlatrace.Str("completed"), "pendingResp": tlatrace.Bool(true)}),
		// Pre-fix interactiveModel: late request in stateCompleted transitions back to stateTUI.
		tlatrace.Edit(baseAbort, 7, tlatrace.Record{"modelState": tlatrace.Str("tui"), "pendingResp": tlatrace.Bool(true)}),
		// Handler starts sending on an already-closed request channel.
		tlatrace.Extend(baseStop, tuiTraceRecord("Stopped", true, false, true, true, "executing", false, "sending", "idle")),
		// Stopped server illegally transitions back to Running.
		tlatrace.Extend(baseDouble, tuiTraceRecord("Running", false, true, false, false, "executing", false, "idle", "idle")),
		// Running overlay drops pendingResp while staying in stateTUI.
		tlatrace.Edit(baseOverlay, 3, tlatrace.Record{"pendingResp": tlatrace.Bool(false)}),
	}
}

// TestTUIServerLifecycle_TraceHarness records traces from real tuiserver.Server
// and tui.interactiveModel interactions for trace validation against
// TUIServerLifecycleTrace.tla.
func TestTUIServerLifecycle_TraceHarness(t *testing.T) {
	t.Parallel()
	tlatrace.Dir(t)

	scenarios := []string{
		"stop_before_start",
		"start_and_double_stop",
		"cancelled_start",
		"normal_tui_overlay_and_stop",
		"inflight_tui_aborted_on_completed",
		"serve_error_drains_inflight",
	}

	recorded := tlatrace.RecordEach(t, scenarios, runTUIServerTraceScenario)
	if recorded == nil {
		return
	}
	tlatrace.WriteSuite(t, "TUIServerLifecycle", tlatrace.Traces{
		Accepted: recorded.Accepted(),
		Rejected: tuiTraceMutations(t, recorded),
	})
}
