// SPDX-License-Identifier: MPL-2.0
//
// TUI server network exposure decision matrix.
//
// Models the 13-row exposure decision matrix (SelectTUIExposure /
// selectTUIExposure in internal/containerplan/tuiexposure.go), the exposure plan
// validation invariants (TUIExposurePlan.Validate), and the corresponding
// server bind plan (tuiserver.BindPlan in internal/tuiserver/bindplan.go).
//
// Every interactive command execution maps engine and sandbox facts
// (TUINetworkFacts) plus the user opt-in (container.tui_server_bind:
// "all-interfaces") to one of three plan kinds:
//   - PlanNarrow:  binds 127.0.0.1 first, plus at most one verified host route
//                  (Docker bridge gateway on row 8), never 0.0.0.0.
//   - PlanWide:    binds 0.0.0.0 only when allowAllInterfaces is explicitly set
//                  and the selected row is in optInRows.
//   - PlanRefused: binds no address, sets no dial host, and forwards no port.
//
// The 13 rows are evaluated top-to-bottom (first match wins):
//   1. RowHostRuntime        (!container) -> Narrow (127.0.0.1)
//   2. RowFlatpakNoNetwork   (Flatpak && !FlatpakNetwork) -> Refused (never widened)
//   3. RowRemoteEngine       (RemoteEndpoint) -> Restorable (Wide / Refused)
//   4. RowQueryFailed        (QueryError != nil) -> Restorable
//   5. RowSnap               (Sandbox == Snap) -> Restorable
//   6. RowDockerDesktop      (Docker && DockerDesktop) -> Wide if opt-in, else Narrow
//   7. RowDockerRootless     (Docker && Rootless) -> Restorable
//   8. RowPodmanRootful      (Docker && PodmanBackend) -> Restorable [row 9]
//   9. RowDockerBridge       (Docker && valid local IPv4 gateway) -> Narrow [row 8]
//  10. RowPodmanRootful      (Podman && !Rootless) -> Restorable [row 9]
//  11. RowPodmanPersistent   (Podman && PersistentTarget) -> Restorable [row 10]
//  12. RowPodmanPasta        (Podman && PastaAvailable) -> Narrow + pasta [row 11]
//  13. RowPodmanNoPasta      (Podman) -> Restorable [row 12]
//  14. RowUnknown            (default) -> Restorable [row 13]
//
// Notice that Docker+PodmanBackend (evaluated before DockerBridge) maps to
// RowPodmanRootful (row 9), preventing a Docker-CLI-to-rootful-Podman setup from
// mistakenly selecting a Docker bridge route.
//
// Correspondence (checked by `scripts/formal.py correspondence`):
//
// | model element | Go symbol | file | binding | abstraction |
// |---|---|---|---|---|
// | rowSelected | SelectTUIExposure | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | top-level entry point wrapping selectTUIExposure; constructor-error fail-closed fallback (cannot fire on valid row outputs) is outside the model |
// | rowSelected | selectTUIExposure | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | exact 13-row top-to-bottom priority cascade over TUINetworkFacts and allowAllInterfaces; refused reason prose and warning message text are outside the model; engine-tag prefixes on disjoint engine-specific facts (DockerDesktop, PodmanBackend, BridgeGateway, PersistentTarget, PastaAvailable) are already partitioned by TUIExposureMatrix facts |
// | planKindImpl | NewTUIExposurePlanNarrow | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | PlanNarrow constructor; slice cloning and invalid-constructor error wrapping are outside the model |
// | planKindImpl | NewTUIExposurePlanWide | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | PlanWide constructor via wideTUIPlan; warning message text is outside the model |
// | planKindImpl | wideTUIPlan | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | selects host.containers.internal for Podman and host.docker.internal otherwise; warning string formatting is outside the model |
// | planKindImpl | NewTUIExposurePlanRefused | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | PlanRefused constructor; refusal message text is outside the model |
// | planValidImpl | TUIExposurePlan.Validate | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | enforces kind-specific invariants and enum bounds; multi-line message rejection and dialHost hostname validation are outside the model; redundant field re-validation and error-message formatting wrappers inside TUIExposurePlan.Validate are outside TUIExposureMatrix |
// | planValidImpl | TUIExposurePlan.validateNarrow | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | narrowRows membership, loopback first, bridge 2-addr vs 1-addr shape, no unspecified, dialHost required, pasta only on row 11; non-loopback IPv6 error path ordering in validateNarrow is outside TUIExposureMatrix IPv4 address facts |
// | planValidImpl | TUIExposurePlan.validateWide | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | optInRows membership, empty bindAddrs, no pastaForward, non-empty dialHost; warning/refusal text checks are outside the model |
// | planValidImpl | TUIExposurePlan.validateRefused | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | refusedRows membership, empty bindAddrs, empty dialHost, no pastaForward; refusal/warning text checks are outside the model |
// | planKindImpl | TUIExposurePlan.RefusalError | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | returns non-nil *TUIExposureRefusedError iff kind = PlanRefused; TUIExposureRefusedError.Row is diagnostic error struct metadata outside TUIExposureMatrix; bindings check errors.Is(ErrTUIExposureRefused) and Error() |
// | Facts | TUINetworkFacts.Validate | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | enum validity of Engine and Sandbox |
// | Facts | TUIEngineKind.Validate | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | EngineUnknown, EngineDocker, EnginePodman; invalid string rejection is outside the model |
// | Facts | TUISandboxKind.Validate | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | SandboxNone, SandboxFlatpak, SandboxSnap; invalid string rejection is outside the model |
// | Row | TUIPlanRow.Validate | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | bounds 1..13; out-of-range error formatting is outside the model |
// | PlanKind | TUIPlanKind.Validate | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | PlanNarrow, PlanWide, PlanRefused; invalid string rejection is outside the model |
// | planValidImpl | TUIExposureMessage.Validate | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | single-line message check; CR/LF error path is covered by unit tests |
// | dialHostImpl | gatewayDialHost | internal/containerplan/tuiexposure.go | TestTUIExposureMatrix_GoldenVectors | IPv4 gateway literal as dial host; unreachable HostServiceAddress validation fallback is outside the model |
// | bindAddrsImpl | NewBindPlan | internal/tuiserver/bindplan.go | TestTUIExposureMatrix_GoldenVectors | restricted server bind plan for PlanNarrow: 127.0.0.1 first plus optional verified gateway; duplicate/IPv6/unspecified rejection covered by unit tests |
// | bindAddrsImpl | WildcardBindPlan | internal/tuiserver/bindplan.go | TestTUIExposureMatrix_GoldenVectors | wildcard 0.0.0.0 server bind plan for PlanWide |
// | bindAddrsImpl | LoopbackBindPlan | internal/tuiserver/bindplan.go | TestTUIExposureMatrix_GoldenVectors | default loopback-only server bind plan for host runtime (row 1) |
// | serverBindAgreesWithExposure | BindPlan.Validate | internal/tuiserver/bindplan.go | TestTUIExposureMatrix_GoldenVectors | enforces wildcard-has-no-addrs and restricted-starts-with-loopback; InvalidBindPlanError.Reason text and unexported zero-construction struct invariants (unreachable via public tuiserver constructors) are outside TUIExposureMatrix |
// | serverBindAgreesWithExposure | BindPlan.IsWildcard | internal/tuiserver/bindplan.go | TestTUIExposureMatrix_GoldenVectors | true iff PlanWide |
// | serverBindAgreesWithExposure | BindPlan.Addresses | internal/tuiserver/bindplan.go | TestTUIExposureMatrix_GoldenVectors | returns [0.0.0.0] for PlanWide, [127.0.0.1, ...] for PlanNarrow |

