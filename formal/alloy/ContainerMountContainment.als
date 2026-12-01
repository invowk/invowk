// SPDX-License-Identifier: MPL-2.0
//
// Container 3-tier mount containment and workdir mapping.
//
// Models how ResolveContainerMountPlan (internal/runtime/container_mounts.go)
// resolves workspace_mount, custom volumes, and container workdir under the
// 3-tier MountTrustTier containment policy:
//   - TierContained (Layer 1: vendored, remote, ~/.invowk/cmds, provisioned):
//     ceilings = {physInvowkDir}; host mounts must stay inside the module root.
//   - TierLocalCwd (Layer 2: <cwd>/invowkfile.cue and <cwd>/<m>.invowkmod):
//     ceilings = {physInvowkDir} + optional physCeiling (<cwd>).
//   - TierInclude (Layer 3: configured includes):
//     ceilings = {physInvowkDir} + optional physCeiling (workspace_root).
//
// Volume sources are classified as:
//   - VolNamed:    Docker/Podman named volume (always allowed; never maps host workdir).
//   - VolAbsolute: absolute host path (always denied for *.invowkmod modules;
//                  allowed for plain root invowkfiles).
//   - VolRelative: relative host path resolved from invowkDir via
//                  normalizeExistingOrParent (must stay physically inside ceilings).
//
// Container workdir mapping (resolveContainerWorkDirTarget):
//   1. If workspace_mount is enabled and effectiveWorkDir resolves physically
//      inside physWorkspaceRoot -> /workspace[/rel].
//   2. Else if effectiveWorkDir resolves physically inside an accepted host
//      volume -> <vol.ContainerTarget>[/rel].
//   3. Else if effectiveWorkDir is the default workdir: omit -w when workspace
//      mount is disabled; refuse (ErrContainerWorkDirNotMounted) otherwise.
//   4. Else if rawWorkDir is an explicit container-only path ("/..." that is
//      not an existing host path) -> forward cleaned container path.
//   5. Else -> refuse (ErrContainerWorkDirNotMounted).
//
// Bounded resolution: links resolve up to 2 hops (chainsWithinTwo); cycles and
// dangling links resolve to none. In golden vectors, Link.kind is fixed to
// SymKind; Windows junctions are covered by witness commands, the rapid
// property (when host supports junctions), and platform-gated tests.
//
// Correspondence (checked by `scripts/formal.py correspondence`):
//
// | model element | Go symbol | file | binding | abstraction |
// |---|---|---|---|---|
// | planAccepted | ResolveContainerMountPlan | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | top-level entry point extracting invowkDir from ModulePath or dir(FilePath) and delegating to resolveContainerMountPlanForDir; nil/missing-runtime-config error paths and ModulePath vs FilePath parent derivation (golden puts invowkfile inside ModulePath) are outside ContainerMountContainment |
// | planAccepted | resolveContainerMountPlanForDir | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | orchestrates ceilings, workspace mount, volumes, and container workdir; resolveMountCeilings I/O error forwarding, readonly :ro formatting, %w/%v wrapping, and ContainerMountPlan DTO metadata are outside ContainerMountContainment |
// | effectiveTier | ExecutionContext.effectiveMountTrustTier | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | explicit MountTrustTier else TierContained for modules and TierLocalCwd for root invowkfiles |
// | resolvedCeilings | resolveMountCeilings | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | physical invowkDir plus optional physical MountCeiling for TierLocalCwd and TierInclude; TierContained ignores MountCeiling; normalizeExistingOrParent OS/filesystem error branches and %w/%v wrapping are unmodelled I/O error paths |
// | workspaceAccepted | resolveWorkspaceMountHostRoot | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | WsModeInvowkfile uses physInvowkDir; WsModeWorkdir resolves effectiveWD physically and checks ceilings unless WdCLIOverride; container-only raw workdir is rejected for non-CLI WsModeWorkdir; normalizeExistingOrParent OS/filesystem error branches, container-only osPathExists guard, and %w/%v wrapping are outside ContainerMountContainment |
// | volumesAccepted | resolveContainerVolumes | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | VolNamed accepted; VolAbsolute rejected when isModule; VolRelative resolved physically and checked against ceilings; volume spec validation %w/%v error wrapping, RawSpec/Options DTO fields, and I/O normalizeExistingOrParent fallbacks are outside ContainerMountContainment |
// | classifyVol | classifyVolumeSource | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | classifies source into VolNamed, VolRelative, or VolAbsolute; Windows drive-letter and backslash volume-source syntax branches are platform-specific outside Linux ContainerMountContainment replays |
// | inAnyTree | pathWithinAny | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | checks physical containment against any ceiling root |
// | workdirOutcome | resolveContainerWorkDirTarget | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | maps physical workdir into /workspace or accepted host volume, omits -w on default+disabled workspace, allows container-only missing path, and refuses unmounted host paths; multi-volume loop control, non-root host-existence check, and %w/%v error wrapping are outside ContainerMountContainment |
// | rawWD | rawEffectiveWorkDir | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | selects raw workdir string matching the effective workdir precedence source |
// | isContainerOnly | isExplicitContainerOnlyRawWorkDir | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | slash-prefixed container-only path classifier; Windows drive-letter and UNC host-path syntax branches are platform-specific outside Linux ContainerMountContainment replays |
// | hostExists | osPathExists | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | Lstat existence check distinguishing unmounted host slash-paths from container-only paths |
// | effectiveTier | MountTrustTier.Validate | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors | validates contained, local-cwd, include, and empty default; InvalidMountTrustTierError.Value field payload is diagnostic error metadata outside ContainerMountContainment |
// | planAccepted | ContainerMountPlan.Validate | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | validates populated WorkspaceHostRoot, WorkspaceTarget, volumes, and WorkDir |
// | volumesAccepted | ResolvedContainerVolume.Validate | internal/runtime/container_mounts.go | TestContainerMountContainment_GoldenVectors, TestContainerMountContainment_Property | validates RawSpec, ResolvedSpec, optional HostPath, and ContainerTarget; DTO subfield validation ordering and error forwarding inside ResolvedContainerVolume.Validate are outside ContainerMountContainment |
// | policyContained | - | formal/alloy/ContainerMountContainment.als | TestContainerMountContainment_Property | independent containment policy: accepted mounts stay within tier ceilings, modules never admit absolute volumes, and workdirs never forward unmounted host paths |

