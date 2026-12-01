// SPDX-License-Identifier: MPL-2.0

package commandsvc

import (
	"context"
	"errors"
	"testing"

	"pgregory.net/rapid"

	"github.com/invowk/invowk/pkg/types"
)

type watchSessionMachine struct {
	ctx                 context.Context
	session             *WatchSession
	nextOutcome         WatchExecutionOutcome
	limit               WatchInfraErrorLimit
	expectedConsecutive watchInfraErrorCount
}

// ChangeSuccess models a successful command re-execution (exit 0, no error).
func (m *watchSessionMachine) ChangeSuccess(rt *rapid.T) {
	m.nextOutcome = WatchExecutionOutcome{ExitCode: 0}
	out, err := m.session.HandleChange(m.ctx, []string{"main.go"})
	if err != nil {
		rt.Fatalf("HandleChange(success) error = %v", err)
	}
	if out.ExitCode != 0 || out.Err != nil {
		rt.Fatalf("HandleChange(success) outcome = %+v, want zero", out)
	}
	m.expectedConsecutive = 0
}

// ChangeCommandFailure models a non-zero command exit code without infra error.
func (m *watchSessionMachine) ChangeCommandFailure(rt *rapid.T) {
	code := types.ExitCode(rapid.IntRange(1, 255).Draw(rt, "exitCode"))
	m.nextOutcome = WatchExecutionOutcome{ExitCode: code}
	out, err := m.session.HandleChange(m.ctx, []string{"main.go"})
	if err != nil {
		rt.Fatalf("HandleChange(exit %d) error = %v", code, err)
	}
	if out.ExitCode != code {
		rt.Fatalf("HandleChange() exitCode = %d, want %d", out.ExitCode, code)
	}
	// Non-infra failures reset the consecutive infra error counter.
	m.expectedConsecutive = 0
}

// ChangeInfraError models an infrastructure execution failure up to and past the abort limit.
func (m *watchSessionMachine) ChangeInfraError(rt *rapid.T) {
	infraErr := errors.New("infra boom")
	m.nextOutcome = WatchExecutionOutcome{ExitCode: 1, Err: infraErr}
	_, err := m.session.HandleChange(m.ctx, []string{"main.go"})
	m.expectedConsecutive++
	if m.expectedConsecutive >= watchInfraErrorCount(m.limit) {
		if !errors.Is(err, infraErr) {
			rt.Fatalf("expected abort error wrapping infraErr at count %d/%d, got %v",
				m.expectedConsecutive, m.limit, err)
		}
		return
	}
	if err != nil {
		rt.Fatalf("unexpected abort before limit (%d/%d): %v", m.expectedConsecutive, m.limit, err)
	}
}

// ChangeCancelled models caller cancellation during HandleChange.
func (m *watchSessionMachine) ChangeCancelled(rt *rapid.T) {
	cancelCtx, cancel := context.WithCancel(m.ctx)
	cancel()
	m.nextOutcome = WatchExecutionOutcome{ExitCode: 1, Err: errors.New("interrupted")}
	_, err := m.session.HandleChange(cancelCtx, []string{"main.go"})
	if !errors.Is(err, context.Canceled) {
		rt.Fatalf("HandleChange(cancelled) error = %v, want context.Canceled", err)
	}
}

// Check verifies the WatchSession state invariants after every transition.
func (m *watchSessionMachine) Check(rt *rapid.T) {
	if err := m.session.Validate(); err != nil {
		rt.Fatalf("session.Validate() error = %v", err)
	}
	if m.session.consecutiveInfraErrors != m.expectedConsecutive {
		rt.Fatalf("consecutiveInfraErrors = %d, want %d", m.session.consecutiveInfraErrors, m.expectedConsecutive)
	}
}

// TestWatchSession_Prop_StateMachine verifies WatchSession infrastructure-error
// counter resets, abort thresholds, and cancellation invariants under rapid.StateMachineActions.
func TestWatchSession_Prop_StateMachine(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rapid.Check(t, func(rt *rapid.T) {
		limit := WatchInfraErrorLimit(rapid.IntRange(1, 5).Draw(rt, "infraLimit"))
		machine := &watchSessionMachine{
			ctx:   ctx,
			limit: limit,
		}
		session, err := NewWatchSession(
			WatchPlan{InfraErrorAbortLimit: limit},
			func(context.Context, []string) WatchExecutionOutcome {
				return machine.nextOutcome
			},
		)
		if err != nil {
			rt.Fatalf("NewWatchSession() error = %v", err)
		}
		machine.session = session
		rt.Repeat(rapid.StateMachineActions(machine))
	})
}
