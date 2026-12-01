// SPDX-License-Identifier: MPL-2.0

package moduleops

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/invowk/invowk/pkg/types"
)

func FuzzNormalizeZIPPathAndUnpack(f *testing.F) {
	f.Add("demo.invowkmod/invowkmod.cue", `module: "io.invowk.demo"
version: "1.0.0"
`)
	f.Add("../escape.invowkmod/invowkmod.cue", "bad")
	f.Add("/abs/path/invowkmod.cue", "bad")
	f.Add(`demo.invowkmod\scripts\run.sh`, "echo ok")
	f.Add(".", "")
	f.Add("", "")

	f.Fuzz(func(t *testing.T, entryName, content string) {
		clean, err := normalizeZIPPath(entryName)
		if err == nil {
			if clean == "" || clean == "." || clean == ".." ||
				strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "../") {
				t.Fatalf("normalizeZIPPath(%q) returned unsafe path %q", entryName, clean)
			}
		}

		if len(entryName) > 256 || len(content) > 4096 {
			return
		}

		tmpDir := t.TempDir()
		zipPath := filepath.Join(tmpDir, "fuzz.zip")
		zipFile, createErr := os.Create(zipPath)
		if createErr != nil {
			t.Fatalf("Create(fuzz.zip) error = %v", createErr)
		}
		zw := zip.NewWriter(zipFile)
		if w, wErr := zw.Create(entryName); wErr == nil {
			_, _ = w.Write([]byte(content))
		}
		if closeErr := zw.Close(); closeErr != nil {
			_ = zipFile.Close()
			t.Fatalf("zip Close() error = %v", closeErr)
		}
		if closeErr := zipFile.Close(); closeErr != nil {
			t.Fatalf("file Close() error = %v", closeErr)
		}

		destDir := filepath.Join(tmpDir, "dest")
		_, _ = Unpack(t.Context(), UnpackOptions{
			Source:  zipPath,
			DestDir: types.FilesystemPath(destDir),
		})
	})
}
