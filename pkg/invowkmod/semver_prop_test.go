// SPDX-License-Identifier: MPL-2.0

package invowkmod

import (
	"fmt"
	"testing"

	"pgregory.net/rapid"
)

func genVersion(rt *rapid.T, label string) *Version {
	maj := rapid.IntRange(0, 5).Draw(rt, label+"-maj")
	minV := rapid.IntRange(0, 5).Draw(rt, label+"-min")
	pat := rapid.IntRange(0, 5).Draw(rt, label+"-pat")
	pre := rapid.SampledFrom([]string{"", "alpha.1", "alpha.2", "beta.1", "rc.1"}).Draw(rt, label+"-pre")
	orig := fmt.Sprintf("%d.%d.%d", maj, minV, pat)
	if pre != "" {
		orig += "-" + pre
	}
	return &Version{
		Major:      maj,
		Minor:      minV,
		Patch:      pat,
		Prerelease: pre,
		Original:   orig,
	}
}

// TestVersion_Prop_CompareTotalOrderAxioms verifies reflexivity, antisymmetry,
// transitivity, and prerelease ordering for Version.Compare.
func TestVersion_Prop_CompareTotalOrderAxioms(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(rt *rapid.T) {
		a := genVersion(rt, "a")
		b := genVersion(rt, "b")
		c := genVersion(rt, "c")

		aCopy := *a
		if a.Compare(&aCopy) != 0 {
			rt.Fatalf("reflexivity failed for %s", a)
		}
		ab := a.Compare(b)
		ba := b.Compare(a)
		if ab != -ba {
			rt.Fatalf("antisymmetry failed: %s.Compare(%s)=%d, reverse=%d", a, b, ab, ba)
		}

		bc := b.Compare(c)
		ac := a.Compare(c)
		if ab <= 0 && bc <= 0 && ac > 0 {
			rt.Fatalf("transitivity failed: %s <= %s <= %s yet %s > %s", a, b, c, a, c)
		}
		if ab >= 0 && bc >= 0 && ac < 0 {
			rt.Fatalf("transitivity failed: %s >= %s >= %s yet %s < %s", a, b, c, a, c)
		}

		// Same core version: prerelease < release.
		pre := &Version{Major: a.Major, Minor: a.Minor, Patch: a.Patch, Prerelease: "alpha.1"}
		rel := &Version{Major: a.Major, Minor: a.Minor, Patch: a.Patch}
		if pre.Compare(rel) != -1 || rel.Compare(pre) != 1 {
			rt.Fatalf("prerelease ordering failed between %+v and %+v", pre, rel)
		}
	})
}

// TestConstraint_Prop_MatchesAndSortVersions verifies constraint operator
// bounds (=, >, >=, <, <=, ~, ^) and SortVersions descending monotonicity.
func TestConstraint_Prop_MatchesAndSortVersions(t *testing.T) {
	t.Parallel()

	ops := []ConstraintOp{
		ConstraintOpEqual,
		ConstraintOpCaret,
		ConstraintOpTilde,
		ConstraintOpGT,
		ConstraintOpGTE,
		ConstraintOpLT,
		ConstraintOpLTE,
	}

	rapid.Check(t, func(rt *rapid.T) {
		base := genVersion(rt, "base")
		candidate := genVersion(rt, "cand")
		op := rapid.SampledFrom(ops).Draw(rt, "op")

		c := &Constraint{Op: op, Version: base, Original: string(op) + base.Original}
		got := c.Matches(candidate)
		cmpRes := candidate.Compare(base)

		var want bool
		switch op {
		case ConstraintOpEqual:
			want = cmpRes == 0
		case ConstraintOpGT:
			want = cmpRes > 0
		case ConstraintOpGTE:
			want = cmpRes >= 0
		case ConstraintOpLT:
			want = cmpRes < 0
		case ConstraintOpLTE:
			want = cmpRes <= 0
		case ConstraintOpTilde:
			want = cmpRes >= 0 && candidate.Major == base.Major && candidate.Minor == base.Minor
		case ConstraintOpCaret:
			switch {
			case cmpRes < 0:
				want = false
			case base.Major != 0:
				want = candidate.Major == base.Major
			case base.Minor != 0:
				want = candidate.Major == 0 && candidate.Minor == base.Minor
			default:
				want = candidate.Major == 0 && candidate.Minor == 0 && candidate.Patch == base.Patch
			}
		}

		if got != want {
			rt.Fatalf("(%s).Matches(%s) = %t, want %t", c.Original, candidate.Original, got, want)
		}

		// SortVersions produces descending order.
		list := make([]SemVer, rapid.IntRange(1, 8).Draw(rt, "listLen"))
		for i := range list {
			list[i] = SemVer(genVersion(rt, fmt.Sprintf("v%d", i)).Original)
		}
		sorted := SortVersions(list)
		for i := 1; i < len(sorted); i++ {
			prev, err1 := ParseVersion(string(sorted[i-1]))
			curr, err2 := ParseVersion(string(sorted[i]))
			if err1 != nil || err2 != nil {
				rt.Fatalf("ParseVersion failed on sorted output: %v / %v", err1, err2)
			}
			if prev.Compare(curr) < 0 {
				rt.Fatalf("SortVersions not descending: %s before %s", prev, curr)
			}
		}
	})
}
