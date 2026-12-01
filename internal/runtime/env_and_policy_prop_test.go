// SPDX-License-Identifier: MPL-2.0

package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"pgregory.net/rapid"

	"github.com/invowk/invowk/pkg/invowkfile"
)

// TestDefaultEnvBuilder_Prop_TenLevelPrecedenceAndStripping verifies that for
// any subset of the 10 precedence levels, the highest-priority enabled level
// wins, host INVOWK_* and OSC7577_TOKEN variables are stripped when configured,
// and INVOWK_STATE_* in ExtraEnv cannot be overwritten by RuntimeEnvVars.
func TestDefaultEnvBuilder_Prop_TenLevelPrecedenceAndStripping(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	createEnvFile(t, tmpDir, "root.env", "PROP_KEY=lvl2_root_file\n")
	createEnvFile(t, tmpDir, "cmd.env", "PROP_KEY=lvl3_cmd_file\n")
	createEnvFile(t, tmpDir, "impl.env", "PROP_KEY=lvl4_impl_file\n")
	createEnvFile(t, tmpDir, "runtime.env", "PROP_KEY=lvl9_runtime_file\n")

	levelValues := []string{
		"lvl1_host",
		"lvl2_root_file",
		"lvl3_cmd_file",
		"lvl4_impl_file",
		"lvl5_root_var",
		"lvl6_cmd_var",
		"lvl7_impl_var",
		"lvl8_extra",
		"lvl9_runtime_file",
		"lvl10_runtime_var",
	}

	ctx := t.Context()
	rapid.Check(t, func(rt *rapid.T) {
		mask := rapid.IntRange(1, (1<<len(levelValues))-1).Draw(rt, "levelMask")
		stripToken := rapid.Bool().Draw(rt, "stripToken")

		hasLevel := func(lvl int) bool {
			return mask&(1<<(lvl-1)) != 0
		}

		hostEnv := []string{
			"INVOWK_ARG_LEAK=secret",
			"INVOWK_CMD_NAME=forged",
			ansi.ProgramResumeTokenEnv + "=host-resume-token",
		}
		if hasLevel(1) {
			hostEnv = append(hostEnv, "PROP_KEY=lvl1_host")
		}

		inv := &invowkfile.Invowkfile{
			FilePath: invowkfile.FilesystemPath(filepath.Join(tmpDir, "invowkfile.cue")),
			Env:      &invowkfile.EnvConfig{},
		}
		if hasLevel(2) {
			inv.Env.Files = []invowkfile.DotenvFilePath{"root.env"}
		}
		if hasLevel(5) {
			inv.Env.Vars = map[invowkfile.EnvVarName]string{"PROP_KEY": "lvl5_root_var"}
		}

		cmd := testCommandWithScript("prop-cmd", "echo ok", invowkfile.RuntimeNative)
		cmd.Env = &invowkfile.EnvConfig{}
		if hasLevel(3) {
			cmd.Env.Files = []invowkfile.DotenvFilePath{"cmd.env"}
		}
		if hasLevel(6) {
			cmd.Env.Vars = map[invowkfile.EnvVarName]string{"PROP_KEY": "lvl6_cmd_var"}
		}

		impl := &cmd.Implementations[0]
		impl.Env = &invowkfile.EnvConfig{}
		if hasLevel(4) {
			impl.Env.Files = []invowkfile.DotenvFilePath{"impl.env"}
		}
		if hasLevel(7) {
			impl.Env.Vars = map[invowkfile.EnvVarName]string{"PROP_KEY": "lvl7_impl_var"}
		}

		execCtx := NewExecutionContext(ctx, cmd, inv)
		execCtx.SelectedImpl = impl
		execCtx.Env.Cwd = invowkfile.WorkDir(tmpDir)
		execCtx.Env.StripProgramResumeToken = stripToken
		execCtx.Env.ExtraEnv["INVOWK_STATE_BIN_PATH"] = "/trusted/bin"
		if hasLevel(8) {
			execCtx.Env.ExtraEnv["PROP_KEY"] = "lvl8_extra"
		}
		if hasLevel(9) {
			execCtx.Env.RuntimeEnvFiles = []invowkfile.DotenvFilePath{"runtime.env"}
		}
		execCtx.Env.RuntimeEnvVars = map[string]string{
			"INVOWK_STATE_BIN_PATH": "/spoofed/bin",
		}
		if hasLevel(10) {
			execCtx.Env.RuntimeEnvVars["PROP_KEY"] = "lvl10_runtime_var"
		}

		builder := &DefaultEnvBuilder{Environ: func() []string { return hostEnv }}
		got, err := builder.Build(execCtx, invowkfile.EnvInheritAll)
		if err != nil {
			rt.Fatalf("DefaultEnvBuilder.Build() error = %v", err)
		}

		want := ""
		for i := len(levelValues); i >= 1; i-- {
			if hasLevel(i) {
				want = levelValues[i-1]
				break
			}
		}
		if got["PROP_KEY"] != want {
			rt.Fatalf("PROP_KEY = %q, want %q (mask=%010b)", got["PROP_KEY"], want, mask)
		}
		if _, leaked := got["INVOWK_ARG_LEAK"]; leaked {
			rt.Fatal("INVOWK_ARG_LEAK leaked from host env")
		}
		if _, leaked := got["INVOWK_CMD_NAME"]; leaked {
			rt.Fatal("INVOWK_CMD_NAME leaked from host env")
		}
		if got["INVOWK_STATE_BIN_PATH"] != "/trusted/bin" {
			rt.Fatalf("INVOWK_STATE_BIN_PATH = %q, want /trusted/bin", got["INVOWK_STATE_BIN_PATH"])
		}
		_, hasToken := got[ansi.ProgramResumeTokenEnv]
		if stripToken && hasToken {
			rt.Fatalf("%s survived StripProgramResumeToken=true", ansi.ProgramResumeTokenEnv)
		}
		if !stripToken && !hasToken {
			rt.Fatalf("%s missing when StripProgramResumeToken=false", ansi.ProgramResumeTokenEnv)
		}
	})
}

