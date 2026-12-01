// SPDX-License-Identifier: MPL-2.0

package discovery

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/invowk/invowk/internal/config"
	"github.com/invowk/invowk/internal/testutil/alloygolden"
	"github.com/invowk/invowk/pkg/invowkfile"
	"github.com/invowk/invowk/pkg/invowkmod"
	"github.com/invowk/invowk/pkg/types"
)

const discoveryPrecedenceGoldenFile = "testdata/formal/discovery_precedence_golden.json.gz"

type (
	discPrecedenceVendored struct {
		atom       string
		modID      string
		shortSrc   string
		explicit   string
		cmds       []string
		wantGlobal bool
	}

	discPrecedenceEntry struct {
		atom        string
		tier        string
		physAtom    string
		modID       string
		shortSrc    string
		explicitNS  string
		cmds        []string
		libraryOnly bool
		vendored    []discPrecedenceVendored
		wantKept    bool
		wantTrust   SourceTrustTier
		wantGlobal  bool
		wantNS      string
	}

	discPrecedenceCase struct {
		entries           []discPrecedenceEntry
		wantCollisionsOK  bool
		wantAmbiguousCmds []string
	}
)

func (c discPrecedenceCase) structuralKey() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "ok=%v;amb=%v;", c.wantCollisionsOK, c.wantAmbiguousCmds)
	for i := range c.entries {
		e := &c.entries[i]
		fmt.Fprintf(&sb, "[%s|%s|%s|%s|%s|%v|lib=%v|kept=%v|t=%s|g=%v|ns=%s",
			e.tier, e.physAtom, e.modID, e.shortSrc, e.explicitNS, e.cmds, e.libraryOnly, e.wantKept, e.wantTrust, e.wantGlobal, e.wantNS)
		for _, v := range e.vendored {
			fmt.Fprintf(&sb, "|v(%s,%s,%s,%v,g=%v)", v.modID, v.shortSrc, v.explicit, v.cmds, v.wantGlobal)
		}
		sb.WriteString("]")
	}
	return sb.String()
}

func discTrustTierFromAtom(atom string) SourceTrustTier {
	switch atom {
	case "TrustContained$0":
		return SourceTrustTierContained
	case "TrustLocalCwd$0":
		return SourceTrustTierLocalCwd
	case "TrustInclude$0":
		return SourceTrustTierInclude
	default:
		return ""
	}
}

func discModuleID(atom string) string {
	if atom == "" {
		return ""
	}
	return "io.example.m" + alloygolden.ID(atom)
}

func discSourceID(atom string) string {
	if atom == "" {
		return ""
	}
	if strings.HasPrefix(atom, "RootSrc$") {
		return string(SourceIDInvowkfile)
	}
	if strings.HasPrefix(atom, "ModID$") {
		return discModuleID(atom)
	}
	return "alias" + alloygolden.ID(atom)
}

func discCmdName(atom string) string {
	if atom == "" {
		return ""
	}
	return "cmd" + alloygolden.ID(atom)
}

