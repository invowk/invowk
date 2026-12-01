// SPDX-License-Identifier: MPL-2.0
//
// Six-level discovery precedence, physical deduplication, and collision checks.
//
// Models DiscoverAll (internal/discovery/discovery_files.go), physical directory
// deduplication and mergeDuplicateModule (internal/discovery/discovery_module_dedupe.go),
// CheckModuleCollisions and moduleIdentityFor / commandSourceFor
// (internal/discovery/discovery.go), and DiscoveredCommandSet.Analyze
// (internal/discovery/discovery_commands.go).
//
// DiscoverAll scans 6 ordered precedence tiers:
//   1. Current directory (Tier1CwdFile: ./invowkfile.cue, OR Tier1CwdSelfMod
//      when cwd itself is a *.invowkmod directory; Tier1CwdSelfMod suppresses
//      Tier1CwdFile and Tier2CwdMod).
//   2. Modules in the current directory (Tier2CwdMod: ./*.invowkmod).
//   3. Configured includes (Tier3Include: TrustInclude, optional Alias).
//   4. Provisioned non-global modules (Tier4Prov: TrustContained, optional NS).
//   5. Provisioned global modules (Tier5ProvGlobal: TrustContained, global, optional NS).
//   6. User commands directory (Tier6UserGlobal: ~/.invowk/cmds, TrustContained, global).
//
// Physical deduplication (os.SameFile via appendedModuleDirs) keeps the first
// (highest-precedence) Entry for each PhysDir and folds lower-precedence
// duplicates via mergeDuplicateModule:
//   - IsGlobalModule promotes to True when any duplicate is global, and all
//     vendored children of the kept module inherit IsGlobalModule = True.
//   - CommandNamespace is adopted from the first duplicate with an explicit
//     namespace only when the kept entry has none.
//   - TrustTier stays the kept entry's tier (never widened or downgraded from
//     a lower-precedence duplicate).
//
// Alignment with ScopeConstruction.als:
//   When CheckModuleCollisions succeeds, every admitted source carries a unique
//   command SourceID (srcUnique), module-backed sources never use RootSrc
//   ("invowkfile") and always carry a ModuleID (moduleSourcesHaveIDs), and
//   vendored children of global modules inherit IsGlobalModule (globalChildren).
//   Note: CheckModuleCollisions admits two copies of the same ModuleID when at
//   least one has ExplicitCommandScope (and their command SourceIDs differ),
//   whereas ScopeConstruction's modUnlessExplicit assumes both carry Explicit.
//
// Correspondence (checked by `scripts/formal.py correspondence`):
//
// | model element | Go symbol | file | binding | abstraction |
// |---|---|---|---|---|
// | keptEntries | DiscoverAll | internal/discovery/discovery_files.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | 6-level precedence and deduplication outcome; non-fatal diagnostics return is outside the model |
// | keptEntries | Discovery.discoverAllWithDiagnostics | internal/discovery/discovery_files.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | scans tiers 1-6 in precedence order, skipping level 2 when cwd is a module; FromCurrentDir/MountCeiling assignment (modeled by containment models), WithCurrentDir diagnostics, verifyErr returns, and SC-10 shadowing warnings are outside DiscoveryPrecedence |
// | keptEntries | Discovery.appendModulesWithVendored | internal/discovery/discovery_files.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | deduplicates top-level module dirs via appendedModuleDirs.find, calls mergeDuplicateModule, scans vendored children once, and propagates IsGlobalModule to vendored children; diagnostic slice forwarding and vendored integrity verification error returns (modeled by LockIntegrity) are outside DiscoveryPrecedence |
// | vendoredIsGlobal | Discovery.discoverVendoredModulesWithDiagnostics | internal/discovery/discovery_files.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | flat one-level vendored scan assigning TrustTier = TrustContained and CommandNamespace; parentModule nil guards, os.Stat I/O errors, vendored lock/hash verification (modeled by LockIntegrity), nested vendor warnings, and unused DiscoveredFile metadata are outside DiscoveryPrecedence |
// | samePhysDir | appendedModuleDirs.find | internal/discovery/discovery_module_dedupe.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | models os.SameFile physical-directory identity matching across symlinks/case variants/tiers |
// | samePhysDir | topLevelModuleDirInfo | internal/discovery/discovery_module_dedupe.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | deduplicates only top-level module entries; defensive nil Module and vendored ParentModule guards (callers only pass non-vendored module entries) are outside DiscoveryPrecedence |
// | keptIsGlobal | Discovery.mergeDuplicateModule | internal/discovery/discovery_module_dedupe.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | promotes IsGlobalModule (including kept.vendored) and adopts explicit CommandNamespace when kept has none; never alters TrustTier |
// | explicitNS | Discovery.explicitCommandNamespace | internal/discovery/discovery_module_dedupe.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | returns CommandNamespace or configured include Alias for module path |
// | collisionsPass | Discovery.CheckModuleCollisions | internal/discovery/discovery.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | rejects duplicate ModuleID without ExplicitCommandScope and any duplicate command SourceID; error-message formatting and file.Error skipping are outside the model |
// | srcModID | Discovery.moduleIdentityFor | internal/discovery/discovery.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | extracts ModuleID and ExplicitCommandScope; SourcePath formatting and invowkfile-only metadata fallback are outside the model |
// | srcCmdID | Discovery.commandSourceFor | internal/discovery/discovery.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | computes command publication SourceID (explicit namespace else directory short name) for loaded module invowkfiles; invowkfile-backed module metadata without File.Module is outside DiscoveryPrecedence (all modeled modules are directory-backed) |
// | srcCmdID | Discovery.GetEffectiveCommandNamespace | internal/discovery/discovery.go | TestDiscoveryPrecedence_GoldenVectors | returns effective command SourceID or empty when non-module |
// | explicitNS | Discovery.getAliasForModulePath | internal/discovery/discovery.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | resolves configured include alias for a module path; filepath.Clean path-string normalization is outside the model |
// | isAmbiguous | DiscoveredCommandSet.Add | internal/discovery/discovery_commands.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | indexes commands by full Name (first-wins), SimpleName, and SourceID; ByName first-wins and SourceOrder insertion deduplication guards are outside DiscoveryPrecedence once CheckModuleCollisions rejects duplicate command sources |
// | isAmbiguous | DiscoveredCommandSet.Analyze | internal/discovery/discovery_commands.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | marks SimpleName ambiguous iff >= 2 distinct SourceIDs declare it, and sorts SourceOrder with invowkfile first; early break in BySource slice sort loop affects only sources with multiple unsorted commands beyond single-command-per-source topologies |
// | isAmbiguous | commandsSpanMultipleSources | internal/discovery/discovery_commands.go | TestDiscoveryPrecedence_GoldenVectors, TestDiscoveryPrecedence_Property | returns true iff commands under a SimpleName come from > 1 distinct SourceID |
// | sourceOrderFirst | compareSourceIDs | internal/discovery/discovery_commands.go | TestDiscoveryPrecedence_GoldenVectors | orders RootSrc ("invowkfile") precedes all module SourceIDs; alphabetical ordering among module names is outside the finite atom model |
// | tierTrust | SourceTrustTier.Validate | internal/discovery/trust_tier.go | TestDiscoveryPrecedence_GoldenVectors | validates TrustContained, TrustLocalCwd, TrustInclude; InvalidSourceTrustTierError.Value field payload is diagnostic error metadata outside DiscoveryPrecedence |
// | srcCmdID | SourceID.Validate | internal/discovery/discovery_commands.go | TestDiscoveryPrecedence_GoldenVectors | valid source identifiers; InvalidSourceIDError.Value field payload is diagnostic error metadata outside DiscoveryPrecedence |
// | RootSrc | SourceIDInvowkfile | internal/discovery/discovery_commands.go | TestDiscoveryPrecedence_GoldenVectors | reserved "invowkfile" source ID belonging exclusively to cwd plain invowkfile |

