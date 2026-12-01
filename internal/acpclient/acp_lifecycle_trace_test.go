// SPDX-License-Identifier: MPL-2.0

package acpclient

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/invowk/invowk/internal/testutil/tlatrace"
)

type acpTraceState struct {
	mu                   sync.Mutex
	phase                string
	outcome              string
	termPolicy           string
	advertisedTerminal   bool
	agentSupportsClose   bool
	cancelSent           bool
	closeSessionSent     bool
	processRunning       bool
	stdinClosed          bool
	admittedUnauthorized bool
	rec                  tlatrace.Recorder
}

func newACPTraceState(termPolicy string, agentSupportsClose bool) *acpTraceState {
	st := &acpTraceState{
		phase:              "begin",
		outcome:            "running",
		termPolicy:         termPolicy,
		agentSupportsClose: agentSupportsClose,
	}
	st.observe()
	return st
}

func (s *acpTraceState) observe() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.observeLocked()
}

func (s *acpTraceState) observeLocked() {
	str, b := tlatrace.Str, tlatrace.Bool
	s.rec.Observe(tlatrace.Record{
		"phase":                str(s.phase),
		"outcome":              str(s.outcome),
		"termPolicy":           str(s.termPolicy),
		"advertisedTerminal":   b(s.advertisedTerminal),
		"agentSupportsClose":   b(s.agentSupportsClose),
		"cancelSent":           b(s.cancelSent),
		"closeSessionSent":     b(s.closeSessionSent),
		"processRunning":       b(s.processRunning),
		"stdinClosed":          b(s.stdinClosed),
		"admittedUnauthorized": b(s.admittedUnauthorized),
	})
}

func acpTraceRecord(
	phase, outcome, termPolicy string,
	advertisedTerminal, agentSupportsClose, cancelSent, closeSessionSent bool,
	processRunning, stdinClosed, admittedUnauthorized bool,
) tlatrace.Record {
	str, b := tlatrace.Str, tlatrace.Bool
	return tlatrace.Record{
		"phase":                str(phase),
		"outcome":              str(outcome),
		"termPolicy":           str(termPolicy),
		"advertisedTerminal":   b(advertisedTerminal),
		"agentSupportsClose":   b(agentSupportsClose),
		"cancelSent":           b(cancelSent),
		"closeSessionSent":     b(closeSessionSent),
		"processRunning":       b(processRunning),
		"stdinClosed":          b(stdinClosed),
		"admittedUnauthorized": b(admittedUnauthorized),
	}
}

