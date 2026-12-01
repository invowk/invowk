// SPDX-License-Identifier: MPL-2.0

package invowkmod

import "testing"

func FuzzParseLockFile(f *testing.F) {
	f.Add(`version: "2.0"
generated: "2026-11-30T00:00:00Z"
modules: {
	"io.invowk.sample@1.0.0": {
		version: "1.0.0"
		resolved_version: "1.0.0"
		git_url: "https://example.com/sample.git"
		commit: "0123456789abcdef0123456789abcdef01234567"
		content_hash: "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	}
}
`)
	f.Add(`version: "1.0"
generated: "2026-11-30T00:00:00Z"
modules: {}
`)
	f.Add(`version: "3.0"`)
	f.Add(`{`)
	f.Add(``)

	f.Fuzz(func(t *testing.T, content string) {
		lock, err := parseLockFile(content)
		if err != nil {
			return
		}
		if !IsKnownLockFileVersion(lock.Version) {
			t.Fatalf("parseLockFile returned unknown version %q", lock.Version)
		}
	})
}

func FuzzParseVersionAndConstraint(f *testing.F) {
	seeds := []string{
		"1.2.3",
		"v0.0.1-alpha.1+build.42",
		"^1.2.3",
		"~0.2.0",
		">=1.0.0",
		"<2.0.0-rc.1",
		"",
		"not-a-semver",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	resolver := NewSemverResolver()
	f.Fuzz(func(t *testing.T, input string) {
		v, vErr := ParseVersion(input)
		if vErr == nil {
			vCopy := *v
			if v.Compare(&vCopy) != 0 {
				t.Fatalf("ParseVersion(%q): self-Compare != 0", input)
			}
		}
		c, cErr := resolver.ParseConstraint(input)
		if cErr == nil && vErr == nil {
			_ = c.Matches(v)
		}
	})
}