module DiscoveryPrecedence

abstract sig Bool {}
one sig True, False extends Bool {}

sig PhysDir {}
abstract sig SrcID {}
one sig RootSrc extends SrcID {}
sig ModID extends SrcID {}
sig AliasID extends SrcID {}
sig CmdName {}

abstract sig TrustTier {}
one sig TrustContained, TrustLocalCwd, TrustInclude extends TrustTier {}

abstract sig DiscTier {}
one sig
	Tier1CwdFile,
	Tier1CwdSelfMod,
	Tier2CwdMod,
	Tier3Include,
	Tier4Prov,
	Tier5ProvGlobal,
	Tier6UserGlobal
extends DiscTier {}

fun tierRank[t: DiscTier]: one Int {
	t = Tier1CwdFile => 1
	else t = Tier1CwdSelfMod => 1
	else t = Tier2CwdMod => 2
	else t = Tier3Include => 3
	else t = Tier4Prov => 4
	else t = Tier5ProvGlobal => 5
	else 6
}

fun tierTrust[t: DiscTier]: one TrustTier {
	t in (Tier1CwdFile + Tier1CwdSelfMod + Tier2CwdMod) => TrustLocalCwd
	else t = Tier3Include => TrustInclude
	else TrustContained
}

fun tierIsGlobal[t: DiscTier]: one Bool {
	t in (Tier5ProvGlobal + Tier6UserGlobal) implies True else False
}

