// SPDX-License-Identifier: MPL-2.0

package acpclient

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/invowk/invowk/pkg/types"
)

type (
	stubTerminalPolicy struct{}

	pipedAgentConfig struct {
		supportsClose bool
		failInit      bool
		failSession   bool
		failPrompt    bool
		failClose     bool
		hangOnClose   bool
		onInitialize  func(acp.InitializeRequest)
		onNewSession  func()
		onPrompt      func()
		onCancel      func()
		onCloseSess   func()
		onCloseStart  func()
		promptBlocked chan struct{}
	}

	pipedFakeAgent struct {
		*fakeAgent
		cfg  pipedAgentConfig
		conn *acp.AgentSideConnection
	}

	hookWriteCloser struct {
		io.WriteCloser
		once   sync.Once
		onOpen func()
	}
)

func (stubTerminalPolicy) CreateTerminal(context.Context, CreateTerminalRequest) (CreateTerminalResponse, error) {
	return CreateTerminalResponse{TerminalID: "term-1"}, nil
}

func (stubTerminalPolicy) TerminalOutput(context.Context, TerminalOutputRequest) (TerminalOutputResponse, error) {
	return TerminalOutputResponse{}, nil
}

func (stubTerminalPolicy) ReleaseTerminal(context.Context, ReleaseTerminalRequest) (ReleaseTerminalResponse, error) {
	return ReleaseTerminalResponse{}, nil
}

func (stubTerminalPolicy) WaitForTerminalExit(context.Context, WaitForTerminalExitRequest) (WaitForTerminalExitResponse, error) {
	return WaitForTerminalExitResponse{}, nil
}

func (stubTerminalPolicy) KillTerminal(context.Context, KillTerminalRequest) (KillTerminalResponse, error) {
	return KillTerminalResponse{}, nil
}

func (w *hookWriteCloser) Close() error {
	w.once.Do(func() {
		if w.onOpen != nil {
			w.onOpen()
		}
	})
	return w.WriteCloser.Close()
}

func (a *pipedFakeAgent) Initialize(_ context.Context, params acp.InitializeRequest) (acp.InitializeResponse, error) {
	if a.cfg.failInit {
		if a.cfg.onInitialize != nil {
			a.cfg.onInitialize(params)
		}
		return acp.InitializeResponse{}, errors.New("injected initialize failure")
	}
	var closeCap *acp.SessionCloseCapabilities
	if a.cfg.supportsClose {
		closeCap = &acp.SessionCloseCapabilities{}
	}
	if a.cfg.onInitialize != nil {
		a.cfg.onInitialize(params)
	}
	return acp.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersionNumber,
		AgentInfo:       &acp.Implementation{Name: "piped-fake", Version: "test"},
		AgentCapabilities: acp.AgentCapabilities{
			SessionCapabilities: acp.SessionCapabilities{Close: closeCap},
		},
	}, nil
}

func (a *pipedFakeAgent) NewSession(context.Context, acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	if a.cfg.failSession {
		return acp.NewSessionResponse{}, errors.New("injected new session failure")
	}
	if a.cfg.onNewSession != nil {
		a.cfg.onNewSession()
	}
	return acp.NewSessionResponse{SessionId: "piped-session"}, nil
}

func (a *pipedFakeAgent) Prompt(ctx context.Context, params acp.PromptRequest) (acp.PromptResponse, error) {
	if a.cfg.onPrompt != nil {
		a.cfg.onPrompt()
	}
	if a.cfg.promptBlocked != nil {
		close(a.cfg.promptBlocked)
		select {
		case <-a.conn.Done():
		case <-ctx.Done():
		}
		return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, errors.New("prompt cancelled")
	}
	if a.cfg.failPrompt {
		return acp.PromptResponse{}, errors.New("injected prompt failure")
	}
	_ = a.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: params.SessionId,
		Update:    acp.UpdateAgentMessageText("piped ok"),
	})
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
}

func (a *pipedFakeAgent) Cancel(context.Context, acp.CancelNotification) error {
	if a.cfg.onCancel != nil {
		a.cfg.onCancel()
	}
	return nil
}

func (a *pipedFakeAgent) CloseSession(context.Context, acp.CloseSessionRequest) (acp.CloseSessionResponse, error) {
	if a.cfg.onCloseSess != nil {
		a.cfg.onCloseSess()
	}
	if a.cfg.failClose {
		return acp.CloseSessionResponse{}, errors.New("injected close session failure")
	}
	return acp.CloseSessionResponse{}, nil
}

