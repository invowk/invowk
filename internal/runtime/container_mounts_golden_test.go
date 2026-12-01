// SPDX-License-Identifier: MPL-2.0

package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/invowk/invowk/internal/container"
	"github.com/invowk/invowk/internal/testutil/alloygolden"
	"github.com/invowk/invowk/internal/testutil/fstree"
	"github.com/invowk/invowk/internal/testutil/mpctree"
	"github.com/invowk/invowk/pkg/invowkfile"
	"github.com/invowk/invowk/pkg/types"
)

const containerMountGoldenFile = "testdata/formal/container_mount_containment_golden.json.gz"

type containerMountCase struct {
	spec              fstree.Spec
	invowkDirAtom     string
	ceilingAtom       string
	wdNodeAtom        string
	volHostAtom       string
	isModule          bool
	explicitTier      MountTrustTier
	wsEnabled         bool
	wsRootMode        invowkfile.WorkspaceMountRoot
	wdSource          string // "WdDefault", "WdConfig", "WdCLIOverride"
	wdSyntax          string // "WdSyntaxDefault", "WdSyntaxHostNode", "WdSyntaxContainerOnly"
	volKind           string // "named", "relative", "absolute"
	dTier             MountTrustTier
	dCeilingDefined   bool
	dWorkspaceAccepts bool
	dVolumesAccepts   bool
	dPlanAccepts      bool
	dWorkdirOutcome   string
}

func (c containerMountCase) structuralKey() string {
	return fmt.Sprintf("mod=%v:%s:%v", c.isModule, c.invowkDirAtom, c.spec)
}

func trustTierFromAtom(atom string) MountTrustTier {
	switch atom {
	case "TierContained$0":
		return MountTrustTierContained
	case "TierLocalCwd$0":
		return MountTrustTierLocalCwd
	case "TierInclude$0":
		return MountTrustTierInclude
	default:
		return ""
	}
}

func sanitizeTreeAtom(atom string) string {
	if atom == "" {
		return ""
	}
	return strings.ReplaceAll(atom, "$", "_")
}

