// SPDX-License-Identifier: MPL-2.0

package runtime

import (
	"strings"
	"testing"

	"mvdan.cc/sh/v3/expand"
)

func FuzzVirtualShCdParsing(f *testing.F) {
	seeds := []string{
		"cd\x00/tmp",
		"builtin\x00cd\x00-P\x00--\x00/etc",
		"command\x00-p\x00cd\x00-",
		"command\x00-v\x00cd",
		"pushd\x00-n\x00/dir",
		"popd",
		"cd\x00too\x00many",
		"",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	env := expand.ListEnviron("HOME=/home/fuzz", "OLDPWD=/prev/fuzz")
	f.Fuzz(func(t *testing.T, joined string) {
		var args []string
		if joined != "" {
			args = strings.Split(joined, "\x00")
		}
		_ = unwrapDirCallPrefix(args)
		cmdName, operands, ok := parseVirtualShDirCall(args)
		if !ok {
			return
		}
		switch cmdName {
		case virtualShCdBuiltin, virtualShPushdBuiltin, virtualShPopdBuiltin:
		default:
			t.Fatalf("unexpected cmdName %q", cmdName)
		}
		_, _ = virtualShDirDirectTarget(cmdName, env, operands)
		_ = stripVirtualShCdFlags(operands)
	})
}