module ContainerMountContainment

abstract sig Bool {}
one sig True, False extends Bool {}

abstract sig LinkKind {}
one sig SymKind, JunKind extends LinkKind {}

// Filesystem tree rooted at Root. MissingOutside represents the resolved
// target path of a dangling symlink under Root (outside every mount ceiling).
abstract sig Node {
	parent: lone Dir
}
sig Dir extends Node {}
sig Link extends Node {
	tgt: lone Node,   // no tgt = dangling link
	kind: one LinkKind
}
one sig Root extends Dir {}
one sig MissingOutside extends Node {}

fact treeShape {
	no Root.parent
	MissingOutside.parent = Root
	all n: Node - Root | one n.parent
	all n: Node | n not in n.^parent
	Root in Node.*parent or one Node
}

fact chainsWithinTwo {
	all l: Link | (l.tgt in Link and l not in l.^tgt) implies no l.tgt.tgt.tgt
}

fun physTarget[n: Node]: lone Node {
	n not in Link => n
	else (n in n.^tgt => none
	      else (no n.tgt => MissingOutside
	            else (n.tgt in Link => (no n.tgt.tgt implies MissingOutside else n.tgt.tgt) else n.tgt)))
}

pred inTree[d: Node, n: Node] { d in n.*parent }

pred inAnyTree[roots: set Dir, n: Node] {
	some r: roots | inTree[r, n]
}

// ---------------------------------------------------------------------------
// Trust tiers, workspace mount, workdir, and volumes

abstract sig TrustTier {}
one sig TierContained, TierLocalCwd, TierInclude extends TrustTier {}

abstract sig WsRootMode {}
one sig WsModeInvowkfile, WsModeWorkdir extends WsRootMode {}