sig VendoredChild {
	vmod: one ModID,
	vexplicit: lone SrcID,
	vcmds: set CmdName
}

sig Entry {
	tier: one DiscTier,
	next: lone Entry,
	phys: lone PhysDir,
	mod: lone ModID,
	explicitNS: lone SrcID,
	vendored: set VendoredChild,
	cmds: set CmdName,
	libraryOnly: one Bool
}

// Well-formedness of discovery entries and physical directories.
fact entryShape {
	// Total linear ordering of entries consistent with 6-level precedence.
	all e: Entry | e not in e.^next
	some Entry implies (one head: Entry | no next.head and Entry in head.*next)
	all e: Entry | some e.next implies tierRank[e.tier] <= tierRank[e.next.tier]

	// Tier1CwdFile is a plain invowkfile without PhysDir/Module; all other tiers are modules.
	all e: Entry | e.tier = Tier1CwdFile iff (no e.phys and no e.mod and no e.explicitNS and no e.vendored)
	all e: Entry | e.tier != Tier1CwdFile iff (one e.phys and one e.mod)
	all e: Entry | e.tier = Tier1CwdFile implies e.libraryOnly = False
	all e: Entry | e.libraryOnly = True implies no e.cmds

	// At most one cwd plain file or cwd self-module; cwd self-module suppresses level 1 file & level 2.
	lone e: Entry | e.tier = Tier1CwdFile
	lone e: Entry | e.tier = Tier1CwdSelfMod
	(some e: Entry | e.tier = Tier1CwdSelfMod) implies (no e: Entry | e.tier in (Tier1CwdFile + Tier2CwdMod))

	// Only configured includes and provisioned entries carry an explicit namespace/alias directly.
	all e: Entry | some e.explicitNS implies e.tier in (Tier3Include + Tier4Prov + Tier5ProvGlobal)

	// Reserved "invowkfile" (RootSrc) is never used as a module short name or explicit namespace.
	all e: Entry | e.explicitNS != RootSrc
	all v: VendoredChild | v.vexplicit != RootSrc

	// Entries sharing the same physical directory describe the same on-disk module.
	all disj a, b: Entry | (some a.phys and a.phys = b.phys) implies (
		a.mod = b.mod and a.vendored = b.vendored and a.cmds = b.cmds and a.libraryOnly = b.libraryOnly
	)
}

pred precedes[a, b: Entry] { b in a.^next }
pred samePhysDir[a, b: Entry] { some a.phys and a.phys = b.phys }

// ---------------------------------------------------------------------------
// Check modes (Normal is production code; mutants break one invariant each)

abstract sig CheckMode {}
one sig
	Normal,
	MutantOverwriteTrustTier,
	MutantDropGlobalMerge,
	MutantVendoredNoGlobalInherit,
	MutantOverwriteExplicitNS,
	MutantSkipCmdSourceCollision,
	MutantSkipModIDCollision,
	MutantSingleSourceAmbiguous
extends CheckMode {}

// ---------------------------------------------------------------------------
// Deduplication & mergeDuplicateModule

fun keptEntries: set Entry {
	{ e: Entry | no e.phys or (no prev: Entry | precedes[prev, e] and samePhysDir[prev, e]) }
}

fun keptTrustTier[e: Entry, mode: CheckMode]: one TrustTier {
	(mode = MutantOverwriteTrustTier and some dup: Entry | precedes[e, dup] and samePhysDir[e, dup]) =>
		(let lastDup = { dup: Entry | precedes[e, dup] and samePhysDir[e, dup] and (no later: Entry | precedes[dup, later] and samePhysDir[e, later]) } |
		 tierTrust[lastDup.tier])
	else tierTrust[e.tier]
}

fun keptIsGlobal[e: Entry, mode: CheckMode]: one Bool {
	no e.phys => False
	else (mode = MutantDropGlobalMerge => tierIsGlobal[e.tier]
	      else ((some dup: Entry | (dup = e or samePhysDir[e, dup]) and tierIsGlobal[dup.tier] = True) implies True else False))
}