module TUIExposureMatrix

abstract sig Bool {}
one sig True, False extends Bool {}

abstract sig SandboxKind {}
one sig SandboxNone, SandboxFlatpak, SandboxSnap extends SandboxKind {}

abstract sig EngineKind {}
one sig EngineUnknown, EngineDocker, EnginePodman extends EngineKind {}

abstract sig GatewayKind {}
one sig GwNone, GwUnspecified, GwLoopback, GwValidIPv4 extends GatewayKind {}

abstract sig Row {}
one sig
	RowHostRuntime,
	RowFlatpakNoNetwork,
	RowRemoteEngine,
	RowQueryFailed,
	RowSnap,
	RowDockerDesktop,
	RowDockerRootless,
	RowDockerBridge,
	RowPodmanRootful,
	RowPodmanPersistent,
	RowPodmanPasta,
	RowPodmanNoPasta,
	RowUnknown
extends Row {}

abstract sig PlanKind {}
one sig PlanNarrow, PlanWide, PlanRefused extends PlanKind {}

abstract sig DialHost {}
one sig DialLoopback, DialGateway, DialDockerAlias, DialPodmanAlias extends DialHost {}

abstract sig BindAddr {}
one sig AddrLoopback, AddrGateway, AddrWildcard extends BindAddr {}

