// SPDX-License-Identifier: MPL-2.0

package runtime

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/invowk/invowk/internal/container"
	"github.com/invowk/invowk/internal/provision"
	"github.com/invowk/invowk/pkg/invowkfile"
)

type (
	recordingHostCallbacks struct {
		mu      sync.Mutex
		issued  []HostCallbackToken
		revoked []HostCallbackToken
	}

	emptyImageProvisioner struct{}
)

func (h *recordingHostCallbacks) IsRunning() bool { return true }

func (h *recordingHostCallbacks) GetConnectionInfo(_ HostCallbackCommandID) (*HostCallbackConnectionInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	tok := HostCallbackToken("tok-seq")
	h.issued = append(h.issued, tok)
	return &HostCallbackConnectionInfo{
		Host:  "127.0.0.1",
		Port:  2222,
		User:  "invowk",
		Token: tok,
	}, nil
}

func (h *recordingHostCallbacks) RevokeToken(token HostCallbackToken) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.revoked = append(h.revoked, token)
}

func (emptyImageProvisioner) Config() *provision.Config { return provision.DefaultConfig() }

func (emptyImageProvisioner) Provision(context.Context, provision.Request) (*provision.Result, error) {
	return &provision.Result{}, nil
}

func (emptyImageProvisioner) CleanupProvisionedImages(context.Context) error { return nil }

func (emptyImageProvisioner) GetProvisionedImageTag(context.Context, container.ImageTag) (string, error) {
	return "", nil
}

func (emptyImageProvisioner) IsImageProvisioned(context.Context, container.ImageTag) (bool, error) {
	return false, nil
}

// TestHostCallbackToken_PrepareContainerExecutionRevokesOnAllPaths binds the
// HostCallbackToken End action across success, error, and cancel paths of
// ContainerRuntime.prepareContainerExecution.
func TestHostCallbackToken_PrepareContainerExecutionRevokesOnAllPaths(t *testing.T) {
	t.Parallel()

	newCmd := func() (*invowkfile.Invowkfile, *invowkfile.Command) {
		tmpDir := t.TempDir()
		inv := &invowkfile.Invowkfile{
			FilePath: invowkfile.FilesystemPath(filepath.Join(tmpDir, "invowkfile.cue")),
		}
		cmd := &invowkfile.Command{
			Name: "ssh-end-paths",
			Implementations: []invowkfile.Implementation{{
				Script: invowkfile.ImplementationScript{
					Content:     "echo ok",
					Interpreter: "sh",
				},
				Runtimes: []invowkfile.RuntimeConfig{{
					Name:          invowkfile.RuntimeContainer,
					Image:         "debian:stable-slim",
					EnableHostSSH: true,
				}},
				Platforms: invowkfile.AllPlatformConfigs(),
			}},
		}
		return inv, cmd
	}

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		inv, cmd := newCmd()
		callbacks := &recordingHostCallbacks{}
		rt, err := NewContainerRuntimeWithEngine(NewMockEngine())
		if err != nil {
			t.Fatalf("NewContainerRuntimeWithEngine() error = %v", err)
		}
		rt.SetHostCallbacks(callbacks)
		ctx := NewExecutionContext(t.Context(), cmd, inv)
		ctx.SelectedRuntime = invowkfile.RuntimeContainer
		ctx.SelectedImpl = &cmd.Implementations[0]
		ctx.ExecutionID = "exec-success-1"

		res := rt.ExecuteCapture(ctx)
		if res.ExitCode != 0 || res.Error != nil {
			t.Fatalf("ExecuteCapture() = exit %d, error %v", res.ExitCode, res.Error)
		}
		if len(callbacks.issued) != 1 || len(callbacks.revoked) != 1 || callbacks.revoked[0] != callbacks.issued[0] {
			t.Fatalf("callbacks = issued %v, revoked %v, want matching single revoke", callbacks.issued, callbacks.revoked)
		}
	})

	t.Run("error", func(t *testing.T) {
		t.Parallel()
		inv, cmd := newCmd()
		callbacks := &recordingHostCallbacks{}
		rt, err := NewContainerRuntimeWithEngine(
			NewMockEngine(),
			WithContainerProvisioner(emptyImageProvisioner{}, provision.DefaultConfig()),
		)
		if err != nil {
			t.Fatalf("NewContainerRuntimeWithEngine() error = %v", err)
		}
		rt.SetHostCallbacks(callbacks)
		ctx := NewExecutionContext(t.Context(), cmd, inv)
		ctx.SelectedRuntime = invowkfile.RuntimeContainer
		ctx.SelectedImpl = &cmd.Implementations[0]
		ctx.ExecutionID = "exec-error-1"

		prep, errRes := rt.prepareContainerExecution(ctx, containerExecOptions{})
		if prep != nil || errRes == nil || errRes.Error == nil {
			t.Fatalf("prepareContainerExecution() = (%v, %v), want error result after empty image tag", prep, errRes)
		}
		if len(callbacks.issued) != 1 || len(callbacks.revoked) != 1 || callbacks.revoked[0] != callbacks.issued[0] {
			t.Fatalf("deferred cleanup on error = issued %v, revoked %v, want matching revoke", callbacks.issued, callbacks.revoked)
		}
	})

	t.Run("cancel", func(t *testing.T) {
		t.Parallel()
		inv, cmd := newCmd()
		callbacks := &recordingHostCallbacks{}
		engine := &cancelBlockingMockEngine{
			MockEngine: NewMockEngine(),
			started:    make(chan struct{}),
		}
		rt, err := NewContainerRuntimeWithEngine(engine)
		if err != nil {
			t.Fatalf("NewContainerRuntimeWithEngine() error = %v", err)
		}
		rt.SetHostCallbacks(callbacks)

		cancelCtx, cancel := context.WithCancel(t.Context())
		defer cancel()
		execCtx := NewExecutionContext(cancelCtx, cmd, inv)
		execCtx.SelectedRuntime = invowkfile.RuntimeContainer
		execCtx.SelectedImpl = &cmd.Implementations[0]
		execCtx.ExecutionID = "exec-cancel-1"

		resCh := make(chan *Result, 1)
		go func() {
			resCh <- rt.Execute(execCtx)
		}()
		var res *Result
		select {
		case <-engine.started:
			cancel()
			res = <-resCh
		case res = <-resCh:
			t.Fatalf("Execute() finished before engine.Run started: exit %d, error %v", res.ExitCode, res.Error)
		}
		if !errors.Is(res.Error, context.Canceled) {
			t.Fatalf("Execute() error = %v, want context.Canceled", res.Error)
		}
		if len(callbacks.issued) != 1 || len(callbacks.revoked) != 1 || callbacks.revoked[0] != callbacks.issued[0] {
			t.Fatalf("cleanup on cancel = issued %v, revoked %v, want matching revoke", callbacks.issued, callbacks.revoked)
		}
	})
}
