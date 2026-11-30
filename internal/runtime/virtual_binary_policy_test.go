// SPDX-License-Identifier: MPL-2.0

package runtime

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"

	"github.com/invowk/invowk/pkg/invowkfile"
)

type hostBinaryPolicyFixture struct {
	workDir           string
	pathDir           string
	toolName          string
	workTool          string
	pathTool          string
	evilTool          string
	pathSymlink       string
	allowTarget       string
	allowLink         string
	relWorkTool       string
	relMasqueradeTool string
	relNonExec        string
	pathNonExec       string
}

func TestVirtualHostBinaryPolicy_StrictMode(t *testing.T) {
	t.Parallel()

	f := newHostBinaryPolicyFixture(t)

	t.Run("bare allowlist denies workdir and PATH path-qualified calls", func(t *testing.T) {
		t.Parallel()

		env := map[string]string{"PATH": f.pathDir}
		policy := newVirtualHostBinaryPolicy([]string{f.toolName}, invowkfile.BinaryLookupModeStrict, f.workDir, env)
		assertPolicyDeniedAll(t, policy, f.relWorkTool, f.workTool, f.pathTool, f.evilTool)
	})

	t.Run("wildcard denies path-qualified calls outside strict dirs", func(t *testing.T) {
		t.Parallel()

		env := map[string]string{"PATH": f.pathDir}
		policy := newVirtualHostBinaryPolicy([]string{"*"}, invowkfile.BinaryLookupModeStrict, f.workDir, env)
		assertPolicyDeniedAll(t, policy, f.relWorkTool, f.workTool, f.pathTool, f.evilTool)
	})

	t.Run("bare system binary allowed by strict path on Unix", func(t *testing.T) {
		t.Parallel()

		if goruntime.GOOS == goosWindows {
			t.Skip("Unix strict directory layout test")
		}
		if _, err := os.Stat("/bin/sh"); err != nil {
			t.Skip("/bin/sh unavailable")
		}

		policy := newVirtualHostBinaryPolicy([]string{"sh"}, invowkfile.BinaryLookupModeStrict, f.workDir, map[string]string{})
		got, err := policy.resolve("/bin/sh")
		if err != nil {
			t.Fatalf("resolve(/bin/sh) error = %v, want allowed", err)
		}
		if got != "/bin/sh" {
			t.Errorf("resolve(/bin/sh) = %q, want /bin/sh", got)
		}
	})
}

func TestVirtualHostBinaryPolicy_HostModeAndSymlinks(t *testing.T) {
	t.Parallel()

	f := newHostBinaryPolicyFixture(t)

	t.Run("bare allowlist denies outside PATH and allows inside PATH", func(t *testing.T) {
		t.Parallel()

		runEnv := map[string]string{"PATH": f.pathDir}
		policy := newVirtualHostBinaryPolicy([]string{f.toolName}, invowkfile.BinaryLookupModeHost, f.workDir, runEnv)
		assertPolicyDeniedAll(t, policy, f.relWorkTool, f.workTool, f.evilTool, f.relMasqueradeTool)
		assertPolicyAllowedAll(t, policy, runEnv, f.pathTool, f.pathSymlink)
	})

	t.Run("wildcard allows path-qualified calls", func(t *testing.T) {
		t.Parallel()

		env := map[string]string{"PATH": f.pathDir}
		policy := newVirtualHostBinaryPolicy([]string{"*"}, invowkfile.BinaryLookupModeHost, f.workDir, env)
		got, err := policy.resolve(f.relWorkTool)
		if err != nil {
			t.Fatalf("resolve(%q) error = %v", f.relWorkTool, err)
		}
		if got != f.workTool {
			t.Errorf("resolve(%q) = %q, want %q", f.relWorkTool, got, f.workTool)
		}
	})

	t.Run("explicit absolute entry resolves symlinks on both sides", func(t *testing.T) {
		t.Parallel()

		env := map[string]string{"PATH": f.pathDir}
		policy := newVirtualHostBinaryPolicy([]string{f.allowLink}, invowkfile.BinaryLookupModeStrict, f.workDir, env)
		assertPolicyAllowedExact(t, policy, f.allowTarget)
		assertPolicyAllowedExact(t, policy, f.allowLink)
		assertPolicyDeniedAll(t, policy, f.evilTool)
	})

	t.Run("non-executable path-qualified file is denied on Unix", func(t *testing.T) {
		t.Parallel()

		if goruntime.GOOS == goosWindows {
			t.Skip("Unix execute bit check does not apply on Windows")
		}

		nonExecEnv := map[string]string{"PATH": filepath.Dir(f.pathNonExec)}
		for _, mode := range []invowkfile.BinaryLookupMode{invowkfile.BinaryLookupModeHost, invowkfile.BinaryLookupModeStrict} {
			policy := newVirtualHostBinaryPolicy([]string{f.toolName, "*"}, mode, f.workDir, nonExecEnv)
			assertPolicyDeniedAll(t, policy, f.relNonExec, f.pathNonExec)
		}
	})
}

