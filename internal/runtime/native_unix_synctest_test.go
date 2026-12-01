// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package runtime

import (
	"bytes"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

type recordedSignal struct {
	pid int
	sig syscall.Signal
}

// TestNativeUnix_Synctest_CancelEscalatesToSIGKILL verifies that when a process
// ignores the initial termination signal past gracePeriod, cmd.Cancel escalates
// to SIGKILL against the isolated process group in virtual time.
func TestNativeUnix_Synctest_CancelEscalatesToSIGKILL(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const (
			fakePID     = 4242
			gracePeriod = 3 * time.Second
		)
		var (
			mu      sync.Mutex
			signals []recordedSignal
		)
		killFn := func(pid int, sig syscall.Signal) error {
			mu.Lock()
			defer mu.Unlock()
			signals = append(signals, recordedSignal{pid: pid, sig: sig})
			if sig == 0 {
				return syscall.ESRCH
			}
			return nil
		}

		cmd := &exec.Cmd{Process: &os.Process{Pid: fakePID}}
		var outBuf bytes.Buffer
		cleanup := configureNativeCmdCancellationWithKill(
			t.Context(), cmd, gracePeriod, nil, &outBuf, &outBuf, killFn,
		)

		if err := cmd.Cancel(); err != nil {
			t.Fatalf("cmd.Cancel() error = %v", err)
		}
		synctest.Wait()

		mu.Lock()
		if len(signals) != 1 || signals[0] != (recordedSignal{pid: -fakePID, sig: syscall.SIGTERM}) {
			mu.Unlock()
			t.Fatalf("initial signals = %+v, want [-4242 SIGTERM]", signals)
		}
		mu.Unlock()

		// Advance just before gracePeriod: SIGKILL must not have fired yet.
		time.Sleep(gracePeriod - time.Millisecond)
		synctest.Wait()
		mu.Lock()
		if len(signals) != 1 {
			mu.Unlock()
			t.Fatalf("signals before gracePeriod = %+v, want only SIGTERM", signals)
		}
		mu.Unlock()

		// Cross gracePeriod: SIGKILL fires on the process group.
		time.Sleep(time.Millisecond)
		synctest.Wait()
		mu.Lock()
		if len(signals) != 2 || signals[1] != (recordedSignal{pid: -fakePID, sig: syscall.SIGKILL}) {
			mu.Unlock()
			t.Fatalf("signals after gracePeriod = %+v, want SIGTERM then SIGKILL", signals)
		}
		mu.Unlock()

		cleanup()
	})
}

// TestNativeUnix_Synctest_CleanupBeforeGraceSkipsSIGKILL verifies that calling
// cleanup before gracePeriod stops the escalation timer without sending SIGKILL.
func TestNativeUnix_Synctest_CleanupBeforeGraceSkipsSIGKILL(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const (
			fakePID     = 5150
			gracePeriod = 5 * time.Second
		)
		var (
			mu      sync.Mutex
			signals []recordedSignal
		)
		killFn := func(pid int, sig syscall.Signal) error {
			mu.Lock()
			defer mu.Unlock()
			signals = append(signals, recordedSignal{pid: pid, sig: sig})
			if sig == 0 {
				return syscall.ESRCH
			}
			return nil
		}

		ctx := ContextWithTerminationSignalLookup(t.Context(), func() os.Signal { return syscall.SIGINT })
		cmd := &exec.Cmd{Process: &os.Process{Pid: fakePID}}
		var outBuf bytes.Buffer
		cleanup := configureNativeCmdCancellationWithKill(
			ctx, cmd, gracePeriod, nil, &outBuf, &outBuf, killFn,
		)

		if err := cmd.Cancel(); err != nil {
			t.Fatalf("cmd.Cancel() error = %v", err)
		}
		time.Sleep(time.Second)
		cleanup()
		time.Sleep(gracePeriod)
		synctest.Wait()

		mu.Lock()
		defer mu.Unlock()
		for _, s := range signals {
			if s.sig == syscall.SIGKILL {
				t.Fatalf("unexpected SIGKILL after early cleanup: %+v", signals)
			}
		}
	})
}

// TestNativeUnix_Synctest_ProcessGroupPollingEscalation verifies that
// cleanupRemainingProcessGroupWithKill converts SIGINT to SIGTERM, polls at
// pgidPollInterval (10ms) until gracePeriod, then escalates to SIGKILL and
// polls until pgidKillWait (1s).
func TestNativeUnix_Synctest_ProcessGroupPollingEscalation(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const (
			fakePGID    = 7777
			gracePeriod = 50 * time.Millisecond
		)
		var (
			mu       sync.Mutex
			sigkills int
			sigterms int
			probes   int
		)
		killFn := func(_ int, sig syscall.Signal) error {
			mu.Lock()
			defer mu.Unlock()
			if sig == syscall.SIGTERM {
				sigterms++
				return nil
			}
			if sig == syscall.SIGKILL {
				sigkills++
				return nil
			}
			if sig == 0 {
				probes++
				// Remain alive through gracePeriod + 30ms of pgidKillWait, then vanish.
				if sigkills > 0 && probes >= 8 {
					return syscall.ESRCH
				}
			}
			return nil
		}

		start := time.Now()
		cleanupRemainingProcessGroupWithKill(fakePGID, syscall.SIGINT, start, gracePeriod, killFn)
		elapsed := time.Since(start)

		mu.Lock()
		defer mu.Unlock()
		if sigterms != 1 {
			t.Fatalf("sigterms = %d, want 1", sigterms)
		}
		if sigkills != 1 {
			t.Fatalf("sigkills = %d, want 1", sigkills)
		}
		if elapsed < gracePeriod {
			t.Fatalf("elapsed = %v, want >= gracePeriod %v", elapsed, gracePeriod)
		}
	})
}
