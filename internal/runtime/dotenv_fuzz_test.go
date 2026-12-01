// SPDX-License-Identifier: MPL-2.0

package runtime

import "testing"

func FuzzParseEnvFile(f *testing.F) {
	seeds := [][]byte{
		[]byte("FOO=bar\n"),
		[]byte("export BAZ=\"hello\\nworld\\r\\t\\\\\\\"\\$\"\n"),
		[]byte("SINGLE='literal\\nvalue'\n"),
		[]byte("# comment\r\nEMPTY=\n"),
		[]byte("KEY=val # inline comment\n"),
		[]byte("UNTERMINATED=\"abc"),
		[]byte("MISSING_EQUALS"),
		[]byte("=empty_key"),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		env := make(map[string]string)
		err := ParseEnvFile(env, data, "fuzz.env")
		if err != nil {
			return
		}
		if _, hasEmpty := env[""]; hasEmpty {
			t.Fatal("ParseEnvFile inserted an empty key")
		}
	})
}