func TestVirtualRuntimes_PathQualifiedBinaryPolicyParity(t *testing.T) {
	t.Parallel()

	if goruntime.GOOS == goosWindows {
		t.Skip("POSIX shell script fixture test")
	}

	baseDir := t.TempDir()
	workDir := filepath.Join(baseDir, "work")
	localTool := writeBinaryFixture(t, workDir, "mytool", "#!/bin/sh\necho ran\n", 0o755)
	_ = writeBinaryFixture(t, filepath.Join(workDir, "nonexec"), "mytool", "#!/bin/sh\necho no\n", 0o644)

	inv := &invowkfile.Invowkfile{
		FilePath: invowkfile.FilesystemPath(filepath.Join(workDir, "invowkfile.cue")),
	}

	bareAllowed := []invowkfile.AllowedBinary{"mytool"}
	for _, mode := range []invowkfile.BinaryLookupMode{invowkfile.BinaryLookupModeHost, invowkfile.BinaryLookupModeStrict} {
		for _, call := range []string{"./mytool", localTool, "./nonexec/mytool"} {
			assertVirtualShBinaryDenied(t, inv, workDir, mode, bareAllowed, call)
			assertVirtualLuaBinaryDenied(t, inv, workDir, mode, bareAllowed, call)
		}
	}

	absAllowed := []invowkfile.AllowedBinary{invowkfile.AllowedBinary(localTool)}
	assertVirtualShBinaryAllowed(t, inv, invowkfile.BinaryLookupModeStrict, absAllowed, "./mytool", "ran")
	assertVirtualLuaBinaryAllowed(t, inv, invowkfile.BinaryLookupModeStrict, absAllowed, "./mytool", "ran\n:0")
}

func newHostBinaryPolicyFixture(t *testing.T) hostBinaryPolicyFixture {
	t.Helper()

	baseDir := t.TempDir()
	workDir := filepath.Join(baseDir, "work")
	pathDir := filepath.Join(baseDir, "pathbin")
	evilDir := filepath.Join(baseDir, "evil")
	linkDir := filepath.Join(baseDir, "links")
	if err := os.MkdirAll(linkDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(linkDir) error = %v", err)
	}

	toolName, scriptBody := binaryFixtureTemplate()
	workTool := writeBinaryFixture(t, workDir, toolName, scriptBody, 0o755)
	pathTool := writeBinaryFixture(t, pathDir, toolName, scriptBody, 0o755)
	evilTool := writeBinaryFixture(t, evilDir, toolName, scriptBody, 0o755)
	otherPathTool := writeBinaryFixture(t, pathDir, "other", scriptBody, 0o755)

	var pathNonExec string
	if goruntime.GOOS != goosWindows {
		_ = writeBinaryFixture(t, filepath.Join(workDir, "nonexec"), toolName, scriptBody, 0o644)
		pathNonExec = writeBinaryFixture(t, filepath.Join(pathDir, "nonexec"), toolName, scriptBody, 0o644)
	}

	pathSymlink := filepath.Join(linkDir, toolName)
	requireHostBinarySymlink(t, pathTool, pathSymlink)

	subDir := filepath.Join(workDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(subDir) error = %v", err)
	}
	requireHostBinarySymlink(t, otherPathTool, filepath.Join(subDir, toolName))
	requireHostBinarySymlink(t, pathDir, filepath.Join(workDir, "alias-dir"))

	allowTarget := writeBinaryFixture(t, filepath.Join(baseDir, "target"), toolName, scriptBody, 0o755)
	allowLink := filepath.Join(linkDir, "allowed-link")
	requireHostBinarySymlink(t, allowTarget, allowLink)

	sep := string(filepath.Separator)
	return hostBinaryPolicyFixture{
		workDir:           workDir,
		pathDir:           pathDir,
		toolName:          toolName,
		workTool:          workTool,
		pathTool:          pathTool,
		evilTool:          evilTool,
		pathSymlink:       pathSymlink,
		allowTarget:       allowTarget,
		allowLink:         allowLink,
		relWorkTool:       "." + sep + toolName,
		relMasqueradeTool: "." + sep + filepath.Join("sub", toolName),
		relNonExec:        "." + sep + filepath.Join("nonexec", toolName),
		pathNonExec:       pathNonExec,
	}
}