func containerMountCaseFromAlloy(inst alloygolden.Instance) containerMountCase {
	rootAtom := inst.Atoms("Root")[0]
	ctxAtom := inst.Atoms("Ctx")[0]
	volAtom := inst.Atoms("Vol")[0]
	decAtom := inst.Atoms("Decisions")[0]

	isModule := inst.Target("isModule", ctxAtom) == "True$0"
	invowkDirAtom := inst.Target("invowkDir", ctxAtom)

	nodes := make([]fstree.Node, 0, 6)
	for _, d := range inst.Atoms("Dir") {
		if d == rootAtom {
			continue
		}
		n := fstree.Node{
			Atom:   sanitizeTreeAtom(d),
			Parent: sanitizeTreeAtom(inst.Target("parent", d)),
			Kind:   fstree.KindDir,
			Name:   "d" + alloygolden.ID(d),
		}
		if d == invowkDirAtom && isModule {
			n.ModuleRoot = true
			n.Name = "mod" + alloygolden.ID(d) + ".invowkmod"
		}
		nodes = append(nodes, n)
	}
	for _, l := range inst.Atoms("Link") {
		kind := fstree.KindSymlink
		if inst.In("JunKind", inst.Target("kind", l)) {
			kind = fstree.KindJunction
		}
		tgt := inst.Target("tgt", l)
		nodes = append(nodes, fstree.Node{
			Atom:     sanitizeTreeAtom(l),
			Parent:   sanitizeTreeAtom(inst.Target("parent", l)),
			Kind:     kind,
			Name:     "l" + alloygolden.ID(l),
			Target:   sanitizeTreeAtom(tgt),
			Dangling: tgt == "",
		})
	}

	wsRootMode := invowkfile.WorkspaceMountRootInvowkfile
	if inst.Target("wsRootMode", ctxAtom) == "WsModeWorkdir$0" {
		wsRootMode = invowkfile.WorkspaceMountRootWorkdir
	}

	volKind := containerVolumeKindNamed
	switch inst.Target("kind", volAtom) {
	case "VolRelative$0":
		volKind = containerVolumeKindRelative
	case "VolAbsolute$0":
		volKind = containerVolumeKindAbsolute
	}

	return containerMountCase{
		spec:              fstree.Spec{RootAtom: sanitizeTreeAtom(rootAtom), Nodes: nodes},
		invowkDirAtom:     sanitizeTreeAtom(invowkDirAtom),
		ceilingAtom:       sanitizeTreeAtom(inst.Target("ceilingNode", ctxAtom)),
		wdNodeAtom:        sanitizeTreeAtom(inst.Target("wdNode", ctxAtom)),
		volHostAtom:       sanitizeTreeAtom(inst.Target("hostNode", volAtom)),
		isModule:          isModule,
		explicitTier:      trustTierFromAtom(inst.Target("explicitTier", ctxAtom)),
		wsEnabled:         inst.Target("wsEnabled", ctxAtom) == "True$0",
		wsRootMode:        wsRootMode,
		wdSource:          mpctree.Which(inst, inst.Target("wdSource", ctxAtom), "WdDefault", "WdConfig", "WdCLIOverride"),
		wdSyntax:          mpctree.Which(inst, inst.Target("wdSyntax", ctxAtom), "WdSyntaxDefault", "WdSyntaxHostNode", "WdSyntaxContainerOnly"),
		volKind:           volKind,
		dTier:             trustTierFromAtom(inst.Target("dTier", decAtom)),
		dCeilingDefined:   inst.Target("dCeilingDefined", decAtom) == "True$0",
		dWorkspaceAccepts: inst.Target("dWorkspaceAccepted", decAtom) == "True$0",
		dVolumesAccepts:   inst.Target("dVolumesAccepted", decAtom) == "True$0",
		dPlanAccepts:      inst.Target("dPlanAccepted", decAtom) == "True$0",
		dWorkdirOutcome:   mpctree.Which(inst, inst.Target("dWorkdirOutcome", decAtom), "WdOmitted", "WdMappedWorkspace", "WdMappedVolume", "WdContainerOnly", "WdForwardedUnmounted", "WdRejected"),
	}
}

func relativeMountSource(baseDir, targetPath string) string {
	rel, err := filepath.Rel(baseDir, targetPath)
	if err != nil {
		return targetPath
	}
	slashed := filepath.ToSlash(rel)
	if slashed != "." && slashed != ".." && !strings.HasPrefix(slashed, "./") && !strings.HasPrefix(slashed, "../") {
		return "./" + slashed
	}
	return slashed
}

