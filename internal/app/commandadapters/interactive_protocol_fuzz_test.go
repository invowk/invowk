// SPDX-License-Identifier: MPL-2.0

package commandadapters

import (
	"encoding/json"
	"testing"

	"github.com/invowk/invowk/internal/tui"
)

func FuzzComponentRequestFromProtocol(f *testing.F) {
	components := []tui.ComponentType{
		tui.ComponentTypeInput,
		tui.ComponentTypeConfirm,
		tui.ComponentTypeChoose,
		tui.ComponentTypeFilter,
		tui.ComponentTypeFile,
		tui.ComponentTypeWrite,
		tui.ComponentTypeTextArea,
		tui.ComponentTypeSpin,
		tui.ComponentTypePager,
		tui.ComponentTypeTable,
		tui.ComponentType("unknown"),
	}

	seeds := []string{
		`{}`,
		`{"title":"Proceed?","width":40,"height":12}`,
		`{"title":"Bad","width":-1}`,
		`{"description":"unsupported"}`,
		`{"rows":[["a","b"]],"columns":[{"title":"c1"}]}`,
		`not-json`,
		`null`,
	}
	for idx, seed := range seeds {
		f.Add(uint8(idx), []byte(seed))
	}

	f.Fuzz(func(_ *testing.T, compIdx uint8, payload []byte) {
		comp := components[int(compIdx)%len(components)]
		_, _ = componentRequestFromProtocol(comp, json.RawMessage(payload))
	})
}
