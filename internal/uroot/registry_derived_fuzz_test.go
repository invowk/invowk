// SPDX-License-Identifier: MPL-2.0

package uroot

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func FuzzUrootDerivedPaths(f *testing.F) {
	f.Add("file.txt", "dest.txt", ".gz", false, false)
	f.Add("dir/sub", "out", "/bad", true, true)
	f.Add("../escape", "target", `sub\bad`, true, false)
	f.Add("", "", "", false, true)

	f.Fuzz(func(t *testing.T, op1, op2, suffix string, recursive, decompress bool) {
		if len(op1) > 128 || len(op2) > 128 || len(suffix) > 64 {
			return
		}

		tmpDir := t.TempDir()
		hc := &HandlerContext{
			Dir: tmpDir,
			ValidatePath: func(cwd, p string) (string, error) {
				if filepath.IsAbs(p) {
					return p, nil
				}
				return filepath.Join(cwd, p), nil
			},
		}

		gzipArgs := urootArgs{
			options: []urootOption{
				{name: "S", value: suffix, isBool: false},
			},
			operands: []string{op1},
		}
		if decompress {
			gzipArgs.options = append(gzipArgs.options, urootOption{name: "d", value: "true", isBool: true})
		}
		gzipErr := checkGzipOutputPaths(hc, gzipArgs)
		if strings.ContainsRune(suffix, '/') && gzipErr == nil {
			t.Fatalf("checkGzipOutputPaths accepted slash in -S %q", suffix)
		}

		srcFile := filepath.Join(tmpDir, "src.txt")
		if err := os.WriteFile(srcFile, []byte("x"), 0o600); err != nil {
			t.Fatalf("WriteFile error = %v", err)
		}
		cpArgs := urootArgs{
			operands: []string{srcFile, filepath.Join(tmpDir, filepath.Base(op2))},
		}
		if recursive {
			cpArgs.options = []urootOption{{name: "r", value: "true", isBool: true}}
		}
		_ = cpDerivedPaths(t.Context(), cpArgs, func(derivedPath) error { return nil })

		archivePath := filepath.Join(tmpDir, "archive.tar")
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		entryName := strings.TrimPrefix(op1, "/")
		if entryName == "" {
			entryName = "entry.txt"
		}
		if hdrErr := tw.WriteHeader(&tar.Header{Name: entryName, Mode: 0o644, Size: 1}); hdrErr == nil {
			_, _ = tw.Write([]byte("a"))
		}
		_ = tw.Close()
		if err := os.WriteFile(archivePath, buf.Bytes(), 0o600); err != nil {
			t.Fatalf("WriteFile(archive) error = %v", err)
		}
		tarArgs := urootArgs{
			options: []urootOption{
				{name: "x", value: "true", isBool: true},
				{name: "f", value: archivePath, isBool: false},
			},
			operands: []string{filepath.Join(tmpDir, "extract")},
		}
		_ = tarDerivedPaths(t.Context(), tarArgs, func(derivedPath) error { return nil })
	})
}