func buildMountExecutionContext(t *testing.T, c containerMountCase, b *fstree.Built) (*ExecutionContext, invowkfile.RuntimeConfig, string) {
	t.Helper()

	invowkDir := b.Path[c.invowkDirAtom]
	if !c.isModule {
		invFile := filepath.Join(invowkDir, "invowkfile.cue")
		if _, err := os.Stat(invFile); errors.Is(err, os.ErrNotExist) {
			if writeErr := os.WriteFile(invFile, []byte("cmds: {}\n"), 0o644); writeErr != nil {
				t.Fatalf("write invowkfile.cue: %v", writeErr)
			}
		}
	}

	var volSpec invowkfile.VolumeMountSpec
	switch c.volKind {
	case containerVolumeKindNamed:
		volSpec = "cache_vol:/cache:ro"
	case containerVolumeKindRelative:
		volSpec = invowkfile.VolumeMountSpec(relativeMountSource(invowkDir, b.Path[c.volHostAtom]) + ":/vol:ro")
	case containerVolumeKindAbsolute:
		volSpec = invowkfile.VolumeMountSpec(filepath.ToSlash(b.Path[c.volHostAtom]) + ":/vol:ro")
	}

	wsEnabled := c.wsEnabled
	rtCfg := invowkfile.RuntimeConfig{
		Name:    invowkfile.RuntimeContainer,
		Image:   "debian:stable-slim",
		Volumes: []invowkfile.VolumeMountSpec{volSpec},
		WorkspaceMount: &invowkfile.WorkspaceMountConfig{
			Enabled: &wsEnabled,
			Root:    c.wsRootMode,
		},
	}

	var cmdWD, cliWD invowkfile.WorkDir
	switch c.wdSyntax {
	case "WdSyntaxHostNode":
		wdVal := invowkfile.WorkDir(relativeMountSource(invowkDir, b.Path[c.wdNodeAtom]))
		if c.wdSource == "WdCLIOverride" {
			cliWD = wdVal
		} else {
			cmdWD = wdVal
		}
	case "WdSyntaxContainerOnly":
		cmdWD = "/invowk-nonexistent-container-wd"
	}

	inv := &invowkfile.Invowkfile{
		FilePath: invowkfile.FilesystemPath(filepath.Join(invowkDir, "invowkfile.cue")),
	}
	if c.isModule {
		inv.ModulePath = invowkfile.FilesystemPath(invowkDir)
	}
	cmd := &invowkfile.Command{
		Name:    "test",
		WorkDir: cmdWD,
		Implementations: []invowkfile.Implementation{{
			Script:    invowkfile.ImplementationScript{Content: "pwd"},
			Runtimes:  []invowkfile.RuntimeConfig{rtCfg},
			Platforms: invowkfile.AllPlatformConfigs(),
		}},
	}
	execCtx := NewExecutionContext(t.Context(), cmd, inv)
	execCtx.SelectedRuntime = invowkfile.RuntimeContainer
	execCtx.SelectedImpl = &cmd.Implementations[0]
	execCtx.MountTrustTier = c.explicitTier
	if c.ceilingAtom != "" {
		execCtx.MountCeiling = types.FilesystemPath(b.Path[c.ceilingAtom])
	}
	execCtx.WorkDir = cliWD
	return execCtx, rtCfg, invowkDir
}

func classifyRealWorkdirOutcome(planWD string, err error, wsEnabled bool) string {
	if err != nil {
		return "WdRejected"
	}
	if planWD == "" {
		if !wsEnabled {
			return "WdOmitted"
		}
		return "WdRejected"
	}
	if planWD == containerWorkspaceRoot || strings.HasPrefix(planWD, containerWorkspacePrefix) {
		return "WdMappedWorkspace"
	}
	if planWD == "/vol" || strings.HasPrefix(planWD, "/vol/") {
		return "WdMappedVolume"
	}
	if strings.HasPrefix(planWD, "/") {
		return "WdContainerOnly"
	}
	return "WdForwardedUnmounted"
}

