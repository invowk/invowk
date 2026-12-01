// SPDX-License-Identifier: MPL-2.0

package tuiclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func newInMemoryTUIClient(rt http.RoundTripper) *Client {
	return &Client{
		addr:         URL("http://127.0.0.1:1"),
		token:        AuthToken("0123456789abcdef0123456789abcdef"),
		reachTimeout: reachTimeout,
		client: &http.Client{
			Transport: rt,
			Timeout:   10 * time.Minute,
		},
	}
}

// TestClient_Synctest_HealthTimeoutBecomesUnreachable verifies that a silent
// /health endpoint exceeding reachTimeout (5s) yields UnreachableError in virtual time.
func TestClient_Synctest_HealthTimeoutBecomesUnreachable(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client := newInMemoryTUIClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}))

		start := time.Now()
		err := client.checkReachable(t.Context())
		if !errors.Is(err, ErrTUIServerUnreachable) {
			t.Fatalf("checkReachable() error = %v, want ErrTUIServerUnreachable", err)
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("checkReachable() error = %v, want DeadlineExceeded", err)
		}
		if elapsed := time.Since(start); elapsed != reachTimeout {
			t.Fatalf("elapsed = %v, want %v", elapsed, reachTimeout)
		}
	})
}

// TestClient_Synctest_SlowHealthWithinBudgetProceedsToRequest verifies that a
// /health check taking 2s (< 5s reachTimeout) succeeds and allows POST /tui.
func TestClient_Synctest_SlowHealthWithinBudgetProceedsToRequest(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const healthLatency = 2 * time.Second
		var paths []string
		client := newInMemoryTUIClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
			paths = append(paths, req.URL.Path)
			if req.URL.Path == "/health" {
				timer := time.NewTimer(healthLatency)
				defer timer.Stop()
				select {
				case <-timer.C:
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader("ok")),
						Header:     make(http.Header),
					}, nil
				case <-req.Context().Done():
					return nil, req.Context().Err()
				}
			}
			body, err := json.Marshal(Response{Result: json.RawMessage(`{"confirmed":true}`)})
			if err != nil {
				return nil, err
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(string(body))),
				Header:     make(http.Header),
			}, nil
		}))

		start := time.Now()
		ok, err := client.ConfirmContext(t.Context(), ConfirmRequest{Title: "Proceed?"})
		if err != nil {
			t.Fatalf("ConfirmContext() error = %v", err)
		}
		if !ok {
			t.Fatal("ConfirmContext() = false, want true")
		}
		if elapsed := time.Since(start); elapsed != healthLatency {
			t.Fatalf("elapsed = %v, want %v", elapsed, healthLatency)
		}
		if len(paths) != 2 || paths[0] != "/health" || paths[1] != "/tui" {
			t.Fatalf("paths = %v, want [/health /tui]", paths)
		}
	})
}

// TestClient_Synctest_CallerCancelDuringHealthPreservesCanceled verifies that
// caller cancellation during /health returns context.Canceled rather than ErrTUIServerUnreachable.
func TestClient_Synctest_CallerCancelDuringHealthPreservesCanceled(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		client := newInMemoryTUIClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}))

		errCh := make(chan error, 1)
		go func() {
			errCh <- client.checkReachable(ctx)
		}()

		time.Sleep(time.Second)
		cancel()
		synctest.Wait()

		err := <-errCh
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("checkReachable() error = %v, want context.Canceled", err)
		}
		if errors.Is(err, ErrTUIServerUnreachable) {
			t.Fatalf("checkReachable() error = %v, must not wrap ErrTUIServerUnreachable on caller cancel", err)
		}
	})
}
