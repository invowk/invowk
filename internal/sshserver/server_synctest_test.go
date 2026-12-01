// SPDX-License-Identifier: MPL-2.0

package sshserver

import (
	"testing"
	"testing/synctest"
	"time"
)

// TestServer_Synctest_CleanupExpiredTokensTicker verifies that
// cleanupExpiredTokens purges only expired tokens on its 5-minute ticker and
// exits cleanly when the server base context is cancelled.
func TestServer_Synctest_CleanupExpiredTokensTicker(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.TokenTTL = 2 * time.Minute
		srv := mustNew(t, cfg)

		if err := srv.base.TransitionToStarting(t.Context()); err != nil {
			t.Fatalf("TransitionToStarting() error = %v", err)
		}
		srv.base.AddGoroutine()
		go srv.cleanupExpiredTokens()
		srv.base.TransitionToRunning()
		synctest.Wait()

		shortToken, err := srv.GenerateToken(CommandID("short-lived"))
		if err != nil {
			t.Fatalf("GenerateToken(short) error = %v", err)
		}

		// Insert a long-lived token directly so it survives the first 5m tick.
		longValue := TokenValue("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
		srv.tokenMu.Lock()
		srv.tokens[longValue] = &Token{
			Value:     longValue,
			CreatedAt: time.Now(),
			ExpiresAt: time.Now().Add(8 * time.Minute),
			CommandID: CommandID("long-lived"),
		}
		srv.tokenMu.Unlock()

		// Advance 5m: first ticker fires; shortToken (TTL 2m) is evicted, longValue stays.
		time.Sleep(5 * time.Minute)
		synctest.Wait()

		srv.tokenMu.RLock()
		_, hasShort := srv.tokens[shortToken.Value]
		_, hasLong := srv.tokens[longValue]
		srv.tokenMu.RUnlock()
		if hasShort {
			t.Fatal("short-lived token still present after 5m cleanup tick")
		}
		if !hasLong {
			t.Fatal("long-lived token evicted prematurely at 5m tick")
		}

		// Advance another 5m (total 10m > 8m TTL): longValue is now evicted too.
		time.Sleep(5 * time.Minute)
		synctest.Wait()

		srv.tokenMu.RLock()
		remaining := len(srv.tokens)
		srv.tokenMu.RUnlock()
		if remaining != 0 {
			t.Fatalf("remaining tokens = %d, want 0", remaining)
		}

		srv.base.TransitionToStopping()
		srv.base.WaitForShutdown()
		srv.base.TransitionToStopped()
	})
}