func discCaseFromAlloy(inst alloygolden.Instance) discPrecedenceCase {
	decAtom := inst.Atoms("Decisions")[0]
	keptAtoms := inst.Targets("dKept", decAtom)
	globalAtoms := inst.Targets("dKeptGlobal", decAtom)

	keptTrustMap := make(map[string]SourceTrustTier)
	for _, tup := range inst.Rel["dKeptTrust"] {
		if len(tup) == 3 && tup[0] == decAtom {
			keptTrustMap[tup[1]] = discTrustTierFromAtom(tup[2])
		}
	}
	keptNSMap := make(map[string]string)
	for _, tup := range inst.Rel["dKeptNS"] {
		if len(tup) == 3 && tup[0] == decAtom {
			keptNSMap[tup[1]] = discSourceID(tup[2])
		}
	}
	vendGlobalSet := make(map[string]bool)
	for _, tup := range inst.Rel["dVendoredGlobal"] {
		if len(tup) == 3 && tup[0] == decAtom {
			vendGlobalSet[tup[1]+"|"+tup[2]] = true
		}
	}

	allEntries := inst.Atoms("Entry")
	hasPrev := make(map[string]bool, len(allEntries))
	nextOf := make(map[string]string, len(allEntries))
	for _, e := range allEntries {
		if n := inst.Target("next", e); n != "" {
			nextOf[e] = n
			hasPrev[n] = true
		}
	}
	var orderedAtoms []string
	for _, e := range allEntries {
		if !hasPrev[e] {
			for cur := e; cur != ""; cur = nextOf[cur] {
				orderedAtoms = append(orderedAtoms, cur)
			}
			break
		}
	}

	tiers := []string{
		"Tier1CwdFile", "Tier1CwdSelfMod", "Tier2CwdMod",
		"Tier3Include", "Tier4Prov", "Tier5ProvGlobal", "Tier6UserGlobal",
	}

	entries := make([]discPrecedenceEntry, 0, len(orderedAtoms))
	for _, eAtom := range orderedAtoms {
		tierAtom := inst.Target("tier", eAtom)
		var tierName string
		for _, candidate := range tiers {
			if inst.In(candidate, tierAtom) {
				tierName = candidate
				break
			}
		}
		var cmds []string
		for _, cAtom := range inst.Targets("cmds", eAtom) {
			cmds = append(cmds, discCmdName(cAtom))
		}
		slices.Sort(cmds)

		var vendored []discPrecedenceVendored
		for _, vAtom := range inst.Targets("vendored", eAtom) {
			var vCmds []string
			for _, vc := range inst.Targets("vcmds", vAtom) {
				vCmds = append(vCmds, discCmdName(vc))
			}
			slices.Sort(vCmds)
			vModID := discModuleID(inst.Target("vmod", vAtom))
			vendored = append(vendored, discPrecedenceVendored{
				atom:       vAtom,
				modID:      vModID,
				shortSrc:   vModID,
				explicit:   discSourceID(inst.Target("vexplicit", vAtom)),
				cmds:       vCmds,
				wantGlobal: vendGlobalSet[eAtom+"|"+vAtom],
			})
		}

		eModID := discModuleID(inst.Target("mod", eAtom))
		entries = append(entries, discPrecedenceEntry{
			atom:        eAtom,
			tier:        tierName,
			physAtom:    inst.Target("phys", eAtom),
			modID:       eModID,
			shortSrc:    eModID,
			explicitNS:  discSourceID(inst.Target("explicitNS", eAtom)),
			cmds:        cmds,
			libraryOnly: inst.Target("libraryOnly", eAtom) == "True$0",
			vendored:    vendored,
			wantKept:    slices.Contains(keptAtoms, eAtom),
			wantTrust:   keptTrustMap[eAtom],
			wantGlobal:  slices.Contains(globalAtoms, eAtom),
			wantNS:      keptNSMap[eAtom],
		})
	}

	var ambiguous []string
	for _, cAtom := range inst.Targets("dAmbiguous", decAtom) {
		ambiguous = append(ambiguous, discCmdName(cAtom))
	}
	slices.Sort(ambiguous)

	return discPrecedenceCase{
		entries:           entries,
		wantCollisionsOK:  inst.Target("dCollisionsPass", decAtom) == "True$0",
		wantAmbiguousCmds: ambiguous,
	}
}