abstract sig WorkdirSource {}
one sig WdDefault, WdConfig, WdCLIOverride extends WorkdirSource {}

abstract sig WorkdirSyntax {}
one sig WdSyntaxDefault, WdSyntaxHostNode, WdSyntaxContainerOnly extends WorkdirSyntax {}

abstract sig VolKind {}
one sig VolNamed, VolRelative, VolAbsolute extends VolKind {}

sig Vol {
	kind: one VolKind,
	hostNode: lone Node
}

fact volShape {
	all v: Vol | v.kind = VolNamed implies no v.hostNode
	all v: Vol | v.kind != VolNamed implies one v.hostNode
}

one sig Ctx {
	isModule: one Bool,
	explicitTier: lone TrustTier,
	invowkDir: one Dir,
	ceilingNode: lone Node,
	wsEnabled: one Bool,
	wsRootMode: one WsRootMode,
	wdSource: one WorkdirSource,
	wdSyntax: one WorkdirSyntax,
	wdNode: lone Node
}

fact ctxShape {
	Ctx.invowkDir != Root
	Ctx.wdSource = WdDefault iff Ctx.wdSyntax = WdSyntaxDefault
	Ctx.wdSyntax = WdSyntaxHostNode iff one Ctx.wdNode
	Ctx.wdSource = WdCLIOverride implies Ctx.wdSyntax = WdSyntaxHostNode
}

// ---------------------------------------------------------------------------
// Check modes: Normal is production code; mutants each drop one security check.

abstract sig CheckMode {}
one sig
	Normal,
	MutantAllowContainedCeiling,
	MutantSkipMountCeilingCheck,
	MutantAllowModuleAbsVol,
	MutantLexicalContainment,
	MutantForwardUnmountedWorkdir,
	MutantDefaultModuleLocalCwd
extends CheckMode {}

// ---------------------------------------------------------------------------
// Implementation transcription

fun effectiveTier[mode: CheckMode]: one TrustTier {
	some Ctx.explicitTier => Ctx.explicitTier
	else (
		(Ctx.isModule = True and mode != MutantDefaultModuleLocalCwd) => TierContained
		else TierLocalCwd
	)
}

fun resolvedCeilings[mode: CheckMode]: set Dir {
	let physInv = Ctx.invowkDir,
	    tier = effectiveTier[mode],
	    cTarget = (some Ctx.ceilingNode implies physTarget[Ctx.ceilingNode] else none),
	    cDir = (cTarget in Dir implies cTarget else none) |
	(tier = TierContained and mode != MutantAllowContainedCeiling) => physInv
	else (physInv + cDir)
}

pred ceilingDefined[mode: CheckMode] {
	let tier = effectiveTier[mode] |
	(tier = TierContained and mode != MutantAllowContainedCeiling) or
	no Ctx.ceilingNode or
	(some physTarget[Ctx.ceilingNode] and physTarget[Ctx.ceilingNode] in Dir)
}

pred nodeWithin[roots: set Dir, n: Node, mode: CheckMode] {
	mode = MutantLexicalContainment => inAnyTree[roots, n]
	else (some physTarget[n] and inAnyTree[roots, physTarget[n]])
}

// Workspace mount host root resolution.
pred workspaceAccepted[mode: CheckMode] {
	Ctx.wsEnabled = False
	or Ctx.wsRootMode = WsModeInvowkfile
	or (
		// WsModeWorkdir:
		not (Ctx.wdSource != WdCLIOverride and Ctx.wdSyntax = WdSyntaxContainerOnly)
		and (
			Ctx.wdSyntax = WdSyntaxDefault implies (
				Ctx.wdSource = WdCLIOverride or mode = MutantSkipMountCeilingCheck or inAnyTree[resolvedCeilings[mode], Ctx.invowkDir]
			)
			else (
				some Ctx.wdNode
				and some physTarget[Ctx.wdNode]
				and (Ctx.wdSource = WdCLIOverride or mode = MutantSkipMountCeilingCheck or nodeWithin[resolvedCeilings[mode], Ctx.wdNode, mode])
			)
		)
	)
}