one sig Facts {
	container: one Bool,
	sandbox: one SandboxKind,
	flatpakNetwork: one Bool,
	queryError: one Bool,
	engine: one EngineKind,
	remoteEndpoint: one Bool,
	dockerDesktop: one Bool,
	rootless: one Bool,
	pastaAvailable: one Bool,
	persistentTarget: one Bool,
	bridgeGateway: one GatewayKind,
	gatewayLocal: one Bool,
	podmanBackend: one Bool,
	allowAllInterfaces: one Bool
}

// ---------------------------------------------------------------------------
// Selection modes: NormalMode is the production implementation; the remaining
// modes are rejecting mutants that weaken one guard or priority edge.

abstract sig SelectMode {}
one sig
	NormalMode,
	MutantFlatpakOptIn,
	MutantWideWithoutOptIn,
	MutantWidenVerifiedNarrow,
	MutantBridgeBeforePodmanBackend,
	MutantNarrowWildcard,
	MutantRefusedLoopback,
	MutantSkipHostRuntime
extends SelectMode {}

// ---------------------------------------------------------------------------
// Matrix row sets (matching narrowRows, optInRows, refusedRows in tuiexposure.go)

fun narrowRows: set Row {
	RowHostRuntime + RowDockerDesktop + RowDockerBridge + RowPodmanPasta
}

fun optInRows: set Row {
	RowRemoteEngine + RowQueryFailed + RowSnap + RowDockerDesktop + RowDockerRootless
	+ RowPodmanRootful + RowPodmanPersistent + RowPodmanNoPasta + RowUnknown
}

fun refusedRows: set Row {
	RowFlatpakNoNetwork + RowRemoteEngine + RowQueryFailed + RowSnap + RowDockerRootless
	+ RowPodmanRootful + RowPodmanPersistent + RowPodmanNoPasta + RowUnknown
}

// ---------------------------------------------------------------------------
// Implementation transcription (selectTUIExposure + plan constructors + Validate)

pred gatewaySelectable {
	Facts.engine = EngineDocker
	Facts.bridgeGateway = GwValidIPv4
	Facts.gatewayLocal = True
}

