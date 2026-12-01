// SPDX-License-Identifier: MPL-2.0

package invowkfile

import "testing"

func FuzzParseBytes(f *testing.F) {
	f.Add([]byte(`cmds: [{
	name: "hello"
	implementations: [{
		script: "echo hello"
		runtimes: [{name: "virtual-sh"}]
		platforms: [{name: "linux"}, {name: "macos"}, {name: "windows"}]
	}]
}]
`))
	f.Add([]byte(`cmds: [{name: "bad", args: [{name: "a"}], cmds: [{name: "sub"}]}]`))
	f.Add([]byte(`cmds: "not-a-list"`))
	f.Add([]byte(`{`))
	f.Add([]byte(``))

	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _ = ParseBytes(data, "invowkfile.cue")
	})
}
