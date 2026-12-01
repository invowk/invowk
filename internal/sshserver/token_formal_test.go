// SPDX-License-Identifier: MPL-2.0

package sshserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"charm.land/ssh"
	gossh "golang.org/x/crypto/ssh"
	"pgregory.net/rapid"

	"github.com/invowk/invowk/internal/core/serverbase"
	"github.com/invowk/invowk/internal/testutil"
)

const (
	tokenNone tokenModelState = iota
	tokenValid
	tokenRevoked
)

type (
	tokenModelState int

	// modelSession is an authenticated connection: the server's wrapper and
	// the recording connection underneath it.
	modelSession struct {
		raw  *recordingConn
		conn *tokenConn
	}

	teardownTestListener struct {
		mu         sync.Mutex
		closeCalls int
		unblock    chan struct{}
		once       sync.Once
	}
)

// TestHostCallbackToken_AdmitConnSequential deterministically exercises every
// sequential branch of Server.admitConn: admitting multiple connections on one
// valid token, binding token/commandID metadata so Close() forgets the
// connection, rejecting already-closed connections, rejecting unknown/revoked
// tokens, and dropping expired tokens without closing existing connections.
func TestHostCallbackToken_AdmitConnSequential(t *testing.T) {
	t.Parallel()

	clock := testutil.NewFakeClock(time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC))
	cfg := DefaultConfig()
	srv, err := NewWithClock(cfg, clock)
	if err != nil {
		t.Fatalf("NewWithClock() error = %v", err)
	}

	const cmdID = CommandID("exec-seq")
	issued, err := srv.GenerateToken(cmdID)
	if err != nil {
		t.Fatalf("GenerateToken() error = %v", err)
	}

	raw1 := &recordingConn{}
	conn1 := &tokenConn{Conn: raw1, server: srv}
	gotTok1, ok := srv.admitConn(issued.Value, conn1)
	if !ok || gotTok1 == nil {
		t.Fatalf("admitConn(first) = (%v, %v), want non-nil token and true", gotTok1, ok)
	}
	if gotTok1.Value != issued.Value || gotTok1.CommandID != cmdID {
		t.Fatalf("admitConn(first) token = %+v, want Value=%q CommandID=%q", gotTok1, issued.Value, cmdID)
	}
	if conn1.token != issued.Value || conn1.commandID != cmdID {
		t.Fatalf("conn1 metadata = (%q, %q), want (%q, %q)", conn1.token, conn1.commandID, issued.Value, cmdID)
	}

	raw2 := &recordingConn{}
	conn2 := &tokenConn{Conn: raw2, server: srv}
	gotTok2, ok := srv.admitConn(issued.Value, conn2)
	if !ok || gotTok2 == nil || gotTok2.Value != issued.Value {
		t.Fatalf("admitConn(second) = (%v, %v), want valid token", gotTok2, ok)
	}
	srv.tokenMu.RLock()
	tracked := len(srv.conns[issued.Value])
	srv.tokenMu.RUnlock()
	if tracked != 2 {
		t.Fatalf("srv.conns[token] len = %d, want 2", tracked)
	}

	if closeErr := conn1.Close(); closeErr != nil {
		t.Fatalf("conn1.Close() error = %v", closeErr)
	}
	srv.tokenMu.RLock()
	trackedAfterClose := len(srv.conns[issued.Value])
	srv.tokenMu.RUnlock()
	if trackedAfterClose != 1 {
		t.Fatalf("srv.conns[token] len after conn1.Close() = %d, want 1", trackedAfterClose)
	}

	closedConn := &tokenConn{Conn: &recordingConn{}, server: srv, closed: true}
	if tok, admitted := srv.admitConn(issued.Value, closedConn); admitted || tok != nil {
		t.Fatalf("admitConn(closed conn) = (%v, %v), want (nil, false)", tok, admitted)
	}

	unknownConn := &tokenConn{Conn: &recordingConn{}, server: srv}
	if tok, admitted := srv.admitConn(TokenValue("0000000000000000000000000000000000000000000000000000000000000000"), unknownConn); admitted || tok != nil {
		t.Fatalf("admitConn(unknown token) = (%v, %v), want (nil, false)", tok, admitted)
	}

	clock.Advance(cfg.TokenTTL + time.Second)
	expiredConn := &tokenConn{Conn: &recordingConn{}, server: srv}
	if tok, admitted := srv.admitConn(issued.Value, expiredConn); admitted || tok != nil {
		t.Fatalf("admitConn(expired token) = (%v, %v), want (nil, false)", tok, admitted)
	}
	if raw2.closed.Load() {
		t.Fatal("admitConn(expired) closed already-admitted conn2; only revocation may")
	}

	srv.RevokeToken(issued.Value)
	if !raw2.closed.Load() {
		t.Fatal("RevokeToken() did not close conn2")
	}
}