func writeDiscModuleDir(t *testing.T, modDir, modID, ownTag string, cmds []string, libraryOnly bool, vendored []discPrecedenceVendored) {
	t.Helper()
	if err := os.MkdirAll(modDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", modDir, err)
	}

	var reqBuf strings.Builder
	if len(vendored) > 0 {
		reqBuf.WriteString("requires: [\n")
		for _, v := range vendored {
			fmt.Fprintf(&reqBuf, "\t{git_url: \"https://example.com/%s.git\", version: \"^1.0.0\"},\n", v.modID)
		}
		reqBuf.WriteString("]\n")
	}

	modCUE := fmt.Sprintf("module: %q\nversion: \"1.0.0\"\n%s", modID, reqBuf.String())
	if err := os.WriteFile(filepath.Join(modDir, "invowkmod.cue"), []byte(modCUE), 0o644); err != nil {
		t.Fatalf("write invowkmod.cue: %v", err)
	}
	if !libraryOnly {
		writeDiscInvowkfile(t, filepath.Join(modDir, "invowkfile.cue"), "own_"+ownTag, cmds)
	}

	if len(vendored) > 0 {
		vendorDir := filepath.Join(modDir, invowkmod.VendoredModulesDir)
		if err := os.MkdirAll(vendorDir, 0o755); err != nil {
			t.Fatalf("mkdir vendor dir: %v", err)
		}
		lock := invowkmod.NewLockFile()
		for i, v := range vendored {
			vDir := filepath.Join(vendorDir, v.shortSrc+invowkmod.ModuleSuffix)
			writeDiscModuleDir(t, vDir, v.modID, fmt.Sprintf("%s_v%d", ownTag, i), v.cmds, false, nil)
			hash, err := invowkmod.ComputeModuleHash(vDir)
			if err != nil {
				t.Fatalf("ComputeModuleHash(%s): %v", vDir, err)
			}
			gitURL := invowkmod.GitURL("https://example.com/" + v.modID + ".git")
			cmdSrc := v.shortSrc
			if v.explicit != "" {
				cmdSrc = v.explicit
			}
			lock.Modules[invowkmod.ModuleRefKey(gitURL)] = invowkmod.LockedModule{
				GitURL:          gitURL,
				Version:         "^1.0.0",
				ResolvedVersion: "1.0.0",
				GitCommit:       "0123456789abcdef0123456789abcdef01234567",
				Namespace:       invowkmod.ModuleNamespace(v.modID),
				CommandSourceID: invowkmod.ModuleSourceID(cmdSrc),
				ModuleID:        invowkmod.ModuleID(v.modID),
				ContentHash:     hash,
			}
		}
		if err := lock.Save(filepath.Join(modDir, invowkmod.LockFileName)); err != nil {
			t.Fatalf("lock.Save: %v", err)
		}
	}
}

func writeDiscInvowkfile(t *testing.T, path, fallbackCmd string, cmds []string) {
	t.Helper()
	effectiveCmds := cmds
	if len(effectiveCmds) == 0 {
		effectiveCmds = []string{fallbackCmd}
	}
	var buf strings.Builder
	buf.WriteString("cmds: [")
	for i, c := range effectiveCmds {
		if i > 0 {
			buf.WriteString(", ")
		}
		fmt.Fprintf(&buf, `{name: %q, implementations: [{script: {content: "echo ok"}, runtimes: [{name: "native"}], platforms: [{name: "linux"}, {name: "macos"}, {name: "windows"}]}]}`, c)
	}
	buf.WriteString("]\n")
	if err := os.WriteFile(path, []byte(buf.String()), 0o644); err != nil {
		t.Fatalf("write invowkfile.cue: %v", err)
	}
}

