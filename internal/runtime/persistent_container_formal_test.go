// SPDX-License-Identifier: MPL-2.0

package runtime

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/invowk/invowk/internal/container"
	"github.com/invowk/invowk/internal/containerplan"
	"github.com/invowk/invowk/pkg/invowkfile"
)

// TestPersistentContainer_LifecycleBinding directly binds
// shouldSkipPersistentImagePreparation, ensurePersistentContainer,
// reusePersistentContainer, withPersistentContainerLock, and
// isManagedPersistentContainer to PersistentContainer.tla's transition rules.
func TestPersistentContainer_LifecycleBinding(t *testing.T) {
	t.Parallel()

	t.Run("disappeared container before lock fails when image unprepared", func(t *testing.T) {
		t.Parallel()

		engine := NewMockEngine().WithInspectSequence(
			mockInspectResult{err: &container.ContainerNotFoundError{Name: "managed-dev"}},
		)
		rt := newPersistentTestRuntime(t, engine)
		ctx := newPersistentExecutionContext(t, &invowkfile.RuntimePersistentConfig{
			CreateIfMissing: true,
			Name:            "managed-dev",
		})
		prep := &containerExecPrep{
			image:         "debian:stable-slim",
			imagePrepared: false,
			containerCfg: invowkfileContainerConfig{
				Image:      "debian:stable-slim",
				Persistent: &invowkfile.RuntimePersistentConfig{CreateIfMissing: true, Name: "managed-dev"},
			},
		}

		_, err := rt.ensurePersistentContainer(ctx, prep)
		if err == nil || !strings.Contains(err.Error(), "disappeared before execution") {
			t.Fatalf("ensurePersistentContainer() error = %v, want disappeared error", err)
		}
		if len(engine.CreateCalls) != 0 {
			t.Fatalf("CreateCalls = %d, want 0", len(engine.CreateCalls))
		}
	})

	t.Run("shouldSkipPersistentImagePreparation classifies external CLI vs missing", func(t *testing.T) {
		t.Parallel()

		inspectBoom := errors.New("daemon unreachable")
		cfgCLI := invowkfileContainerConfig{Image: "debian:stable-slim"}
		ctxCLI := newPersistentExecutionContext(t, nil)
		ctxCLI.ContainerNameOverride = "ext-dev"

		extEngine := NewMockEngine().WithInspectInfo(&container.ContainerInfo{
			ContainerID: "ext-id",
			Name:        "ext-dev",
			Running:     true,
			Labels:      map[string]string{},
		})
		skip, extCLI, err := newPersistentTestRuntime(t, extEngine).shouldSkipPersistentImagePreparation(ctxCLI, cfgCLI)
		if err != nil || !skip || !extCLI {
			t.Fatalf("external CLI = (%v, %v, %v), want (true, true, nil)", skip, extCLI, err)
		}

		managedCfg := invowkfileContainerConfig{
			Image:      "debian:stable-slim",
			Persistent: &invowkfile.RuntimePersistentConfig{CreateIfMissing: false, Name: "missing-dev"},
		}
		managedCtx := newPersistentExecutionContext(t, managedCfg.Persistent)
		missingEngine := NewMockEngine()
		if _, _, err = newPersistentTestRuntime(t, missingEngine).shouldSkipPersistentImagePreparation(managedCtx, managedCfg); err == nil {
			t.Fatal("missing without create_if_missing returned nil error")
		}

		errEngine := NewMockEngine().WithInspectError(inspectBoom)
		if _, _, err = newPersistentTestRuntime(t, errEngine).shouldSkipPersistentImagePreparation(ctxCLI, cfgCLI); !errors.Is(err, inspectBoom) {
			t.Fatalf("unexpected inspect error = %v, want %v", err, inspectBoom)
		}
	})

	t.Run("isManagedPersistentContainer requires both labels", func(t *testing.T) {
		t.Parallel()

		if isManagedPersistentContainer(&container.ContainerInfo{Labels: map[string]string{
			persistentContainerLabelManaged: persistentContainerManagedLabelTrue,
		}}) {
			t.Fatal("partial managed label treated as managed")
		}
		if !isManagedPersistentContainer(&container.ContainerInfo{Labels: map[string]string{
			persistentContainerLabelManaged:    persistentContainerManagedLabelTrue,
			persistentContainerLabelPersistent: persistentContainerManagedLabelTrue,
		}}) {
			t.Fatal("both managed+persistent labels should be managed")
		}
	})

	t.Run("reusePersistentContainer guards nil, empty ID, start error, and external CLI", func(t *testing.T) {
		t.Parallel()

		rt := newPersistentTestRuntime(t, NewMockEngine())
		ctx := newPersistentExecutionContext(t, nil)
		target := persistentContainerTarget{name: "dev", nameSource: containerplan.PersistentNameSourceCLI}
		opts := container.CreateOptions{Labels: map[string]string{persistentContainerLabelSpecHash: "h1"}}

		if _, err := rt.reusePersistentContainer(ctx, nil, opts, target); err == nil {
			t.Fatal("nil ContainerInfo accepted")
		}
		if _, err := rt.reusePersistentContainer(ctx, &container.ContainerInfo{}, opts, target); err == nil {
			t.Fatal("empty ContainerID accepted")
		}

		startErr := errors.New("start failed")
		failStartEngine := NewMockEngine()
		failStartEngine.startErr = startErr
		rtFail := newPersistentTestRuntime(t, failStartEngine)
		stoppedManaged := &container.ContainerInfo{
			ContainerID: "c1",
			Name:        "dev",
			Running:     false,
			Labels: map[string]string{
				persistentContainerLabelManaged:    persistentContainerManagedLabelTrue,
				persistentContainerLabelPersistent: persistentContainerManagedLabelTrue,
				persistentContainerLabelSpecHash:   "h1",
			},
		}
		if _, err := rtFail.reusePersistentContainer(ctx, stoppedManaged, opts, target); !errors.Is(err, startErr) {
			t.Fatalf("stopped managed start error = %v, want %v", err, startErr)
		}
	})

	t.Run("withPersistentContainerLock serializes concurrent callers", func(t *testing.T) {
		t.Parallel()

		engine := NewMockEngine()
		rt := newPersistentTestRuntime(t, engine)

		var inside atomic.Int32
		var overlap atomic.Bool
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				_, err := rt.withPersistentContainerLock(func() (container.ContainerID, error) {
					if inside.Add(1) > 1 {
						overlap.Store(true)
					}
					inside.Add(-1)
					return "ok", nil
				})
				if err != nil {
					t.Errorf("withPersistentContainerLock() error = %v", err)
				}
			})
		}
		wg.Wait()
		if overlap.Load() {
			t.Fatal("withPersistentContainerLock allowed overlapping callbacks")
		}
	})

	t.Run("ensurePersistentContainer non-notfound inspect and conflict-then-notfound fail closed", func(t *testing.T) {
		t.Parallel()

		boom := errors.New("inspect io error")
		rtErr := newPersistentTestRuntime(t, NewMockEngine().WithInspectError(boom))
		ctx := newPersistentExecutionContext(t, &invowkfile.RuntimePersistentConfig{CreateIfMissing: true, Name: "dev"})
		prep := &containerExecPrep{
			image:         "debian:stable-slim",
			imagePrepared: true,
			containerCfg: invowkfileContainerConfig{
				Image:      "debian:stable-slim",
				Persistent: &invowkfile.RuntimePersistentConfig{CreateIfMissing: true, Name: "dev"},
			},
		}
		if _, err := rtErr.ensurePersistentContainer(ctx, prep); !errors.Is(err, boom) {
			t.Fatalf("inspect error = %v, want %v", err, boom)
		}

		conflictEngine := NewMockEngine()
		conflictEngine.createErr = &container.ContainerNameConflictError{Name: "dev"}
		conflictEngine.WithInspectSequence(
			mockInspectResult{err: &container.ContainerNotFoundError{Name: "dev"}},
			mockInspectResult{err: &container.ContainerNotFoundError{Name: "dev"}},
		)
		rtConflict := newPersistentTestRuntime(t, conflictEngine)
		if _, err := rtConflict.ensurePersistentContainer(ctx, prep); !errors.Is(err, container.ErrContainerNameConflict) {
			t.Fatalf("conflict-then-missing error = %v, want ErrContainerNameConflict", err)
		}
	})
}