fun vendoredIsGlobal[e: Entry, v: VendoredChild, mode: CheckMode]: one Bool {
	(e in keptEntries and v in e.vendored and mode != MutantVendoredNoGlobalInherit) =>
		keptIsGlobal[e, mode]
	else False
}

fun keptExplicitNS[e: Entry, mode: CheckMode]: lone SrcID {
	no e.phys => none
	else (mode = MutantOverwriteExplicitNS => (
		let lastNS = { dup: Entry | (dup = e or samePhysDir[e, dup]) and some dup.explicitNS
		               and (no later: Entry | precedes[dup, later] and samePhysDir[e, later] and some later.explicitNS) } |
		lastNS.explicitNS
	)
	else (some e.explicitNS => e.explicitNS
	      else (
		let firstDupNS = { dup: Entry | precedes[e, dup] and samePhysDir[e, dup] and some dup.explicitNS
		                   and (no mid: Entry | precedes[e, mid] and precedes[mid, dup] and samePhysDir[e, mid] and some mid.explicitNS) } |
		firstDupNS.explicitNS
	)))
}

// Effective command SourceID and ModuleID for top-level kept entries and vendored children.
fun srcCmdID[e: Entry, mode: CheckMode]: one SrcID {
	no e.phys => RootSrc
	else (let ns = keptExplicitNS[e, mode] | some ns implies ns else e.mod)
}

fun srcModID[e: Entry]: lone ModID { e.mod }

fun vendoredCmdID[v: VendoredChild]: one SrcID {
	some v.vexplicit implies v.vexplicit else v.vmod
}

// ---------------------------------------------------------------------------
// CheckModuleCollisions

pred modPairCollides[m1: ModID, exp1: Bool, m2: ModID, exp2: Bool] {
	m1 = m2 and exp1 = False and exp2 = False
}

pred collisionsPass[mode: CheckMode] {
	// Top-level vs top-level (commandSourceFor skips library-only modules with nil Invowkfile)
	(all disj a, b: keptEntries | (some a.phys and some b.phys) implies (
		(mode = MutantSkipModIDCollision or not modPairCollides[
			a.mod, (some keptExplicitNS[a, mode] implies True else False),
			b.mod, (some keptExplicitNS[b, mode] implies True else False)
		])
		and (mode = MutantSkipCmdSourceCollision or a.libraryOnly = True or b.libraryOnly = True or srcCmdID[a, mode] != srcCmdID[b, mode])
	))
	// Top-level vs vendored child (vendoredCommandNamespace always populates CommandNamespace
	// from EffectiveCommandSourceID, so vendored entries always carry ExplicitCommandScope = True).
	and (all a, p: keptEntries, v: p.vendored | some a.phys implies (
		(mode = MutantSkipModIDCollision or not modPairCollides[
			a.mod, (some keptExplicitNS[a, mode] implies True else False),
			v.vmod, True
		])
		and (mode = MutantSkipCmdSourceCollision or a.libraryOnly = True or srcCmdID[a, mode] != vendoredCmdID[v])
	))
	// Vendored vs vendored (different kept parent or different child in same parent)
	and (all p1, p2: keptEntries, v1: p1.vendored, v2: p2.vendored | (p1 != p2 or v1 != v2) implies (
		(mode = MutantSkipModIDCollision or not modPairCollides[
			v1.vmod, True,
			v2.vmod, True
		])
		and (mode = MutantSkipCmdSourceCollision or vendoredCmdID[v1] != vendoredCmdID[v2])
	))
}

// ---------------------------------------------------------------------------
// DiscoveredCommandSet.Analyze (ambiguity and source order)

fun sourcesDeclaringCmd[c: CmdName, mode: CheckMode]: set SrcID {
	{ s: SrcID |
		(some e: keptEntries | srcCmdID[e, mode] = s and c in e.cmds)
		or (some e: keptEntries, v: e.vendored | vendoredCmdID[v] = s and c in v.vcmds)
	}
}

pred isAmbiguous[c: CmdName, mode: CheckMode] {
	mode = MutantSingleSourceAmbiguous => some sourcesDeclaringCmd[c, mode]
	else #(sourcesDeclaringCmd[c, mode]) > 1
}

fun sourceOrderFirst: lone SrcID {
	(some e: keptEntries | no e.phys and some e.cmds) implies RootSrc else none
}

// ---------------------------------------------------------------------------
// Independent policy predicates & ScopeConstruction alignment