func newPipedStarter(t *testing.T, cfg pipedAgentConfig, onStart func()) (starter agentStarter, exited <-chan struct{}) {
	t.Helper()
	agentExited := make(chan struct{})
	starter = func(ctx context.Context, opts Options) (*agentProcess, io.Reader, *stderrCapture, error) {
		procCtx, cancelProc := context.WithCancel(context.WithoutCancel(ctx))
		toAgentR, toAgentW := io.Pipe()
		toClientR, toClientW := io.Pipe()

		agent := &pipedFakeAgent{
			fakeAgent: &fakeAgent{ready: make(chan struct{})},
			cfg:       cfg,
		}
		conn := acp.NewAgentSideConnection(agent, toClientW, toAgentR)
		agent.conn = conn

		wait := make(chan error, 1)
		go func() {
			defer close(agentExited)
			<-conn.Done()
			_ = toAgentR.Close()
			if cfg.hangOnClose {
				<-procCtx.Done()
			}
			_ = toClientW.Close()
			wait <- nil
		}()

		if onStart != nil {
			onStart()
		}

		return &agentProcess{
			cancel:          cancelProc,
			stdin:           &hookWriteCloser{WriteCloser: toAgentW, onOpen: cfg.onCloseStart},
			wait:            wait,
			shutdownTimeout: opts.ShutdownDuration(),
		}, toClientR, &stderrCapture{}, nil
	}
	return starter, agentExited
}

func pipedTestOptions(t *testing.T, term TerminalPolicy) Options {
	t.Helper()
	return Options{
		Command:         Command{Name: CommandName("piped-agent")},
		WorkDir:         types.FilesystemPath(t.TempDir()),
		Policies:        Policies{Terminal: term},
		ShutdownTimeout: 25 * time.Millisecond,
	}
}

// TestACPClientLifecycle_RunPromptBinding verifies RunPrompt capability negotiation,
// conditional CloseSession invocation, pre-cancelled context checks, and error cleanup.
func TestACPClientLifecycle_RunPromptBinding(t *testing.T) {
	t.Parallel()

	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := RunPrompt(canceledCtx, pipedTestOptions(t, nil), Prompt{Text: PromptText("hi")}); !errors.Is(err, context.Canceled) {
		t.Fatalf("RunPrompt(canceled) error = %v, want context.Canceled", err)
	}
	if _, err := RunPrompt(t.Context(), Options{}, Prompt{Text: PromptText("hi")}); err == nil {
		t.Fatal("RunPrompt(invalid options) expected error, got nil")
	}
	if _, err := RunPrompt(t.Context(), pipedTestOptions(t, nil), Prompt{}); err == nil {
		t.Fatal("RunPrompt(empty prompt) expected error, got nil")
	}

	missingOpts := pipedTestOptions(t, nil)
	missingOpts.Command = Command{Name: CommandName("invowk-nonexistent-acp-agent-binary")}
	if _, _, _, err := startAgent(t.Context(), missingOpts); err == nil {
		t.Fatal("startAgent(missing binary) expected error, got nil")
	}

	t.Run("cancel_during_prompt_sends_cancel", func(t *testing.T) {
		t.Parallel()
		promptBlocked := make(chan struct{})
		var cancelSeen atomic.Bool
		starter, exited := newPipedStarter(t, pipedAgentConfig{
			supportsClose: true,
			promptBlocked: promptBlocked,
			onCancel: func() {
				cancelSeen.Store(true)
			},
		}, nil)
		ctx, cancelPrompt := context.WithCancel(t.Context())
		errCh := make(chan error, 1)
		go func() {
			_, err := runPromptWithStarter(ctx, pipedTestOptions(t, nil), Prompt{Text: PromptText("cancel")}, starter)
			errCh <- err
		}()
		<-promptBlocked
		cancelPrompt()
		if err := <-errCh; !errors.Is(err, context.Canceled) {
			t.Fatalf("runPromptWithStarter(cancel) error = %v, want context.Canceled", err)
		}
		<-exited
		if !cancelSeen.Load() {
			t.Fatal("expected sendCancel to notify agent on prompt cancellation")
		}
	})

	tests := []struct {
		name           string
		supportsClose  bool
		termPolicy     TerminalPolicy
		failInit       bool
		failSession    bool
		failPrompt     bool
		failClose      bool
		wantErr        bool
		wantCloseCalls int
		wantTerminal   bool
	}{
		{name: "no_close_no_terminal", supportsClose: false, termPolicy: nil, wantCloseCalls: 0, wantTerminal: false},
		{name: "with_close_and_terminal", supportsClose: true, termPolicy: stubTerminalPolicy{}, wantCloseCalls: 1, wantTerminal: true},
		{name: "init_error_reaps_process", failInit: true, wantErr: true},
		{name: "session_error_reaps_process", failSession: true, wantErr: true},
		{name: "prompt_error_reaps_process", failPrompt: true, wantErr: true},
		{name: "close_session_error_reaps_process", supportsClose: true, failClose: true, wantErr: true, wantCloseCalls: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var closeCalls int
			var gotTerminal bool
			starter, exited := newPipedStarter(t, pipedAgentConfig{
				supportsClose: tc.supportsClose,
				failInit:      tc.failInit,
				failSession:   tc.failSession,
				failPrompt:    tc.failPrompt,
				failClose:     tc.failClose,
				onInitialize: func(req acp.InitializeRequest) {
					gotTerminal = req.ClientCapabilities.Terminal
				},
				onCloseSess: func() {
					closeCalls++
				},
			}, nil)

			_, err := runPromptWithStarter(t.Context(), pipedTestOptions(t, tc.termPolicy), Prompt{Text: PromptText("hello")}, starter)
			if (err != nil) != tc.wantErr {
				t.Fatalf("runPromptWithStarter() error = %v, wantErr=%v", err, tc.wantErr)
			}
			if closeCalls != tc.wantCloseCalls {
				t.Fatalf("CloseSession calls = %d, want %d", closeCalls, tc.wantCloseCalls)
			}
			if gotTerminal != tc.wantTerminal {
				t.Fatalf("advertised ClientCapabilities.Terminal = %v, want %v", gotTerminal, tc.wantTerminal)
			}
			<-exited
		})
	}
}