func runACPTraceScenario(t *testing.T, name string) []tlatrace.Record {
	t.Helper()

	switch name {
	case "pre_cancelled_ctx":
		st := newACPTraceState("restrictive", false)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		starter, _ := newPipedStarter(t, pipedAgentConfig{}, nil)
		_, err := runPromptWithStarter(ctx, pipedTestOptions(t, nil), Prompt{Text: PromptText("cancelled")}, starter)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
		st.mu.Lock()
		st.phase = "done"
		st.outcome = "err_cancel"
		st.observeLocked()
		st.mu.Unlock()
		return st.rec.Trace()

	case "start_error":
		st := newACPTraceState("restrictive", false)
		startErr := errors.New("boom")
		starter := func(context.Context, Options) (*agentProcess, io.Reader, *stderrCapture, error) {
			return nil, nil, nil, startErr
		}
		_, err := runPromptWithStarter(t.Context(), pipedTestOptions(t, nil), Prompt{Text: PromptText("start-err")}, starter)
		if !errors.Is(err, startErr) {
			t.Fatalf("expected startErr, got %v", err)
		}
		st.mu.Lock()
		st.phase = "done"
		st.outcome = "err_start"
		st.observeLocked()
		st.mu.Unlock()
		return st.rec.Trace()

	case "success_no_close_session":
		return runACPTraceNormal(t, false, nil, false, false)

	case "success_with_close_session_and_terminal":
		return runACPTraceNormal(t, true, stubTerminalPolicy{}, false, false)

	case "init_error_still_closes_process":
		return runACPTraceNormal(t, false, nil, true, false)

	case "shutdown_timeout_cancels_process":
		return runACPTraceNormal(t, false, nil, false, true)

	case "prompt_cancel_sends_cancel":
		st := newACPTraceState("restrictive", true)
		promptStarted := make(chan struct{})
		starter, exited := newPipedStarter(t, pipedAgentConfig{
			supportsClose: true,
			promptBlocked: promptStarted,
			onInitialize: func(req acp.InitializeRequest) {
				st.mu.Lock()
				st.advertisedTerminal = req.ClientCapabilities.Terminal
				st.phase = "initialized"
				st.observeLocked()
				st.mu.Unlock()
			},
			onNewSession: func() {
				st.mu.Lock()
				st.phase = "session_open"
				st.observeLocked()
				st.mu.Unlock()
			},
			onPrompt: func() {
				st.mu.Lock()
				st.phase = "prompting"
				st.observeLocked()
				st.mu.Unlock()
			},
			onCancel: func() {
				st.mu.Lock()
				st.phase = "cancelling"
				st.observeLocked()
				st.mu.Unlock()
			},
			onCloseStart: func() {
				st.mu.Lock()
				st.cancelSent = true
				st.outcome = "err_cancel"
				st.phase = "closing_process"
				st.observeLocked()
				st.mu.Unlock()
			},
		}, func() {
			st.mu.Lock()
			st.phase = "started"
			st.processRunning = true
			st.observeLocked()
			st.mu.Unlock()
		})

		ctx, cancel := context.WithCancel(t.Context())
		errCh := make(chan error, 1)
		go func() {
			_, err := runPromptWithStarter(ctx, pipedTestOptions(t, nil), Prompt{Text: PromptText("cancel")}, starter)
			errCh <- err
		}()
		<-promptStarted
		cancel()
		err := <-errCh
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
		<-exited
		st.mu.Lock()
		st.stdinClosed = true
		st.processRunning = false
		st.phase = "done"
		st.observeLocked()
		st.mu.Unlock()
		return st.rec.Trace()

	default:
		t.Fatalf("unknown acp trace scenario %q", name)
		return nil
	}
}

func runACPTraceNormal(t *testing.T, supportsClose bool, term TerminalPolicy, failInit, hangOnClose bool) []tlatrace.Record {
	t.Helper()
	termMode := "restrictive"
	if term != nil {
		termMode = "custom"
	}
	st := newACPTraceState(termMode, supportsClose)
	closeCalled := false

	starter, exited := newPipedStarter(t, pipedAgentConfig{
		supportsClose: supportsClose,
		failInit:      failInit,
		hangOnClose:   hangOnClose,
		onInitialize: func(req acp.InitializeRequest) {
			st.mu.Lock()
			st.advertisedTerminal = req.ClientCapabilities.Terminal
			if !failInit {
				st.phase = "initialized"
				st.observeLocked()
			}
			st.mu.Unlock()
		},
		onNewSession: func() {
			st.mu.Lock()
			st.phase = "session_open"
			st.observeLocked()
			st.mu.Unlock()
		},
		onPrompt: func() {
			st.mu.Lock()
			st.phase = "prompting"
			st.observeLocked()
			st.mu.Unlock()
		},
		onCloseSess: func() {
			closeCalled = true
			st.mu.Lock()
			st.phase = "closing_session"
			st.observeLocked()
			st.mu.Unlock()
		},
		onCloseStart: func() {
			st.mu.Lock()
			if failInit {
				st.outcome = "err_init"
			}
			if closeCalled {
				st.closeSessionSent = true
			}
			st.phase = "closing_process"
			st.observeLocked()
			st.mu.Unlock()
		},
	}, func() {
		st.mu.Lock()
		st.phase = "started"
		st.processRunning = true
		st.observeLocked()
		st.mu.Unlock()
	})

	opts := pipedTestOptions(t, term)
	if hangOnClose {
		opts.ShutdownTimeout = 15 * time.Millisecond
	}
	_, err := runPromptWithStarter(t.Context(), opts, Prompt{Text: PromptText("run")}, starter)
	switch {
	case failInit && err == nil:
		t.Fatal("expected init error")
	case hangOnClose && err == nil:
		t.Fatal("expected shutdown timeout error")
	case !failInit && !hangOnClose && err != nil:
		t.Fatalf("unexpected RunPrompt error = %v", err)
	}
	<-exited
	st.mu.Lock()
	st.stdinClosed = true
	st.processRunning = false
	if hangOnClose {
		st.outcome = "err_process"
	} else if !failInit {
		st.outcome = "ok"
	}
	st.phase = "done"
	st.observeLocked()
	st.mu.Unlock()
	return st.rec.Trace()
}

