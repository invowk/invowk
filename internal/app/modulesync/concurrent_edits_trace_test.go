// SPDX-License-Identifier: MPL-2.0

package modulesync_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/invowk/invowk/internal/agentcmd"
	"github.com/invowk/invowk/internal/app/modulesync"
	"github.com/invowk/invowk/internal/modulelock"
	"github.com/invowk/invowk/internal/testutil/tlatrace"
	"github.com/invowk/invowk/pkg/invowkmod"
	"github.com/invowk/invowk/pkg/types"
)

const (
	traceURLA = modulesync.GitURL("https://github.com/user/alpha.git")
	traceURLB = modulesync.GitURL("https://github.com/user/beta.git")
	traceURLX = modulesync.GitURL("https://github.com/user/xtra.git")
	traceURLR = modulesync.GitURL("https://github.com/user/repo.git")
)

type (
	traceSpyLocker struct {
		mu       sync.Mutex
		inner    modulesync.EditLocker
		onLocked func(kind string)
		onUnlock func(kind string)
	}

	editTraceState struct {
		mu            sync.Mutex
		scen          string
		trackSrc      bool
		abortOnUnlock [2]bool
		workDir       string
		keyMap        map[modulesync.ModuleRefKey]string
		pRes          [2]string
		pHolds        [2]map[string]bool
		rec           tlatrace.Recorder
	}

	hookCompleter struct {
		response string
		before   func()
	}

	seededGitFetcher struct {
		inner    *modulesync.GitFetcher
		versions []modulesync.SemVer
	}

	traceModuleSetup struct {
		workDir  string
		invPath  string
		cacheDir string
		fetcherA *modulesync.TraceFetcher
		fetcherB *modulesync.TraceFetcher
		fetcherX *modulesync.TraceFetcher
	}
)

func (f *seededGitFetcher) ListVersions(context.Context, modulesync.GitURL) ([]modulesync.SemVer, error) {
	return f.versions, nil
}

func (f *seededGitFetcher) Fetch(ctx context.Context, gitURL modulesync.GitURL, version modulesync.SemVer) (types.FilesystemPath, modulesync.GitCommit, error) {
	return f.inner.Fetch(ctx, gitURL, version)
}

func (h hookCompleter) Complete(context.Context, string, string) (string, error) {
	if h.before != nil {
		h.before()
	}
	return h.response, nil
}

func (l *traceSpyLocker) Lock(ctx context.Context, path types.FilesystemPath, onBusy func()) (func() error, error) {
	kind := "proj"
	if strings.HasPrefix(filepath.Base(string(path)), "source-") {
		kind = "src"
	}
	unlock, err := l.inner.Lock(ctx, path, onBusy)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	lockedHook := l.onLocked
	unlockHook := l.onUnlock
	l.mu.Unlock()
	if lockedHook != nil {
		lockedHook(kind)
	}
	return func() error {
		if unlockHook != nil {
			unlockHook(kind)
		}
		return unlock()
	}, nil
}

func (l *traceSpyLocker) PhysicalDir(dir types.FilesystemPath) (types.FilesystemPath, error) {
	return l.inner.PhysicalDir(dir)
}

func newEditTraceState(scen, workDir string, keyMap map[modulesync.ModuleRefKey]string) *editTraceState {
	st := &editTraceState{
		scen:     scen,
		trackSrc: scen == "fetch_v1_v2" || scen == "sync_update_same_source",
		workDir:  workDir,
		keyMap:   keyMap,
		pRes:     [2]string{"running", "running"},
		pHolds:   [2]map[string]bool{{}, {}},
	}
	st.observe()
	return st
}

func (s *editTraceState) observe() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.observeLocked()
}

func (s *editTraceState) observeLocked() {
	modKeys := s.readModKeysLocked()
	lockKeys := s.readLockKeysLocked()
	str, b, set := tlatrace.Str, tlatrace.Bool, tlatrace.Set
	s.rec.Observe(tlatrace.Record{
		"scen":     str(s.scen),
		"modA":     set(modKeys...),
		"lockA":    set(lockKeys...),
		"p1_res":   str(s.pRes[0]),
		"p1_holds": set(holdSlice(s.pHolds[0])...),
		"p2_res":   str(s.pRes[1]),
		"p2_holds": set(holdSlice(s.pHolds[1])...),
		"torn":     b(false),
		"stale":    b(false),
	})
}

