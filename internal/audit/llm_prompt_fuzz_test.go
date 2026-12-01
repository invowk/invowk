// SPDX-License-Identifier: MPL-2.0

package audit

import (
	"errors"
	"testing"

	"github.com/invowk/invowk/internal/llm"
)

func FuzzParseLLMFindings(f *testing.F) {
	seeds := []string{
		`{"findings":[{"script_id":"s1","severity":"high","category":"execution","title":"RCE","description":"desc","recommendation":"fix"}]}`,
		"```json\n{\"findings\":[]}\n```",
		`Prose before {"findings":[{"script_id":"s1","command_name":"run"}]} prose after`,
		`{"findings":`,
		`}{`,
		``,
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		_, err := parseFindings(raw)
		if err != nil {
			if _, ok := errors.AsType[*llm.MalformedResponseError](err); !ok {
				t.Fatalf("parseFindings(%q) returned %T, want *llm.MalformedResponseError", raw, err)
			}
		}
	})
}