func binaryFixtureTemplate() (toolName, scriptBody string) {
	if goruntime.GOOS == goosWindows {
		return "git.bat", "@echo off\r\necho ok\r\n"
	}
	return "git", "#!/bin/sh\necho ok\n"
}

func writeBinaryFixture(t *testing.T, dir, name, body string, mode os.FileMode) string {
	t.Helper()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", dir, err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}
	return path
}

func requireHostBinarySymlink(t *testing.T, target, link string) {
	t.Helper()

	if err := os.Symlink(target, link); err != nil {
		if goruntime.GOOS == goosWindows {
			t.Skipf("symlink creation unavailable on this Windows host: %v", err)
		}
		t.Fatalf("Symlink(%q, %q) error = %v", target, link, err)
	}
}

func assertPolicyDeniedAll(t *testing.T, policy *virtualHostBinaryPolicy, calls ...string) {
	t.Helper()

	for _, call := range calls {
		got, err := policy.resolve(call)
		if err == nil {
			t.Errorf("resolve(%q) = %q, want denial", call, got)
			continue
		}
		if !errors.Is(err, errVirtualHostBinaryDenied) {
			t.Errorf("resolve(%q) error = %v, want errVirtualHostBinaryDenied", call, err)
		}
	}
}

func assertPolicyAllowedAll(t *testing.T, policy *virtualHostBinaryPolicy, env map[string]string, calls ...string) {
	t.Helper()

	for _, call := range calls {
		assertPolicyAllowedExact(t, policy, call)
		if env[EnvVarStateBinPath] != call {
			t.Errorf("INVOWK_STATE_BIN_PATH = %q, want %q", env[EnvVarStateBinPath], call)
		}
	}
}

func assertPolicyAllowedExact(t *testing.T, policy *virtualHostBinaryPolicy, call string) {
	t.Helper()

	got, err := policy.resolve(call)
	if err != nil {
		t.Fatalf("resolve(%q) error = %v, want allowed", call, err)
	}
	if got != call {
		t.Errorf("resolve(%q) = %q, want %q", call, got, call)
	}
}

func assertVirtualShBinaryDenied(
	t *testing.T,
	inv *invowkfile.Invowkfile,
	workDir string,
	mode invowkfile.BinaryLookupMode,
	allowed []invowkfile.AllowedBinary,
	script string,
) {
	t.Helper()

	ctx := newVirtualBinaryTestContext(t, inv, invowkfile.RuntimeVirtualSh, mode, allowed, script)
	if result := NewShRuntime(false).ExecuteCapture(ctx); result.Success() {
		t.Fatalf("ShRuntime mode=%s script=%q succeeded unexpectedly: output=%q", mode, script, result.Output)
	}

	outFile, err := os.CreateTemp(t.TempDir(), "sh-out-*")
	if err != nil {
		t.Fatalf("CreateTemp(stdout) error = %v", err)
	}
	defer func() { _ = outFile.Close() }()
	errFile, err := os.CreateTemp(t.TempDir(), "sh-err-*")
	if err != nil {
		t.Fatalf("CreateTemp(stderr) error = %v", err)
	}
	defer func() { _ = errFile.Close() }()

	if runErr := RunShScript(t.Context(), ShScriptOptions{
		Script:           script,
		WorkDir:          workDir,
		ScriptBasePath:   workDir,
		AllowedBinaries:  allowedBinaryStringsFromList(allowed),
		BinaryLookupMode: mode,
		Stdout:           outFile,
		Stderr:           errFile,
	}); runErr == nil {
		t.Fatalf("RunShScript mode=%s script=%q succeeded unexpectedly", mode, script)
	}
}

