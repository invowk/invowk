// SPDX-License-Identifier: MPL-2.0

package runtime

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/invowk/invowk/internal/container"
	"github.com/invowk/invowk/internal/testutil/procgate"
	"github.com/invowk/invowk/internal/testutil/tlatrace"
	"github.com/invowk/invowk/pkg/invowkfile"
)

type (
	persistentProcConfig struct {
		src             string // "cli" | "config"
		createIfMissing bool
		wantHash        string // "h1" | "h2"
	}

	persistentTraceProcState struct {
		cfg     persistentProcConfig
		pc      string
		outcome string
	}

	// persistentTraceEngine is an in-process fake container.Engine +
	// LifecycleCoordinator shared by up to two simulated invocations (p1, p2).
	// It records PersistentContainerTrace.tla's flat Proj at every step.
	persistentTraceEngine struct {
		mu          sync.Mutex
		lifecycleMu sync.Mutex

		cState string // "absent" | "stopped" | "running"
		cKind  string // "none" | "managed" | "external"
		cHash  string // "none" | "h1" | "h2"
		lock   string // "none" | "p1" | "p2"

		procs [2]persistentTraceProcState
		rec   tlatrace.Recorder

		// Optional scenario injections.
		disappearAfterPrep  bool
		conflictAppearKind  string // "managed" | "external" | ""
		conflictAppearState string // "stopped" | "running"
		conflictAppearHash  string // "h1" | "h2" | "none"
		p1CreateGate        *procgate.Gate
		p1PrepImageGate     *procgate.Gate
		disappearedInjected bool
		conflictInjected    bool
		prepDoneCount       [2]int
		inLockInspectCount  [2]int
		realSpecHashes      map[string]string // maps real SHA-256 spec hash -> "h1"/"h2"
		reverseSpecHashes   map[string]string // maps "h1"/"h2" -> fake container label hash
		createdContainerID  container.ContainerID
	}

	persistentTraceEngineView struct {
		eng  *persistentTraceEngine
		proc int
	}
)

func newPersistentTraceEngine(
	cState, cKind, cHash string,
	p1Cfg, p2Cfg persistentProcConfig,
) *persistentTraceEngine {
	e := &persistentTraceEngine{
		cState: cState,
		cKind:  cKind,
		cHash:  cHash,
		lock:   "none",
		procs: [2]persistentTraceProcState{
			{cfg: p1Cfg, pc: "prep_inspect", outcome: "running"},
			{cfg: p2Cfg, pc: "prep_inspect", outcome: "running"},
		},
		realSpecHashes:     make(map[string]string),
		reverseSpecHashes:  map[string]string{"h1": "spec-h1", "h2": "spec-h2"},
		createdContainerID: "trace-container-1",
	}
	e.observeLocked()
	return e
}

func (e *persistentTraceEngine) projLocked() tlatrace.Record {
	str, b := tlatrace.Str, tlatrace.Bool
	return tlatrace.Record{
		"cState":     str(e.cState),
		"cKind":      str(e.cKind),
		"cHash":      str(e.cHash),
		"lock":       str(e.lock),
		"p1_src":     str(e.procs[0].cfg.src),
		"p1_create":  b(e.procs[0].cfg.createIfMissing),
		"p1_want":    str(e.procs[0].cfg.wantHash),
		"p1_pc":      str(e.procs[0].pc),
		"p1_outcome": str(e.procs[0].outcome),
		"p2_src":     str(e.procs[1].cfg.src),
		"p2_create":  b(e.procs[1].cfg.createIfMissing),
		"p2_want":    str(e.procs[1].cfg.wantHash),
		"p2_pc":      str(e.procs[1].pc),
		"p2_outcome": str(e.procs[1].outcome),
	}
}

func (e *persistentTraceEngine) observeLocked() {
	e.rec.Observe(e.projLocked())
}

func (e *persistentTraceEngine) procName(proc int) string {
	if proc == 0 {
		return "p1"
	}
	return "p2"
}

func (e *persistentTraceEngine) registerSpecHash(prep *containerExecPrep, logicalHash string) {
	realHash := persistentContainerSpecHash(prep)
	e.mu.Lock()
	e.realSpecHashes[realHash] = logicalHash
	e.reverseSpecHashes[logicalHash] = realHash
	e.mu.Unlock()
}