// TestVirtualHostBinaryPolicy_Prop_Matrix verifies virtualHostBinaryPolicy
// across empty, bare, wildcard, and absolute allowlists under host and strict modes.
func TestVirtualHostBinaryPolicy_Prop_Matrix(t *testing.T) {
	t.Parallel()

	binDir := t.TempDir()
	otherDir := t.TempDir()
	toolName := "invowkproptool"
	if goruntime.GOOS == goosWindows {
		toolName += ".exe"
	}
	toolPath := filepath.Join(binDir, toolName)
	otherToolPath := filepath.Join(otherDir, toolName)
	for _, p := range []string{toolPath, otherToolPath} {
		if err := os.WriteFile(p, []byte("echo ok\n"), 0o755); err != nil {
			t.Fatalf("WriteFile(%q) error = %v", p, err)
		}
	}

	modes := []invowkfile.BinaryLookupMode{invowkfile.BinaryLookupModeHost, invowkfile.BinaryLookupModeStrict}
	allowKinds := []string{"empty", "bare", "wildcard", "abs"}
	callKinds := []string{"bare", "rel-in-path", "rel-outside", "abs-in-path", "abs-outside"}

	rapid.Check(t, func(rt *rapid.T) {
		mode := rapid.SampledFrom(modes).Draw(rt, "mode")
		allowKind := rapid.SampledFrom(allowKinds).Draw(rt, "allowKind")
		callKind := rapid.SampledFrom(callKinds).Draw(rt, "callKind")

		var allowed []string
		switch allowKind {
		case "empty":
			allowed = nil
		case "bare":
			allowed = []string{toolName}
		case "wildcard":
			allowed = []string{"*"}
		case "abs":
			allowed = []string{toolPath}
		}

		env := map[string]string{"PATH": binDir}
		policy := newVirtualHostBinaryPolicy(allowed, mode, binDir, env)

		var call, workDir string
		switch callKind {
		case "bare":
			call = toolName
			workDir = binDir
		case "rel-in-path":
			call = "." + string(filepath.Separator) + toolName
			workDir = binDir
		case "rel-outside":
			call = "." + string(filepath.Separator) + toolName
			workDir = otherDir
		case "abs-in-path":
			call = toolPath
			workDir = otherDir
		case "abs-outside":
			call = otherToolPath
			workDir = otherDir
		}

		resolved, err := policy.resolveFromDir(workDir, call)

		wantAllowed := false
		switch allowKind {
		case "empty":
			wantAllowed = false
		case "wildcard":
			// Strict mode admits path-qualified calls only if physically inside strict dirs
			// (never our temp dirs); bare calls in strict mode do not search env["PATH"].
			wantAllowed = mode == invowkfile.BinaryLookupModeHost
		case "abs":
			wantAllowed = callKind == "bare" && mode == invowkfile.BinaryLookupModeHost ||
				callKind == "rel-in-path" || callKind == "abs-in-path"
		case "bare":
			// Bare allowlist in host mode allows bare lookup from PATH and path-qualified
			// targets whose physically resolved dir is in PATH (binDir). Strict mode never
			// includes temp binDir in lookupDirs().
			wantAllowed = mode == invowkfile.BinaryLookupModeHost &&
				(callKind == "bare" || callKind == "rel-in-path" || callKind == "abs-in-path")
		}

		if (err == nil) != wantAllowed {
			rt.Fatalf("resolveFromDir(mode=%s allow=%s call=%s) = (%q, %v), wantAllowed=%t",
				mode, allowKind, callKind, resolved, err, wantAllowed)
		}
		if err == nil && env[EnvVarStateBinPath] != resolved {
			rt.Fatalf("%s = %q, want %q (context: %s)", EnvVarStateBinPath, env[EnvVarStateBinPath], resolved, fmt.Sprintf("%s/%s/%s", mode, allowKind, callKind))
		}
	})
}
