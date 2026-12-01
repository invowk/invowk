// SPDX-License-Identifier: MPL-2.0

package discovery

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/invowk/invowk/internal/config"
	"github.com/invowk/invowk/internal/testutil/fstree"
	"github.com/invowk/invowk/pkg/invowkfile"
	"github.com/invowk/invowk/pkg/invowkmod"
	"github.com/invowk/invowk/pkg/types"
)

// TestDiscoveryPrecedence_Property verifies 6-level discovery precedence,
// physical deduplication (os.SameFile via symlinks), mergeDuplicateModule
// global/namespace/trust-tier invariants, CheckModuleCollisions, and
// DiscoveredCommandSet.Analyze over randomized multi-tier setups.
func TestDiscoveryPrecedence_Property(t *testing.T) {
	t.Parallel()
	fstree.Require(t, fstree.CapSymlink)

	baseRoot, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("eval temp dir: %v", err)
	}
	iter := 0

	rapid.Check(t, func(rt *rapid.T) {
		iter++
		root := filepath.Join(baseRoot, fmt.Sprintf("r%d", iter))
		defer func() { _ = os.RemoveAll(root) }()

		// Create 2 physical module directories in neutral locations, one optionally
		// inside commandsDir and optionally reached via a symlink in includes/provisioned.
		baseDir := filepath.Join(root, "base")
		cmdsDir := filepath.Join(root, "cmds")
		storeDir := filepath.Join(root, "store")
		linkDir := filepath.Join(root, "links")
		for _, d := range []string{baseDir, cmdsDir, storeDir, linkDir} {
			if mkErr := os.MkdirAll(d, 0o755); mkErr != nil {
				rt.Fatalf("mkdir %s: %v", d, mkErr)
			}
		}

		hasRootFile := rapid.Bool().Draw(rt, "hasRootFile")
		var rootCmds []string
		if hasRootFile {
			if rapid.Bool().Draw(rt, "rootHasBuild") {
				rootCmds = append(rootCmds, "build")
			}
			if rapid.Bool().Draw(rt, "rootHasDeploy") {
				rootCmds = append(rootCmds, "deploy")
			}
			writeDiscInvowkfile(t, filepath.Join(baseDir, "invowkfile.cue"), "own_root", rootCmds)
		}

		type modSpec struct {
			physPath    string
			modID       string
			shortSrc    string
			cmds        []string
			libraryOnly bool
			vendored    []discPrecedenceVendored
			firstTier   int // 2=cwd, 3=include, 4=prov, 5=provGlobal, 6=userGlobal
			dupGlobal   bool
			firstNS     string
			dupNS       string
			useSymlink  bool
		}

		modIDs := []string{"io.example.alpha", "io.example.beta"}
		aliases := []string{"", "aliasa", "aliasb"}
		cmdPool := []string{"build", "deploy"}

		modCount := rapid.IntRange(1, 2).Draw(rt, "modCount")
		specs := make([]modSpec, 0, modCount)
		for i := range modCount {
			modID := rapid.SampledFrom(modIDs).Draw(rt, fmt.Sprintf("modID%d", i))
			firstTier := rapid.IntRange(2, 6).Draw(rt, fmt.Sprintf("firstTier%d", i))
			// Avoid two distinct modules sharing the same directory name in baseDir or cmdsDir.
			if i > 0 && firstTier == specs[0].firstTier && (firstTier == 2 || firstTier == 6) && modID == specs[0].modID {
				modID = "io.example.gamma"
			}
			shortSrc := modID
			libraryOnly := rapid.Bool().Draw(rt, fmt.Sprintf("libOnly%d", i))
			var cmds []string
			if !libraryOnly {
				for _, c := range cmdPool {
					if rapid.Bool().Draw(rt, fmt.Sprintf("mod%d_%s", i, c)) {
						cmds = append(cmds, c)
					}
				}
			}

			var vendored []discPrecedenceVendored
			if rapid.Bool().Draw(rt, fmt.Sprintf("hasVend%d", i)) {
				vShort := fmt.Sprintf("vend%d", i)
				vMod := fmt.Sprintf("io.example.vend%d", i)
				vAlias := ""
				if rapid.Bool().Draw(rt, fmt.Sprintf("vAlias%d", i)) {
					vAlias = fmt.Sprintf("valias%d", i)
				}
				var vCmds []string
				if rapid.Bool().Draw(rt, fmt.Sprintf("vCmd%d", i)) {
					vCmds = []string{"build"}
				}
				vendored = append(vendored, discPrecedenceVendored{
					modID:    vMod,
					shortSrc: vShort,
					explicit: vAlias,
					cmds:     vCmds,
				})
			}

			var physPath string
			switch firstTier {
			case 2:
				physPath = filepath.Join(baseDir, shortSrc+invowkmod.ModuleSuffix)
			case 6:
				physPath = filepath.Join(cmdsDir, shortSrc+invowkmod.ModuleSuffix)
			default:
				physPath = filepath.Join(storeDir, fmt.Sprintf("m%d", i), shortSrc+invowkmod.ModuleSuffix)
			}
			writeDiscModuleDir(t, physPath, modID, fmt.Sprintf("m%d", i), cmds, libraryOnly, vendored)

			firstNS := ""
			if firstTier >= 3 && firstTier <= 5 {
				firstNS = rapid.SampledFrom(aliases).Draw(rt, fmt.Sprintf("firstNS%d", i))
			}
			dupGlobal := firstTier < 5 && rapid.Bool().Draw(rt, fmt.Sprintf("dupGlobal%d", i))
			dupNS := ""
			if firstTier < 5 && rapid.Bool().Draw(rt, fmt.Sprintf("hasDupNS%d", i)) {
				dupNS = rapid.SampledFrom([]string{"dupa", "dupb"}).Draw(rt, fmt.Sprintf("dupNS%d", i))
			}
			useSymlink := rapid.Bool().Draw(rt, fmt.Sprintf("symlink%d", i))

			specs = append(specs, modSpec{
				physPath:    physPath,
				modID:       modID,
				shortSrc:    shortSrc,
				cmds:        cmds,
				libraryOnly: libraryOnly,
				vendored:    vendored,
				firstTier:   firstTier,
				dupGlobal:   dupGlobal,
				firstNS:     firstNS,
				dupNS:       dupNS,
				useSymlink:  useSymlink,
			})
		}

		// Sort specs into 6-level discovery precedence order (os.ReadDir scans
		// tiers 2 and 6 alphabetically) so specs[i] aligns with topModules[i].
		slices.SortStableFunc(specs, func(a, b modSpec) int {
			if c := cmp.Compare(a.firstTier, b.firstTier); c != 0 {
				return c
			}
			if a.firstTier == 2 || a.firstTier == 6 {
				return cmp.Compare(a.modID, b.modID)
			}
			return 0
		})

		cfg := config.DefaultConfig()
		var prov, provGlobal ProvisionedModuleEntries

		addEntryAt := func(tier int, path, ns string) {
			switch tier {
			case 3:
				cfg.Includes = append(cfg.Includes, config.IncludeEntry{
					Path:  config.ModuleIncludePath(path),
					Alias: invowkmod.ModuleAlias(ns),
				})
			case 4:
				prov = append(prov, ProvisionedModuleEntry{
					Path:             types.FilesystemPath(path),
					CommandNamespace: invowkmod.ModuleNamespace(ns),
				})
			case 5:
				provGlobal = append(provGlobal, ProvisionedModuleEntry{
					Path:             types.FilesystemPath(path),
					CommandNamespace: invowkmod.ModuleNamespace(ns),
				})
			}
		}

		for i, sp := range specs {
			entryPath := sp.physPath
			if sp.firstTier >= 3 && sp.firstTier <= 5 && sp.useSymlink {
				linkParent := filepath.Join(linkDir, fmt.Sprintf("link%d", i))
				fstree.MustSymlink(rt, filepath.Dir(sp.physPath), linkParent)
				entryPath = filepath.Join(linkParent, filepath.Base(sp.physPath))
			}
			addEntryAt(sp.firstTier, entryPath, sp.firstNS)

			// Add a lower-precedence duplicate referencing the same physical module
			// via symlink or direct path.
			if sp.dupGlobal || sp.dupNS != "" {
				dupPath := sp.physPath
				if sp.useSymlink && sp.firstTier == 2 {
					linkParent := filepath.Join(linkDir, fmt.Sprintf("duplink%d", i))
					fstree.MustSymlink(rt, filepath.Dir(sp.physPath), linkParent)
					dupPath = filepath.Join(linkParent, filepath.Base(sp.physPath))
				}
				if sp.dupGlobal {
					addEntryAt(5, dupPath, sp.dupNS)
				} else {
					addEntryAt(4, dupPath, sp.dupNS)
				}
			}
		}

		d := New(
			cfg,
			WithBaseDir(types.FilesystemPath(baseDir)),
			WithCommandsDir(types.FilesystemPath(cmdsDir)),
			WithProvisionedModuleEntries(prov),
			WithProvisionedGlobalModuleEntries(provGlobal),
		)

		files, err := d.DiscoverAll()
		if err != nil {
			rt.Fatalf("DiscoverAll() = %v", err)
		}

		// Verify physical deduplication, TrustTier preservation, IsGlobalModule
		// propagation to vendored children, and kept explicit namespace precedence.
		expectedTrust := func(tier int) SourceTrustTier {
			switch tier {
			case 2:
				return SourceTrustTierLocalCwd
			case 3:
				return SourceTrustTierInclude
			default:
				return SourceTrustTierContained
			}
		}

		var topModules []*DiscoveredFile
		var vendoredFiles []*DiscoveredFile
		for _, f := range files {
			switch {
			case f.Module == nil:
				if f.TrustTier != SourceTrustTierLocalCwd {
					rt.Fatalf("root file TrustTier = %q, want local-cwd", f.TrustTier)
				}
			case f.ParentModule != nil:
				vendoredFiles = append(vendoredFiles, f)
			default:
				topModules = append(topModules, f)
			}
		}
		if len(topModules) != len(specs) {
			rt.Fatalf("deduplicated top-level module count = %d, want %d", len(topModules), len(specs))
		}
		for i, sp := range specs {
			got := topModules[i]
			if wantTrust := expectedTrust(sp.firstTier); got.TrustTier != wantTrust {
				rt.Fatalf("module %d TrustTier = %q, want %q (dupGlobal=%v)", i, got.TrustTier, wantTrust, sp.dupGlobal)
			}
			wantGlobal := sp.firstTier >= 5 || sp.dupGlobal
			if got.IsGlobalModule != wantGlobal {
				rt.Fatalf("module %d IsGlobalModule = %v, want %v", i, got.IsGlobalModule, wantGlobal)
			}
			if sp.firstNS != "" && string(d.explicitCommandNamespace(got)) != sp.firstNS {
				rt.Fatalf("module %d explicit NS = %q, want kept %q", i, d.explicitCommandNamespace(got), sp.firstNS)
			}
			for _, vf := range vendoredFiles {
				if vf.ParentModule != nil && string(vf.ParentModule.Path) == string(got.Module.Path) {
					if vf.IsGlobalModule != wantGlobal {
						rt.Fatalf("vendored child of module %d IsGlobalModule = %v, want %v", i, vf.IsGlobalModule, wantGlobal)
					}
					if vf.TrustTier != SourceTrustTierContained {
						rt.Fatalf("vendored child TrustTier = %q, want contained", vf.TrustTier)
					}
				}
			}
		}

		// Verify CheckModuleCollisions and DiscoveredCommandSet ambiguity invariants.
		wantCollide := false
		if len(specs) == 2 {
			effNS := func(sp modSpec) string {
				if sp.firstNS != "" {
					return sp.firstNS
				}
				if sp.dupNS != "" {
					return sp.dupNS
				}
				return ""
			}
			cmdSrc := func(sp modSpec) string {
				if ns := effNS(sp); ns != "" {
					return ns
				}
				return sp.shortSrc
			}
			if specs[0].modID == specs[1].modID && effNS(specs[0]) == "" && effNS(specs[1]) == "" {
				wantCollide = true
			}
			if !specs[0].libraryOnly && !specs[1].libraryOnly && cmdSrc(specs[0]) == cmdSrc(specs[1]) {
				wantCollide = true
			}
		}
		// Check vendored command source collisions too.
		allCmdSources := make([]string, 0, len(specs)*2)
		for _, sp := range specs {
			if !sp.libraryOnly {
				ns := sp.firstNS
				if ns == "" {
					ns = sp.dupNS
				}
				if ns == "" {
					ns = sp.shortSrc
				}
				allCmdSources = append(allCmdSources, ns)
			}
			for _, v := range sp.vendored {
				vs := v.explicit
				if vs == "" {
					vs = v.shortSrc
				}
				allCmdSources = append(allCmdSources, vs)
			}
		}
		for i := range allCmdSources {
			if slices.Contains(allCmdSources[i+1:], allCmdSources[i]) {
				wantCollide = true
			}
		}

		if wantCollide {
			if _, _, loadErr := d.loadAllWithDiagnostics(); loadErr == nil {
				rt.Fatalf("expected CheckModuleCollisions failure for specs=%+v", specs)
			}
			return
		}

		cmdRes, cmdErr := d.DiscoverCommandSet(t.Context())
		if cmdErr != nil {
			rt.Fatalf("DiscoverCommandSet() = %v", cmdErr)
		}

		// ScopeConstruction invariant: unique non-empty SourceIDs on admitted modules.
		seenSrc := make(map[SourceID]bool)
		invByPath := make(map[types.FilesystemPath]*invowkfile.Invowkfile, len(cmdRes.Set.Commands))
		for _, cmd := range cmdRes.Set.Commands {
			invByPath[cmd.FilePath] = cmd.Invowkfile
			if cmd.ModuleID == nil {
				continue
			}
			if cmd.SourceID == "" || cmd.SourceID == SourceIDInvowkfile {
				rt.Fatalf("invalid module SourceID %q", cmd.SourceID)
			}
			seenSrc[cmd.SourceID] = true
		}
		for _, f := range topModules {
			f.Invowkfile = invByPath[f.Path]
			ns := d.GetEffectiveCommandNamespace(f)
			if f.Invowkfile == nil {
				if ns != "" {
					rt.Fatalf("library-only module namespace = %q, want empty", ns)
				}
				continue
			}
			if ns == "" || ns == SourceIDInvowkfile || !seenSrc[ns] {
				rt.Fatalf("invalid or missing module SourceID %q", ns)
			}
		}
		for _, simple := range cmdPool {
			sources := make(map[SourceID]bool)
			for _, cmd := range cmdRes.Set.BySimpleName[invowkfile.CommandName(simple)] {
				sources[cmd.SourceID] = true
			}
			wantAmb := len(sources) > 1
			if cmdRes.Set.AmbiguousNames[invowkfile.CommandName(simple)] != wantAmb {
				rt.Fatalf("AmbiguousNames[%q] = %v, want %v (sources=%v)", simple, cmdRes.Set.AmbiguousNames[invowkfile.CommandName(simple)], wantAmb, sources)
			}
		}
	})
}