func (e *persistentTraceEngine) currentContainerInfoLocked(name container.ContainerName) *container.ContainerInfo {
	labels := map[string]string{}
	if e.cKind == "managed" {
		labels[persistentContainerLabelManaged] = persistentContainerManagedLabelTrue
		labels[persistentContainerLabelPersistent] = persistentContainerManagedLabelTrue
		if realHash, ok := e.reverseSpecHashes[e.cHash]; ok {
			labels[persistentContainerLabelSpecHash] = realHash
		} else {
			labels[persistentContainerLabelSpecHash] = e.cHash
		}
	}
	return &container.ContainerInfo{
		ContainerID: e.createdContainerID,
		Name:        name,
		Running:     e.cState == "running",
		Labels:      labels,
	}
}

func (v *persistentTraceEngineView) Name() string                            { return "trace-fake" }
func (v *persistentTraceEngineView) Available() bool                         { return true }
func (v *persistentTraceEngineView) Version(context.Context) (string, error) { return "1.0.0", nil }
func (v *persistentTraceEngineView) Build(context.Context, container.BuildOptions) error {
	return nil
}

func (v *persistentTraceEngineView) Run(context.Context, container.RunOptions) (*container.RunResult, error) {
	return &container.RunResult{ExitCode: 0}, nil
}

func (v *persistentTraceEngineView) Stop(context.Context, container.ContainerID, time.Duration) error {
	return nil
}

func (v *persistentTraceEngineView) Remove(context.Context, container.ContainerID, bool) error {
	return nil
}

func (v *persistentTraceEngineView) ImageExists(context.Context, container.ImageTag) (bool, error) {
	e := v.eng
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.procs[v.proc].pc == "prep_image" {
		e.procs[v.proc].pc = "lock_acq"
		e.observeLocked()
	}
	return true, nil
}

func (v *persistentTraceEngineView) RemoveImage(context.Context, container.ImageTag, bool) error {
	return nil
}

func (v *persistentTraceEngineView) CoordinateLifecycle(fn func() error) error {
	e := v.eng
	if v.proc == 0 && e.p1PrepImageGate != nil {
		e.p1PrepImageGate.Park()
	}
	e.mu.Lock()
	if e.procs[v.proc].pc == "prep_image" {
		e.procs[v.proc].pc = "lock_acq"
		e.observeLocked()
	}
	e.mu.Unlock()
	e.lifecycleMu.Lock()
	defer func() {
		e.mu.Lock()
		if e.lock == e.procName(v.proc) {
			e.lock = "none"
		}
		if e.procs[v.proc].pc == "lock_rel" {
			e.procs[v.proc].pc = "exec"
		}
		e.observeLocked()
		e.mu.Unlock()
		e.lifecycleMu.Unlock()
	}()

	e.mu.Lock()
	e.lock = e.procName(v.proc)
	e.procs[v.proc].pc = "lock_inspect"
	e.observeLocked()
	e.mu.Unlock()

	return fn()
}