fun workspacePhysRoot: lone Node {
	Ctx.wsEnabled = False => none
	else (Ctx.wsRootMode = WsModeInvowkfile => Ctx.invowkDir
	      else (Ctx.wdSyntax = WdSyntaxDefault => Ctx.invowkDir
	            else physTarget[Ctx.wdNode]))
}

// Volume resolution.
fun classifyVol[v: Vol]: one VolKind { v.kind }

pred volAccepted[v: Vol, mode: CheckMode] {
	classifyVol[v] = VolNamed
	or (classifyVol[v] = VolAbsolute and (Ctx.isModule = False or mode = MutantAllowModuleAbsVol))
	or (classifyVol[v] = VolRelative and (
		some physTarget[v.hostNode]
		and (mode = MutantSkipMountCeilingCheck or nodeWithin[resolvedCeilings[mode], v.hostNode, mode])
	))
}

pred volumesAccepted[mode: CheckMode] {
	all v: Vol | volAccepted[v, mode]
}

// Container workdir mapping outcomes.
abstract sig WorkdirOutcome {}
one sig WdOmitted, WdMappedWorkspace, WdMappedVolume, WdContainerOnly, WdForwardedUnmounted, WdRejected extends WorkdirOutcome {}

fun effectivePhysWD: lone Node {
	Ctx.wdSyntax = WdSyntaxDefault => Ctx.invowkDir
	else (Ctx.wdSyntax = WdSyntaxHostNode => physTarget[Ctx.wdNode]
	      else none)
}

pred isContainerOnly[s: WorkdirSyntax] { s = WdSyntaxContainerOnly }

pred hostExists[n: lone Node] { some physTarget[n] }

fun rawWD: one WorkdirSyntax { Ctx.wdSyntax }

pred workdirMapsToWorkspace {
	Ctx.wsEnabled = True
	some workspacePhysRoot
	some effectivePhysWD
	inTree[workspacePhysRoot, effectivePhysWD]
}

pred workdirMapsToVolume[mode: CheckMode] {
	not workdirMapsToWorkspace
	some effectivePhysWD
	some v: Vol | (
		volAccepted[v, mode]
		and v.kind != VolNamed
		and some physTarget[v.hostNode]
		and inTree[physTarget[v.hostNode], effectivePhysWD]
	)
}

fun workdirOutcome[mode: CheckMode]: one WorkdirOutcome {
	workdirMapsToWorkspace => WdMappedWorkspace
	else workdirMapsToVolume[mode] => WdMappedVolume
	else (Ctx.wdSource = WdDefault and Ctx.wsEnabled = False) => WdOmitted
	else (isContainerOnly[rawWD] and not hostExists[Ctx.wdNode]) => WdContainerOnly
	else (mode = MutantForwardUnmountedWorkdir) => WdForwardedUnmounted
	else WdRejected
}

pred planAccepted[mode: CheckMode] {
	ceilingDefined[mode]
	and workspaceAccepted[mode]
	and volumesAccepted[mode]
	and workdirOutcome[mode] != WdRejected
}

// ---------------------------------------------------------------------------
// Independent containment policy predicates

// Every accepted non-CLI workspace mount and every accepted relative volume
// resolves physically within the tier's true ceiling.
fun trueCeilings: set Dir {
	let tier = (some Ctx.explicitTier implies Ctx.explicitTier else (Ctx.isModule = True implies TierContained else TierLocalCwd)),
	    cDir = (some Ctx.ceilingNode and physTarget[Ctx.ceilingNode] in Dir implies physTarget[Ctx.ceilingNode] else none) |
	tier = TierContained => Ctx.invowkDir else (Ctx.invowkDir + cDir)
}

