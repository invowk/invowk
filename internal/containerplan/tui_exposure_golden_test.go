// SPDX-License-Identifier: MPL-2.0

package containerplan

import (
	"errors"
	"net/netip"
	"slices"
	"testing"

	"github.com/invowk/invowk/internal/testutil/alloygolden"
	"github.com/invowk/invowk/internal/tuiserver"
	"github.com/invowk/invowk/pkg/types"
)

const tuiExposureGoldenFile = "testdata/formal/tui_exposure_matrix_golden.json.gz"

var (
	goldenGatewayAddr     = netip.MustParseAddr("172.17.0.1")
	goldenLoopbackAddr    = netip.MustParseAddr("127.0.0.1")
	goldenUnspecifiedAddr = netip.IPv4Unspecified()
)

type tuiExposureCase struct {
	facts     TUINetworkFacts
	allowAll  bool
	wantRow   TUIPlanRow
	wantKind  TUIPlanKind
	wantAddrs []netip.Addr
	wantDial  string
	wantPasta bool
}

func tuiRowFromAtom(atom string) TUIPlanRow {
	switch atom {
	case "RowHostRuntime$0":
		return TUIRowHostRuntime
	case "RowFlatpakNoNetwork$0":
		return TUIRowFlatpakNoNetwork
	case "RowRemoteEngine$0":
		return TUIRowRemoteEngine
	case "RowQueryFailed$0":
		return TUIRowQueryFailed
	case "RowSnap$0":
		return TUIRowSnap
	case "RowDockerDesktop$0":
		return TUIRowDockerDesktop
	case "RowDockerRootless$0":
		return TUIRowDockerRootless
	case "RowDockerBridge$0":
		return TUIRowDockerBridge
	case "RowPodmanRootful$0":
		return TUIRowPodmanRootful
	case "RowPodmanPersistent$0":
		return TUIRowPodmanPersistent
	case "RowPodmanPasta$0":
		return TUIRowPodmanPasta
	case "RowPodmanNoPasta$0":
		return TUIRowPodmanNoPasta
	case "RowUnknown$0":
		return TUIRowUnknown
	default:
		return 0
	}
}

func tuiPlanKindFromAtom(atom string) TUIPlanKind {
	switch atom {
	case "PlanNarrow$0":
		return TUIPlanNarrow
	case "PlanWide$0":
		return TUIPlanWide
	case "PlanRefused$0":
		return TUIPlanRefused
	default:
		return ""
	}
}

func tuiSandboxFromAtom(atom string) TUISandboxKind {
	switch atom {
	case "SandboxNone$0":
		return TUISandboxNone
	case "SandboxFlatpak$0":
		return TUISandboxFlatpak
	case "SandboxSnap$0":
		return TUISandboxSnap
	default:
		return ""
	}
}

func tuiEngineFromAtom(atom string) TUIEngineKind {
	switch atom {
	case "EngineDocker$0":
		return TUIEngineDocker
	case "EnginePodman$0":
		return TUIEnginePodman
	default:
		return ""
	}
}

func tuiGatewayFromAtom(atom string) netip.Addr {
	switch atom {
	case "GwValidIPv4$0":
		return goldenGatewayAddr
	case "GwUnspecified$0":
		return goldenUnspecifiedAddr
	case "GwLoopback$0":
		return goldenLoopbackAddr
	default:
		return netip.Addr{}
	}
}

func tuiDialHostFromAtom(atom string) string {
	switch atom {
	case "DialLoopback$0":
		return string(loopbackHost)
	case "DialGateway$0":
		return goldenGatewayAddr.String()
	case "DialDockerAlias$0":
		return string(dockerHostAlias)
	case "DialPodmanAlias$0":
		return string(podmanHostAlias)
	default:
		return ""
	}
}

