// SPDX-License-Identifier: MPL-2.0

package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/invowk/invowk/internal/testutil/fstree"
	"github.com/invowk/invowk/pkg/invowkfile"
	"github.com/invowk/invowk/pkg/types"
)

// TestContainerMountContainment_Property checks ResolveContainerMountPlan
// against the independent 3-tier containment and workdir-mapping policy over
// randomly generated directory/symlink/junction trees and mount specs.
func TestContainerMountContainment_Property(t *testing.T) {
	t.Parallel()
	fstree.Require(t, fstree.CapSymlink)
	caps := fstree.Probe(t)

	rapid.Check(t, func(rt *rapid.T) {
		base, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			rt.Fatalf("eval temp dir: %v", err)
		}

		// Build a fresh directory hierarchy: root/ceiling/sub/mod, root/outside,
		// plus optional symlinks (and junctions on Windows).
		ceilingDir := filepath.Join(base, "ceiling")
		nestedDir := filepath.Join(ceilingDir, "nested")
		isModule := rapid.Bool().Draw(rt, "isModule")
		invowkDir := filepath.Join(nestedDir, "project")
		if isModule {
			invowkDir = filepath.Join(nestedDir, "io.example.prop.invowkmod")
		}
		subDir := filepath.Join(invowkDir, "sub")
		outsideDir := filepath.Join(base, "outside")
		for _, d := range []string{subDir, outsideDir} {
			if mkErr := os.MkdirAll(d, 0o755); mkErr != nil {
				rt.Fatalf("mkdir %s: %v", d, mkErr)
			}
		}
		if isModule {
			fstree.WriteModuleFiles(rt, invowkDir)
		} else if writeErr := os.WriteFile(filepath.Join(invowkDir, "invowkfile.cue"), []byte("cmds: {}\n"), 0o644); writeErr != nil {
			rt.Fatalf("write invowkfile.cue: %v", writeErr)
		}

		// Create an escaping link and an in-module link; use junctions on Windows
		// when supported.
		useJunction := caps.Junction && goruntime.GOOS == "windows" && rapid.Bool().Draw(rt, "useJunction")
		escapingLink := filepath.Join(invowkDir, "escape-link")
		inCeilingLink := filepath.Join(invowkDir, "ceiling-link")
		if useJunction {
			fstree.MustJunction(rt, outsideDir, escapingLink)
			fstree.MustJunction(rt, ceilingDir, inCeilingLink)
		} else {
			fstree.MustSymlink(rt, outsideDir, escapingLink)
			fstree.MustSymlink(rt, ceilingDir, inCeilingLink)
		}

		explicitTier := rapid.SampledFrom([]MountTrustTier{
			"", MountTrustTierContained, MountTrustTierLocalCwd, MountTrustTierInclude,
		}).Draw(rt, "explicitTier")
		hasCeiling := rapid.Bool().Draw(rt, "hasCeiling")
		var ceilingPath types.FilesystemPath
		if hasCeiling {
			ceilingPath = types.FilesystemPath(ceilingDir)
		}

		wsEnabled := rapid.Bool().Draw(rt, "wsEnabled")
		wsRootMode := rapid.SampledFrom([]invowkfile.WorkspaceMountRoot{
			invowkfile.WorkspaceMountRootInvowkfile, invowkfile.WorkspaceMountRootWorkdir,
		}).Draw(rt, "wsRootMode")

		// Candidate host/container workdir shapes.
		type wdChoice struct {
			source   string // "default", "impl", "cmd", "root", "cli"
			raw      string
			hostPath string // empty for default or container-only
			isCont   bool
		}
		wdChoices := []wdChoice{
			{source: "default"},
			{source: "impl", raw: ".", hostPath: invowkDir},
			{source: "cmd", raw: "./sub", hostPath: subDir},
			{source: "root", raw: relativeMountSource(invowkDir, ceilingDir), hostPath: ceilingDir},
			{source: "impl", raw: "./escape-link", hostPath: outsideDir},
			{source: "cmd", raw: "./ceiling-link", hostPath: ceilingDir},
			{source: "impl", raw: "/invowk-prop-container-only", isCont: true},
			{source: "cmd", raw: outsideDir, hostPath: outsideDir},
			{source: "cli", raw: outsideDir, hostPath: outsideDir},
			{source: "cli", raw: subDir, hostPath: subDir},
		}
		wd := rapid.SampledFrom(wdChoices).Draw(rt, "workdir")

		// Candidate volumes (0..2).
		type volChoice struct {
			kind     string
			spec     invowkfile.VolumeMountSpec
			hostPhys string
			target   string
		}
		volChoices := []volChoice{
			{kind: containerVolumeKindNamed, spec: "prop_cache:/cache:ro", target: "/cache"},
			{kind: containerVolumeKindRelative, spec: "./sub:/subvol:ro", hostPhys: subDir, target: "/subvol"},
			{kind: containerVolumeKindRelative, spec: invowkfile.VolumeMountSpec(relativeMountSource(invowkDir, ceilingDir) + ":/ceilvol"), hostPhys: ceilingDir, target: "/ceilvol"},
			{kind: containerVolumeKindRelative, spec: "./escape-link:/escvol", hostPhys: outsideDir, target: "/escvol"},
			{kind: containerVolumeKindRelative, spec: "./ceiling-link:/clinkvol", hostPhys: ceilingDir, target: "/clinkvol"},
			{kind: containerVolumeKindAbsolute, spec: invowkfile.VolumeMountSpec(filepath.ToSlash(outsideDir) + ":/absvol:ro"), hostPhys: outsideDir, target: "/absvol"},
		}
		volCount := rapid.IntRange(0, 2).Draw(rt, "volCount")
		selectedVols := make([]volChoice, 0, volCount)
		volSpecs := make([]invowkfile.VolumeMountSpec, 0, volCount)
		for i := range volCount {
			vc := rapid.SampledFrom(volChoices).Draw(rt, fmt.Sprintf("vol%d", i))
			selectedVols = append(selectedVols, vc)
			volSpecs = append(volSpecs, vc.spec)
		}

		rtCfg := invowkfile.RuntimeConfig{
			Name:    invowkfile.RuntimeContainer,
			Image:   "debian:stable-slim",
			Volumes: volSpecs,
			WorkspaceMount: &invowkfile.WorkspaceMountConfig{
				Enabled: &wsEnabled,
				Root:    wsRootMode,
			},
		}
		inv := &invowkfile.Invowkfile{
			FilePath: invowkfile.FilesystemPath(filepath.Join(invowkDir, "invowkfile.cue")),
		}
		if isModule {
			inv.ModulePath = invowkfile.FilesystemPath(invowkDir)
		}
		impl := invowkfile.Implementation{
			Script:    invowkfile.ImplementationScript{Content: "pwd"},
			Runtimes:  []invowkfile.RuntimeConfig{rtCfg},
			Platforms: invowkfile.AllPlatformConfigs(),
		}
		cmd := &invowkfile.Command{Name: "prop"}
		var cliWD invowkfile.WorkDir
		switch wd.source {
		case "impl":
			impl.WorkDir = invowkfile.WorkDir(wd.raw)
		case "cmd":
			cmd.WorkDir = invowkfile.WorkDir(wd.raw)
		case "root":
			inv.WorkDir = invowkfile.WorkDir(wd.raw)
		case "cli":
			cliWD = invowkfile.WorkDir(wd.raw)
		}
		cmd.Implementations = []invowkfile.Implementation{impl}

		execCtx := NewExecutionContext(t.Context(), cmd, inv)
		execCtx.SelectedRuntime = invowkfile.RuntimeContainer
		execCtx.SelectedImpl = &cmd.Implementations[0]
		execCtx.MountTrustTier = explicitTier
		execCtx.MountCeiling = ceilingPath
		execCtx.WorkDir = cliWD

		// Compute independent expected tier & true ceilings.
		wantTier := explicitTier
		if wantTier == "" {
			if isModule {
				wantTier = MountTrustTierContained
			} else {
				wantTier = MountTrustTierLocalCwd
			}
		}
		if gotTier := execCtx.effectiveMountTrustTier(); gotTier != wantTier {
			rt.Fatalf("effectiveMountTrustTier = %q, want %q", gotTier, wantTier)
		}

		trueCeilings := []string{invowkDir}
		if wantTier != MountTrustTierContained && hasCeiling {
			trueCeilings = append(trueCeilings, ceilingDir)
		}
		withinTrueCeilings := func(p string) bool {
			for _, root := range trueCeilings {
				if fstree.Within(root, p) {
					return true
				}
			}
			return false
		}

		// Independent policy oracle for acceptance.
		wantAccept := true
		var wsPhys string
		if wsEnabled {
			if wsRootMode == invowkfile.WorkspaceMountRootInvowkfile {
				wsPhys = invowkDir
			} else {
				switch {
				case wd.source != "cli" && wd.isCont:
					wantAccept = false
				case wd.source == "default":
					wsPhys = invowkDir
				case wd.hostPath == "":
					wantAccept = false
				default:
					wsPhys = wd.hostPath
					if wd.source != "cli" && !withinTrueCeilings(wsPhys) {
						wantAccept = false
					}
				}
			}
		}
		for _, vc := range selectedVols {
			switch vc.kind {
			case containerVolumeKindAbsolute:
				if isModule {
					wantAccept = false
				}
			case containerVolumeKindRelative:
				if !withinTrueCeilings(vc.hostPhys) {
					wantAccept = false
				}
			}
		}
		if wantAccept {
			wdPhys := wd.hostPath
			if wd.source == "default" {
				wdPhys = invowkDir
			}
			mapped := false
			if wsEnabled && wdPhys != "" && fstree.Within(wsPhys, wdPhys) {
				mapped = true
			}
			if !mapped && wdPhys != "" {
				for _, vc := range selectedVols {
					if vc.kind != containerVolumeKindNamed && fstree.Within(vc.hostPhys, wdPhys) {
						mapped = true
						break
					}
				}
			}
			if !mapped {
				if wd.source == "default" && !wsEnabled {
					mapped = true // omitted -w
				} else if wd.isCont && !osPathExists(wd.raw) {
					mapped = true
				}
			}
			if !mapped {
				wantAccept = false
			}
		}

		plan, planErr := ResolveContainerMountPlan(execCtx)
		if (planErr == nil) != wantAccept {
			rt.Fatalf("ResolveContainerMountPlan accepted=%v (err=%v), want %v (isMod=%v tier=%s ws=(%v,%s) wd=%+v vols=%+v)",
				planErr == nil, planErr, wantAccept, isModule, wantTier, wsEnabled, wsRootMode, wd, selectedVols)
		}
		if planErr != nil {
			if !errors.Is(planErr, ErrContainerMountPolicy) {
				rt.Fatalf("ResolveContainerMountPlan error = %v, want ErrContainerMountPolicy", planErr)
			}
			return
		}
		if err := plan.Validate(); err != nil {
			rt.Fatalf("plan.Validate() = %v", err)
		}
		if plan.WorkspaceEnabled && wd.source != "cli" && !withinTrueCeilings(string(plan.WorkspaceHostRoot)) {
			rt.Fatalf("accepted WorkspaceHostRoot %q outside true ceilings %v", plan.WorkspaceHostRoot, trueCeilings)
		}
		for _, rv := range plan.ResolvedVolumes {
			if rv.SourceKind == containerVolumeKindAbsolute && isModule {
				rt.Fatalf("module admitted absolute volume %+v", rv)
			}
			if rv.SourceKind == containerVolumeKindRelative && !withinTrueCeilings(string(rv.HostPath)) {
				rt.Fatalf("accepted relative volume %q outside true ceilings %v", rv.HostPath, trueCeilings)
			}
		}
		if wd.isCont && !wsEnabled && string(plan.WorkDir) != wd.raw {
			rt.Fatalf("container-only workdir = %q, want %q", plan.WorkDir, wd.raw)
		}
		if !slices.Contains([]string{"", containerWorkspaceRoot}, string(plan.WorkDir)) &&
			!strings.HasPrefix(string(plan.WorkDir), "/") {
			rt.Fatalf("invalid container workdir %q", plan.WorkDir)
		}
	})
}