// TestContainerMountContainment_GoldenVectors replays every instance of
// formal/alloy/ContainerMountContainment.als against a materialised fstree
// and the real ResolveContainerMountPlan stack.
func TestContainerMountContainment_GoldenVectors(t *testing.T) {
	t.Parallel()
	fstree.Require(t, fstree.CapSymlink)

	instances := alloygolden.Load(t, containerMountGoldenFile, "ContainerMountContainment")
	cache := fstree.NewCache(t)
	report := mpctree.NewReporter(t)

	for _, tier := range []MountTrustTier{"", MountTrustTierContained, MountTrustTierLocalCwd, MountTrustTierInclude} {
		if err := tier.Validate(); err != nil {
			report.Errorf("MountTrustTier(%q).Validate() = %v", tier, err)
		}
	}
	verifyMountValidationEdges(t)

	seenOutcomes := make(map[string]bool)
	for i, inst := range instances {
		c := containerMountCaseFromAlloy(inst)
		b := cache.Get(t, c.structuralKey(), c.spec)
		if b == nil {
			continue
		}

		execCtx, rtCfg, invowkDir := buildMountExecutionContext(t, c, b)

		if gotTier := execCtx.effectiveMountTrustTier(); gotTier != c.dTier {
			report.Errorf("instance %d: effectiveMountTrustTier = %q, model dTier = %q", i, gotTier, c.dTier)
		}

		ceilings, ceilErr := resolveMountCeilings(execCtx, invowkDir)
		if (ceilErr == nil) != c.dCeilingDefined {
			report.Errorf("instance %d: resolveMountCeilings err=%v, model dCeilingDefined=%v", i, ceilErr, c.dCeilingDefined)
		}
		if ceilErr != nil {
			continue
		}

		effectiveWD := execCtx.Invowkfile.ResolveEffectiveWorkDir(execCtx.Command, execCtx.SelectedImpl, execCtx.WorkDir)
		rawWD := rawEffectiveWorkDir(execCtx, effectiveWD.Source)
		_, physWSRoot, wsErr := resolveWorkspaceMountHostRoot(execCtx, invowkDir, ceilings, c.wsRootMode, effectiveWD, rawWD)
		if !c.wsEnabled {
			wsErr = nil
			physWSRoot = ""
		}
		if (wsErr == nil) != c.dWorkspaceAccepts {
			report.Errorf("instance %d: resolveWorkspaceMountHostRoot err=%v, model dWorkspaceAccepted=%v", i, wsErr, c.dWorkspaceAccepts)
		}

		parsedVol, parseErr := parseVolumeMountSpec(string(rtCfg.Volumes[0]))
		if parseErr != nil {
			report.Errorf("instance %d: parseVolumeMountSpec(%q) = %v", i, rtCfg.Volumes[0], parseErr)
		} else if parsedVol.sourceKind != c.volKind {
			report.Errorf("instance %d: classifyVolumeSource(%q) = %q, model %q", i, parsedVol.source, parsedVol.sourceKind, c.volKind)
		}

		resolvedVols, volErr := resolveContainerVolumes(execCtx, rtCfg.Volumes, invowkDir, ceilings)
		if (volErr == nil) != c.dVolumesAccepts {
			report.Errorf("instance %d: resolveContainerVolumes err=%v, model dVolumesAccepted=%v (vol=%q isMod=%v)",
				i, volErr, c.dVolumesAccepts, rtCfg.Volumes[0], c.isModule)
		}
		if c.isModule && c.volKind == containerVolumeKindAbsolute && !errors.Is(volErr, ErrContainerModuleAbsoluteVolume) {
			report.Errorf("instance %d: module absolute volume err=%v, want ErrContainerModuleAbsoluteVolume", i, volErr)
		}

		if wsErr == nil && volErr == nil {
			wdTarget, wdErr := resolveContainerWorkDirTarget(invowkDir, c.wsEnabled, physWSRoot, resolvedVols, effectiveWD, rawWD)
			gotOutcome := classifyRealWorkdirOutcome(wdTarget, wdErr, c.wsEnabled)
			seenOutcomes[gotOutcome] = true
			if gotOutcome != c.dWorkdirOutcome {
				report.Errorf("instance %d: workdir outcome=%s (target=%q err=%v), model dWorkdirOutcome=%s",
					i, gotOutcome, wdTarget, wdErr, c.dWorkdirOutcome)
			}
		}

		plan, planErr := ResolveContainerMountPlan(execCtx)
		if (planErr == nil) != c.dPlanAccepts {
			report.Errorf("instance %d: ResolveContainerMountPlan err=%v, model dPlanAccepted=%v", i, planErr, c.dPlanAccepts)
		}
		if planErr == nil {
			if err := plan.Validate(); err != nil {
				report.Errorf("instance %d: plan.Validate() = %v", i, err)
			}
			for _, rv := range plan.ResolvedVolumes {
				if err := rv.Validate(); err != nil {
					report.Errorf("instance %d: rv.Validate() = %v", i, err)
				}
			}
			if err := verifyContainerMountPolicyOracle(execCtx, invowkDir, b, c, plan); err != nil {
				report.Errorf("instance %d: policy violation: %v", i, err)
			}
		}
	}

	if !testing.Short() {
		for _, want := range []string{"WdOmitted", "WdMappedWorkspace", "WdMappedVolume", "WdContainerOnly", "WdRejected"} {
			if !seenOutcomes[want] {
				report.Errorf("golden replay never observed workdir outcome %s", want)
			}
		}
	}
	cache.LogSkips(t)
	report.Finish("ContainerMountContainment", len(instances))
}