// TestHostCallbackToken_LifecycleMatchesModel binds formal/tla/HostCallbackToken.tla
// to the real token API: random sequences of generate, login, revoke, session
// end, and clock advances past the TTL must agree with the model's token
// states. A revoked or expired token never logs in again (NoAuthAfterExecution),
// revocation closes every connection the token authenticated
// (NoSessionAfterExecution), and expiry alone closes none. Connections are
// recording stand-ins; TestRevokeTokenClosesAuthenticatedConnection covers a
// real SSH client.
func TestHostCallbackToken_LifecycleMatchesModel(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(rt *rapid.T) {
		clock := testutil.NewFakeClock(time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC))
		cfg := DefaultConfig()
		srv, err := NewWithClock(cfg, clock)
		if err != nil {
			rt.Fatalf("NewWithClock() error = %v", err)
		}

		const executions = 3
		model := make([]tokenModelState, executions)
		issuedAt := make([]time.Time, executions)
		tokens := make([]*Token, executions)
		sessions := make([][]modelSession, executions)

		steps := rapid.IntRange(1, 20).Draw(rt, "steps")
		for step := range steps {
			e := rapid.IntRange(0, executions-1).Draw(rt, fmt.Sprintf("exec%d", step))
			switch action := rapid.IntRange(0, 4).Draw(rt, fmt.Sprintf("action%d", step)); action {
			case 0: // an execution starts and generates its token
				if model[e] != tokenNone {
					continue
				}
				tok, genErr := srv.GenerateToken(CommandID(fmt.Sprintf("exec-%d", e)))
				if genErr != nil {
					rt.Fatalf("GenerateToken() error = %v", genErr)
				}
				tokens[e], model[e], issuedAt[e] = tok, tokenValid, clock.Now()
			case 1: // a process in the container tries to log in
				if tokens[e] == nil {
					continue
				}
				expired := clock.Now().After(issuedAt[e].Add(cfg.TokenTTL))
				want := model[e] == tokenValid && !expired
				raw := &recordingConn{}
				conn := &tokenConn{Conn: raw, server: srv}
				if _, got := srv.admitConn(tokens[e].Value, conn); got != want {
					rt.Fatalf("step %d: login(exec %d) = %v, model %v (state %d, expired %v)", step, e, got, want, model[e], expired)
				} else if got {
					sessions[e] = append(sessions[e], modelSession{raw: raw, conn: conn})
				}
				if expired {
					model[e] = tokenRevoked // expired tokens are dropped at login
				}
				for _, open := range sessions[e] {
					if open.raw.closed.Load() {
						rt.Fatalf("step %d: expiry closed a session of exec %d; only revocation may", step, e)
					}
				}
			case 2: // the execution ends on any path; the deferred cleanup revokes
				if tokens[e] == nil {
					continue
				}
				srv.RevokeToken(tokens[e].Value)
				model[e] = tokenRevoked
				for _, open := range sessions[e] {
					if !open.raw.closed.Load() {
						rt.Fatalf("step %d: a session of exec %d outlived its revoked token (F7)", step, e)
					}
				}
				sessions[e] = nil
			case 3: // the process in the container ends a session itself
				if len(sessions[e]) == 0 {
					continue
				}
				srv.tokenMu.RLock()
				tracked := len(srv.conns[tokens[e].Value])
				srv.tokenMu.RUnlock()
				if tracked != len(sessions[e]) {
					rt.Fatalf("step %d: server tracks %d sessions of exec %d, model %d", step, tracked, e, len(sessions[e]))
				}
				last := sessions[e][len(sessions[e])-1]
				sessions[e] = sessions[e][:len(sessions[e])-1]
				_ = last.conn.Close()
			default: // time passes beyond the TTL
				clock.Advance(cfg.TokenTTL + time.Second)
			}
		}
	})
}