// Physical deduplication never widens or downgrades TrustTier from a lower-precedence duplicate.
pred propDedupPreservesTrustTier[mode: CheckMode] {
	all e: keptEntries | keptTrustTier[e, mode] = tierTrust[e.tier]
}

// Any global duplicate promotes both the kept entry and all its vendored children to global.
pred propGlobalPromotionReachesVendored[mode: CheckMode] {
	all e: keptEntries |
		(some dup: Entry | (dup = e or samePhysDir[e, dup]) and tierIsGlobal[dup.tier] = True) implies (
			keptIsGlobal[e, mode] = True
			and (all v: e.vendored | vendoredIsGlobal[e, v, mode] = True)
		)
}

// A kept entry's own explicit namespace is never overwritten by a duplicate; if absent, it
// adopts the first duplicate's explicit namespace.
pred propKeptNamespaceWins[mode: CheckMode] {
	all e: keptEntries |
		(some e.explicitNS implies keptExplicitNS[e, mode] = e.explicitNS)
}

// When CheckModuleCollisions passes, ScopeConstruction's discovery invariants hold:
//   - srcUnique: all admitted sources have distinct SourceIDs
//   - moduleSourcesHaveIDs: module sources have SourceID != RootSrc; plain invowkfile has RootSrc
//   - globalChildren: vendored children of global modules are global
pred propAdmittedSatisfiesScopeFacts[mode: CheckMode] {
	collisionsPass[mode] implies (
		// srcUnique across command-bearing top-level kept entries
		(all disj a, b: keptEntries | (a.libraryOnly = False and b.libraryOnly = False) implies srcCmdID[a, mode] != srcCmdID[b, mode])
		// srcUnique between command-bearing top-level and vendored
		and (all a, p: keptEntries, v: p.vendored | a.libraryOnly = False implies srcCmdID[a, mode] != vendoredCmdID[v])
		// srcUnique across vendored
		and (all p1, p2: keptEntries, v1: p1.vendored, v2: p2.vendored | (p1 != p2 or v1 != v2) implies vendoredCmdID[v1] != vendoredCmdID[v2])
		// moduleSourcesHaveIDs & RootSrc boundary
		and (all e: keptEntries | (srcCmdID[e, mode] = RootSrc iff no srcModID[e]))
		and (all e: keptEntries, v: e.vendored | vendoredCmdID[v] != RootSrc)
		// globalChildren
		and (all e: keptEntries, v: e.vendored | keptIsGlobal[e, mode] = True implies vendoredIsGlobal[e, v, mode] = True)
	)
}

// Two distinct module sources with the same ModuleID and no ExplicitCommandScope never pass collisions.
pred propModIDCollisionRejected[mode: CheckMode] {
	all disj a, b: keptEntries |
		(some a.phys and some b.phys and a.mod = b.mod and no keptExplicitNS[a, mode] and no keptExplicitNS[b, mode])
		implies not collisionsPass[mode]
}

// SimpleName ambiguity holds iff >= 2 distinct sources declare the command.
pred propAmbiguityIffMultiSource[mode: CheckMode] {
	collisionsPass[mode] implies (
		all c: CmdName | isAmbiguous[c, mode] iff #(sourcesDeclaringCmd[c, mode]) > 1
	)
}

// ---------------------------------------------------------------------------
// Antecedents and witnesses

