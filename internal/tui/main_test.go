// SPDX-License-Identifier: MPL-2.0

package tui

import (
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	// chroma/v2 syntax highlighting (used by glamour/v2) invokes regexp2, whose
	// fastclock spawns a package-level runClock goroutine with a >1s shutdown slop.
	goleak.VerifyTestMain(m, goleak.IgnoreAnyFunction("github.com/dlclark/regexp2/v2.runClock"))
}

func newTestInteractiveModel(t *testing.T, opts InteractiveOptions, term InteractiveTerminal) *interactiveModel {
	t.Helper()

	model := newInteractiveModel(opts, term)
	t.Cleanup(func() {
		model.screen.close()
		<-model.screen.pumpDone
		<-model.screen.writerDone
	})
	return model
}
