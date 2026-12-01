// SPDX-License-Identifier: MPL-2.0

package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestInteractiveModel_CompletionAbortsActiveOverlay verifies the fix for the
// completion-stall bug: when doneMsg arrives while an overlay component is
// active in stateTUI, interactiveModel replies with ErrCancelled on
// componentDoneCh before clearing it, never stalling the HTTP caller.
func TestInteractiveModel_CompletionAbortsActiveOverlay(t *testing.T) {
	t.Parallel()

	model := newTestInteractiveModel(t, InteractiveOptions{}, nil)
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	respCh := make(chan ComponentResponse, 1)
	model.Update(TUIComponentMsg{
		Component:  ComponentTypeConfirm,
		Options:    ConfirmOptions{Title: "Proceed?"},
		ResponseCh: respCh,
	})
	if model.state != stateTUI || model.componentDoneCh == nil {
		t.Fatalf("state = %v, componentDoneCh = %v, want stateTUI with pending channel", model.state, model.componentDoneCh)
	}

	model.Update(doneMsg{result: InteractiveResult{ExitCode: 0}})
	if model.state != stateCompleted {
		t.Fatalf("state = %v, want stateCompleted", model.state)
	}
	if model.componentDoneCh != nil || model.activeComponent != nil {
		t.Fatalf("overlay fields not cleared: componentDoneCh=%v active=%v", model.componentDoneCh, model.activeComponent)
	}

	resp := <-respCh
	if !errors.Is(resp.Err, ErrCancelled) {
		t.Fatalf("resp.Err = %v, want ErrCancelled", resp.Err)
	}
}

// TestInteractiveModel_CompletedRejectsLateRequest verifies that a
// TUIComponentMsg arriving in stateCompleted or while quitting is immediately
// aborted with ErrCancelled without transitioning back to stateTUI.
func TestInteractiveModel_CompletedRejectsLateRequest(t *testing.T) {
	t.Parallel()

	t.Run("completed state rejects modal and styled text", func(t *testing.T) {
		t.Parallel()

		for _, comp := range []ComponentType{ComponentTypeConfirm, ComponentTypeWrite} {
			model := newTestInteractiveModel(t, InteractiveOptions{}, nil)
			model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			model.Update(doneMsg{result: InteractiveResult{ExitCode: 0}})

			respCh := make(chan ComponentResponse, 1)
			_, cmd := model.handleTUIComponentRequest(TUIComponentMsg{
				Component:  comp,
				Options:    ConfirmOptions{Title: "Late"},
				ResponseCh: respCh,
			})
			if cmd != nil {
				t.Fatalf("component %s returned non-nil cmd in stateCompleted", comp)
			}
			if model.state != stateCompleted || model.componentDoneCh != nil || model.activeComponent != nil {
				t.Fatalf("component %s corrupted stateCompleted: state=%v active=%v", comp, model.state, model.activeComponent)
			}
			resp := <-respCh
			if !errors.Is(resp.Err, ErrCancelled) {
				t.Fatalf("component %s resp.Err = %v, want ErrCancelled", comp, resp.Err)
			}
		}
	})

	t.Run("quitting model rejects request", func(t *testing.T) {
		t.Parallel()

		model := newTestInteractiveModel(t, InteractiveOptions{}, nil)
		model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		model.quitting = true

		respCh := make(chan ComponentResponse, 1)
		model.Update(TUIComponentMsg{
			Component:  ComponentTypeConfirm,
			Options:    ConfirmOptions{Title: "Late"},
			ResponseCh: respCh,
		})
		if model.state != stateExecuting || model.componentDoneCh != nil {
			t.Fatalf("quitting model transitioned to state %v", model.state)
		}
		resp := <-respCh
		if !errors.Is(resp.Err, ErrCancelled) {
			t.Fatalf("resp.Err = %v, want ErrCancelled", resp.Err)
		}
	})
}

// TestTUIServerLifecycle_InteractiveCompletionBinding binds
// interactiveModel.Update, handleTUIComponentRequest, handleTUIComponentDone,
// and cancelComponentResponse to TUIServerLifecycle.tla.
func TestTUIServerLifecycle_InteractiveCompletionBinding(t *testing.T) {
	t.Parallel()

	model := newTestInteractiveModel(t, InteractiveOptions{}, nil)
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	// Executing -> TUI -> Executing via handleTUIComponentDone.
	resp1 := make(chan ComponentResponse, 1)
	model.Update(TUIComponentMsg{
		Component:  ComponentTypeConfirm,
		Options:    ConfirmOptions{Title: "First"},
		ResponseCh: resp1,
	})
	if model.state != stateTUI {
		t.Fatalf("state = %v, want stateTUI", model.state)
	}
	model.handleTUIComponentDone(tuiComponentDoneMsg{result: "yes"})
	if r := <-resp1; r.Result != "yes" || r.Err != nil {
		t.Fatalf("first response = %+v, want result=yes", r)
	}
	if model.state != stateExecuting {
		t.Fatalf("state = %v, want stateExecuting", model.state)
	}

	// Executing -> TUI -> Completed via doneMsg (must cancel active overlay).
	resp2 := make(chan ComponentResponse, 1)
	model.Update(TUIComponentMsg{
		Component:  ComponentTypeConfirm,
		Options:    ConfirmOptions{Title: "Second"},
		ResponseCh: resp2,
	})
	model.Update(doneMsg{result: InteractiveResult{ExitCode: 0}})
	if r := <-resp2; !errors.Is(r.Err, ErrCancelled) {
		t.Fatalf("active response on doneMsg = %+v, want ErrCancelled", r)
	}
	if model.state != stateCompleted {
		t.Fatalf("state = %v, want stateCompleted", model.state)
	}

	// Completed rejects subsequent requests without leaving stateCompleted.
	resp3 := make(chan ComponentResponse, 1)
	model.Update(TUIComponentMsg{
		Component:  ComponentTypeConfirm,
		Options:    ConfirmOptions{Title: "Third"},
		ResponseCh: resp3,
	})
	if r := <-resp3; !errors.Is(r.Err, ErrCancelled) {
		t.Fatalf("late response in stateCompleted = %+v, want ErrCancelled", r)
	}
	if model.state != stateCompleted {
		t.Fatalf("state = %v, want stateCompleted", model.state)
	}

	// Unbuffered channel also delivers via cancelComponentResponse fallback goroutine.
	unbuffered := make(chan ComponentResponse)
	cancelComponentResponse(unbuffered)
	if r := <-unbuffered; !errors.Is(r.Err, ErrCancelled) {
		t.Fatalf("unbuffered cancel response = %+v, want ErrCancelled", r)
	}
	cancelComponentResponse(nil)
}
