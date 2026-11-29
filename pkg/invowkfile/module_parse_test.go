// SPDX-License-Identifier: MPL-2.0

package invowkfile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/invowk/invowk/pkg/invowkmod"
)

func TestParseModuleUsesInvowkmodLoadValidation(t *testing.T) {
	t.Parallel()

	moduleDir := filepath.Join(t.TempDir(), "wrong-name.invowkmod")
	if err := os.Mkdir(moduleDir, 0o755); err != nil {
		t.Fatalf("failed to create module dir: %v", err)
	}
	writeParseModuleFile(t, filepath.Join(moduleDir, "invowkmod.cue"), `module: "io.example.actual"
version: "1.0.0"
`)

	_, err := ParseModule(FilesystemPath(moduleDir))
	if err == nil {
		t.Fatal("ParseModule() returned nil error, want validation error")
	}
	if !strings.Contains(err.Error(), "invalid module") {
		t.Fatalf("ParseModule() error = %v, want invowkmod.Load validation error", err)
	}
	if errors.Unwrap(err) == nil {
		t.Fatalf("ParseModule() error = %v, want wrapped module load error", err)
	}
}

func TestParseModuleLoadsValidatedMetadataAndCommands(t *testing.T) {
	t.Parallel()

	moduleDir := filepath.Join(t.TempDir(), "io.example.demo.invowkmod")
	if err := os.Mkdir(moduleDir, 0o755); err != nil {
		t.Fatalf("failed to create module dir: %v", err)
	}
	writeParseModuleFile(t, filepath.Join(moduleDir, "invowkmod.cue"), `module: "io.example.demo"
version: "1.0.0"
`)
	writeParseModuleFile(t, filepath.Join(moduleDir, "invowkfile.cue"), GenerateCUE(&Invowkfile{
		Commands: []Command{
			{
				Name: "build",
				Implementations: []Implementation{
					{
						Script:    ImplementationScript{Content: "echo build"},
						Runtimes:  []RuntimeConfig{{Name: RuntimeVirtualSh}},
						Platforms: AllPlatformConfigs(),
					},
				},
			},
		},
	}))

	mod, err := ParseModule(FilesystemPath(moduleDir))
	if err != nil {
		t.Fatalf("ParseModule() error = %v", err)
	}
	if mod.Metadata == nil {
		t.Fatal("ParseModule() metadata is nil")
	}
	if mod.Commands == nil {
		t.Fatal("ParseModule() commands are nil")
	}
	if got, want := mod.Commands.GetModule(), "io.example.demo"; string(got) != want {
		t.Fatalf("Commands.GetModule() = %q, want %q", got, want)
	}
}

func TestParseLoadedModuleInvowkfileAttachesModuleIdentity(t *testing.T) {
	t.Parallel()

	moduleDir := filepath.Join(t.TempDir(), "io.example.helper.invowkmod")
	if err := os.Mkdir(moduleDir, 0o755); err != nil {
		t.Fatalf("failed to create module dir: %v", err)
	}
	writeParseModuleFile(t, filepath.Join(moduleDir, "invowkmod.cue"), `module: "io.example.helper"
version: "1.0.0"
`)
	writeParseModuleFile(t, filepath.Join(moduleDir, "invowkfile.cue"), GenerateCUE(&Invowkfile{
		Commands: []Command{{
			Name: "build",
			Implementations: []Implementation{{
				Script:    ImplementationScript{Content: "echo build"},
				Runtimes:  []RuntimeConfig{{Name: RuntimeVirtualSh}},
				Platforms: AllPlatformConfigs(),
			}},
		}},
	}))

	loaded, err := invowkmod.Load(FilesystemPath(moduleDir))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	inv, err := ParseLoadedModuleInvowkfile(loaded)
	if err != nil {
		t.Fatalf("ParseLoadedModuleInvowkfile() error = %v", err)
	}
	if inv == nil {
		t.Fatal("ParseLoadedModuleInvowkfile() = nil, want invowkfile")
	}
	if got, want := inv.GetModule(), invowkmod.ModuleID("io.example.helper"); got != want {
		t.Fatalf("Invowkfile.GetModule() = %q, want %q", got, want)
	}
	if inv.ModulePath != FilesystemPath(moduleDir) {
		t.Fatalf("Invowkfile.ModulePath = %q, want %q", inv.ModulePath, moduleDir)
	}
}

func TestParseBytesRejectsInvalidModulePath(t *testing.T) {
	t.Parallel()

	data := []byte(GenerateCUE(&Invowkfile{
		Commands: []Command{{
			Name: "build",
			Implementations: []Implementation{{
				Script:    ImplementationScript{Content: "echo build"},
				Runtimes:  []RuntimeConfig{{Name: RuntimeVirtualSh}},
				Platforms: AllPlatformConfigs(),
			}},
		}},
	}))

	_, err := parseBytes(data, "invowkfile.cue", FilesystemPath(" \t "), nil)
	if !errors.Is(err, ErrInvalidFilesystemPath) {
		t.Fatalf("parseBytes() error = %v, want ErrInvalidFilesystemPath", err)
	}
	if !strings.Contains(err.Error(), "module path:") {
		t.Fatalf("parseBytes() error = %q, want module path prefix", err)
	}
}

func TestParseLoadedModuleInvowkfileRejectsLibraryOnlyBeforeRead(t *testing.T) {
	t.Parallel()

	module := &Module{
		Path:          FilesystemPath(filepath.Join(t.TempDir(), "io.example.library.invowkmod")),
		IsLibraryOnly: true,
	}

	_, err := ParseLoadedModuleInvowkfile(module)
	if !errors.Is(err, ErrModuleInvowkfileUnavailable) {
		t.Fatalf("ParseLoadedModuleInvowkfile() error = %v, want ErrModuleInvowkfileUnavailable", err)
	}
}

func TestParseBytesInModule_AllowsScriptFile(t *testing.T) {
	t.Parallel()

	moduleDir := filepath.Join(t.TempDir(), "io.example.scriptfile.invowkmod")
	scriptsDir := filepath.Join(moduleDir, "scripts")
	if err := os.MkdirAll(scriptsDir, 0o755); err != nil {
		t.Fatalf("mkdir scripts: %v", err)
	}
	scriptPath := filepath.Join(scriptsDir, "build.sh")
	writeParseModuleFile(t, scriptPath, "#!/bin/sh\necho hi\n")
	invowkfilePath := filepath.Join(moduleDir, "invowkfile.cue")
	data := []byte(`cmds: [{
	name: "build"
	implementations: [{
		script: {file: "scripts/build.sh"}
		runtimes: [{name: "virtual-sh"}]
		platforms: [{name: "linux"}]
	}]
}]
`)

	inv, err := ParseBytesInModule(data, invowkfilePath, FilesystemPath(moduleDir))
	if err != nil {
		t.Fatalf("ParseBytesInModule() error = %v", err)
	}
	if inv.ModulePath != FilesystemPath(moduleDir) {
		t.Fatalf("Invowkfile.ModulePath = %q, want %q", inv.ModulePath, moduleDir)
	}

	if _, standaloneErr := ParseBytes(data, invowkfilePath); standaloneErr == nil {
		t.Fatal("ParseBytes() without module context accepted script.file, want error")
	}
}

func writeParseModuleFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write %s: %v", path, err)
	}
}