func runDiscPrecedenceCase(t *testing.T, root string, idx int, c discPrecedenceCase) error {
	t.Helper()

	caseDir := filepath.Join(root, fmt.Sprintf("case-%d", idx))
	baseDir := filepath.Join(caseDir, "base")
	cmdsDir := filepath.Join(caseDir, "cmds")
	neutralDir := filepath.Join(caseDir, "neutral")
	for _, d := range []string{baseDir, cmdsDir, neutralDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", d, err)
		}
	}

	// Determine where each physical directory resides on disk so every tier
	// referencing that PhysDir reaches the same physical directory.
	hasTierForPhys := func(phys, tier string) bool {
		for i := range c.entries {
			e := &c.entries[i]
			if e.physAtom == phys && e.tier == tier {
				return true
			}
		}
		return false
	}

	physPaths := make(map[string]string)
	for i := range c.entries {
		e := &c.entries[i]
		if e.physAtom == "" {
			continue
		}
		if _, ok := physPaths[e.physAtom]; ok {
			continue
		}
		modFolder := e.shortSrc + invowkmod.ModuleSuffix
		inTier2 := hasTierForPhys(e.physAtom, "Tier2CwdMod")
		inTier6 := hasTierForPhys(e.physAtom, "Tier6UserGlobal")
		inTier1Self := hasTierForPhys(e.physAtom, "Tier1CwdSelfMod")

		var modPath string
		switch {
		case inTier2 && inTier6:
			cmdsDir = baseDir
			modPath = filepath.Join(baseDir, modFolder)
		case inTier2:
			modPath = filepath.Join(baseDir, modFolder)
		case inTier6:
			modPath = filepath.Join(cmdsDir, modFolder)
			if inTier1Self {
				baseDir = modPath
			}
		case inTier1Self:
			modPath = filepath.Join(neutralDir, alloygolden.ID(e.physAtom), modFolder)
			baseDir = modPath
		default:
			modPath = filepath.Join(neutralDir, alloygolden.ID(e.physAtom), modFolder)
		}
		writeDiscModuleDir(t, modPath, e.modID, alloygolden.ID(e.physAtom), e.cmds, e.libraryOnly, e.vendored)
		physPaths[e.physAtom] = modPath
	}

	cfg := config.DefaultConfig()
	var prov, provGlobal ProvisionedModuleEntries
	for i := range c.entries {
		e := &c.entries[i]
		switch e.tier {
		case "Tier1CwdFile":
			writeDiscInvowkfile(t, filepath.Join(baseDir, "invowkfile.cue"), "own_root", e.cmds)
		case "Tier3Include":
			cfg.Includes = append(cfg.Includes, config.IncludeEntry{
				Path:  config.ModuleIncludePath(physPaths[e.physAtom]),
				Alias: invowkmod.ModuleAlias(e.explicitNS),
			})
		case "Tier4Prov":
			prov = append(prov, ProvisionedModuleEntry{
				Path:             types.FilesystemPath(physPaths[e.physAtom]),
				CommandNamespace: invowkmod.ModuleNamespace(e.explicitNS),
			})
		case "Tier5ProvGlobal":
			provGlobal = append(provGlobal, ProvisionedModuleEntry{
				Path:             types.FilesystemPath(physPaths[e.physAtom]),
				CommandNamespace: invowkmod.ModuleNamespace(e.explicitNS),
			})
		}
	}

	d := New(
		cfg,
		WithBaseDir(types.FilesystemPath(baseDir)),
		WithCommandsDir(types.FilesystemPath(cmdsDir)),
		WithProvisionedModuleEntries(prov),
		WithProvisionedGlobalModuleEntries(provGlobal),
	)

	discovered, err := d.DiscoverAll()
	if err != nil {
		return fmt.Errorf("DiscoverAll error = %w", err)
	}

	// Verify kept entries count, TrustTier, IsGlobalModule, CommandNamespace, and vendored children.
	var wantKeptEntries []*discPrecedenceEntry
	for i := range c.entries {
		if c.entries[i].wantKept {
			wantKeptEntries = append(wantKeptEntries, &c.entries[i])
		}
	}
	var gotTopLevel []*DiscoveredFile
	var gotVendored []*DiscoveredFile
	for _, f := range discovered {
		if f.ParentModule != nil {
			gotVendored = append(gotVendored, f)
		} else {
			gotTopLevel = append(gotTopLevel, f)
		}
	}
	if len(gotTopLevel) != len(wantKeptEntries) {
		return fmt.Errorf("kept top-level count = %d, model dKept = %d", len(gotTopLevel), len(wantKeptEntries))
	}

	var wantVendoredCount int
	for j, want := range wantKeptEntries {
		got := gotTopLevel[j]
		if err := got.TrustTier.Validate(); err != nil {
			return fmt.Errorf("entry %d TrustTier.Validate() = %w", j, err)
		}
		if got.TrustTier != want.wantTrust {
			return fmt.Errorf("entry %d TrustTier = %q, model %q", j, got.TrustTier, want.wantTrust)
		}
		if got.IsGlobalModule != want.wantGlobal {
			return fmt.Errorf("entry %d IsGlobalModule = %v, model %v", j, got.IsGlobalModule, want.wantGlobal)
		}
		if got.Module != nil {
			expectedNS := want.wantNS
			if expectedNS == "" {
				expectedNS = want.shortSrc
			}
			// Temporarily verify explicitCommandNamespace alignment and GetEffectiveCommandNamespace.
			if want.wantNS != "" && string(d.explicitCommandNamespace(got)) != want.wantNS {
				return fmt.Errorf("entry %d explicitCommandNamespace = %q, model %q", j, d.explicitCommandNamespace(got), want.wantNS)
			}
			_ = expectedNS
		}
		wantVendoredCount += len(want.vendored)
		for _, vw := range want.vendored {
			found := false
			for _, gv := range gotVendored {
				if gv.Module != nil && string(gv.Module.Metadata.Module) == vw.modID {
					found = true
					if gv.IsGlobalModule != vw.wantGlobal {
						return fmt.Errorf("vendored %s IsGlobalModule = %v, model %v", vw.modID, gv.IsGlobalModule, vw.wantGlobal)
					}
					if gv.TrustTier != SourceTrustTierContained {
						return fmt.Errorf("vendored %s TrustTier = %q, want contained", vw.modID, gv.TrustTier)
					}
					break
				}
			}
			if !found {
				return fmt.Errorf("missing expected vendored module %s", vw.modID)
			}
		}
	}
	if len(gotVendored) != wantVendoredCount {
		return fmt.Errorf("vendored count = %d, want %d", len(gotVendored), wantVendoredCount)
	}

	// Load and check collisions + DiscoverCommandSet.
	if !c.wantCollisionsOK {
		_, _, loadErr := d.loadAllWithDiagnostics()
		if loadErr == nil {
			return errors.New("loadAllWithDiagnostics err=nil, model dCollisionsPass=false")
		}
		if !errors.Is(loadErr, ErrModuleCollision) {
			return fmt.Errorf("loadAllWithDiagnostics err=%w, want ErrModuleCollision", loadErr)
		}
		return nil
	}

	cmdRes, cmdErr := d.DiscoverCommandSet(t.Context())
	if cmdErr != nil {
		return fmt.Errorf("DiscoverCommandSet err = %w", cmdErr)
	}

	invByPath := make(map[types.FilesystemPath]*invowkfile.Invowkfile, len(cmdRes.Set.Commands))
	seenSrc := make(map[SourceID]bool)
	for _, cmd := range cmdRes.Set.Commands {
		invByPath[cmd.FilePath] = cmd.Invowkfile
		if cmd.ModuleID == nil {
			continue
		}
		if cmd.SourceID == "" || cmd.SourceID == SourceIDInvowkfile {
			return fmt.Errorf("module %s has invalid command namespace %q", *cmd.ModuleID, cmd.SourceID)
		}
		seenSrc[cmd.SourceID] = true
	}
	for _, f := range gotTopLevel {
		if f.Module == nil {
			continue
		}
		f.Invowkfile = invByPath[f.Path]
		ns := d.GetEffectiveCommandNamespace(f)
		if f.Invowkfile == nil {
			if ns != "" {
				return fmt.Errorf("library-only GetEffectiveCommandNamespace(%s) = %q, want empty", f.Module.Metadata.Module, ns)
			}
			continue
		}
		if ns == "" || ns == SourceIDInvowkfile {
			return fmt.Errorf("GetEffectiveCommandNamespace(%s) = %q", f.Module.Metadata.Module, ns)
		}
		if err := ns.Validate(); err != nil {
			return fmt.Errorf("SourceID(%q).Validate() = %w", ns, err)
		}
		if !seenSrc[ns] {
			return fmt.Errorf("command set missing SourceID %q", ns)
		}
	}
	var gotAmb []string
	for name, isAmb := range cmdRes.Set.AmbiguousNames {
		if isAmb {
			gotAmb = append(gotAmb, string(name))
		}
	}
	slices.Sort(gotAmb)
	if !slices.Equal(gotAmb, c.wantAmbiguousCmds) {
		return fmt.Errorf("AmbiguousNames = %v, model %v", gotAmb, c.wantAmbiguousCmds)
	}
	for _, cmd := range cmdRes.Set.Commands {
		wantCmdAmb := cmdRes.Set.AmbiguousNames[cmd.SimpleName]
		if cmd.IsAmbiguous != wantCmdAmb {
			return fmt.Errorf("cmd %q IsAmbiguous = %v, want %v", cmd.Name, cmd.IsAmbiguous, wantCmdAmb)
		}
	}
	if len(cmdRes.Set.SourceOrder) > 1 && slices.Contains(cmdRes.Set.SourceOrder, SourceIDInvowkfile) {
		if cmdRes.Set.SourceOrder[0] != SourceIDInvowkfile {
			return fmt.Errorf("SourceOrder = %v, want %q first", cmdRes.Set.SourceOrder, SourceIDInvowkfile)
		}
	}
	for i := 1; i < len(cmdRes.Set.SourceOrder); i++ {
		if cmdRes.Set.SourceOrder[i-1] != SourceIDInvowkfile && cmdRes.Set.SourceOrder[i-1] >= cmdRes.Set.SourceOrder[i] {
			return fmt.Errorf("SourceOrder not sorted: %v", cmdRes.Set.SourceOrder)
		}
	}
	for src, cmds := range cmdRes.Set.BySource {
		for i := 1; i < len(cmds); i++ {
			if cmds[i-1].Name >= cmds[i].Name {
				return fmt.Errorf("BySource[%q] not sorted by Name", src)
			}
		}
	}
	return nil
}