func (v *persistentTraceEngineView) InspectContainer(_ context.Context, name container.ContainerName) (*container.ContainerInfo, error) {
	e := v.eng
	e.mu.Lock()
	defer e.mu.Unlock()

	p := &e.procs[v.proc]
	if p.pc == "prep_inspect" {
		e.prepDoneCount[v.proc]++
		if e.cState == "absent" {
			if !p.cfg.createIfMissing {
				p.pc = "done"
				p.outcome = "err_missing"
				e.observeLocked()
				return nil, &container.ContainerNotFoundError{Name: name}
			}
			p.pc = "prep_image"
			e.observeLocked()
			return nil, &container.ContainerNotFoundError{Name: name}
		}
		p.pc = "lock_acq"
		e.observeLocked()
		info := e.currentContainerInfoLocked(name)
		if e.disappearAfterPrep && !e.disappearedInjected {
			e.disappearedInjected = true
			e.cState = "absent"
			e.cKind = "none"
			e.cHash = "none"
			e.observeLocked()
		}
		return info, nil
	}

	// Inside CoordinateLifecycle: either initial lock_inspect or conflict re-inspect.
	if p.pc == "lock_inspect" {
		e.inLockInspectCount[v.proc]++
		if e.cState == "absent" {
			switch {
			case !p.cfg.createIfMissing:
				p.pc = "done"
				p.outcome = "err_missing"
				e.lock = "none"
			case e.disappearedInjected && v.proc == 0:
				p.pc = "done"
				p.outcome = "err_disappeared"
				e.lock = "none"
			default:
				p.pc = "lock_create"
			}
			e.observeLocked()
			return nil, &container.ContainerNotFoundError{Name: name}
		}
		v.decideReuseLocked(p)
		e.observeLocked()
		return e.currentContainerInfoLocked(name), nil
	}

	if p.pc == "lock_conflict_inspect" {
		if e.cState == "absent" {
			p.pc = "done"
			p.outcome = "err_conflict"
			e.lock = "none"
			e.observeLocked()
			return nil, &container.ContainerNotFoundError{Name: name}
		}
		v.decideReuseLocked(p)
		e.observeLocked()
		return e.currentContainerInfoLocked(name), nil
	}

	if e.cState == "absent" {
		return nil, &container.ContainerNotFoundError{Name: name}
	}
	return e.currentContainerInfoLocked(name), nil
}