fun rowSelected[mode: SelectMode]: one Row {
	(mode != MutantSkipHostRuntime and Facts.container = False) => RowHostRuntime
	else (Facts.container = True and Facts.sandbox = SandboxFlatpak and Facts.flatpakNetwork = False) => RowFlatpakNoNetwork
	else (Facts.remoteEndpoint = True) => RowRemoteEngine
	else (Facts.queryError = True) => RowQueryFailed
	else (Facts.sandbox = SandboxSnap) => RowSnap
	else (Facts.engine = EngineDocker and Facts.dockerDesktop = True) => RowDockerDesktop
	else (Facts.engine = EngineDocker and Facts.rootless = True) => RowDockerRootless
	else (mode = MutantBridgeBeforePodmanBackend and gatewaySelectable) => RowDockerBridge
	else (Facts.engine = EngineDocker and Facts.podmanBackend = True) => RowPodmanRootful
	else (gatewaySelectable) => RowDockerBridge
	else (Facts.engine = EnginePodman and Facts.rootless = False) => RowPodmanRootful
	else (Facts.engine = EnginePodman and Facts.persistentTarget = True) => RowPodmanPersistent
	else (Facts.engine = EnginePodman and Facts.pastaAvailable = True) => RowPodmanPasta
	else (Facts.engine = EnginePodman) => RowPodmanNoPasta
	else RowUnknown
}

fun planKindImpl[mode: SelectMode]: one PlanKind {
	let r = rowSelected[mode] |
	(r = RowFlatpakNoNetwork) => (
		(mode = MutantFlatpakOptIn and Facts.allowAllInterfaces = True) => PlanWide else PlanRefused
	)
	else (r in (RowHostRuntime + RowDockerBridge + RowPodmanPasta)) => (
		(mode = MutantWidenVerifiedNarrow and Facts.allowAllInterfaces = True) => PlanWide else PlanNarrow
	)
	else (r = RowDockerDesktop) => (
		(Facts.allowAllInterfaces = True or mode = MutantWideWithoutOptIn) => PlanWide else PlanNarrow
	)
	else (
		(Facts.allowAllInterfaces = True or mode = MutantWideWithoutOptIn) => PlanWide else PlanRefused
	)
}

fun bindAddrsImpl[mode: SelectMode]: set BindAddr {
	let k = planKindImpl[mode], r = rowSelected[mode] |
	(k = PlanNarrow) => (
		AddrLoopback
		+ (r = RowDockerBridge implies AddrGateway else none)
		+ (mode = MutantNarrowWildcard implies AddrWildcard else none)
	)
	else (k = PlanWide) => AddrWildcard
	else (mode = MutantRefusedLoopback implies AddrLoopback else none)
}

fun pastaForwardImpl[mode: SelectMode]: one Bool {
	(planKindImpl[mode] = PlanNarrow and rowSelected[mode] = RowPodmanPasta) implies True else False
}

fun dialHostImpl[mode: SelectMode]: lone DialHost {
	let k = planKindImpl[mode], r = rowSelected[mode] |
	(k = PlanRefused) => none
	else (k = PlanWide) => (Facts.engine = EnginePodman implies DialPodmanAlias else DialDockerAlias)
	else (r = RowDockerDesktop) => DialDockerAlias
	else (r = RowDockerBridge) => DialGateway
	else DialLoopback
}

pred planValidImpl[mode: SelectMode] {
	let r = rowSelected[mode],
	    k = planKindImpl[mode],
	    addrs = bindAddrsImpl[mode],
	    dial = dialHostImpl[mode],
	    pasta = pastaForwardImpl[mode] |
	(k = PlanNarrow implies (
		r in narrowRows
		and AddrLoopback in addrs
		and AddrWildcard not in addrs
		and (r = RowDockerBridge iff AddrGateway in addrs)
		and some dial
		and (pasta = True iff r = RowPodmanPasta)
	))
	and (k = PlanWide implies (
		r in optInRows
		and addrs = AddrWildcard
		and pasta = False
		and dial in (DialDockerAlias + DialPodmanAlias)
	))
	and (k = PlanRefused implies (
		r in refusedRows
		and no addrs
		and pasta = False
		and no dial
	))
}

// ---------------------------------------------------------------------------
// Independent security policy predicates (parameterized by SelectMode)