pred policyContained[mode: CheckMode] {
	planAccepted[mode] implies (
		// Non-CLI workspace mount stays physically inside trueCeilings
		((Ctx.wsEnabled = True and Ctx.wsRootMode = WsModeWorkdir and Ctx.wdSource != WdCLIOverride and Ctx.wdSyntax = WdSyntaxHostNode) implies (
			some physTarget[Ctx.wdNode] and inAnyTree[trueCeilings, physTarget[Ctx.wdNode]]
		))
		// Every relative volume stays physically inside trueCeilings
		and (all v: Vol | v.kind = VolRelative implies (
			some physTarget[v.hostNode] and inAnyTree[trueCeilings, physTarget[v.hostNode]]
		))
		// Modules never accept absolute host volumes
		and (Ctx.isModule = True implies (no v: Vol | v.kind = VolAbsolute))
		// Workdir never forwards an unmounted host path
		and workdirOutcome[mode] != WdForwardedUnmounted
	)
}

pred propMountsWithinCeiling[mode: CheckMode] {
	planAccepted[mode] implies (
		((Ctx.wsEnabled = True and Ctx.wsRootMode = WsModeWorkdir and Ctx.wdSource != WdCLIOverride and Ctx.wdSyntax = WdSyntaxHostNode) implies (
			some physTarget[Ctx.wdNode] and inAnyTree[trueCeilings, physTarget[Ctx.wdNode]]
		))
		and (all v: Vol | v.kind = VolRelative implies (
			some physTarget[v.hostNode] and inAnyTree[trueCeilings, physTarget[v.hostNode]]
		))
	)
}

pred propModuleDeniesAbsoluteVolume[mode: CheckMode] {
	(Ctx.isModule = True and some v: Vol | v.kind = VolAbsolute) implies not volumesAccepted[mode]
}

pred propContainedStrict[mode: CheckMode] {
	(effectiveTier[mode] = TierContained and planAccepted[mode]) implies (
		all v: Vol | v.kind = VolRelative implies (
			some physTarget[v.hostNode] and inTree[Ctx.invowkDir, physTarget[v.hostNode]]
		)
	)
}

pred propModuleDefaultContained[mode: CheckMode] {
	(Ctx.isModule = True and no Ctx.explicitTier) implies effectiveTier[mode] = TierContained
}

pred propWorkdirMountedOrExplicitContainer[mode: CheckMode] {
	planAccepted[mode] implies workdirOutcome[mode] in (WdOmitted + WdMappedWorkspace + WdMappedVolume + WdContainerOnly)
}

// ---------------------------------------------------------------------------
// Antecedents and witnesses

pred anteMounts {
	planAccepted[Normal]
	and some v: Vol | v.kind = VolRelative
}
pred anteModuleAbsVol {
	Ctx.isModule = True and some v: Vol | v.kind = VolAbsolute
}
pred anteContainedStrict {
	effectiveTier[Normal] = TierContained
	and planAccepted[Normal]
	and some v: Vol | v.kind = VolRelative
}
pred anteModuleDefault { Ctx.isModule = True and no Ctx.explicitTier }
pred anteWorkdir { planAccepted[Normal] }

pred witTierContained { effectiveTier[Normal] = TierContained and planAccepted[Normal] }
pred witTierLocalCwd { effectiveTier[Normal] = TierLocalCwd and some Ctx.ceilingNode and planAccepted[Normal] and some v: Vol | v.kind = VolRelative and not inTree[Ctx.invowkDir, physTarget[v.hostNode]] }
pred witTierInclude { effectiveTier[Normal] = TierInclude and some Ctx.ceilingNode and planAccepted[Normal] }
pred witCLIBypass { Ctx.wdSource = WdCLIOverride and Ctx.wsEnabled = True and Ctx.wsRootMode = WsModeWorkdir and planAccepted[Normal] and not inAnyTree[trueCeilings, physTarget[Ctx.wdNode]] }
pred witWorkdirMappedToVolume { planAccepted[Normal] and workdirOutcome[Normal] = WdMappedVolume }
pred witWorkdirOmitted { planAccepted[Normal] and workdirOutcome[Normal] = WdOmitted }
pred witWorkdirContainerOnly { planAccepted[Normal] and workdirOutcome[Normal] = WdContainerOnly }
pred witSymlinkEscapeDenied { some v: Vol | v.kind = VolRelative and inTree[Ctx.invowkDir, v.hostNode] and not inAnyTree[trueCeilings, physTarget[v.hostNode]] and not volAccepted[v, Normal] }
pred witJunction { some l: Link | l.kind = JunKind }
pred witRootAbsVolAccepted { Ctx.isModule = False and some v: Vol | v.kind = VolAbsolute and planAccepted[Normal] }