func holdSlice(m map[string]bool) []string {
	var out []string
	if m["proj"] {
		out = append(out, "proj")
	}
	if m["src"] {
		out = append(out, "src")
	}
	return out
}

func (s *editTraceState) mapKey(k modulesync.ModuleRefKey) string {
	if mapped, ok := s.keyMap[k]; ok {
		return mapped
	}
	return string(k)
}

func (s *editTraceState) readModKeysLocked() []string {
	parsed, err := invowkmod.ParseInvowkmod(types.FilesystemPath(filepath.Join(s.workDir, "invowkmod.cue")))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(parsed.Requires))
	for _, req := range parsed.Requires {
		out = append(out, s.mapKey(modulesync.ModuleRefKey(req.GitURL)))
	}
	return out
}

func (s *editTraceState) readLockKeysLocked() []string {
	lockFile, err := invowkmod.LoadLockFile(filepath.Join(s.workDir, modulesync.LockFileName))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(lockFile.Modules))
	for k := range lockFile.Modules {
		out = append(out, s.mapKey(k))
	}
	return out
}

func (s *editTraceState) spyLocks(procIdx int, cacheDir string) modulesync.EditLocks {
	locker := &traceSpyLocker{
		inner: modulelock.NewFileLocker(),
		onLocked: func(kind string) {
			if kind == "src" && !s.trackSrc {
				return
			}
			s.mu.Lock()
			s.pHolds[procIdx][kind] = true
			s.observeLocked()
			s.mu.Unlock()
		},
		onUnlock: func(kind string) {
			if kind == "src" && !s.trackSrc {
				return
			}
			s.mu.Lock()
			if kind == "proj" && !s.abortOnUnlock[procIdx] {
				s.observeLocked()
			}
			delete(s.pHolds[procIdx], kind)
			if !s.abortOnUnlock[procIdx] {
				s.observeLocked()
			}
			s.mu.Unlock()
		},
	}
	return modulesync.EditLocks{
		Locker:   locker,
		CacheDir: types.FilesystemPath(cacheDir),
	}
}

func editTraceRecord(
	scen string,
	modA, lockA []string,
	p1Res string, p1Holds []string,
	p2Res string, p2Holds []string,
	torn, stale bool,
) tlatrace.Record {
	str, b, set := tlatrace.Str, tlatrace.Bool, tlatrace.Set
	return tlatrace.Record{
		"scen":     str(scen),
		"modA":     set(modA...),
		"lockA":    set(lockA...),
		"p1_res":   str(p1Res),
		"p1_holds": set(p1Holds...),
		"p2_res":   str(p2Res),
		"p2_holds": set(p2Holds...),
		"torn":     b(torn),
		"stale":    b(stale),
	}
}

func writeTraceModuleTree(t *testing.T, dir, moduleID, version string) types.FilesystemPath {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "invowkmod.cue"), []byte("module: \""+moduleID+"\"\nversion: \""+version+"\"\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(invowkmod.cue) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "invowkfile.cue"), []byte("cmds: {}\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(invowkfile.cue) error = %v", err)
	}
	return types.FilesystemPath(dir)
}