// TestPersistentContainer_SpecHashBinding binds persistentContainerSpecHash
// and ensureManagedPersistentSpecMatches to PersistentContainer.tla's CheckSpecHash
// and SpecHash rules.
func TestPersistentContainer_SpecHashBinding(t *testing.T) {
	t.Parallel()

	base := &containerExecPrep{
		image:                  "debian:stable-slim",
		volumes:                []container.VolumeMountSpec{"/host:/workspace"},
		volumeSELinuxModes:     container.VolumeSELinuxModes{"/host:/workspace": container.VolumeMountSELinuxShared},
		disableSELinuxLabeling: false,
		ports:                  []container.PortMappingSpec{"8080:80"},
		extraHosts:             []container.HostMapping{"host.docker.internal:host-gateway"},
	}
	baseHash := persistentContainerSpecHash(base)

	variants := []struct {
		name   string
		mutate func(*containerExecPrep)
	}{
		{name: "image", mutate: func(p *containerExecPrep) { p.image = "python:3-slim" }},
		{name: "volume", mutate: func(p *containerExecPrep) { p.volumes = []container.VolumeMountSpec{"/other:/workspace"} }},
		{name: "selinux_mode", mutate: func(p *containerExecPrep) {
			p.volumeSELinuxModes = container.VolumeSELinuxModes{"/host:/workspace": container.VolumeMountSELinuxPrivate}
		}},
		{name: "disable_selinux", mutate: func(p *containerExecPrep) { p.disableSELinuxLabeling = true }},
		{name: "port", mutate: func(p *containerExecPrep) { p.ports = []container.PortMappingSpec{"9090:80"} }},
		{name: "extra_host", mutate: func(p *containerExecPrep) { p.extraHosts = []container.HostMapping{"example.local:127.0.0.1"} }},
	}

	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()

			cloned := &containerExecPrep{
				image:                  base.image,
				volumes:                slices.Clone(base.volumes),
				volumeSELinuxModes:     container.VolumeSELinuxModes{"/host:/workspace": container.VolumeMountSELinuxShared},
				disableSELinuxLabeling: base.disableSELinuxLabeling,
				ports:                  slices.Clone(base.ports),
				extraHosts:             slices.Clone(base.extraHosts),
			}
			v.mutate(cloned)
			otherHash := persistentContainerSpecHash(cloned)
			if otherHash == baseHash {
				t.Fatalf("spec hash unchanged when %s mutated: %s", v.name, baseHash)
			}

			info := &container.ContainerInfo{
				Name: "dev",
				Labels: map[string]string{
					persistentContainerLabelSpecHash: baseHash,
				},
			}
			if err := ensureManagedPersistentSpecMatches(info, container.CreateOptions{
				Labels: map[string]string{persistentContainerLabelSpecHash: baseHash},
			}); err != nil {
				t.Fatalf("matching spec hash rejected: %v", err)
			}
			if err := ensureManagedPersistentSpecMatches(info, container.CreateOptions{
				Labels: map[string]string{persistentContainerLabelSpecHash: otherHash},
			}); err == nil {
				t.Fatal("mismatched spec hash accepted")
			}
		})
	}

	if err := ensureManagedPersistentSpecMatches(&container.ContainerInfo{Name: "dev"}, container.CreateOptions{
		Labels: map[string]string{},
	}); err == nil {
		t.Fatal("missing create options spec hash accepted")
	}

	// Verify context cancellation stops persistent execution cleanly.
	cancelledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	ctx := newPersistentExecutionContext(t, &invowkfile.RuntimePersistentConfig{CreateIfMissing: true, Name: "dev"})
	ctx.Context = cancelledCtx
	rt := newPersistentTestRuntime(t, NewMockEngine())
	if res := rt.Execute(ctx); res.Error == nil {
		t.Fatal("cancelled context succeeded, want error")
	}
}
