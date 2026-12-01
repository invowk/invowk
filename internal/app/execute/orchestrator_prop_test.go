// SPDX-License-Identifier: MPL-2.0

package execute

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/invowk/invowk/internal/config"
	"github.com/invowk/invowk/pkg/invowkfile"
)

// TestResolveRuntime_Prop_Precedence verifies the 3-level runtime-selection
// precedence (CLI override > config default > command default) and fail-closed
// behavior on disallowed CLI overrides across all platforms.
func TestResolveRuntime_Prop_Precedence(t *testing.T) {
	t.Parallel()

	allRuntimes := []invowkfile.RuntimeMode{
		invowkfile.RuntimeNative,
		invowkfile.RuntimeVirtualSh,
		invowkfile.RuntimeVirtualLua,
		invowkfile.RuntimeContainer,
	}
	allPlatforms := []invowkfile.Platform{
		invowkfile.PlatformLinux,
		invowkfile.PlatformMac,
		invowkfile.PlatformWindows,
	}

	rapid.Check(t, func(rt *rapid.T) {
		platform := rapid.SampledFrom(allPlatforms).Draw(rt, "platform")
		mask := rapid.IntRange(1, (1<<len(allRuntimes))-1).Draw(rt, "runtimeMask")

		var supported []invowkfile.RuntimeConfig
		var supportedModes []invowkfile.RuntimeMode
		for i, mode := range allRuntimes {
			if mask&(1<<i) != 0 {
				supported = append(supported, invowkfile.RuntimeConfig{Name: mode})
				supportedModes = append(supportedModes, mode)
			}
		}

		cmd := &invowkfile.Command{
			Name: "prop-cmd",
			Implementations: []invowkfile.Implementation{
				{
					Runtimes:  supported,
					Platforms: []invowkfile.PlatformConfig{{Name: platform}},
				},
			},
		}

		overrideChoices := append([]invowkfile.RuntimeMode{""}, allRuntimes...)
		override := rapid.SampledFrom(overrideChoices).Draw(rt, "override")
		cfgModeChoices := append([]config.RuntimeMode{""},
			invowkfile.RuntimeNative,
			invowkfile.RuntimeVirtualSh,
			invowkfile.RuntimeVirtualLua,
			invowkfile.RuntimeContainer,
		)
		cfgMode := rapid.SampledFrom(cfgModeChoices).Draw(rt, "cfgDefault")
		var cfg *config.Config
		if cfgMode != "" {
			cfg = &config.Config{DefaultRuntime: cfgMode}
		}

		sel, err := ResolveRuntime(cmd, "prop-cmd", override, cfg, platform)
		if override != "" {
			if !slices.Contains(supportedModes, override) {
				if _, ok := errors.AsType[*RuntimeNotAllowedError](err); !ok {
					rt.Fatalf("disallowed override %q returned err=%v, want *RuntimeNotAllowedError", override, err)
				}
				return
			}
			if err != nil {
				rt.Fatalf("allowed override %q failed: %v", override, err)
			}
			if sel.Mode() != override {
				rt.Fatalf("selected mode = %q, want override %q", sel.Mode(), override)
			}
			return
		}

		if err != nil {
			rt.Fatalf("ResolveRuntime(override=\"\") failed: %v", err)
		}
		if cfg != nil && cfg.DefaultRuntime != "" && slices.Contains(supportedModes, cfg.DefaultRuntime) {
			if sel.Mode() != cfg.DefaultRuntime {
				rt.Fatalf("selected mode = %q, want config default %q", sel.Mode(), cfg.DefaultRuntime)
			}
			return
		}
		wantDefault := cmd.GetDefaultRuntimeForPlatform(platform)
		if sel.Mode() != wantDefault {
			rt.Fatalf("selected mode = %q, want command default %q", sel.Mode(), wantDefault)
		}
	})
}

// TestProjectVariadicArgEnvVars_Prop_CountAndIndexedKeys verifies that
// variadic argument projection sets <ENV>_COUNT, <ENV>_1..N, and joined <ENV>.
func TestProjectVariadicArgEnvVars_Prop_CountAndIndexedKeys(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rapid.Check(t, func(rt *rapid.T) {
		args := rapid.SliceOfN(rapid.StringMatching(`[a-z0-9._-]{1,10}`), 0, 8).Draw(rt, "args")
		index := rapid.IntRange(0, 4).Draw(rt, "index")
		envName := "INVOWK_ARG_FILES"

		inv := &invowkfile.Invowkfile{FilePath: "invowkfile.cue"}
		cmd := &invowkfile.Command{Name: "variadic"}
		execCtx, err := BuildExecutionContext(ctx, BuildExecutionContextOptions{
			Command:    cmd,
			Invowkfile: inv,
			Selection: RuntimeSelection{
				mode:     invowkfile.RuntimeVirtualSh,
				platform: invowkfile.PlatformLinux,
				impl:     &invowkfile.Implementation{},
			},
			Args: args,
		})
		if err != nil {
			rt.Fatalf("BuildExecutionContext() error = %v", err)
		}

		projectVariadicArgEnvVars(BuildExecutionContextOptions{Args: args}, execCtx, index, envName)

		tail := args[min(index, len(args)):]
		if got := execCtx.Env.ExtraEnv[envName+"_COUNT"]; got != strconv.Itoa(len(tail)) {
			rt.Fatalf("%s_COUNT = %q, want %d", envName, got, len(tail))
		}
		if got := execCtx.Env.ExtraEnv[envName]; got != strings.Join(tail, " ") {
			rt.Fatalf("%s = %q, want %q", envName, got, strings.Join(tail, " "))
		}
		for i, wantVal := range tail {
			key := fmt.Sprintf("%s_%d", envName, i+1)
			if got := execCtx.Env.ExtraEnv[key]; got != wantVal {
				rt.Fatalf("%s = %q, want %q", key, got, wantVal)
			}
		}
	})
}