func setupTraceModuleProject(t *testing.T, extraReq modulesync.GitURL) traceModuleSetup {
	t.Helper()
	root := t.TempDir()
	workDir := filepath.Join(root, "io.example.proj.invowkmod")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	cacheDir := filepath.Join(root, "cache")
	invPath := filepath.Join(workDir, "invowkmod.cue")

	reqBlock := "{\n\t\tgit_url: \"" + string(traceURLA) + "\"\n\t\tversion: \"^1.0.0\"\n\t}"
	modCUE := "module: \"io.example.proj\"\nversion: \"1.0.0\"\nrequires: [\n\t" + reqBlock + "\n]\n"
	if err := os.WriteFile(invPath, []byte(modCUE), 0o644); err != nil {
		t.Fatalf("WriteFile(invowkmod.cue) error = %v", err)
	}
	fileCUE := "cmds: [{\n\tname: \"hello\"\n\timplementations: [{\n\t\tscript: {content: \"echo hi\"}\n\t\truntimes: [{name: \"virtual-sh\"}]\n\t\tplatforms: [{name: \"linux\"}, {name: \"macos\"}, {name: \"windows\"}]\n\t}]\n}]\n"
	if err := os.WriteFile(filepath.Join(workDir, "invowkfile.cue"), []byte(fileCUE), 0o644); err != nil {
		t.Fatalf("WriteFile(invowkfile.cue) error = %v", err)
	}

	treesRoot := filepath.Join(root, "trees")
	fetcherA := &modulesync.TraceFetcher{
		Trees: map[modulesync.GitCommit]types.FilesystemPath{
			modulesync.TraceCommitC1: writeTraceModuleTree(t, filepath.Join(treesRoot, "alpha1"), "io.example.alpha", "1.0.0"),
			modulesync.TraceCommitC2: writeTraceModuleTree(t, filepath.Join(treesRoot, "alpha2"), "io.example.alpha", "1.1.0"),
		},
		Commit:   modulesync.TraceCommitC1,
		Versions: []modulesync.SemVer{"1.0.0"},
	}
	fetcherB := &modulesync.TraceFetcher{
		Trees: map[modulesync.GitCommit]types.FilesystemPath{
			modulesync.TraceCommitC1: writeTraceModuleTree(t, filepath.Join(treesRoot, "beta1"), "io.example.beta", "1.0.0"),
		},
		Commit:   modulesync.TraceCommitC1,
		Versions: []modulesync.SemVer{"1.0.0"},
	}
	fetcherX := &modulesync.TraceFetcher{
		Trees: map[modulesync.GitCommit]types.FilesystemPath{
			modulesync.TraceCommitC1: writeTraceModuleTree(t, filepath.Join(treesRoot, "xtra1"), "io.example.xtra", "1.0.0"),
		},
		Commit:   modulesync.TraceCommitC1,
		Versions: []modulesync.SemVer{"1.0.0"},
	}

	seedResolver, err := modulesync.NewResolverWithFetcher(types.FilesystemPath(workDir), types.FilesystemPath(cacheDir), fetcherA,
		modulesync.WithEditLocks(modulesync.EditLocks{Locker: modulelock.NewFileLocker(), CacheDir: types.FilesystemPath(cacheDir)}),
	)
	if err != nil {
		t.Fatalf("NewResolverWithFetcher(seed) error = %v", err)
	}
	if _, err := seedResolver.SyncModule(t.Context(), types.FilesystemPath(invPath)); err != nil {
		t.Fatalf("seed SyncModule() error = %v", err)
	}
	if extraReq != "" {
		reqBlock += ", {\n\t\tgit_url: \"" + string(extraReq) + "\"\n\t\tversion: \"^1.0.0\"\n\t}"
		modCUE = "module: \"io.example.proj\"\nversion: \"1.0.0\"\nrequires: [\n\t" + reqBlock + "\n]\n"
		if err := os.WriteFile(invPath, []byte(modCUE), 0o644); err != nil {
			t.Fatalf("WriteFile(invowkmod.cue extra) error = %v", err)
		}
	}
	return traceModuleSetup{
		workDir:  workDir,
		invPath:  invPath,
		cacheDir: cacheDir,
		fetcherA: fetcherA,
		fetcherB: fetcherB,
		fetcherX: fetcherX,
	}
}

