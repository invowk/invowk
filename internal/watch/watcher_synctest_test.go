// SPDX-License-Identifier: MPL-2.0

package watch

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/invowk/invowk/pkg/types"
)

// TestWatch_Synctest_RealAfterFuncDebounceCoalesces verifies that the real
// time.AfterFunc debounce scheduler coalesces events separated by less than the
// debounce window and delivers them once the quiet window elapses.
func TestWatch_Synctest_RealAfterFuncDebounceCoalesces(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		backend := newFakeWatcherBackend()
		var (
			mu        sync.Mutex
			delivered [][]string
		)
		w, err := newWithBackend(Config{
			BaseDir:  types.FilesystemPath(dir),
			Debounce: time.Hour,
			Stdout:   &bytes.Buffer{},
			Stderr:   &bytes.Buffer{},
			OnChange: func(_ context.Context, changed []string) error {
				mu.Lock()
				defer mu.Unlock()
				cp := slices.Clone(changed)
				slices.Sort(cp)
				delivered = append(delivered, cp)
				return nil
			},
		}, backend, types.FilesystemPath(dir))
		if err != nil {
			t.Fatalf("newWithBackend() error = %v", err)
		}

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		runErr := make(chan error, 1)
		go func() { runErr <- w.Run(ctx) }()
		<-w.Ready()

		backend.events <- fsnotify.Event{Name: filepath.Join(dir, "a.go"), Op: fsnotify.Write}
		synctest.Wait()

		// Advance 30m (< 1h): timer must not have fired yet, and a second event resets it.
		time.Sleep(30 * time.Minute)
		synctest.Wait()
		mu.Lock()
		if len(delivered) != 0 {
			mu.Unlock()
			t.Fatalf("callback fired prematurely after 30m: %v", delivered)
		}
		mu.Unlock()

		backend.events <- fsnotify.Event{Name: filepath.Join(dir, "b.go"), Op: fsnotify.Write}
		synctest.Wait()

		// 59m after the second event: still inside the reset 1h debounce window.
		time.Sleep(59 * time.Minute)
		synctest.Wait()
		mu.Lock()
		if len(delivered) != 0 {
			mu.Unlock()
			t.Fatalf("callback fired before reset 1h window elapsed: %v", delivered)
		}
		mu.Unlock()

		// Advance past the remaining 1m to complete the 1h quiet period.
		time.Sleep(time.Minute)
		synctest.Wait()

		mu.Lock()
		if len(delivered) != 1 || !slices.Equal(delivered[0], []string{"a.go", "b.go"}) {
			mu.Unlock()
			t.Fatalf("delivered = %v, want [[a.go b.go]]", delivered)
		}
		mu.Unlock()

		cancel()
		if err := <-runErr; err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	})
}

// TestWatch_Synctest_RealAfterFuncSkipIfBusyRearms verifies skip-if-busy timer
// re-arming using the real time.AfterFunc scheduler and WaitGroup accounting.
func TestWatch_Synctest_RealAfterFuncSkipIfBusyRearms(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		backend := newFakeWatcherBackend()
		var (
			mu           sync.Mutex
			delivered    []string
			calls        int
			firstStarted = make(chan struct{})
			releaseFirst = make(chan struct{})
		)
		var stderrBuf bytes.Buffer
		w, err := newWithBackend(Config{
			BaseDir:  types.FilesystemPath(dir),
			Debounce: time.Hour,
			Stdout:   &bytes.Buffer{},
			Stderr:   &stderrBuf,
			OnChange: func(_ context.Context, changed []string) error {
				mu.Lock()
				calls++
				call := calls
				delivered = append(delivered, changed...)
				mu.Unlock()
				if call == 1 {
					close(firstStarted)
					<-releaseFirst
				}
				return nil
			},
		}, backend, types.FilesystemPath(dir))
		if err != nil {
			t.Fatalf("newWithBackend() error = %v", err)
		}

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		runErr := make(chan error, 1)
		go func() { runErr <- w.Run(ctx) }()
		<-w.Ready()

		backend.events <- fsnotify.Event{Name: filepath.Join(dir, "first.go"), Op: fsnotify.Write}
		synctest.Wait()
		time.Sleep(time.Hour)
		<-firstStarted

		// Second event arrives while first OnChange is still running.
		backend.events <- fsnotify.Event{Name: filepath.Join(dir, "second.go"), Op: fsnotify.Write}
		synctest.Wait()

		// Advance 1h: busy fire logs skip message and re-arms the timer.
		time.Sleep(time.Hour)
		synctest.Wait()

		// Unblock the first callback, then advance 1h so the re-armed timer delivers second.go.
		close(releaseFirst)
		synctest.Wait()
		time.Sleep(time.Hour)
		synctest.Wait()

		cancel()
		if err := <-runErr; err != nil {
			t.Fatalf("Run() error = %v", err)
		}

		mu.Lock()
		defer mu.Unlock()
		slices.Sort(delivered)
		if !slices.Equal(delivered, []string{"first.go", "second.go"}) {
			t.Fatalf("delivered = %v, want [first.go second.go]", delivered)
		}
	})
}

// TestWatch_Synctest_CancelStopsPendingTimer verifies that cancelling Run
// before the debounce window expires stops the timer cleanly without firing.
func TestWatch_Synctest_CancelStopsPendingTimer(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		backend := newFakeWatcherBackend()
		var called bool
		w, err := newWithBackend(Config{
			BaseDir:  types.FilesystemPath(dir),
			Debounce: time.Hour,
			Stdout:   &bytes.Buffer{},
			Stderr:   &bytes.Buffer{},
			OnChange: func(_ context.Context, _ []string) error {
				called = true
				return nil
			},
		}, backend, types.FilesystemPath(dir))
		if err != nil {
			t.Fatalf("newWithBackend() error = %v", err)
		}

		ctx, cancel := context.WithCancel(t.Context())
		runErr := make(chan error, 1)
		go func() { runErr <- w.Run(ctx) }()
		<-w.Ready()

		backend.events <- fsnotify.Event{Name: filepath.Join(dir, "pending.go"), Op: fsnotify.Write}
		synctest.Wait()

		cancel()
		if err := <-runErr; err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if called {
			t.Fatal("OnChange called after cancel before debounce elapsed")
		}
	})
}
