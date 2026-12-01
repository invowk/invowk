// SPDX-License-Identifier: MPL-2.0

package agentcmd

import (
	"testing"

	"github.com/invowk/invowk/pkg/invowkfile"
)

func FuzzPatchInvowkfile(f *testing.F) {
	validCmd := `{
	name: "hello"
	implementations: [{
		script: "echo hi"
		runtimes: [{name: "virtual-sh"}]
		platforms: [{name: "linux"}, {name: "macos"}, {name: "windows"}]
	}]
}`
	existing := `cmds: [` + validCmd + `]`

	f.Add("", false, validCmd, "hello", false)
	f.Add(existing, true, validCmd, "hello", true)
	f.Add(existing, true, validCmd, "hello", false)
	f.Add("cmds: [", true, "{bad", "bad", false)
	f.Add("", true, "", "", false)

	f.Fuzz(func(_ *testing.T, base string, exists bool, cmdCUE, name string, replace bool) {
		_, _ = PatchInvowkfile(base, exists, cmdCUE, invowkfile.CommandName(name), replace, "invowkfile.cue")
	})
}
