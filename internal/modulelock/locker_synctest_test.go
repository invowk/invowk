// SPDX-License-Identifier: MPL-2.0

package modulelock

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/invowk/invowk/pkg/types"
)

// TestFileLocker_Synctest_PollingAndOnBusyOnce verifies the 100ms polling loop
// and single onBusy invocation under virtual time.
func TestFileLocker_Synctest_PollingAndOnBusyOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		locker := NewFileLocker()
		const busyTries = 5
		attempts := 0
		busyCalls := 0
		start := time.Now()

		err := locker.waitWithTry(
			t.Context(),
			types.FilesystemPath("invowk.lock"),
			func() { busyCalls++ },
			func() (bool, error) {
				attempts++
				return attempts <= busyTries, nil
			},
		)
		if err != nil {
			t.Fatalf("waitWithTry() error = %v", err)
		}
		if attempts != busyTries+1 {
			t.Fatalf("attempts = %d, want %d", attempts, busyTries+1)
		}
		if busyCalls != 1 {
			t.Fatalf("busyCalls = %d, want 1", busyCalls)
		}
		wantElapsed := time.Duration(busyTries) * DefaultPollInterval
		if elapsed := time.Since(start); elapsed != wantElapsed {
			t.Fatalf("elapsed = %v, want %v", elapsed, wantElapsed)
		}
	})
}

// TestFileLocker_Synctest_TimeoutAfterFiveMinutes verifies that a continuously
// busy lock times out after DefaultTimeout (5m) in virtual time.
func TestFileLocker_Synctest_TimeoutAfterFiveMinutes(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		locker := NewFileLocker()
		busyCalls := 0
		start := time.Now()

		err := locker.waitWithTry(
			t.Context(),
			types.FilesystemPath("busy.lock"),
			func() { busyCalls++ },
			func() (bool, error) { return true, nil },
		)
		var timeoutErr *TimeoutError
		if !errors.As(err, &timeoutErr) {
			t.Fatalf("waitWithTry() error = %v, want *TimeoutError", err)
		}
		if timeoutErr.Timeout != DefaultTimeout {
			t.Fatalf("TimeoutError.Timeout = %v, want %v", timeoutErr.Timeout, DefaultTimeout)
		}
		if busyCalls != 1 {
			t.Fatalf("busyCalls = %d, want 1", busyCalls)
		}
		if elapsed := time.Since(start); elapsed != DefaultTimeout {
			t.Fatalf("elapsed = %v, want %v", elapsed, DefaultTimeout)
		}
	})
}

// TestFileLocker_Synctest_ContextCancelStopsPolling verifies that cancelling the
// context aborts polling promptly without waiting for the 5m timeout.
func TestFileLocker_Synctest_ContextCancelStopsPolling(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		locker := NewFileLocker()
		ctx, cancel := context.WithCancel(t.Context())
		errCh := make(chan error, 1)

		go func() {
			errCh <- locker.waitWithTry(
				ctx,
				types.FilesystemPath("cancel.lock"),
				nil,
				func() (bool, error) { return true, nil },
			)
		}()

		const cancelAfter = 250 * time.Millisecond
		time.Sleep(cancelAfter)
		cancel()
		synctest.Wait()

		err := <-errCh
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("waitWithTry() error = %v, want context.Canceled", err)
		}
	})
}