pred anteDedupTrust { some disj a, b: Entry | samePhysDir[a, b] and tierTrust[a.tier] != tierTrust[b.tier] }
pred anteGlobalVendored { some e: keptEntries, dup: Entry | samePhysDir[e, dup] and tierIsGlobal[e.tier] = False and tierIsGlobal[dup.tier] = True and some e.vendored }
pred anteKeptExplicitNS { some disj a, b: Entry | precedes[a, b] and samePhysDir[a, b] and some a.explicitNS and some b.explicitNS and a.explicitNS != b.explicitNS }
pred anteScopeFacts { collisionsPass[Normal] and some e: keptEntries | some e.vendored and keptIsGlobal[e, Normal] = True }
pred anteModIDCollision { some disj a, b: keptEntries | some a.phys and some b.phys and a.mod = b.mod and no keptExplicitNS[a, Normal] and no keptExplicitNS[b, Normal] }
pred anteAmbiguity { collisionsPass[Normal] and some c: CmdName | #(sourcesDeclaringCmd[c, Normal]) = 1 }

pred witTier1CwdSelfMod { some e: Entry | e.tier = Tier1CwdSelfMod and some dup: Entry | samePhysDir[e, dup] and dup.tier = Tier3Include }
pred witCwdModAlsoGlobal { some e: keptEntries, dup: Entry | e.tier = Tier2CwdMod and dup.tier = Tier6UserGlobal and samePhysDir[e, dup] and keptTrustTier[e, Normal] = TrustLocalCwd and keptIsGlobal[e, Normal] = True }
pred witVendoredGlobalPromoted { anteGlobalVendored }
pred witAliasAdoptedFromDup { some e: keptEntries, dup: Entry | precedes[e, dup] and samePhysDir[e, dup] and no e.explicitNS and some dup.explicitNS and keptExplicitNS[e, Normal] = dup.explicitNS }
pred witCollisionSameModIDResolvedByAlias { collisionsPass[Normal] and some disj a, b: keptEntries | some a.phys and some b.phys and a.mod = b.mod }
pred witCollisionSameShortNameDifferentMod { not collisionsPass[Normal] and some disj a, b: keptEntries | some a.phys and some b.phys and a.mod != b.mod and srcCmdID[a, Normal] = srcCmdID[b, Normal] }
pred witAmbiguousRootVsModule { collisionsPass[Normal] and some e1, e2: keptEntries | no e1.phys and some e2.phys and some (e1.cmds & e2.cmds) }

// ---------------------------------------------------------------------------
// Golden-vector support. Commands live in formal/manifest.toml.

one sig Decisions {
	dKept: set Entry,
	dKeptTrust: Entry -> lone TrustTier,
	dKeptGlobal: set Entry,
	dKeptNS: Entry -> lone SrcID,
	dVendoredGlobal: Entry -> VendoredChild,
	dCollisionsPass: one Bool,
	dAmbiguous: set CmdName
}

pred goldenDecisions {
	Decisions.dKept = keptEntries
	Decisions.dKeptTrust = { e: keptEntries, t: TrustTier | t = keptTrustTier[e, Normal] }
	Decisions.dKeptGlobal = { e: keptEntries | keptIsGlobal[e, Normal] = True }
	Decisions.dKeptNS = { e: keptEntries, s: SrcID | s = keptExplicitNS[e, Normal] }
	Decisions.dVendoredGlobal = { e: keptEntries, v: VendoredChild | vendoredIsGlobal[e, v, Normal] = True }
	Decisions.dCollisionsPass = (collisionsPass[Normal] implies True else False)
	Decisions.dAmbiguous = { c: CmdName | collisionsPass[Normal] and isAmbiguous[c, Normal] }
}

pred goldenScenario {
	some Entry
	all e: Entry | e.tier = Tier1CwdFile implies some e.cmds
	(some e: Entry | e.libraryOnly = True) implies (no VendoredChild and no Entry.cmds and no Entry.explicitNS)
	lone VendoredChild
	all v: VendoredChild | v in Entry.vendored and no v.vexplicit and some v.vcmds
	all e: keptEntries, v: e.vendored | v.vmod != e.mod
	lone e: keptEntries | some e.vendored
	all e: Entry | some e.explicitNS implies e.explicitNS != e.mod
	(some e: Entry | e.tier = Tier1CwdFile) implies (
		no VendoredChild
		and (all e: Entry | e.tier in (Tier1CwdFile + Tier2CwdMod + Tier3Include + Tier6UserGlobal))
	)
	// A single flat directory scan (baseDir or commandsDir) cannot list the same
	// directory twice nor contain two distinct directories with the same basename.
	no disj a, b: Entry | a.tier = Tier2CwdMod and b.tier = Tier2CwdMod and (samePhysDir[a, b] or a.mod = b.mod)
	no disj a, b: Entry | a.tier = Tier6UserGlobal and b.tier = Tier6UserGlobal and (samePhysDir[a, b] or a.mod = b.mod)
	all e: Entry | e.tier = Tier5ProvGlobal implies some e.explicitNS
	all e: Entry | e.tier = Tier4Prov implies (some e.explicitNS or some dup: Entry - e | samePhysDir[e, dup] or some e.vendored)
	no disj a, b: Entry | samePhysDir[a, b] and a.tier = b.tier and no a.explicitNS and no b.explicitNS
	not collisionsPass[Normal] implies (no Entry.cmds and no VendoredChild.vcmds)
}

pred noJunk {
	PhysDir = Entry.phys
	ModID = Entry.mod + VendoredChild.vmod
	AliasID in Entry.explicitNS + VendoredChild.vexplicit
	VendoredChild = Entry.vendored
	CmdName = Entry.cmds + VendoredChild.vcmds
}