// TestHostCallbackToken_StopClosesAuthenticatedConnection is the regression
// test of the fixed finding F11 (HostCallbackToken.noSessionAfterStopFixed;
// the pre-fix code is kept as mutantPreFixF11StopKeepsSessions) with a real
// SSH client: Stop closes the authenticated connection and returns nil well
// inside ShutdownTimeout, and the client can open no new session. The base
// closed no connection, and Stop returned context.DeadlineExceeded.
func TestHostCallbackToken_StopClosesAuthenticatedConnection(t *testing.T) {
	t.Parallel()

	cfg := DefaultConfig()
	cfg.ShutdownTimeout = 5 * time.Second
	srv := mustNew(t, cfg)
	if err := srv.Start(t.Context()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	t.Cleanup(func() { _ = srv.Stop() })

	token, err := srv.GenerateToken("exec-f11")
	if err != nil {
		t.Fatalf("GenerateToken() error = %v", err)
	}
	client := dialWithToken(t, srv, token.Value)
	closed := closedSignal(client)
	waitUntilServerTracksConn(t, client)

	began := time.Now()
	if err := srv.Stop(); err != nil {
		t.Fatalf("Stop() error = %v, want nil with an authenticated connection open", err)
	}
	if elapsed := time.Since(began); elapsed >= cfg.ShutdownTimeout/2 {
		t.Errorf("Stop() took %v, want well inside ShutdownTimeout %v", elapsed, cfg.ShutdownTimeout)
	}
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the client's connection is still open 5s after Stop returned (F11)")
	}
	if session, err := client.NewSession(); err == nil {
		_ = session.Close()
		t.Fatal("NewSession() after Stop succeeded, want the connection closed (F11)")
	}
	srv.tokenMu.RLock()
	tracked := len(srv.conns)
	srv.tokenMu.RUnlock()
	if tracked != 0 {
		t.Errorf("server indexes connections of %d tokens after Stop, want 0", tracked)
	}
}

