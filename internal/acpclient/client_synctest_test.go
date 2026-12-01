// SPDX-License-Identifier: MPL-2.0

package acpclient

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type spyWriteCloser struct {
	closed bool
}

func (s *spyWriteCloser) Write(p []byte) (int, error) {
	return len(p), nil
}

func (s *spyWriteCloser) Close() error {
	s.closed = true
	return nil
}

// TestAgentProcess_Synctest_CloseReturnsBeforeTimeout verifies that
// agentProcess.close closes stdin, returns wait's result before shutdownTimeout,
// and cancels processCtx.
func TestAgentProcess_Synctest_CloseReturnsBeforeTimeout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		procCtx, cancel := context.WithCancel(t.Context())
		stdin := &spyWriteCloser{}
		waitCh := make(chan error, 1)
		proc := &agentProcess{
			cancel:          cancel,
			stdin:           stdin,
			wait:            waitCh,
			shutdownTimeout: 5 * time.Second,
		}

		closeErrCh := make(chan error, 1)
		go func() {
			closeErrCh <- proc.close()
		}()

		time.Sleep(500 * time.Millisecond)
		waitCh <- nil
		synctest.Wait()

		if err := <-closeErrCh; err != nil {
			t.Fatalf("proc.close() error = %v, want nil", err)
		}
		if !stdin.closed {
			t.Fatal("stdin was not closed")
		}
		if procCtx.Err() == nil {
			t.Fatal("processCtx was not cancelled on close")
		}
	})
}

// TestAgentProcess_Synctest_CloseShutdownTimeoutCancelsProcess verifies that a
// hung agent process triggers cancel after shutdownTimeout in virtual time and
// returns a timeout-annotated error.
func TestAgentProcess_Synctest_CloseShutdownTimeoutCancelsProcess(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const timeout = 3 * time.Second
		procCtx, cancel := context.WithCancel(t.Context())
		_, pw := io.Pipe()
		waitCh := make(chan error, 1)
		proc := &agentProcess{
			cancel:          cancel,
			stdin:           pw,
			wait:            waitCh,
			shutdownTimeout: timeout,
		}

		start := time.Now()
		closeErrCh := make(chan error, 1)
		go func() {
			closeErrCh <- proc.close()
		}()

		// Wait until proc.close cancels procCtx at shutdownTimeout.
		<-procCtx.Done()
		if elapsed := time.Since(start); elapsed != timeout {
			t.Fatalf("cancel fired at %v, want %v", elapsed, timeout)
		}

		// Simulate the process exiting with nil only after being cancelled.
		waitCh <- nil
		synctest.Wait()

		err := <-closeErrCh
		if err == nil || !strings.Contains(err.Error(), "shutdown timeout") {
			t.Fatalf("proc.close() error = %v, want shutdown timeout error", err)
		}
	})
}

// TestAgentProcess_Synctest_CloseWrapsWaitErrorOnTimeout verifies that a wait
// error returned after shutdownTimeout cancellation is wrapped in the returned error.
func TestAgentProcess_Synctest_CloseWrapsWaitErrorOnTimeout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const timeout = 2 * time.Second
		procCtx, cancel := context.WithCancel(t.Context())
		stdin := &spyWriteCloser{}
		waitCh := make(chan error, 1)
		proc := &agentProcess{
			cancel:          cancel,
			stdin:           stdin,
			wait:            waitCh,
			shutdownTimeout: timeout,
		}

		sentinel := errors.New("killed by signal")
		closeErrCh := make(chan error, 1)
		go func() {
			closeErrCh <- proc.close()
		}()

		<-procCtx.Done()
		waitCh <- sentinel
		synctest.Wait()

		err := <-closeErrCh
		if !errors.Is(err, sentinel) {
			t.Fatalf("proc.close() error = %v, want wrapped %v", err, sentinel)
		}
	})
}