// ---------------------------------------------------------------------------
// Golden-vector support. Commands live in formal/manifest.toml.

one sig Decisions {
	dTier: one TrustTier,
	dCeilingDefined: one Bool,
	dWorkspaceAccepted: one Bool,
	dVolumesAccepted: one Bool,
	dPlanAccepted: one Bool,
	dWorkdirOutcome: one WorkdirOutcome
}

pred goldenDecisions {
	Decisions.dTier = effectiveTier[Normal]
	Decisions.dCeilingDefined = (ceilingDefined[Normal] implies True else False)
	Decisions.dWorkspaceAccepted = (workspaceAccepted[Normal] implies True else False)
	Decisions.dVolumesAccepted = (volumesAccepted[Normal] implies True else False)
	Decisions.dPlanAccepted = (planAccepted[Normal] implies True else False)
	Decisions.dWorkdirOutcome = workdirOutcome[Normal]
}

// goldenScenario keeps the tree bounded and fixes Link.kind = SymKind (junctions
// are covered by witJunction, rapid, and platform-gated tests) so materialised
// fstree replay stays compact and fast.
pred goldenScenario {
	// Ctx.invowkDir sits directly under Root, or inside one parent dir under Root.
	Ctx.invowkDir.parent = Root or Ctx.invowkDir.parent.parent = Root
	// All other non-Root Dirs sit directly under Root or under Ctx.invowkDir.
	all d: Dir - Root - Ctx.invowkDir | d.parent = Root or d.parent = Ctx.invowkDir
	// Links sit inside Ctx.invowkDir, use SymKind, and target a non-Root Dir (or dangle).
	all l: Link | l.parent = Ctx.invowkDir and l.kind = SymKind and (no l.tgt or l.tgt in (Dir - Root))
	// Irrelevant wsRootMode when workspace mount is disabled.
	Ctx.wsEnabled = False implies Ctx.wsRootMode = WsModeInvowkfile
	// Ceiling node, when set, is a non-Root Dir distinct from invowkDir (only when explicitTier is LocalCwd or Include).
	some Ctx.ceilingNode implies (Ctx.explicitTier in (TierLocalCwd + TierInclude) and Ctx.ceilingNode in (Dir - Root - Ctx.invowkDir))
	// Avoid duplicating default tier with explicit equivalent tier on the same isModule value.
	Ctx.isModule = True implies Ctx.explicitTier != TierContained
	Ctx.isModule = False implies Ctx.explicitTier != TierLocalCwd
	// Workdir node is a non-Root Dir or Link; CLIOverride only matters for WsModeWorkdir.
	some Ctx.wdNode implies Ctx.wdNode in (Dir - Root + Link)
	(Ctx.wsEnabled = False or Ctx.wsRootMode = WsModeInvowkfile) implies Ctx.wdSource != WdCLIOverride
	Ctx.wdSource = WdCLIOverride implies Vol.kind = VolNamed
	(Ctx.wsEnabled = True and Ctx.wsRootMode = WsModeWorkdir and Ctx.wdSyntax = WdSyntaxContainerOnly) implies Vol.kind = VolNamed
	// Volume hostNode is a non-Root Dir or Link. When isModule = True and VolAbsolute, it is
	// unconditionally rejected regardless of hostNode, so pin hostNode to invowkDir.
	all v: Vol | some v.hostNode implies v.hostNode in (Dir - Root + Link)
	all v: Vol | (Ctx.isModule = True and v.kind = VolAbsolute) implies v.hostNode = Ctx.invowkDir
}

pred noJunk {
	Node = Root + MissingOutside + Ctx.invowkDir.*parent + Ctx.ceilingNode + Ctx.wdNode + Vol.hostNode + (Ctx.wdNode + Vol.hostNode).tgt
	Link in Ctx.wdNode + Vol.hostNode
	some Vol
}