func tuiCaseFromAlloy(inst alloygolden.Instance) tuiExposureCase {
	factsAtom := inst.Atoms("Facts")[0]
	decAtom := inst.Atoms("Decisions")[0]
	isTrue := func(field string) bool { return inst.Target(field, factsAtom) == "True$0" }

	var queryErr error
	if isTrue("queryError") {
		queryErr = errors.New("engine query failed")
	}

	facts := TUINetworkFacts{
		Container:        isTrue("container"),
		Sandbox:          tuiSandboxFromAtom(inst.Target("sandbox", factsAtom)),
		FlatpakNetwork:   isTrue("flatpakNetwork"),
		QueryError:       queryErr,
		Engine:           tuiEngineFromAtom(inst.Target("engine", factsAtom)),
		RemoteEndpoint:   isTrue("remoteEndpoint"),
		DockerDesktop:    isTrue("dockerDesktop"),
		Rootless:         isTrue("rootless"),
		PastaAvailable:   isTrue("pastaAvailable"),
		PersistentTarget: isTrue("persistentTarget"),
		BridgeGateway:    tuiGatewayFromAtom(inst.Target("bridgeGateway", factsAtom)),
		GatewayLocal:     isTrue("gatewayLocal"),
		PodmanBackend:    isTrue("podmanBackend"),
	}

	wantKind := tuiPlanKindFromAtom(inst.Target("dPlanKind", decAtom))
	var wantAddrs []netip.Addr
	if wantKind == TUIPlanNarrow {
		addrAtoms := inst.Targets("dBindAddrs", decAtom)
		if slices.Contains(addrAtoms, "AddrLoopback$0") {
			wantAddrs = append(wantAddrs, goldenLoopbackAddr)
		}
		if slices.Contains(addrAtoms, "AddrGateway$0") {
			wantAddrs = append(wantAddrs, goldenGatewayAddr)
		}
	}

	return tuiExposureCase{
		facts:     facts,
		allowAll:  isTrue("allowAllInterfaces"),
		wantRow:   tuiRowFromAtom(inst.Target("dRow", decAtom)),
		wantKind:  wantKind,
		wantAddrs: wantAddrs,
		wantDial:  tuiDialHostFromAtom(inst.Target("dDialHost", decAtom)),
		wantPasta: inst.Target("dPastaForward", decAtom) == "True$0",
	}
}