func runConcurrentEditsTraceScenario(t *testing.T, name string) []tlatrace.Record {
	t.Helper()
	keyMap := map[modulesync.ModuleRefKey]string{
		modulesync.ModuleRefKey(traceURLA): "a",
		modulesync.ModuleRefKey(traceURLB): "b",
		modulesync.ModuleRefKey(traceURLX): "x",
		modulesync.ModuleRefKey(traceURLR): "r",
		modulesync.ModuleRefKey(string(traceURLR) + "#" + string(modulesync.ConcurrentTwoTagModulePath)): "r",
	}

	switch name {
	case "sync_add":
		fx := setupTraceModuleProject(t, "")
		st := newEditTraceState("sync_add", fx.workDir, keyMap)

		r1, err := modulesync.NewResolverWithFetcher(types.FilesystemPath(fx.workDir), types.FilesystemPath(fx.cacheDir), fx.fetcherA,
			modulesync.WithEditLocks(st.spyLocks(0, fx.cacheDir)))
		if err != nil {
			t.Fatalf("NewResolverWithFetcher(1) error = %v", err)
		}
		if _, syncErr := r1.SyncModule(t.Context(), types.FilesystemPath(fx.invPath)); syncErr != nil {
			t.Fatalf("SyncModule() error = %v", syncErr)
		}
		st.mu.Lock()
		st.pRes[0] = "ok"
		st.observeLocked()
		st.mu.Unlock()

		r2, err := modulesync.NewResolverWithFetcher(types.FilesystemPath(fx.workDir), types.FilesystemPath(fx.cacheDir), fx.fetcherB,
			modulesync.WithEditLocks(st.spyLocks(1, fx.cacheDir)))
		if err != nil {
			t.Fatalf("NewResolverWithFetcher(2) error = %v", err)
		}
		if res, err := r2.AddModuleDependency(t.Context(), types.FilesystemPath(fx.invPath), modulesync.ModuleRef{GitURL: traceURLB, Version: "^1.0.0"}); err != nil || res.Declaration().Err() != nil {
			t.Fatalf("AddModuleDependency(b) error = (%v, %v)", err, res.Declaration().Err())
		}
		st.mu.Lock()
		st.pRes[1] = "ok"
		st.observeLocked()
		st.mu.Unlock()
		return st.rec.Trace()

	case "update_add":
		fx := setupTraceModuleProject(t, "")
		fx.fetcherA.Commit = modulesync.TraceCommitC2
		fx.fetcherA.Versions = []modulesync.SemVer{"1.0.0", "1.1.0"}
		st := newEditTraceState("update_add", fx.workDir, keyMap)

		r1, err := modulesync.NewResolverWithFetcher(types.FilesystemPath(fx.workDir), types.FilesystemPath(fx.cacheDir), fx.fetcherA,
			modulesync.WithEditLocks(st.spyLocks(0, fx.cacheDir)))
		if err != nil {
			t.Fatalf("NewResolverWithFetcher(1) error = %v", err)
		}
		if _, updErr := r1.UpdateModule(t.Context(), ""); updErr != nil {
			t.Fatalf("UpdateModule() error = %v", updErr)
		}
		st.mu.Lock()
		st.pRes[0] = "ok"
		st.observeLocked()
		st.mu.Unlock()

		r2, err := modulesync.NewResolverWithFetcher(types.FilesystemPath(fx.workDir), types.FilesystemPath(fx.cacheDir), fx.fetcherB,
			modulesync.WithEditLocks(st.spyLocks(1, fx.cacheDir)))
		if err != nil {
			t.Fatalf("NewResolverWithFetcher(2) error = %v", err)
		}
		if res, err := r2.AddModuleDependency(t.Context(), types.FilesystemPath(fx.invPath), modulesync.ModuleRef{GitURL: traceURLB, Version: "^1.0.0"}); err != nil || res.Declaration().Err() != nil {
			t.Fatalf("AddModuleDependency(b) error = (%v, %v)", err, res.Declaration().Err())
		}
		st.mu.Lock()
		st.pRes[1] = "ok"
		st.observeLocked()
		st.mu.Unlock()
		return st.rec.Trace()

	case "add_add_same":
		fx := setupTraceModuleProject(t, "")
		st := newEditTraceState("add_add_same", fx.workDir, keyMap)

		r1, err := modulesync.NewResolverWithFetcher(types.FilesystemPath(fx.workDir), types.FilesystemPath(fx.cacheDir), fx.fetcherX,
			modulesync.WithEditLocks(st.spyLocks(0, fx.cacheDir)))
		if err != nil {
			t.Fatalf("NewResolverWithFetcher(1) error = %v", err)
		}
		if res, addErr := r1.AddModuleDependency(t.Context(), types.FilesystemPath(fx.invPath), modulesync.ModuleRef{GitURL: traceURLX, Version: "^1.0.0"}); addErr != nil || res.Declaration().Err() != nil {
			t.Fatalf("AddModuleDependency(1) error = (%v, %v)", addErr, res.Declaration().Err())
		}
		st.mu.Lock()
		st.pRes[0] = "ok"
		st.observeLocked()
		st.mu.Unlock()

		r2, err := modulesync.NewResolverWithFetcher(types.FilesystemPath(fx.workDir), types.FilesystemPath(fx.cacheDir), fx.fetcherX,
			modulesync.WithEditLocks(st.spyLocks(1, fx.cacheDir)))
		if err != nil {
			t.Fatalf("NewResolverWithFetcher(2) error = %v", err)
		}
		res2, err := r2.AddModuleDependency(t.Context(), types.FilesystemPath(fx.invPath), modulesync.ModuleRef{GitURL: traceURLX, Version: "^1.0.0"})
		if err != nil || res2.Declaration().Rollback() != modulesync.DeclarationRollbackComplete {
			t.Fatalf("AddModuleDependency(2) = (%v, %s), want rollback", err, res2.Declaration().Rollback())
		}
		st.mu.Lock()
		st.pRes[1] = "rolled_back"
		st.observeLocked()
		st.mu.Unlock()
		return st.rec.Trace()

	case "rollback_read":
		fx := setupTraceModuleProject(t, traceURLX)
		st := newEditTraceState("rollback_read", fx.workDir, keyMap)

		r1, err := modulesync.NewResolverWithFetcher(types.FilesystemPath(fx.workDir), types.FilesystemPath(fx.cacheDir), fx.fetcherX,
			modulesync.WithEditLocks(st.spyLocks(0, fx.cacheDir)))
		if err != nil {
			t.Fatalf("NewResolverWithFetcher(1) error = %v", err)
		}
		res, err := r1.AddModuleDependency(t.Context(), types.FilesystemPath(fx.invPath), modulesync.ModuleRef{GitURL: traceURLX, Version: "^1.0.0"})
		if err != nil || res.Declaration().Rollback() != modulesync.DeclarationRollbackComplete {
			t.Fatalf("AddModuleDependency() = (%v, %s), want rollback", err, res.Declaration().Rollback())
		}
		st.mu.Lock()
		st.pRes[0] = "rolled_back"
		st.observeLocked()
		st.mu.Unlock()

		if _, err := invowkmod.ParseInvowkmod(types.FilesystemPath(fx.invPath)); err != nil {
			t.Fatalf("ParseInvowkmod() error = %v", err)
		}
		st.mu.Lock()
		st.pRes[1] = "ok"
		st.observeLocked()
		st.mu.Unlock()
		return st.rec.Trace()

	case "fetch_v1_v2":
		repoDir, commits := modulesync.ConcurrentNewTwoTagModuleRepo(t)
		cacheDir := filepath.Join(t.TempDir(), "cache")
		modulesync.ConcurrentSeedSourceClone(t, repoDir, cacheDir, traceURLR)

		workDirA := filepath.Join(t.TempDir(), "projA")
		workDirB := filepath.Join(t.TempDir(), "projB")
		for _, dir := range []string{workDirA, workDirB} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatalf("MkdirAll(%s) error = %v", dir, err)
			}
			if err := os.WriteFile(filepath.Join(dir, "invowkmod.cue"), []byte("module: \"io.example.fetch\"\nversion: \"1.0.0\"\n"), 0o644); err != nil {
				t.Fatalf("WriteFile() error = %v", err)
			}
		}
		st := newEditTraceState("fetch_v1_v2", workDirA, keyMap)

		makeGitResolver := func(procIdx int, dir string) *modulesync.Resolver {
			fetcher := &seededGitFetcher{
				inner:    modulesync.NewGitFetcher(types.FilesystemPath(cacheDir)),
				versions: []modulesync.SemVer{"2.0.0", "1.0.0"},
			}
			r, err := modulesync.NewResolverWithFetcher(types.FilesystemPath(dir), types.FilesystemPath(cacheDir), fetcher,
				modulesync.WithEditLocks(st.spyLocks(procIdx, cacheDir)),
			)
			if err != nil {
				t.Fatalf("NewResolverWithFetcher() error = %v", err)
			}
			return r
		}

		sub := modulesync.ConcurrentTwoTagModulePath
		key := invowkmod.ModuleRefKey(string(traceURLR) + "#" + string(modulesync.ConcurrentTwoTagModulePath))
		r1 := makeGitResolver(0, workDirA)
		res1, err := r1.AddModuleDependency(t.Context(), types.FilesystemPath(filepath.Join(workDirA, "invowkmod.cue")),
			modulesync.ModuleRef{GitURL: traceURLR, Version: "1.0.0", Path: sub})
		if err != nil || res1.Declaration().Err() != nil {
			t.Fatalf("AddModuleDependency(v1) = (%v, %v)", err, res1.Declaration().Err())
		}
		lockA, lErr := invowkmod.LoadLockFile(filepath.Join(workDirA, modulesync.LockFileName))
		if lErr != nil || lockA.Modules[key].GitCommit != commits["1.0.0"] {
			t.Fatalf("unexpected v1 lock commit (%v): got %q, want %q", lErr, lockA.Modules[key].GitCommit, commits["1.0.0"])
		}
		st.mu.Lock()
		st.pRes[0] = "ok"
		st.observeLocked()
		st.mu.Unlock()

		r2 := makeGitResolver(1, workDirB)
		res2, err := r2.AddModuleDependency(t.Context(), types.FilesystemPath(filepath.Join(workDirB, "invowkmod.cue")),
			modulesync.ModuleRef{GitURL: traceURLR, Version: "2.0.0", Path: sub})
		if err != nil || res2.Declaration().Err() != nil {
			t.Fatalf("AddModuleDependency(v2) = (%v, %v)", err, res2.Declaration().Err())
		}
		lockB, lErr := invowkmod.LoadLockFile(filepath.Join(workDirB, modulesync.LockFileName))
		if lErr != nil || lockB.Modules[key].GitCommit != commits["2.0.0"] {
			t.Fatalf("unexpected v2 lock commit (%v): got %q, want %q", lErr, lockB.Modules[key].GitCommit, commits["2.0.0"])
		}
		st.mu.Lock()
		st.pRes[1] = "ok"
		st.observeLocked()
		st.mu.Unlock()
		return st.rec.Trace()

	case "agent_edit_ok":
		fx := setupTraceModuleProject(t, "")
		st := newEditTraceState("agent_edit", fx.workDir, keyMap)

		newMod := "module: \"io.example.proj\"\nversion: \"1.1.0\"\nrequires: [{\n\tgit_url: \"" + string(traceURLA) + "\"\n\tversion: \"^1.0.0\"\n}]\n"
		newFile, _ := os.ReadFile(filepath.Join(fx.workDir, "invowkfile.cue"))
		respBytes, _ := json.Marshal(map[string]string{
			"invowkmod_cue":  newMod,
			"invowkfile_cue": string(newFile),
			"summary":        "bump version",
		})
		if _, err := agentcmd.ChangeModule(t.Context(), agentcmd.ModuleChangeOptions{
			Target:      fx.workDir,
			Description: "bump version",
			Completer:   hookCompleter{response: string(respBytes)},
			EditLocks:   st.spyLocks(1, fx.cacheDir),
		}); err != nil {
			t.Fatalf("ChangeModule() error = %v", err)
		}
		st.mu.Lock()
		st.pRes[1] = "ok"
		st.observeLocked()
		st.mu.Unlock()

		r1, err := modulesync.NewResolverWithFetcher(types.FilesystemPath(fx.workDir), types.FilesystemPath(fx.cacheDir), fx.fetcherX,
			modulesync.WithEditLocks(st.spyLocks(0, fx.cacheDir)))
		if err != nil {
			t.Fatalf("NewResolverWithFetcher(1) error = %v", err)
		}
		if res, err := r1.AddModuleDependency(t.Context(), types.FilesystemPath(fx.invPath), modulesync.ModuleRef{GitURL: traceURLX, Version: "^1.0.0"}); err != nil || res.Declaration().Err() != nil {
			t.Fatalf("AddModuleDependency(x) error = (%v, %v)", err, res.Declaration().Err())
		}
		st.mu.Lock()
		st.pRes[0] = "ok"
		st.observeLocked()
		st.mu.Unlock()
		return st.rec.Trace()

	case "agent_edit_conflict":
		fx := setupTraceModuleProject(t, "")
		st := newEditTraceState("agent_edit", fx.workDir, keyMap)
		st.abortOnUnlock[1] = true

		newMod := "module: \"io.example.proj\"\nversion: \"1.1.0\"\nrequires: [{\n\tgit_url: \"" + string(traceURLA) + "\"\n\tversion: \"^1.0.0\"\n}]\n"
		newFile, _ := os.ReadFile(filepath.Join(fx.workDir, "invowkfile.cue"))
		respBytes, _ := json.Marshal(map[string]string{
			"invowkmod_cue":  newMod,
			"invowkfile_cue": string(newFile),
			"summary":        "stale bump",
		})

		_, changeErr := agentcmd.ChangeModule(t.Context(), agentcmd.ModuleChangeOptions{
			Target:      fx.workDir,
			Description: "stale bump",
			Completer: hookCompleter{
				response: string(respBytes),
				before: func() {
					r1, rErr := modulesync.NewResolverWithFetcher(types.FilesystemPath(fx.workDir), types.FilesystemPath(fx.cacheDir), fx.fetcherX,
						modulesync.WithEditLocks(st.spyLocks(0, fx.cacheDir)))
					if rErr != nil {
						t.Errorf("NewResolverWithFetcher(1) error = %v", rErr)
						return
					}
					if res, aErr := r1.AddModuleDependency(t.Context(), types.FilesystemPath(fx.invPath), modulesync.ModuleRef{GitURL: traceURLX, Version: "^1.0.0"}); aErr != nil || res.Declaration().Err() != nil {
						t.Errorf("AddModuleDependency(x) error = (%v, %v)", aErr, res.Declaration().Err())
						return
					}
					st.mu.Lock()
					st.pRes[0] = "ok"
					st.observeLocked()
					st.mu.Unlock()
				},
			},
			EditLocks: st.spyLocks(1, fx.cacheDir),
		})
		if changeErr == nil {
			t.Fatal("ChangeModule() expected stale-file error, got nil")
		}
		st.mu.Lock()
		st.pRes[1] = "err"
		st.observeLocked()
		st.mu.Unlock()
		return st.rec.Trace()

	default:
		t.Fatalf("unknown concurrent edits trace scenario %q", name)
		return nil
	}
}