func acpTraceMutations(t *testing.T, recorded *tlatrace.Recorded) [][]tlatrace.Record {
	t.Helper()
	baseNoClose := recorded.Base(t, "success_no_close_session")
	baseWithClose := recorded.Base(t, "success_with_close_session_and_terminal")
	baseInitErr := recorded.Base(t, "init_error_still_closes_process")
	baseCancel := recorded.Base(t, "prompt_cancel_sends_cancel")

	return [][]tlatrace.Record{
		// skip_close_on_error: init error finishes without closing stdin or reaping process.
		tlatrace.Edit(baseInitErr, -1, tlatrace.Record{"stdinClosed": tlatrace.Bool(false), "processRunning": tlatrace.Bool(true)}),
		// skip_send_cancel: prompt cancellation jumps straight to closing_process with cancelSent=false.
		tlatrace.Edit(baseCancel, 6, tlatrace.Record{"cancelSent": tlatrace.Bool(false)}),
		// advertise_terminal_when_nil: restrictive terminal policy still advertises Terminal=true.
		tlatrace.Edit(baseNoClose, 2, tlatrace.Record{"advertisedTerminal": tlatrace.Bool(true)}),
		// always_close_session: client enters closing_session when agent does not support Close.
		tlatrace.Edit(baseNoClose, 5, tlatrace.Record{"closeSessionSent": tlatrace.Bool(true)}),
		// allow_unauthorized: restrictive callback or elicitation admitted.
		tlatrace.Edit(baseWithClose, 4, tlatrace.Record{"admittedUnauthorized": tlatrace.Bool(true)}),
		// Skipped Initialize/NewSession straight from started to prompting.
		{baseNoClose[0], baseNoClose[1], baseNoClose[4]},
		// Process remains running after done.
		tlatrace.Extend(baseNoClose, acpTraceRecord("done", "ok", "restrictive", false, false, false, false, true, true, false)),
	}
}

// TestACPClientLifecycle_TraceHarness drives RunPrompt against an in-process
// stdio pipe fake ACP agent and records lifecycle traces for ACPClientLifecycleTrace.tla.
func TestACPClientLifecycle_TraceHarness(t *testing.T) {
	t.Parallel()
	tlatrace.Dir(t)

	scenarios := []string{
		"pre_cancelled_ctx",
		"start_error",
		"success_no_close_session",
		"success_with_close_session_and_terminal",
		"init_error_still_closes_process",
		"shutdown_timeout_cancels_process",
		"prompt_cancel_sends_cancel",
	}

	recorded := tlatrace.RecordEach(t, scenarios, runACPTraceScenario)
	if recorded == nil {
		return
	}
	tlatrace.WriteSuite(t, "ACPClientLifecycle", tlatrace.Traces{
		Accepted: recorded.Accepted(),
		Rejected: acpTraceMutations(t, recorded),
	})
}