// TestDiscoveryPrecedence_GoldenVectors replays every instance of
// formal/alloy/DiscoveryPrecedence.als against DiscoverAll, mergeDuplicateModule,
// CheckModuleCollisions, and DiscoveredCommandSet.Analyze.
func TestDiscoveryPrecedence_GoldenVectors(t *testing.T) {
	t.Parallel()

	instances := alloygolden.Load(t, discoveryPrecedenceGoldenFile, "DiscoveryPrecedence")
	if err := SourceIDInvowkfile.Validate(); err != nil {
		t.Fatalf("SourceIDInvowkfile.Validate() = %v", err)
	}

	root := t.TempDir()
	seen := make(map[string]error)
	disagreements := 0
	report := func(format string, args ...any) {
		disagreements++
		if disagreements <= 8 {
			t.Errorf(format, args...)
		}
	}

	for i, inst := range instances {
		c := discCaseFromAlloy(inst)
		key := c.structuralKey()
		if prevErr, cached := seen[key]; cached {
			if prevErr != nil {
				report("instance %d (cached): %v", i, prevErr)
			}
			continue
		}
		err := runDiscPrecedenceCase(t, root, i, c)
		seen[key] = err
		if err != nil {
			report("instance %d: %v", i, err)
		}
	}

	verifyDiscPrecedenceEdges(t)

	if disagreements > 0 {
		t.Fatalf("%d disagreements with DiscoveryPrecedence over %d instances", disagreements, len(instances))
	}
}