func (v *persistentTraceEngineView) Create(_ context.Context, opts container.CreateOptions) (*container.CreateResult, error) {
	e := v.eng
	if v.proc == 0 && e.p1CreateGate != nil {
		e.p1CreateGate.Park()
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	p := &e.procs[v.proc]
	if e.conflictAppearKind != "" && !e.conflictInjected {
		e.conflictInjected = true
		e.cKind = e.conflictAppearKind
		e.cState = e.conflictAppearState
		e.cHash = e.conflictAppearHash
		e.observeLocked()
		p.pc = "lock_conflict_inspect"
		e.observeLocked()
		return nil, &container.ContainerNameConflictError{Name: opts.Name}
	}

	if e.cState != "absent" {
		p.pc = "lock_conflict_inspect"
		e.observeLocked()
		return nil, &container.ContainerNameConflictError{Name: opts.Name}
	}

	e.cState = "stopped"
	e.cKind = "managed"
	e.cHash = p.cfg.wantHash
	if rawHash, ok := opts.Labels[persistentContainerLabelSpecHash]; ok {
		e.realSpecHashes[rawHash] = p.cfg.wantHash
		e.reverseSpecHashes[p.cfg.wantHash] = rawHash
	}
	p.pc = "lock_start"
	e.observeLocked()
	return &container.CreateResult{ContainerID: e.createdContainerID}, nil
}

func (v *persistentTraceEngineView) Start(_ context.Context, id container.ContainerID) error {
	e := v.eng
	e.mu.Lock()
	defer e.mu.Unlock()

	p := &e.procs[v.proc]
	if e.cState == "absent" {
		p.pc = "done"
		p.outcome = "err_disappeared"
		e.lock = "none"
		e.observeLocked()
		return &container.ContainerNotFoundError{Name: container.ContainerName(id)}
	}
	e.cState = "running"
	p.pc = "lock_rel"
	e.observeLocked()
	return nil
}

func (v *persistentTraceEngineView) Exec(_ context.Context, id container.ContainerID, _ []string, _ container.RunOptions) (*container.RunResult, error) {
	e := v.eng
	e.mu.Lock()
	defer e.mu.Unlock()

	p := &e.procs[v.proc]
	if e.cState != "running" {
		p.pc = "done"
		p.outcome = "err_disappeared"
		e.observeLocked()
		return nil, &container.ContainerNotFoundError{Name: container.ContainerName(id)}
	}
	p.pc = "done"
	p.outcome = "ok"
	e.observeLocked()
	return &container.RunResult{ContainerID: id, ExitCode: 0}, nil
}

func (v *persistentTraceEngineView) decideReuseLocked(p *persistentTraceProcState) {
	e := v.eng
	switch e.cKind {
	case "managed":
		if e.cHash != p.cfg.wantHash {
			p.pc = "done"
			p.outcome = "err_drift"
			e.lock = "none"
			return
		}
		if e.cState == "stopped" {
			p.pc = "lock_start"
			return
		}
		p.pc = "lock_rel"
	case "external":
		if p.cfg.src != "cli" {
			p.pc = "done"
			p.outcome = "err_unmanaged"
			e.lock = "none"
			return
		}
		if e.cState == "stopped" {
			p.pc = "done"
			p.outcome = "err_stopped_ext"
			e.lock = "none"
			return
		}
		p.pc = "lock_rel"
	}
}

func newPersistentTraceExecContext(t *testing.T, sharedDir string, cfg persistentProcConfig) *ExecutionContext {
	t.Helper()
	img := container.ImageTag("debian:stable-slim")
	var ports []invowkfile.PortMappingSpec
	if cfg.wantHash == "h2" {
		ports = []invowkfile.PortMappingSpec{"8080:80"}
	}
	var persistent *invowkfile.RuntimePersistentConfig
	if cfg.src != "cli" || cfg.createIfMissing {
		persistent = &invowkfile.RuntimePersistentConfig{
			Name:            "trace-target",
			CreateIfMissing: cfg.createIfMissing,
		}
	}
	inv := &invowkfile.Invowkfile{
		FilePath: invowkfile.FilesystemPath(filepath.Join(sharedDir, "invowkfile.cue")),
	}
	cmd := &invowkfile.Command{
		Name: "persistent",
		Implementations: []invowkfile.Implementation{{
			Script: invowkfile.ImplementationScript{Content: "echo trace"},
			Runtimes: []invowkfile.RuntimeConfig{{
				Name:       invowkfile.RuntimeContainer,
				Image:      invowkfile.ContainerImage(img),
				Ports:      ports,
				Persistent: persistent,
			}},
			Platforms: invowkfile.AllPlatformConfigs(),
		}},
	}
	ctx := NewExecutionContext(t.Context(), cmd, inv)
	ctx.CommandFullName = "io.invowk.trace persistent"
	ctx.SelectedRuntime = invowkfile.RuntimeContainer
	ctx.SelectedImpl = &cmd.Implementations[0]
	if cfg.src == "cli" {
		ctx.ContainerNameOverride = "trace-target"
	}
	return ctx
}

func runPersistentTraceScenario(t *testing.T, name string) []tlatrace.Record {
	t.Helper()
	sharedDir := t.TempDir()
	idleP2 := persistentProcConfig{src: "config", createIfMissing: false, wantHash: "h1"}

	runSingle := func(cState, cKind, cHash string, p1 persistentProcConfig, setup func(*persistentTraceEngine)) []tlatrace.Record {
		// Pre-compute the real spec hash for h1/h2 using a silent mock engine so
		// the trace engine sees only the actual Execute() call sequence.
		silentRT := newPersistentTestRuntime(t, NewMockEngine())
		h1Ctx := newPersistentTraceExecContext(t, sharedDir, persistentProcConfig{src: p1.src, createIfMissing: true, wantHash: "h1"})
		h2Ctx := newPersistentTraceExecContext(t, sharedDir, persistentProcConfig{src: p1.src, createIfMissing: true, wantHash: "h2"})
		eng := newPersistentTraceEngine(cState, cKind, cHash, p1, idleP2)
		if prep1, _ := silentRT.prepareContainerExecution(h1Ctx, containerExecOptions{}); prep1 != nil {
			eng.registerSpecHash(prep1, "h1")
			prep1.cleanup()
		}
		if prep2, _ := silentRT.prepareContainerExecution(h2Ctx, containerExecOptions{}); prep2 != nil {
			eng.registerSpecHash(prep2, "h2")
			prep2.cleanup()
		}
		if setup != nil {
			setup(eng)
		}
		rt, err := NewContainerRuntimeWithEngine(&persistentTraceEngineView{eng: eng, proc: 0}, WithContainerProvisioner(nil, nil))
		if err != nil {
			t.Fatalf("NewContainerRuntimeWithEngine() error = %v", err)
		}
		ctx := newPersistentTraceExecContext(t, sharedDir, p1)
		_ = rt.Execute(ctx)
		return eng.rec.Trace()
	}

	switch name {
	case "missing_create_ok":
		return runSingle("absent", "none", "none", persistentProcConfig{src: "config", createIfMissing: true, wantHash: "h1"}, nil)
	case "missing_no_flag":
		return runSingle("absent", "none", "none", persistentProcConfig{src: "config", createIfMissing: false, wantHash: "h1"}, nil)
	case "managed_running_ok":
		return runSingle("running", "managed", "h1", persistentProcConfig{src: "config", createIfMissing: true, wantHash: "h1"}, nil)
	case "managed_stopped_start_ok":
		return runSingle("stopped", "managed", "h1", persistentProcConfig{src: "config", createIfMissing: true, wantHash: "h1"}, nil)
	case "managed_drift":
		return runSingle("running", "managed", "h1", persistentProcConfig{src: "config", createIfMissing: true, wantHash: "h2"}, nil)
	case "external_cli_running_ok":
		return runSingle("running", "external", "none", persistentProcConfig{src: "cli", createIfMissing: false, wantHash: "h1"}, nil)
	case "external_cli_stopped_err":
		return runSingle("stopped", "external", "none", persistentProcConfig{src: "cli", createIfMissing: false, wantHash: "h1"}, nil)
	case "external_config_rejected":
		return runSingle("running", "external", "none", persistentProcConfig{src: "config", createIfMissing: true, wantHash: "h1"}, nil)
	case "disappeared_after_prep":
		return runSingle("stopped", "managed", "h1", persistentProcConfig{src: "config", createIfMissing: true, wantHash: "h1"}, func(e *persistentTraceEngine) {
			e.disappearAfterPrep = true
		})
	case "conflict_managed_ok":
		return runSingle("absent", "none", "none", persistentProcConfig{src: "config", createIfMissing: true, wantHash: "h1"}, func(e *persistentTraceEngine) {
			e.conflictAppearKind = "managed"
			e.conflictAppearState = "running"
			e.conflictAppearHash = "h1"
		})
	case "conflict_managed_stopped_start_ok":
		return runSingle("absent", "none", "none", persistentProcConfig{src: "config", createIfMissing: true, wantHash: "h1"}, func(e *persistentTraceEngine) {
			e.conflictAppearKind = "managed"
			e.conflictAppearState = "stopped"
			e.conflictAppearHash = "h1"
		})
	case "conflict_managed_drift":
		return runSingle("absent", "none", "none", persistentProcConfig{src: "config", createIfMissing: true, wantHash: "h2"}, func(e *persistentTraceEngine) {
			e.conflictAppearKind = "managed"
			e.conflictAppearState = "running"
			e.conflictAppearHash = "h1"
		})
	case "conflict_external_rejected":
		return runSingle("absent", "none", "none", persistentProcConfig{src: "config", createIfMissing: true, wantHash: "h1"}, func(e *persistentTraceEngine) {
			e.conflictAppearKind = "external"
			e.conflictAppearState = "running"
			e.conflictAppearHash = "none"
		})
	case "concurrent_create_race":
		cfg := persistentProcConfig{src: "config", createIfMissing: true, wantHash: "h1"}
		eng := newPersistentTraceEngine("absent", "none", "none", cfg, cfg)
		gate := procgate.New()
		eng.p1CreateGate = gate
		rt1, err := NewContainerRuntimeWithEngine(&persistentTraceEngineView{eng: eng, proc: 0}, WithContainerProvisioner(nil, nil))
		if err != nil {
			t.Fatalf("NewContainerRuntimeWithEngine(p1) error = %v", err)
		}
		rt2, err := NewContainerRuntimeWithEngine(&persistentTraceEngineView{eng: eng, proc: 1}, WithContainerProvisioner(nil, nil))
		if err != nil {
			t.Fatalf("NewContainerRuntimeWithEngine(p2) error = %v", err)
		}
		ctx1 := newPersistentTraceExecContext(t, sharedDir, cfg)
		ctx2 := newPersistentTraceExecContext(t, sharedDir, cfg)
		done1 := procgate.Run(func() (*Result, error) { return rt1.Execute(ctx1), nil })
		procgate.AwaitParked(t, gate, done1)
		done2 := procgate.Run(func() (*Result, error) { return rt2.Execute(ctx2), nil })
		gate.Open()
		r1 := (<-done1).Val
		r2 := (<-done2).Val
		if r1.Error != nil || r2.Error != nil {
			t.Fatalf("concurrent race failed: p1=%v p2=%v", r1.Error, r2.Error)
		}
		return eng.rec.Trace()
	default:
		t.Fatalf("unknown persistent trace scenario %q", name)
		return nil
	}
}

func persistentTraceMutations(t *testing.T, recorded *tlatrace.Recorded) [][]tlatrace.Record {
	t.Helper()
	str, b := tlatrace.Str, tlatrace.Bool
	baseMissingNoFlag := recorded.Base(t, "missing_no_flag")
	baseDrift := recorded.Base(t, "managed_drift")
	baseExtCfg := recorded.Base(t, "external_config_rejected")
	baseExtStopped := recorded.Base(t, "external_cli_stopped_err")
	baseDisappeared := recorded.Base(t, "disappeared_after_prep")
	baseConflict := recorded.Base(t, "conflict_managed_ok")
	baseRace := recorded.Base(t, "concurrent_create_race")

	return [][]tlatrace.Record{
		// Mutate without create_if_missing: container gets created anyway.
		tlatrace.Extend(baseMissingNoFlag, tlatrace.Record{
			"cState": str("stopped"), "cKind": str("managed"), "cHash": str("h1"),
			"p1_pc": str("lock_start"), "p1_outcome": str("running"),
		}),
		// Managed spec drift accepted instead of failing err_drift.
		tlatrace.Edit(baseDrift, -1, tlatrace.Record{"p1_outcome": str("ok")}),
		// Config target overwrites/reuses unmanaged external container.
		tlatrace.Edit(baseExtCfg, -1, tlatrace.Record{"p1_outcome": str("ok")}),
		// Stopped external CLI container gets started by Invowk.
		tlatrace.Edit(baseExtStopped, -1, tlatrace.Record{
			"cState": str("running"), "p1_pc": str("lock_rel"), "p1_outcome": str("running"),
		}),
		// Disappeared container after prep gets created without prepared image.
		tlatrace.Edit(baseDisappeared, -1, tlatrace.Record{
			"cState": str("stopped"), "cKind": str("managed"), "cHash": str("h1"),
			"p1_pc": str("lock_start"), "p1_outcome": str("running"),
		}),
		// Conflict skips re-inspect and fails err_conflict on compatible managed container.
		tlatrace.Edit(baseConflict, 6, tlatrace.Record{
			"p1_pc": str("done"), "p1_outcome": str("err_conflict"), "lock": str("none"),
		}),
		// Two processes enter lock_inspect simultaneously without lock.
		tlatrace.Edit(baseRace, 4, tlatrace.Record{
			"p2_pc": str("lock_inspect"), "p1_create": b(true),
		}),
	}
}

// TestPersistentContainer_TraceHarness records real ContainerRuntime persistent
// execution traces against an in-process fake container.Engine seam for trace
// validation against PersistentContainerTrace.tla.
func TestPersistentContainer_TraceHarness(t *testing.T) {
	t.Parallel()
	tlatrace.Dir(t)

	scenarios := []string{
		"missing_create_ok",
		"missing_no_flag",
		"managed_running_ok",
		"managed_stopped_start_ok",
		"managed_drift",
		"external_cli_running_ok",
		"external_cli_stopped_err",
		"external_config_rejected",
		"disappeared_after_prep",
		"conflict_managed_ok",
		"conflict_managed_stopped_start_ok",
		"conflict_managed_drift",
		"conflict_external_rejected",
		"concurrent_create_race",
	}

	recorded := tlatrace.RecordEach(t, scenarios, runPersistentTraceScenario)
	if recorded == nil {
		return
	}
	tlatrace.WriteSuite(t, "PersistentContainer", tlatrace.Traces{
		Accepted: recorded.Accepted(),
		Rejected: persistentTraceMutations(t, recorded),
	})
}