func verifyTUIExposureCase(t *testing.T, idx int, c tuiExposureCase, report func(string, ...any)) {
	t.Helper()

	if err := c.facts.Validate(); err != nil {
		report("instance %d: facts.Validate() = %v", idx, err)
	}
	plan := SelectTUIExposure(c.facts, c.allowAll)
	if err := plan.Validate(); err != nil {
		report("instance %d: plan.Validate() = %v", idx, err)
	}
	if plan.Row() != c.wantRow || plan.Kind() != c.wantKind {
		report("instance %d: got row %d kind %s, model row %d kind %s (facts=%+v allowAll=%v)",
			idx, plan.Row(), plan.Kind(), c.wantRow, c.wantKind, c.facts, c.allowAll)
	}
	if !slices.Equal(plan.BindAddrs(), c.wantAddrs) {
		report("instance %d: BindAddrs = %v, model %v", idx, plan.BindAddrs(), c.wantAddrs)
	}
	if plan.DialHost().String() != c.wantDial {
		report("instance %d: DialHost = %q, model %q", idx, plan.DialHost(), c.wantDial)
	}
	if plan.PastaForward() != c.wantPasta {
		report("instance %d: PastaForward = %v, model %v", idx, plan.PastaForward(), c.wantPasta)
	}

	// Independent policy checks matching TUIExposureMatrix.als invariants.
	if c.facts.Container && c.facts.Sandbox == TUISandboxFlatpak && !c.facts.FlatpakNetwork {
		if plan.Kind() != TUIPlanRefused {
			report("instance %d: Flatpak without network produced %s instead of refused", idx, plan.Kind())
		}
	}
	if plan.Kind() == TUIPlanWide && !c.allowAll {
		report("instance %d: PlanWide reached without allowAllInterfaces opt-in", idx)
	}
	if !c.facts.Container && (plan.Row() != TUIRowHostRuntime || plan.Kind() != TUIPlanNarrow) {
		report("instance %d: non-container runtime got row %d kind %s", idx, plan.Row(), plan.Kind())
	}

	// Cross-check tuiserver.BindPlan alignment.
	switch plan.Kind() {
	case TUIPlanNarrow:
		if plan.RefusalError() != nil {
			report("instance %d: narrow plan returned non-nil RefusalError", idx)
		}
		bp, err := tuiserver.NewBindPlan(plan.BindAddrs()...)
		if err != nil {
			report("instance %d: tuiserver.NewBindPlan(%v): %v", idx, plan.BindAddrs(), err)
			return
		}
		if bp.IsWildcard() {
			report("instance %d: narrow BindPlan reports IsWildcard=true", idx)
		}
		if !slices.Equal(bp.Addresses(), plan.BindAddrs()) {
			report("instance %d: BindPlan.Addresses = %v, plan %v", idx, bp.Addresses(), plan.BindAddrs())
		}
		if plan.Row() == TUIRowHostRuntime {
			lb := tuiserver.LoopbackBindPlan()
			if err := lb.Validate(); err != nil || lb.IsWildcard() || !slices.Equal(lb.Addresses(), plan.BindAddrs()) {
				report("instance %d: LoopbackBindPlan mismatch (err=%v, wildcard=%v, addrs=%v)", idx, err, lb.IsWildcard(), lb.Addresses())
			}
		}
	case TUIPlanWide:
		if plan.RefusalError() != nil {
			report("instance %d: wide plan returned non-nil RefusalError", idx)
		}
		bp := tuiserver.WildcardBindPlan()
		if err := bp.Validate(); err != nil {
			report("instance %d: WildcardBindPlan.Validate() = %v", idx, err)
		}
		if !bp.IsWildcard() {
			report("instance %d: WildcardBindPlan.IsWildcard() = false", idx)
		}
		if addrs := bp.Addresses(); len(addrs) != 1 || !addrs[0].IsUnspecified() {
			report("instance %d: WildcardBindPlan.Addresses() = %v, want [0.0.0.0]", idx, addrs)
		}
	case TUIPlanRefused:
		refusal := plan.RefusalError()
		if !errors.Is(refusal, ErrTUIExposureRefused) {
			report("instance %d: refused plan RefusalError() = %v, want ErrTUIExposureRefused", idx, refusal)
		}
	}
}

// TestTUIExposureMatrix_GoldenVectors replays every instance of
// formal/alloy/TUIExposureMatrix.als against SelectTUIExposure,
// TUIExposurePlan.Validate, and tuiserver.BindPlan.
func TestTUIExposureMatrix_GoldenVectors(t *testing.T) {
	t.Parallel()

	instances := alloygolden.Load(t, tuiExposureGoldenFile, "TUIExposureMatrix")

	disagreements := 0
	report := func(format string, args ...any) {
		disagreements++
		if disagreements <= 8 {
			t.Errorf(format, args...)
		}
	}

	seenRows := make(map[TUIPlanRow]bool, 13)
	for i, inst := range instances {
		c := tuiCaseFromAlloy(inst)
		seenRows[c.wantRow] = true
		verifyTUIExposureCase(t, i, c, report)
	}

	verifyTUIValidationEdges(t)

	if !testing.Short() && len(seenRows) != int(TUIRowUnknown) {
		t.Fatalf("golden vectors covered %d of %d rows: %v", len(seenRows), TUIRowUnknown, seenRows)
	}
	if disagreements > 0 {
		t.Fatalf("%d disagreements with TUIExposureMatrix over %d instances", disagreements, len(instances))
	}
}

