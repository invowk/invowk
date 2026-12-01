// SPDX-License-Identifier: MPL-2.0

package agentcmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/invowk/invowk/internal/app/modulesync"
	"github.com/invowk/invowk/internal/modulelock"
	"github.com/invowk/invowk/pkg/invowkmod"
	"github.com/invowk/invowk/pkg/types"
)

// TestAgentCmd_AgentEditSerializationBinding binds every internal/agentcmd
// file-mutating helper (writeChangedModuleFiles, writeModuleBundle,
// removeValidatedModuleDir, writeInvowkfileSafe, applyInvowkfileRemovalSafe,
// lockTargetProjectIfConfigured) to ConcurrentModuleEdits.tla's AgentProg
// under project EditLocks.
func TestAgentCmd_AgentEditSerializationBinding(t *testing.T) {
	t.Parallel()

	t.Run("writeChangedModuleFiles holds project lock and rejects concurrent change", func(t *testing.T) {
		t.Parallel()

		modulePath := writeModuleFixture(t, t.TempDir(), "io.example.agent")
		modPath := filepath.Join(modulePath, invowkmodFileName)
		filePath := filepath.Join(modulePath, invowkfileFileName)
		modBefore := string(readFixtureFile(t, modPath))
		fileBefore := string(readFixtureFile(t, filePath))
		cacheDir := types.FilesystemPath(t.TempDir())

		locker := &agentRecordingLocker{inner: modulelock.NewFileLocker()}
		locks := modulesync.EditLocks{Locker: locker, CacheDir: cacheDir}
		current := loadedModule{
			Path:          modulePath,
			ModuleID:      "io.example.agent",
			InvowkmodCUE:  modBefore,
			InvowkfileCUE: fileBefore,
		}
		updatedMod := "module: \"io.example.agent\"\nversion: \"1.1.0\"\n"
		if err := writeChangedModuleFiles(t.Context(), locks, current, updatedMod, fileBefore); err != nil {
			t.Fatalf("writeChangedModuleFiles() error = %v", err)
		}
		if len(locker.lockPaths()) != 1 {
			t.Fatalf("expected 1 lock path, got %d", len(locker.lockPaths()))
		}

		staleLocker := &agentRecordingLocker{
			inner: modulelock.NewFileLocker(),
			beforeGrant: func() {
				_ = os.WriteFile(modPath, []byte("module: \"io.example.agent\"\nversion: \"9.9.9\"\n"), 0o644)
			},
		}
		err := writeChangedModuleFiles(t.Context(), modulesync.EditLocks{Locker: staleLocker, CacheDir: cacheDir}, loadedModule{
			Path:          modulePath,
			ModuleID:      "io.example.agent",
			InvowkmodCUE:  updatedMod,
			InvowkfileCUE: fileBefore,
		}, "module: \"io.example.agent\"\nversion: \"1.2.0\"\n", fileBefore)
		if err == nil || !strings.Contains(err.Error(), "changed while the change was generated") {
			t.Fatalf("writeChangedModuleFiles(stale) error = %v, want changed while the change was generated", err)
		}
	})

	t.Run("writeModuleBundle and removeValidatedModuleDir hold project lock", func(t *testing.T) {
		t.Parallel()

		parentDir := t.TempDir()
		moduleID := invowkmod.ModuleID("io.example.bundle")
		modulePath := filepath.Join(parentDir, moduleID.String()+invowkmod.ModuleSuffix)
		cacheDir := types.FilesystemPath(t.TempDir())
		locker := &agentRecordingLocker{inner: modulelock.NewFileLocker()}
		locks := modulesync.EditLocks{Locker: locker, CacheDir: cacheDir}

		modCUE := moduleCUE(moduleID.String())
		fileCUE := moduleInvowkfileCUE()
		if err := writeModuleBundle(t.Context(), locks, moduleID, modulePath, modCUE, fileCUE, true); err != nil {
			t.Fatalf("writeModuleBundle() error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(modulePath, "scripts")); err != nil {
			t.Fatalf("scripts dir missing: %v", err)
		}
		if err := removeValidatedModuleDir(t.Context(), locks, modulePath); err != nil {
			t.Fatalf("removeValidatedModuleDir() error = %v", err)
		}
		if _, err := os.Stat(modulePath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("modulePath still exists after removeValidatedModuleDir: %v", err)
		}
		if len(locker.lockPaths()) != 2 {
			t.Fatalf("expected 2 lock acquisitions (create + remove), got %d", len(locker.lockPaths()))
		}
	})

	t.Run("writeInvowkfileSafe, applyInvowkfileRemovalSafe, and lockTargetProjectIfConfigured", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		targetPath := filepath.Join(dir, invowkfileFileName)
		cacheDir := types.FilesystemPath(t.TempDir())

		noopUnlock, err := lockTargetProjectIfConfigured(t.Context(), modulesync.EditLocks{}, targetPath)
		if err != nil {
			t.Fatalf("lockTargetProjectIfConfigured(nil) error = %v", err)
		}
		if err := noopUnlock(); err != nil {
			t.Fatalf("noopUnlock() error = %v", err)
		}

		locker := &agentRecordingLocker{inner: modulelock.NewFileLocker()}
		locks := modulesync.EditLocks{Locker: locker, CacheDir: cacheDir}

		initial := "cmds: []\n"
		if err := writeInvowkfileSafe(t.Context(), locks, targetPath, "", false, initial); err != nil {
			t.Fatalf("writeInvowkfileSafe(create) error = %v", err)
		}
		updated := "cmds: [// edited\n]\n"
		if err := writeInvowkfileSafe(t.Context(), locks, targetPath, initial, true, updated); err != nil {
			t.Fatalf("writeInvowkfileSafe(update) error = %v", err)
		}
		// Concurrent change mismatch fails closed without overwriting.
		if err := writeInvowkfileSafe(t.Context(), locks, targetPath, initial, true, "cmds: [// overwrite\n]\n"); err == nil {
			t.Fatal("writeInvowkfileSafe(stale) expected concurrent-edit error, got nil")
		}
		// Rewrite with non-empty remaining content, then remove when empty.
		reduced := "cmds: [// one left\n]\n"
		if err := applyInvowkfileRemovalSafe(t.Context(), locks, targetPath, updated, reduced); err != nil {
			t.Fatalf("applyInvowkfileRemovalSafe(rewrite) error = %v", err)
		}
		if err := applyInvowkfileRemovalSafe(t.Context(), locks, targetPath, reduced, ""); err != nil {
			t.Fatalf("applyInvowkfileRemovalSafe(delete) error = %v", err)
		}
		if _, err := os.Stat(targetPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("targetPath still exists after empty removal: %v", err)
		}
		if len(locker.lockPaths()) != 5 {
			t.Fatalf("expected 5 lock acquisitions, got %d", len(locker.lockPaths()))
		}
	})
}