func assertVirtualShBinaryAllowed(
	t *testing.T,
	inv *invowkfile.Invowkfile,
	mode invowkfile.BinaryLookupMode,
	allowed []invowkfile.AllowedBinary,
	script, wantOutput string,
) {
	t.Helper()

	ctx := newVirtualBinaryTestContext(t, inv, invowkfile.RuntimeVirtualSh, mode, allowed, script)
	res := NewShRuntime(false).ExecuteCapture(ctx)
	if !res.Success() || strings.TrimSpace(res.Output) != wantOutput {
		t.Fatalf("ShRuntime explicit abs failed: res=%#v, want output %q", res, wantOutput)
	}
}

func assertVirtualLuaBinaryDenied(
	t *testing.T,
	inv *invowkfile.Invowkfile,
	workDir string,
	mode invowkfile.BinaryLookupMode,
	allowed []invowkfile.AllowedBinary,
	binCall string,
) {
	t.Helper()

	luaScript := fmt.Sprintf(`local out, err, code = invowk.capture(%q); print("code=" .. tostring(code))`, binCall)
	ctx := newVirtualBinaryTestContext(t, inv, invowkfile.RuntimeVirtualLua, mode, allowed, luaScript)
	result := NewLuaRuntime(false).ExecuteCapture(ctx)
	if !result.Success() {
		t.Fatalf("LuaRuntime mode=%s execute failed: %v", mode, result.Error)
	}
	if !strings.Contains(result.Output, "code=126") {
		t.Fatalf("LuaRuntime mode=%s bin=%q output=%q, want code=126", mode, binCall, result.Output)
	}

	var stdout, stderr bytes.Buffer
	err := RunLuaScript(t.Context(), LuaScriptOptions{
		Script:           luaScript,
		ScriptName:       "parity.lua",
		WorkDir:          workDir,
		ScriptBasePath:   workDir,
		AllowedBinaries:  allowedBinaryStringsFromList(allowed),
		BinaryLookupMode: mode,
		Stdout:           &stdout,
		Stderr:           &stderr,
	})
	if err != nil {
		t.Fatalf("RunLuaScript mode=%s error = %v", mode, err)
	}
	if !strings.Contains(stdout.String(), "code=126") {
		t.Fatalf("RunLuaScript mode=%s bin=%q stdout=%q, want code=126", mode, binCall, stdout.String())
	}
}

func assertVirtualLuaBinaryAllowed(
	t *testing.T,
	inv *invowkfile.Invowkfile,
	mode invowkfile.BinaryLookupMode,
	allowed []invowkfile.AllowedBinary,
	binCall, wantOutput string,
) {
	t.Helper()

	luaScript := fmt.Sprintf(`local out, _, code = invowk.capture(%q); print(out .. ":" .. tostring(code))`, binCall)
	ctx := newVirtualBinaryTestContext(t, inv, invowkfile.RuntimeVirtualLua, mode, allowed, luaScript)
	res := NewLuaRuntime(false).ExecuteCapture(ctx)
	if !res.Success() || strings.TrimSpace(res.Output) != wantOutput {
		t.Fatalf("LuaRuntime explicit abs failed: res=%#v, want output %q", res, wantOutput)
	}
}

func newVirtualBinaryTestContext(
	t *testing.T,
	inv *invowkfile.Invowkfile,
	runtimeMode invowkfile.RuntimeMode,
	lookupMode invowkfile.BinaryLookupMode,
	allowed []invowkfile.AllowedBinary,
	script string,
) *ExecutionContext {
	t.Helper()

	cmd := &invowkfile.Command{
		Name: "binary-policy-check",
		Implementations: []invowkfile.Implementation{{
			Script: invowkfile.ImplementationScript{Content: invowkfile.ScriptContent(script)},
			Runtimes: []invowkfile.RuntimeConfig{{
				Name:             runtimeMode,
				AllowedBinaries:  allowed,
				BinaryLookupMode: lookupMode,
			}},
			Platforms: []invowkfile.PlatformConfig{{Name: invowkfile.PlatformLinux}, {Name: invowkfile.PlatformMac}},
		}},
	}
	ctx := NewExecutionContext(t.Context(), cmd, inv)
	ctx.SelectedRuntime = runtimeMode
	ctx.SelectedImpl = &cmd.Implementations[0]
	return ctx
}

func allowedBinaryStringsFromList(allowed []invowkfile.AllowedBinary) []string {
	out := make([]string, len(allowed))
	for i, entry := range allowed {
		out[i] = entry.String()
	}
	return out
}