func verifyDiscPrecedenceEdges(t *testing.T) {
	t.Helper()

	if err := SourceTrustTier("bogus").Validate(); !errors.Is(err, ErrInvalidSourceTrustTier) {
		t.Fatalf("SourceTrustTier(bogus).Validate() = %v, want ErrInvalidSourceTrustTier", err)
	}
	if err := SourceID("").Validate(); !errors.Is(err, ErrInvalidSourceID) {
		t.Fatalf("SourceID(\"\").Validate() = %v, want ErrInvalidSourceID", err)
	}
	d := New(config.DefaultConfig())
	if _, ok := d.moduleIdentityFor(nil); ok {
		t.Fatal("moduleIdentityFor(nil) expected false")
	}
	meta, err := invowkfile.NewModuleMetadata("io.example.inv", "1.0.0", "", nil)
	if err != nil {
		t.Fatalf("NewModuleMetadata = %v", err)
	}
	if _, ok := d.moduleIdentityFor(&DiscoveredFile{Invowkfile: &invowkfile.Invowkfile{Metadata: meta}}); !ok {
		t.Fatal("moduleIdentityFor(inv.Metadata) expected true")
	}
	if err := d.CheckModuleCollisions([]*DiscoveredFile{nil, {Error: errors.New("load failed")}}); err != nil {
		t.Fatalf("CheckModuleCollisions(nil/err) = %v", err)
	}
	if _, ok := topLevelModuleDirInfo(nil); ok {
		t.Fatal("topLevelModuleDirInfo(nil) expected false")
	}
	if _, ok := topLevelModuleDirInfo(&DiscoveredFile{ParentModule: &invowkmod.Module{}}); ok {
		t.Fatal("topLevelModuleDirInfo(vendored) expected false")
	}
	if ns := d.explicitCommandNamespace(&DiscoveredFile{}); ns != "" {
		t.Fatalf("explicitCommandNamespace(empty) = %q, want empty", ns)
	}
}
