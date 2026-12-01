// SPDX-License-Identifier: MPL-2.0

package audit

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/invowk/invowk/pkg/types"
)

// TestTriageValidation_Prop_RejectsInvalidValues verifies that
// TriageDisposition.Validate, TriageRule.Validate, and TriageRationale.Validate
// reject invalid/empty values with their typed errors and accept all defined ones.
func TestTriageValidation_Prop_RejectsInvalidValues(t *testing.T) {
	t.Parallel()

	validDispositions := []TriageDisposition{TriageDispositionConfirmed, TriageDispositionSuppressed}
	validRules := []TriageRule{
		TriageRuleR1, TriageRuleR2, TriageRuleR3, TriageRuleR4,
		TriageRuleR5, TriageRuleR6, TriageRuleR7, TriageRuleR8,
		TriageRuleR9, TriageRuleR10, TriageRuleR11, TriageRuleR12,
	}

	rapid.Check(t, func(rt *rapid.T) {
		disp := rapid.SampledFrom(validDispositions).Draw(rt, "validDisposition")
		rule := rapid.SampledFrom(validRules).Draw(rt, "validRule")
		rationale := TriageRationale(rapid.StringMatching(`[a-zA-Z][a-zA-Z0-9 -]{0,30}`).Draw(rt, "validRationale"))

		tf, err := NewTriagedFinding(
			WithDisposition(disp),
			WithRule(rule),
			WithRationale(rationale),
		)
		if err != nil {
			rt.Fatalf("NewTriagedFinding(valid) error = %v", err)
		}
		if err := tf.Validate(); err != nil {
			rt.Fatalf("TriagedFinding.Validate() error = %v", err)
		}

		badDisp := TriageDisposition(rapid.StringMatching(`invalid-[a-z0-9]{1,8}`).Draw(rt, "badDisposition"))
		if err := badDisp.Validate(); !errors.Is(err, ErrInvalidTriageDisposition) {
			rt.Fatalf("%q.Validate() = %v, want ErrInvalidTriageDisposition", badDisp, err)
		}

		badRule := TriageRule(rapid.StringMatching(`X[0-9]{1,3}`).Draw(rt, "badRule"))
		if err := badRule.Validate(); !errors.Is(err, ErrInvalidTriageRule) {
			rt.Fatalf("%q.Validate() = %v, want ErrInvalidTriageRule", badRule, err)
		}

		ws := TriageRationale(rapid.StringMatching(`[ \t\n]{0,5}`).Draw(rt, "blankRationale"))
		if err := ws.Validate(); !errors.Is(err, ErrInvalidTriageRationale) {
			rt.Fatalf("%q.Validate() = %v, want ErrInvalidTriageRationale", ws, err)
		}
	})
}

// TestCorrelator_Prop_EscalationMonotonicity verifies Correlator severity
// escalation rules, provenance deduplication, and monotonicity when adding
// non-critical findings to a surface.
func TestCorrelator_Prop_EscalationMonotonicity(t *testing.T) {
	t.Parallel()

	severities := []Severity{SeverityInfo, SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical}
	categories := []Category{
		CategoryIntegrity, CategoryPathTraversal, CategoryExfiltration,
		CategoryExecution, CategoryTrust, CategoryObfuscation,
	}

	correlator, err := NewCorrelator(DefaultRules())
	if err != nil {
		t.Fatalf("NewCorrelator() error = %v", err)
	}

	drawFinding := func(rt *rapid.T, idx int, surface ScanSurfaceKey) Finding {
		sev := rapid.SampledFrom(severities).Draw(rt, fmt.Sprintf("sev-%d", idx))
		cat := rapid.SampledFrom(categories).Draw(rt, fmt.Sprintf("cat-%d", idx))
		checker := rapid.SampledFrom([]string{"env", "network", "script", "symlink", "privilege"}).Draw(rt, fmt.Sprintf("chk-%d", idx))
		return Finding{
			Code:        FindingCode(fmt.Sprintf("test-code-%d", idx)),
			Severity:    sev,
			Category:    cat,
			SurfaceID:   surface.String(),
			SurfaceKey:  surface,
			SurfaceKind: SurfaceKindLocalModule,
			CheckerName: checker,
			FilePath:    types.FilesystemPath(fmt.Sprintf("file-%d.sh", idx)),
			Title:       fmt.Sprintf("Finding %d", idx),
		}
	}

	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(1, 6).Draw(rt, "count")
		surface := ScanSurfaceKey("mod-surface")
		findings := make([]Finding, n)
		distinctCats := make(map[Category]bool)
		var medCount, highCount int
		hasCritical := false
		for i := range n {
			f := drawFinding(rt, i, surface)
			findings[i] = f
			distinctCats[f.Category] = true
			switch f.Severity {
			case SeverityMedium:
				medCount++
			case SeverityHigh:
				highCount++
			case SeverityCritical:
				hasCritical = true
			case SeverityInfo, SeverityLow:
			}
		}

		correlated := correlator.Correlate(findings)
		var escalationFindings []Finding
		for i := range correlated {
			if correlated[i].Code == codeCorrelatorMultipleCategories ||
				correlated[i].Code == codeCorrelatorHighPlusOther ||
				correlated[i].Code == codeCorrelatorMediumPlusMedium {
				escalationFindings = append(escalationFindings, correlated[i])
			}
		}

		switch {
		case hasCritical:
			if len(escalationFindings) != 0 {
				rt.Fatalf("expected no escalation when Critical present, got %+v", escalationFindings)
			}
		case len(distinctCats) >= 3:
			if len(escalationFindings) != 1 || escalationFindings[0].Severity != SeverityCritical || escalationFindings[0].Code != codeCorrelatorMultipleCategories {
				rt.Fatalf("3+ categories escalation = %+v, want single Critical multiple-categories", escalationFindings)
			}
		case highCount > 0 && n > 1:
			if len(escalationFindings) != 1 || escalationFindings[0].Severity != SeverityCritical || escalationFindings[0].Code != codeCorrelatorHighPlusOther {
				rt.Fatalf("High+other escalation = %+v, want single Critical high-plus-other", escalationFindings)
			}
		case medCount >= 2:
			if len(escalationFindings) != 1 || escalationFindings[0].Severity != SeverityHigh || escalationFindings[0].Code != codeCorrelatorMediumPlusMedium {
				rt.Fatalf("Med+Med escalation = %+v, want single High medium-plus-medium", escalationFindings)
			}
		default:
			if len(escalationFindings) != 0 {
				rt.Fatalf("unexpected escalation %+v", escalationFindings)
			}
		}

		// Monotonicity: adding one non-Critical finding never reduces max severity.
		baseMax := maxSeverity(findings, correlated)
		extra := drawFinding(rt, n, surface)
		if extra.Severity == SeverityCritical {
			extra.Severity = SeverityHigh
		}
		extended := append(slices.Clone(findings), extra)
		extCorrelated := correlator.Correlate(extended)
		if extMax := maxSeverity(extended, extCorrelated); extMax < baseMax {
			rt.Fatalf("max severity regressed from %v to %v after adding %+v", baseMax, extMax, extra)
		}
	})
}