func verifyTUIValidationEdges(t *testing.T) {
	t.Helper()

	if err := TUIPlanKind("bad").Validate(); !errors.Is(err, ErrInvalidTUIExposureFacts) {
		t.Fatalf("invalid TUIPlanKind error = %v", err)
	}
	if err := TUIEngineKind("bad").Validate(); !errors.Is(err, ErrInvalidTUIExposureFacts) {
		t.Fatalf("invalid TUIEngineKind error = %v", err)
	}
	if err := TUISandboxKind("bad").Validate(); !errors.Is(err, ErrInvalidTUIExposureFacts) {
		t.Fatalf("invalid TUISandboxKind error = %v", err)
	}
	if err := TUIPlanRow(0).Validate(); !errors.Is(err, ErrInvalidTUIExposureFacts) {
		t.Fatalf("row 0 error = %v", err)
	}
	if err := (TUIRowUnknown + 1).Validate(); !errors.Is(err, ErrInvalidTUIExposureFacts) {
		t.Fatalf("row > unknown error = %v", err)
	}
	if err := TUIExposureMessage("a\nb").Validate(); !errors.Is(err, ErrInvalidTUIExposurePlan) {
		t.Fatalf("multiline message error = %v", err)
	}
	if err := (TUINetworkFacts{Engine: "bad", Sandbox: TUISandboxNone}).Validate(); err == nil {
		t.Fatal("expected TUINetworkFacts invalid engine error")
	}
	if err := (TUINetworkFacts{Engine: TUIEngineDocker, Sandbox: "bad"}).Validate(); err == nil {
		t.Fatal("expected TUINetworkFacts invalid sandbox error")
	}

	if gatewayDialHost(goldenGatewayAddr) != types.HostServiceAddress("172.17.0.1") {
		t.Fatalf("gatewayDialHost(gateway) = %q", gatewayDialHost(goldenGatewayAddr))
	}
	if _, err := NewTUIExposurePlanNarrow(TUIRowSnap, []netip.Addr{goldenLoopbackAddr}, loopbackHost, false); err == nil {
		t.Fatal("expected narrow Snap error")
	}
	if _, err := NewTUIExposurePlanNarrow(TUIRowHostRuntime, nil, loopbackHost, false); err == nil {
		t.Fatal("expected narrow empty addrs error")
	}
	if _, err := NewTUIExposurePlanNarrow(TUIRowHostRuntime, []netip.Addr{goldenGatewayAddr}, loopbackHost, false); err == nil {
		t.Fatal("expected narrow non-loopback first error")
	}
	if _, err := NewTUIExposurePlanNarrow(TUIRowHostRuntime, []netip.Addr{goldenLoopbackAddr, goldenGatewayAddr}, loopbackHost, false); err == nil {
		t.Fatal("expected narrow non-bridge 2-addr error")
	}
	if _, err := NewTUIExposurePlanNarrow(TUIRowDockerBridge, []netip.Addr{goldenLoopbackAddr}, loopbackHost, false); err == nil {
		t.Fatal("expected bridge 1-addr error")
	}
	if _, err := NewTUIExposurePlanNarrow(TUIRowDockerBridge, []netip.Addr{goldenLoopbackAddr, goldenLoopbackAddr}, loopbackHost, false); err == nil {
		t.Fatal("expected bridge loopback-second error")
	}
	if _, err := NewTUIExposurePlanNarrow(TUIRowDockerBridge, []netip.Addr{goldenLoopbackAddr, netip.MustParseAddr("::1")}, loopbackHost, false); err == nil {
		t.Fatal("expected bridge IPv6 error")
	}
	if _, err := NewTUIExposurePlanNarrow(TUIRowDockerBridge, []netip.Addr{goldenLoopbackAddr, goldenUnspecifiedAddr}, loopbackHost, false); err == nil {
		t.Fatal("expected bridge unspecified error")
	}
	if _, err := NewTUIExposurePlanNarrow(TUIRowHostRuntime, []netip.Addr{goldenLoopbackAddr}, "", false); err == nil {
		t.Fatal("expected narrow empty dialHost error")
	}
	if _, err := NewTUIExposurePlanNarrow(TUIRowHostRuntime, []netip.Addr{goldenLoopbackAddr}, loopbackHost, true); err == nil {
		t.Fatal("expected narrow pastaForward on host row error")
	}
	if _, err := NewTUIExposurePlanWide(TUIRowHostRuntime, dockerHostAlias, "warn"); err == nil {
		t.Fatal("expected wide host row error")
	}
	if _, err := NewTUIExposurePlanWide(TUIRowSnap, "", "warn"); err == nil {
		t.Fatal("expected wide empty alias error")
	}
	if _, err := NewTUIExposurePlanWide(TUIRowSnap, dockerHostAlias, ""); err == nil {
		t.Fatal("expected wide empty warning error")
	}
	if _, err := NewTUIExposurePlanRefused(TUIRowHostRuntime, "ref"); err == nil {
		t.Fatal("expected refused host row error")
	}
	if _, err := NewTUIExposurePlanRefused(TUIRowFlatpakNoNetwork, ""); err == nil {
		t.Fatal("expected refused empty message error")
	}

	refPlan, err := NewTUIExposurePlanRefused(TUIRowFlatpakNoNetwork, "no network")
	if err != nil {
		t.Fatalf("NewTUIExposurePlanRefused = %v", err)
	}
	if refPlan.RefusalError() == nil || refPlan.RefusalError().Error() != "no network" {
		t.Fatalf("RefusalError = %v", refPlan.RefusalError())
	}

	badPlans := []TUIExposurePlan{
		{row: 0, kind: TUIPlanNarrow},
		{row: TUIRowHostRuntime, kind: "bad"},
		{row: TUIRowHostRuntime, kind: TUIPlanNarrow, bindAddrs: []netip.Addr{goldenLoopbackAddr}, dialHost: loopbackHost, warning: "w"},
		{row: TUIRowHostRuntime, kind: TUIPlanNarrow, bindAddrs: []netip.Addr{goldenLoopbackAddr}, dialHost: loopbackHost, refusal: "r"},
		{row: TUIRowHostRuntime, kind: TUIPlanNarrow, bindAddrs: []netip.Addr{goldenLoopbackAddr}, dialHost: types.HostServiceAddress("   ")},
		{row: TUIRowSnap, kind: TUIPlanWide, bindAddrs: []netip.Addr{goldenLoopbackAddr}, dialHost: dockerHostAlias, warning: "w"},
		{row: TUIRowSnap, kind: TUIPlanWide, dialHost: dockerHostAlias, pastaForward: true, warning: "w"},
		{row: TUIRowSnap, kind: TUIPlanWide, dialHost: dockerHostAlias, warning: "w", refusal: "r"},
		{row: TUIRowFlatpakNoNetwork, kind: TUIPlanRefused, bindAddrs: []netip.Addr{goldenLoopbackAddr}, refusal: "r"},
		{row: TUIRowFlatpakNoNetwork, kind: TUIPlanRefused, dialHost: loopbackHost, refusal: "r"},
		{row: TUIRowFlatpakNoNetwork, kind: TUIPlanRefused, pastaForward: true, refusal: "r"},
		{row: TUIRowFlatpakNoNetwork, kind: TUIPlanRefused, refusal: "r", warning: "w"},
	}
	for idx, bp := range badPlans {
		if bp.Validate() == nil {
			t.Fatalf("badPlans[%d] unexpectedly validated", idx)
		}
	}

	// tuiserver.NewBindPlan and BindPlan.Validate edge checks.
	deduped, err := tuiserver.NewBindPlan(goldenLoopbackAddr, goldenGatewayAddr, goldenGatewayAddr)
	if err != nil {
		t.Fatalf("NewBindPlan dedupe = %v", err)
	}
	if len(deduped.Addresses()) != 2 {
		t.Fatalf("NewBindPlan dedupe addrs = %v, want 2", deduped.Addresses())
	}
	for _, invalid := range [][]netip.Addr{
		{netip.Addr{}},
		{goldenUnspecifiedAddr},
		{netip.MustParseAddr("::1")},
	} {
		if _, err := tuiserver.NewBindPlan(invalid...); !errors.Is(err, tuiserver.ErrInvalidBindPlan) {
			t.Fatalf("NewBindPlan(%v) = %v, want ErrInvalidBindPlan", invalid, err)
		}
	}
}
