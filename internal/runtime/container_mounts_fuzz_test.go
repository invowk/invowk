// SPDX-License-Identifier: MPL-2.0

package runtime

import (
	"strings"
	"testing"
)

func FuzzParseVolumeMountSpec(f *testing.F) {
	seeds := []string{
		"/host/dir:/container/dir",
		"/host/dir:/container/dir:ro",
		`C:\data:/data:rw`,
		"C:/data:/data",
		"./rel:/workspace",
		"named_vol:/var/data",
		"",
		":/target",
		"src:relative_target",
		"a:b:c:d",
		`\\server\share:/mnt`,
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, spec string) {
		parsed, err := parseVolumeMountSpec(spec)
		if err != nil {
			return
		}
		if parsed.source == "" || !strings.HasPrefix(parsed.containerTarget, "/") {
			t.Fatalf("parseVolumeMountSpec(%q) produced invalid source/target: %+v", spec, parsed)
		}
		switch parsed.sourceKind {
		case containerVolumeKindAbsolute, containerVolumeKindRelative, containerVolumeKindNamed:
		default:
			t.Fatalf("parseVolumeMountSpec(%q) produced unknown kind %q", spec, parsed.sourceKind)
		}
	})
}