// Flatpak without host networking can never bind a TUI server, even with opt-in.
pred propFlatpakNoNetRefused[mode: SelectMode] {
	(Facts.container = True and Facts.sandbox = SandboxFlatpak and Facts.flatpakNetwork = False) implies (
		planKindImpl[mode] = PlanRefused
		and no bindAddrsImpl[mode]
		and no dialHostImpl[mode]
		and pastaForwardImpl[mode] = False
	)
}

// Every narrow plan binds loopback, never binds 0.0.0.0, and comes from narrowRows.
pred propNarrowLoopbackNoWildcard[mode: SelectMode] {
	planKindImpl[mode] = PlanNarrow implies (
		AddrLoopback in bindAddrsImpl[mode]
		and AddrWildcard not in bindAddrsImpl[mode]
		and rowSelected[mode] in narrowRows
	)
}

// Wildcard 0.0.0.0 binding requires explicit allowAllInterfaces opt-in on an allowed row.
pred propWideRequiresOptIn[mode: SelectMode] {
	planKindImpl[mode] = PlanWide implies (
		Facts.allowAllInterfaces = True
		and rowSelected[mode] in optInRows
		and bindAddrsImpl[mode] = AddrWildcard
	)
}

// Host runtime and verified narrow host routes (bridge, pasta) are never widened.
pred propVerifiedNarrowNeverWidened[mode: SelectMode] {
	rowSelected[mode] in (RowHostRuntime + RowDockerBridge + RowPodmanPasta) implies
		planKindImpl[mode] = PlanNarrow
}

// Host runtime (non-container) always binds loopback only with no forwarding.
pred propHostRuntimeLoopbackOnly[mode: SelectMode] {
	Facts.container = False implies (
		rowSelected[mode] = RowHostRuntime
		and planKindImpl[mode] = PlanNarrow
		and bindAddrsImpl[mode] = AddrLoopback
		and dialHostImpl[mode] = DialLoopback
		and pastaForwardImpl[mode] = False
	)
}

// Docker CLI backed by rootful Podman must select RowPodmanRootful, never DockerBridge.
pred propPodmanBackendNotDockerBridge[mode: SelectMode] {
	(Facts.container = True
	 and not (Facts.sandbox = SandboxFlatpak and Facts.flatpakNetwork = False)
	 and Facts.remoteEndpoint = False
	 and Facts.queryError = False
	 and Facts.sandbox != SandboxSnap
	 and Facts.engine = EngineDocker
	 and Facts.dockerDesktop = False
	 and Facts.rootless = False
	 and Facts.podmanBackend = True)
	implies rowSelected[mode] = RowPodmanRootful
}

// A refused plan binds no addresses, dials no host, and forwards no port.
pred propRefusedBindsNothing[mode: SelectMode] {
	planKindImpl[mode] = PlanRefused implies (
		no bindAddrsImpl[mode]
		and no dialHostImpl[mode]
		and pastaForwardImpl[mode] = False
	)
}

// Every valid plan satisfies TUIExposurePlan.Validate and tuiserver.BindPlan invariants.
pred serverBindAgreesWithExposure[mode: SelectMode] {
	planValidImpl[mode]
	and (planKindImpl[mode] = PlanNarrow implies (AddrLoopback in bindAddrsImpl[mode] and AddrWildcard not in bindAddrsImpl[mode]))
	and (planKindImpl[mode] = PlanWide implies bindAddrsImpl[mode] = AddrWildcard)
}

// ---------------------------------------------------------------------------
// Antecedents and witnesses (non-vacuity)