// TestTriage_Prop_R1ToR12NonSuppressionInvariants verifies that R1-R5 never
// suppress findings, module surfaces are never suppressed, and every triaged
// entry satisfies TriagedFinding.Validate().
func TestTriage_Prop_R1ToR12NonSuppressionInvariants(t *testing.T) {
	t.Parallel()

	surfaceKinds := []SurfaceKind{
		"", SurfaceKindRootInvowkfile,
		SurfaceKindLocalModule, SurfaceKindVendoredModule, SurfaceKindGlobalModule,
	}
	codes := []FindingCode{
		codeNetworkReverseShell, codeScriptRemoteExecution,
		codeLockfileContentHashMismatch, codeSymlinkEscapesRoot,
		codeEnvInheritDefaultAll, codeEnvSensitiveVar,
		codeNetworkDNSExfiltration, codePrivilegeWorldWritableFile,
		codeNetworkAccessCommand,
	}
	severities := []Severity{SeverityInfo, SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical}

	rapid.Check(t, func(rt *rapid.T) {
		count := rapid.IntRange(1, 8).Draw(rt, "findingCount")
		report := &Report{Findings: make([]Finding, count)}
		for i := range count {
			report.Findings[i] = Finding{
				Code:        rapid.SampledFrom(codes).Draw(rt, fmt.Sprintf("code-%d", i)),
				Severity:    rapid.SampledFrom(severities).Draw(rt, fmt.Sprintf("sev-%d", i)),
				Category:    CategoryExfiltration,
				SurfaceKind: rapid.SampledFrom(surfaceKinds).Draw(rt, fmt.Sprintf("sk-%d", i)),
				CheckerName: "prop-checker",
				FilePath:    types.FilesystemPath(fmt.Sprintf("f%d.sh", i)),
				Title:       fmt.Sprintf("Title %d", i),
			}
		}

		triage := ClassifyReportFindings(report)
		if err := triage.Validate(); err != nil {
			rt.Fatalf("ReportTriage.Validate() error = %v", err)
		}

		for _, sf := range triage.suppressedFindings {
			if err := sf.Validate(); err != nil {
				rt.Fatalf("suppressed TriagedFinding.Validate() error = %v", err)
			}
			f := sf.Finding()
			if findingIsModuleSurface(f) {
				rt.Fatalf("R1 violated: module surface finding was suppressed: %+v", f)
			}
			if f.Code == codeNetworkReverseShell ||
				f.Code == codeScriptRemoteExecution ||
				f.Code == codeLockfileContentHashMismatch ||
				f.Code == codeSymlinkEscapesRoot {
				rt.Fatalf("R2-R5 violated: non-suppressible code %q was suppressed", f.Code)
			}
		}

		if len(triage.confirmedFindings)+len(triage.suppressedFindings) != len(report.Findings) {
			rt.Fatalf("partition mismatch: %d confirmed + %d suppressed != %d total",
				len(triage.confirmedFindings), len(triage.suppressedFindings), len(report.Findings))
		}
	})
}

func maxSeverity(findings, correlated []Finding) Severity {
	best := SeverityInfo
	for i := range findings {
		if findings[i].Severity > best {
			best = findings[i].Severity
		}
	}
	for i := range correlated {
		if correlated[i].Severity > best {
			best = correlated[i].Severity
		}
	}
	return best
}