// TestACPClientLifecycle_ProcessCloseBinding verifies agentProcess.close handles
// nil receivers and error wait results while always invoking cancel.
func TestACPClientLifecycle_ProcessCloseBinding(t *testing.T) {
	t.Parallel()

	var nilProc *agentProcess
	if err := nilProc.close(); err != nil {
		t.Fatalf("nil agentProcess.close() = %v, want nil", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	wait := make(chan error, 1)
	waitErr := errors.New("exit 1")
	wait <- waitErr
	stdin := &spyWriteCloser{}
	proc := &agentProcess{
		cancel:          cancel,
		stdin:           stdin,
		wait:            wait,
		shutdownTimeout: time.Second,
	}
	if err := proc.close(); !errors.Is(err, waitErr) {
		t.Fatalf("agentProcess.close() = %v, want %v", err, waitErr)
	}
	if !stdin.closed || ctx.Err() == nil {
		t.Fatalf("expected stdin closed (%v) and process ctx cancelled (%v)", stdin.closed, ctx.Err())
	}
}

// TestACPClientLifecycle_PolicyFailClosedBinding verifies Policies.Normalize,
// RestrictivePolicy, terminalPolicy(), and every callbackClient handler fail closed.
func TestACPClientLifecycle_PolicyFailClosedBinding(t *testing.T) {
	t.Parallel()

	policies := (Policies{}).Normalize()
	if policies.Permission == nil || policies.Filesystem == nil {
		t.Fatal("Policies.Normalize() left Permission or Filesystem nil")
	}

	client := &callbackClient{policies: policies}
	if client.terminalPolicy() == nil {
		t.Fatal("callbackClient.terminalPolicy() returned nil")
	}

	ctx := t.Context()
	permResp, err := client.RequestPermission(ctx, acp.RequestPermissionRequest{
		SessionId: "s1",
		Options: []acp.PermissionOption{
			{OptionId: "allow", Name: "Allow", Kind: acp.PermissionOptionKindAllowOnce},
		},
	})
	if err != nil {
		t.Fatalf("RequestPermission() unexpected error = %v", err)
	}
	if permResp.Outcome.Cancelled == nil {
		t.Fatalf("RequestPermission() outcome = %#v, want Cancelled", permResp.Outcome)
	}

	if _, err := client.ReadTextFile(ctx, acp.ReadTextFileRequest{SessionId: "s1", Path: "/tmp/x"}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("ReadTextFile() error = %v, want ErrPolicyDenied", err)
	}
	if _, err := client.WriteTextFile(ctx, acp.WriteTextFileRequest{SessionId: "s1", Path: "/tmp/x", Content: "x"}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("WriteTextFile() error = %v, want ErrPolicyDenied", err)
	}
	if _, err := client.CreateTerminal(ctx, acp.CreateTerminalRequest{SessionId: "s1", Command: "echo"}); !errors.Is(err, ErrUnsupportedOperation) {
		t.Fatalf("CreateTerminal() error = %v, want ErrUnsupportedOperation", err)
	}
	if _, err := client.TerminalOutput(ctx, acp.TerminalOutputRequest{SessionId: "s1", TerminalId: "t1"}); !errors.Is(err, ErrUnsupportedOperation) {
		t.Fatalf("TerminalOutput() error = %v, want ErrUnsupportedOperation", err)
	}
	if _, err := client.ReleaseTerminal(ctx, acp.ReleaseTerminalRequest{SessionId: "s1", TerminalId: "t1"}); !errors.Is(err, ErrUnsupportedOperation) {
		t.Fatalf("ReleaseTerminal() error = %v, want ErrUnsupportedOperation", err)
	}
	if _, err := client.WaitForTerminalExit(ctx, acp.WaitForTerminalExitRequest{SessionId: "s1", TerminalId: "t1"}); !errors.Is(err, ErrUnsupportedOperation) {
		t.Fatalf("WaitForTerminalExit() error = %v, want ErrUnsupportedOperation", err)
	}
	if _, err := client.KillTerminal(ctx, acp.KillTerminalRequest{SessionId: "s1", TerminalId: "t1"}); !errors.Is(err, ErrUnsupportedOperation) {
		t.Fatalf("KillTerminal() error = %v, want ErrUnsupportedOperation", err)
	}
	if _, err := client.CreateElicitation(ctx, acp.CreateElicitationRequest{}); err == nil {
		t.Fatal("CreateElicitation() expected error, got nil")
	}
	if err := client.CompleteElicitation(ctx, acp.CompleteElicitationNotification{}); err == nil {
		t.Fatal("CompleteElicitation() expected error, got nil")
	}
}