pred anteFlatpakNoNet {
	Facts.container = True and Facts.sandbox = SandboxFlatpak and Facts.flatpakNetwork = False
	and Facts.allowAllInterfaces = True
}
pred anteNarrow { planKindImpl[NormalMode] = PlanNarrow }
pred anteWide { planKindImpl[NormalMode] = PlanWide }
pred anteVerifiedNarrow { rowSelected[NormalMode] in (RowHostRuntime + RowDockerBridge + RowPodmanPasta) and Facts.allowAllInterfaces = True }
pred anteHostRuntime { Facts.container = False }
pred antePodmanBackend {
	Facts.container = True and Facts.sandbox = SandboxNone and Facts.remoteEndpoint = False
	and Facts.queryError = False and Facts.engine = EngineDocker
	and Facts.dockerDesktop = False and Facts.rootless = False
	and Facts.podmanBackend = True and Facts.bridgeGateway = GwValidIPv4 and Facts.gatewayLocal = True
}
pred anteRefused { planKindImpl[NormalMode] = PlanRefused }

pred witRowHostRuntime { rowSelected[NormalMode] = RowHostRuntime }
pred witRowFlatpakNoNetwork { rowSelected[NormalMode] = RowFlatpakNoNetwork }
pred witRowRemoteEngine { rowSelected[NormalMode] = RowRemoteEngine }
pred witRowQueryFailed { rowSelected[NormalMode] = RowQueryFailed }
pred witRowSnap { rowSelected[NormalMode] = RowSnap }
pred witRowDockerDesktopNarrow { rowSelected[NormalMode] = RowDockerDesktop and planKindImpl[NormalMode] = PlanNarrow }
pred witRowDockerDesktopWide { rowSelected[NormalMode] = RowDockerDesktop and planKindImpl[NormalMode] = PlanWide }
pred witRowDockerRootless { rowSelected[NormalMode] = RowDockerRootless }
pred witRowDockerBridge { rowSelected[NormalMode] = RowDockerBridge }
pred witRowPodmanRootfulFromDocker { rowSelected[NormalMode] = RowPodmanRootful and Facts.engine = EngineDocker }
pred witRowPodmanRootfulFromPodman { rowSelected[NormalMode] = RowPodmanRootful and Facts.engine = EnginePodman }
pred witRowPodmanPersistent { rowSelected[NormalMode] = RowPodmanPersistent }
pred witRowPodmanPasta { rowSelected[NormalMode] = RowPodmanPasta }
pred witRowPodmanNoPasta { rowSelected[NormalMode] = RowPodmanNoPasta }
pred witRowUnknown { rowSelected[NormalMode] = RowUnknown }

// ---------------------------------------------------------------------------
// Golden-vector support. Commands live in formal/manifest.toml.

one sig Decisions {
	dRow: one Row,
	dPlanKind: one PlanKind,
	dBindAddrs: set BindAddr,
	dDialHost: lone DialHost,
	dPastaForward: one Bool
}

pred goldenDecisions {
	Decisions.dRow = rowSelected[NormalMode]
	Decisions.dPlanKind = planKindImpl[NormalMode]
	Decisions.dBindAddrs = bindAddrsImpl[NormalMode]
	Decisions.dDialHost = dialHostImpl[NormalMode]
	Decisions.dPastaForward = pastaForwardImpl[NormalMode]
}

// goldenScenario prunes fields that are irrelevant for a given container/sandbox/engine
// combination while preserving all 13 rows, all gateway validation branches, and the
// host-vs-flatpak priority check.
pred goldenScenario {
	Facts.sandbox != SandboxFlatpak implies Facts.flatpakNetwork = False
	Facts.engine != EngineDocker implies (
		Facts.dockerDesktop = False
		and Facts.podmanBackend = False
		and Facts.bridgeGateway = GwNone
		and Facts.gatewayLocal = False
	)
	Facts.engine != EnginePodman implies (
		Facts.pastaAvailable = False
		and Facts.persistentTarget = False
	)
	Facts.bridgeGateway = GwNone implies Facts.gatewayLocal = False
	Facts.container = False implies (
		Facts.sandbox in (SandboxNone + SandboxFlatpak)
		and Facts.flatpakNetwork = False
		and Facts.queryError = False
		and Facts.engine = EngineUnknown
		and Facts.remoteEndpoint = False
		and Facts.rootless = False
	)
}