func concurrentEditsTraceMutations(t *testing.T, recorded *tlatrace.Recorded) [][]tlatrace.Record {
	t.Helper()
	baseSync := recorded.Base(t, "sync_add")
	baseAddSame := recorded.Base(t, "add_add_same")
	baseRollback := recorded.Base(t, "rollback_read")
	baseAgentConflict := recorded.Base(t, "agent_edit_conflict")

	return [][]tlatrace.Record{
		// Pre-fix F8: sync overwrote concurrent add, dropping b from lockA.
		tlatrace.Edit(baseSync, -1, tlatrace.Record{"lockA": tlatrace.Set("a")}),
		// Pre-fix F8: duplicate add rollback erased earlier add x from modA/lockA.
		tlatrace.Edit(baseAddSame, -1, tlatrace.Record{"modA": tlatrace.Set("a"), "lockA": tlatrace.Set("a")}),
		// Pre-fix agent overwrite: agent wrote stale snapshot, dropping x after P1 succeeded.
		tlatrace.Edit(baseAgentConflict, -1, tlatrace.Record{"modA": tlatrace.Set("a"), "p2_res": tlatrace.Str("ok")}),
		// Pre-fix F10 / missing rollback: lockA retains orphaned x on rollback_read.
		tlatrace.Edit(baseRollback, -1, tlatrace.Record{"lockA": tlatrace.Set("a", "x")}),
		// Torn read observed during edit.
		tlatrace.Edit(baseSync, 1, tlatrace.Record{"torn": tlatrace.Bool(true)}),
		// Process returns ok while still holding project lock.
		tlatrace.Edit(baseSync, 2, tlatrace.Record{"p1_holds": tlatrace.Set("proj"), "p1_res": tlatrace.Str("ok")}),
		// Lock file modified without acquiring project lock.
		tlatrace.Extend(baseSync, editTraceRecord("sync_add", []string{"a", "b"}, []string{"a"}, "ok", nil, "ok", nil, false, false)),
	}
}

// TestConcurrentModuleEdits_TraceHarness records accepted and rejected traces from
// real modulesync.Resolver and agentcmd operations under EditLocks for
// ConcurrentModuleEditsTrace.tla.
func TestConcurrentModuleEdits_TraceHarness(t *testing.T) {
	t.Parallel()
	tlatrace.Dir(t)

	scenarios := []string{
		"sync_add",
		"update_add",
		"add_add_same",
		"rollback_read",
		"fetch_v1_v2",
		"agent_edit_ok",
		"agent_edit_conflict",
	}

	recorded := tlatrace.RecordEach(t, scenarios, runConcurrentEditsTraceScenario)
	if recorded == nil {
		return
	}
	tlatrace.WriteSuite(t, "ConcurrentModuleEdits", tlatrace.Traces{
		Accepted: recorded.Accepted(),
		Rejected: concurrentEditsTraceMutations(t, recorded),
	})
}