func verifyContainerMountPolicyOracle(
	execCtx *ExecutionContext,
	invowkDir string,
	b *fstree.Built,
	c containerMountCase,
	plan ContainerMountPlan,
) error {
	// Independent true ceilings: physical invowkDir plus optional physical ceiling
	// only when effective tier is not TierContained.
	physInvowkDir, err := filepath.EvalSymlinks(invowkDir)
	if err != nil {
		return fmt.Errorf("eval invowkDir: %w", err)
	}
	trueCeilings := []string{physInvowkDir}
	if execCtx.effectiveMountTrustTier() != MountTrustTierContained && c.ceilingAtom != "" {
		physCeil, ceilErr := filepath.EvalSymlinks(b.Path[c.ceilingAtom])
		if ceilErr != nil {
			return fmt.Errorf("eval ceiling: %w", ceilErr)
		}
		if !slices.Contains(trueCeilings, physCeil) {
			trueCeilings = append(trueCeilings, physCeil)
		}
	}

	withinTrueCeilings := func(hostPath string) bool {
		phys, evalErr := filepath.EvalSymlinks(hostPath)
		if evalErr != nil {
			return false
		}
		for _, root := range trueCeilings {
			if fstree.Within(root, phys) {
				return true
			}
		}
		return false
	}

	if plan.WorkspaceEnabled && c.wdSource != "WdCLIOverride" && !withinTrueCeilings(string(plan.WorkspaceHostRoot)) {
		return fmt.Errorf("workspace host root %q escapes true ceilings %v", plan.WorkspaceHostRoot, trueCeilings)
	}
	for _, rv := range plan.ResolvedVolumes {
		if rv.SourceKind == containerVolumeKindAbsolute && c.isModule {
			return fmt.Errorf("module admitted absolute volume %+v", rv)
		}
		if rv.SourceKind == containerVolumeKindRelative && !withinTrueCeilings(string(rv.HostPath)) {
			return fmt.Errorf("relative volume %q escapes true ceilings %v", rv.HostPath, trueCeilings)
		}
	}
	if plan.WorkDir != "" && !isExplicitContainerOnlyRawWorkDir(string(plan.WorkDir)) {
		return fmt.Errorf("non-container workdir %q forwarded", plan.WorkDir)
	}
	if plan.WorkDir != "" && c.wdSyntax == "WdSyntaxContainerOnly" && osPathExists(string(plan.WorkDir)) {
		return fmt.Errorf("existing host path %q forwarded as container-only workdir", plan.WorkDir)
	}
	_ = pathWithinAny // referenced directly by reach targets via resolveMountCeilings/resolveWorkspaceMountHostRoot
	return nil
}