// dialToken logs in to srv over loopback with a real SSH client.
func dialToken(srv *Server, token TokenValue) (*gossh.Client, error) {
	client, err := gossh.Dial("tcp", srv.Address(), &gossh.ClientConfig{
		User:            "invowk",
		Auth:            []gossh.AuthMethod{gossh.Password(string(token))},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // test client for a loopback server with an ephemeral host key
		Timeout:         5 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", srv.Address(), err)
	}
	return client, nil
}

// dialWithToken is dialToken that fails the test on error and closes the
// client when the test ends.
func dialWithToken(t *testing.T, srv *Server, token TokenValue) *gossh.Client {
	t.Helper()
	client, err := dialToken(srv, token)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// waitUntilServerTracksConn returns once the SSH server counts the client's
// connection as open. Dial returns as soon as the client sees authentication
// succeed, but the server's connection goroutine registers the connection
// (charm.land/ssh trackConn, the set Shutdown waits for) only after its side
// of the handshake returns. A Stop in that window finds nothing to wait for
// and returns nil, which a slow CI runner hit once. The server reads global
// requests only on a goroutine it starts after that registration, so any
// reply, accepted or not, proves the connection is tracked. The wait is
// bounded so a server that stops answering fails the test instead of hanging.
func waitUntilServerTracksConn(t *testing.T, client *gossh.Client) {
	t.Helper()
	replied := make(chan error, 1)
	go func() {
		_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
		replied <- err
	}()
	select {
	case err := <-replied:
		if err != nil {
			t.Fatalf("SendRequest(keepalive) error = %v, want a reply once the server tracks the connection", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("SendRequest(keepalive) got no reply within 10s; the server never tracked the connection")
	}
}

// closedSignal returns a channel closed once the client's connection closed
// (gossh.Client.Wait returned).
func closedSignal(client *gossh.Client) <-chan struct{} {
	closed := make(chan struct{})
	go func() {
		_ = client.Wait()
		close(closed)
	}()
	return closed
}

// TestHostCallbackToken_LifecycleHandshakeBinding binds Server.publish,
// Server.failStart, Server.teardown, serveGate.open, serveGate.wait,
// Server.acceptConn, and Server.forgetConn to HostCallbackToken.tla.
func TestHostCallbackToken_LifecycleHandshakeBinding(t *testing.T) {
	t.Parallel()

	t.Run("serveGate open and wait handle nil, open, and cancel", func(t *testing.T) {
		t.Parallel()

		var nilGate *serveGate
		nilGate.open()
		if !nilGate.wait(t.Context()) {
			t.Fatal("nil serveGate.wait() returned false, want true")
		}

		canceledCtx, cancel := context.WithCancel(t.Context())
		cancel()
		gate := newServeGate()
		if gate.wait(canceledCtx) {
			t.Fatal("unopened serveGate.wait(canceled) returned true, want false")
		}
		gate.open()
		gate.open() // idempotent
		if !gate.wait(t.Context()) {
			t.Fatal("opened serveGate.wait() returned false, want true")
		}
	})

	t.Run("publish refuses tornDown server and failStart transitions to Failed", func(t *testing.T) {
		t.Parallel()

		srv, err := New(DefaultConfig())
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		if err := srv.teardown(t.Context()); err != nil {
			t.Fatalf("teardown() error = %v", err)
		}
		if srv.publish(nil, nil, newServeGate()) {
			t.Fatal("publish() succeeded after teardown, want false")
		}
		cause := errors.New("start aborted")
		if failErr := srv.failStart(t.Context(), cause); !errors.Is(failErr, cause) {
			t.Fatalf("failStart() error = %v, want %v", failErr, cause)
		}
		if srv.State() != serverbase.StateFailed {
			t.Fatalf("State() = %v, want Failed", srv.State())
		}
	})

	t.Run("acceptConn refuses after teardown and forgetConn clears accepted and tokenConns", func(t *testing.T) {
		t.Parallel()

		srv, err := New(DefaultConfig())
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		tok, err := srv.GenerateToken("exec-hs")
		if err != nil {
			t.Fatalf("GenerateToken() error = %v", err)
		}
		c1, c2 := net.Pipe()
		defer func() {
			_ = c1.Close()
			_ = c2.Close()
		}()
		tc := &tokenConn{Conn: c1, server: srv}
		if !srv.acceptConn(tc) {
			t.Fatal("acceptConn() before Stop returned false, want true")
		}
		if _, ok := srv.admitConn(tok.Value, tc); !ok {
			t.Fatal("admitConn() returned false before Close")
		}
		srv.forgetConn(tc)

		srv.connMu.Lock()
		_, stillAccepted := srv.accepted[tc]
		srv.connMu.Unlock()
		if stillAccepted {
			t.Fatal("forgetConn() left connection in accepted set")
		}
		srv.tokenMu.RLock()
		connsLen := len(srv.conns[tok.Value])
		srv.tokenMu.RUnlock()
		if connsLen != 0 {
			t.Fatalf("forgetConn() left %d connections indexed under token", connsLen)
		}

		srv.closeAcceptedConns()
		c3, c4 := net.Pipe()
		defer func() {
			_ = c3.Close()
			_ = c4.Close()
		}()
		if srv.acceptConn(&tokenConn{Conn: c3, server: srv}) {
			t.Fatal("acceptConn() after closeAcceptedConns returned true, want false")
		}
	})

	t.Run("teardown ignores closed-connection error when serve loop already exited", func(t *testing.T) {
		t.Parallel()

		srv, err := New(DefaultConfig())
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		srv.hooks = &lifecycleHooks{
			beforeShutdown: func() {
				srv.base.WaitForShutdown()
			},
		}
		if err := srv.Start(t.Context()); err != nil {
			t.Fatalf("Start() error = %v", err)
		}
		if err := srv.Stop(); err != nil {
			t.Fatalf("Stop() error = %v, want nil when serve already closed", err)
		}
	})

	t.Run("serveGate open wins over already-cancelled context deterministically", func(t *testing.T) {
		t.Parallel()

		gate := newServeGate()
		gate.open()
		canceledCtx, cancel := context.WithCancel(t.Context())
		cancel()
		for range 64 {
			if !gate.wait(canceledCtx) {
				t.Fatal("gate.wait(open, canceled) returned false, want true")
			}
		}
	})

	t.Run("teardown ignores net.ErrClosed from srv.Close deterministically", func(t *testing.T) {
		t.Parallel()

		srv, err := New(DefaultConfig())
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		ln := &teardownTestListener{unblock: make(chan struct{})}
		sshSrv := &ssh.Server{}
		gate := newServeGate()
		srv.srvMu.Lock()
		srv.srv = sshSrv
		srv.listener = ln
		srv.gate = gate
		srv.srvMu.Unlock()

		serveDone := make(chan struct{})
		go func() {
			defer close(serveDone)
			_ = sshSrv.Serve(&readyListener{
				serverListener: ln,
				onReady:        gate.open,
			})
		}()
		if !gate.wait(t.Context()) {
			t.Fatal("gate did not open")
		}
		if err := srv.teardown(t.Context()); err != nil {
			t.Fatalf("teardown() error = %v, want nil on net.ErrClosed", err)
		}
		<-serveDone
	})
}

func (l *teardownTestListener) Accept() (net.Conn, error) {
	<-l.unblock
	return nil, net.ErrClosed
}

func (l *teardownTestListener) Close() error {
	l.mu.Lock()
	l.closeCalls++
	n := l.closeCalls
	l.mu.Unlock()
	if n >= 2 {
		l.once.Do(func() { close(l.unblock) })
		return net.ErrClosed
	}
	return nil
}

func (l *teardownTestListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0}
}
