// SPDX-License-Identifier: MPL-2.0

package tui

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
)

func closeInteractiveScreen(m *interactiveModel) {
	m.screen.close()
	<-m.screen.pumpDone
	<-m.screen.writerDone
}

// TestInteractiveModel_Synctest_EscapeFlushCoalescing verifies that
// interactiveEscapeFlushDelay (25ms) ignores superseded ticks when the sequence
// continues within the idle window, and flushes once the window completes.
func TestInteractiveModel_Synctest_EscapeFlushCoalescing(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		model := newInteractiveModel(InteractiveOptions{}, nil)
		defer closeInteractiveScreen(model)
		model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

		// Push an incomplete CSI prefix ("\x1b"): schedules a 25ms escape flush.
		_, cmd1 := model.Update(outputMsg{data: []byte("\x1b")})
		if cmd1 == nil {
			t.Fatal("expected non-nil escape flush command for incomplete ESC")
		}

		msg1Ch := make(chan tea.Msg, 1)
		go func() { msg1Ch <- cmd1() }()

		// Before 25ms elapses, complete the CSI sequence so ansiBuf.seq advances.
		const partialDelay = 20 * time.Millisecond
		time.Sleep(partialDelay)
		synctest.Wait()
		if got := strings.TrimSpace(model.screen.emu.String()); got != "" {
			t.Fatalf("screen flushed prematurely: %q", got)
		}

		_, cmd2 := model.Update(outputMsg{data: []byte("[31mred")})
		if cmd2 != nil {
			t.Fatalf("expected nil escape flush command once sequence completed, got %v", cmd2)
		}

		// Finish the 25ms tick from cmd1; its stale seq must be ignored.
		time.Sleep(interactiveEscapeFlushDelay - partialDelay)
		msg1 := <-msg1Ch
		model.Update(msg1)
		if got := model.screen.emu.String(); !strings.HasPrefix(got, "red") {
			t.Fatalf("screen = %q, want prefix %q", got, "red")
		}

		// Now push a lone trailing ESC and let the 25ms idle flush deliver it.
		_, cmd3 := model.Update(outputMsg{data: []byte("X\x1b")})
		if cmd3 == nil {
			t.Fatal("expected escape flush command for trailing lone ESC")
		}
		msg3Ch := make(chan tea.Msg, 1)
		go func() { msg3Ch <- cmd3() }()

		time.Sleep(interactiveEscapeFlushDelay)
		msg3 := <-msg3Ch
		flushMsg, ok := msg3.(escapeFlushMsg)
		if !ok {
			t.Fatalf("cmd3() produced %T, want escapeFlushMsg", msg3)
		}
		if flushMsg.seq != model.ansiBuf.seq {
			t.Fatalf("flushMsg.seq = %d, want %d", flushMsg.seq, model.ansiBuf.seq)
		}
		model.Update(flushMsg)
		if model.ansiBuf.hasPending() {
			t.Fatal("ansiBuf still has pending bytes after idle escape flush")
		}
	})
}

// TestInteractiveModel_Synctest_CompletedRebuildBatching verifies that
// interactiveRebuildDelay (16ms) coalesces multiple post-completion outputMsgs
// into a single scheduled rebuild tick and re-arms cleanly after firing.
func TestInteractiveModel_Synctest_CompletedRebuildBatching(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		model := newInteractiveModel(InteractiveOptions{}, nil)
		defer closeInteractiveScreen(model)
		model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		model.Update(doneMsg{result: InteractiveResult{ExitCode: 0}})

		_, cmd1 := model.Update(outputMsg{data: []byte("late-1\n")})
		if cmd1 == nil {
			t.Fatal("first post-completion outputMsg must schedule rebuild tick")
		}
		if !model.rebuildPending {
			t.Fatal("rebuildPending = false, want true")
		}

		for _, line := range []string{"late-2\n", "late-3\n", "late-4\n"} {
			_, extraCmd := model.Update(outputMsg{data: []byte(line)})
			if extraCmd != nil {
				t.Fatalf("subsequent outputMsg %q scheduled duplicate rebuild tick", line)
			}
		}

		msgCh := make(chan tea.Msg, 1)
		go func() { msgCh <- cmd1() }()

		// Before 16ms elapses, the tick has not fired yet.
		const halfDelay = 8 * time.Millisecond
		time.Sleep(halfDelay)
		synctest.Wait()
		select {
		case msg := <-msgCh:
			t.Fatalf("rebuild tick fired early: %#v", msg)
		default:
		}

		time.Sleep(interactiveRebuildDelay - halfDelay)
		msg := <-msgCh
		if _, ok := msg.(completedRebuildMsg); !ok {
			t.Fatalf("tick produced %T, want completedRebuildMsg", msg)
		}
		model.Update(msg)
		if model.rebuildPending {
			t.Fatal("rebuildPending remained true after completedRebuildMsg")
		}
		viewContent := model.viewport.View()
		for _, want := range []string{"late-1", "late-2", "late-3", "late-4"} {
			if !strings.Contains(viewContent, want) {
				t.Fatalf("rebuilt viewport lacks %q:\n%s", want, viewContent)
			}
		}
	})
}