func verifyMountValidationEdges(t *testing.T) {
	t.Helper()

	if err := MountTrustTier("bogus").Validate(); !errors.Is(err, ErrInvalidMountTrustTier) {
		t.Fatalf("MountTrustTier(bogus).Validate() = %v, want ErrInvalidMountTrustTier", err)
	}
	if _, err := ResolveContainerMountPlan(nil); err == nil {
		t.Fatal("ResolveContainerMountPlan(nil) expected error")
	}
	if _, err := ResolveContainerMountPlan(&ExecutionContext{}); err == nil {
		t.Fatal("ResolveContainerMountPlan(empty) expected error")
	}
	if got := (&ExecutionContext{}).effectiveMountTrustTier(); got != MountTrustTierLocalCwd {
		t.Fatalf("emptyCtx.effectiveMountTrustTier() = %q", got)
	}
	if got := classifyVolumeSource(`C:\work`); got != containerVolumeKindAbsolute {
		t.Fatalf("classifyVolumeSource(C:\\work) = %q, want absolute", got)
	}
	if isExplicitContainerOnlyRawWorkDir(`\\server\share`) || isExplicitContainerOnlyRawWorkDir(`C:\work`) || !isExplicitContainerOnlyRawWorkDir(`/app`) {
		t.Fatal("expected POSIX path container-only and UNC/drive paths host-only")
	}
	if isExplicitContainerOnlyRawWorkDir("") || isExplicitContainerOnlyRawWorkDir("./rel") {
		t.Fatal("expected empty and relative workdir not to be explicit absolute")
	}

	root := t.TempDir()
	inv := &invowkfile.Invowkfile{
		FilePath: invowkfile.FilesystemPath(filepath.Join(root, "invowkfile.cue")),
		WorkDir:  "./from-root",
		Commands: []invowkfile.Command{{
			Name:    "c",
			WorkDir: "./from-cmd",
			Implementations: []invowkfile.Implementation{{
				WorkDir:  "./from-impl",
				Runtimes: []invowkfile.RuntimeConfig{{Name: invowkfile.RuntimeContainer, Image: "debian:stable-slim"}},
			}},
		}},
	}
	rtCfg := invowkfile.RuntimeConfig{
		Name:           invowkfile.RuntimeContainer,
		Image:          "debian:stable-slim",
		WorkspaceMount: &invowkfile.WorkspaceMountConfig{Readonly: true},
	}
	ctx := NewExecutionContext(t.Context(), &inv.Commands[0], inv)
	ctx.SelectedRuntime = invowkfile.RuntimeContainer
	ctx.SelectedImpl = &inv.Commands[0].Implementations[0]
	if raw := rawEffectiveWorkDir(ctx, invowkfile.WorkDirSourceRoot); raw != "./from-root" {
		t.Fatalf("rawEffectiveWorkDir(Root) = %q", raw)
	}
	if raw := rawEffectiveWorkDir(ctx, invowkfile.WorkDirSourceCommand); raw != "./from-cmd" {
		t.Fatalf("rawEffectiveWorkDir(Command) = %q", raw)
	}
	if raw := rawEffectiveWorkDir(ctx, invowkfile.WorkDirSourceImplementation); raw != "./from-impl" {
		t.Fatalf("rawEffectiveWorkDir(Impl) = %q", raw)
	}
	ctx.WorkDir = "./from-cli"
	if raw := rawEffectiveWorkDir(ctx, invowkfile.WorkDirSourceCLIOverride); raw != "./from-cli" {
		t.Fatalf("rawEffectiveWorkDir(CLI) = %q", raw)
	}
	ctx.WorkDir = ""
	plan, err := resolveContainerMountPlanForDir(ctx, &rtCfg, root)
	if err != nil {
		t.Fatalf("resolveContainerMountPlanForDir readonly = %v", err)
	}
	if !plan.WorkspaceReadonly || plan.WorkspaceTarget != containerWorkspaceRoot {
		t.Fatalf("readonly/target plan = %+v", plan)
	}
	if err := plan.Validate(); err != nil {
		t.Fatalf("plan.Validate() = %v", err)
	}

	// Negative Validate() checks on ResolvedContainerVolume and ContainerMountPlan.
	badVols := []ResolvedContainerVolume{
		{RawSpec: "", ResolvedSpec: "a:/b", ContainerTarget: "/b"},
		{RawSpec: "a:/b", ResolvedSpec: "", ContainerTarget: "/b"},
		{RawSpec: "a:/b", ResolvedSpec: "a:/b", HostPath: types.FilesystemPath("   "), ContainerTarget: "/b"},
		{RawSpec: "a:/b", ResolvedSpec: "a:/b", ContainerTarget: ""},
	}
	for i, bv := range badVols {
		if bv.Validate() == nil {
			t.Fatalf("badVols[%d] unexpectedly validated", i)
		}
	}
	badPlans := []ContainerMountPlan{
		{WorkspaceHostRoot: types.FilesystemPath("   ")},
		{WorkspaceTarget: container.MountTargetPath("   ")},
		{WorkspaceSELinuxLabel: invowkfile.WorkspaceMountSELinuxLabel("bad")},
		{WorkspaceVolumeSpec: container.VolumeMountSpec("invalid")},
		{ResolvedVolumes: []ResolvedContainerVolume{badVols[0]}},
		{WorkDir: container.MountTargetPath("   ")},
	}
	for i, bp := range badPlans {
		if bp.Validate() == nil {
			t.Fatalf("badPlans[%d] unexpectedly validated", i)
		}
	}
}
