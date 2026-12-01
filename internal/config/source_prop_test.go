// SPDX-License-Identifier: MPL-2.0

package config

import (
	"errors"
	"path/filepath"
	"testing"

	"pgregory.net/rapid"

	"github.com/invowk/invowk/pkg/types"
)

// TestSelectSource_Prop_FailClosedPrecedence verifies the config source
// precedence (--ivk-config > INVOWK_CONFIG > implicit) and fail-closed rejection
// of relative INVOWK_CONFIG values without reading lower-precedence sources.
func TestSelectSource_Prop_FailClosedPrecedence(t *testing.T) {
	t.Parallel()

	absBase := t.TempDir()
	absFlag := types.FilesystemPath(filepath.Join(absBase, "flag.cue"))
	absEnv := filepath.Join(absBase, "env.cue")

	flagChoices := []types.FilesystemPath{"", absFlag, "relative/flag.cue"}
	envChoices := []string{"", absEnv, "relative/env.cue", "   "}

	rapid.Check(t, func(rt *rapid.T) {
		flagPath := rapid.SampledFrom(flagChoices).Draw(rt, "flagPath")
		envVal := rapid.SampledFrom(envChoices).Draw(rt, "envVal")
		nilGetenv := rapid.Bool().Draw(rt, "nilGetenv")

		envLookups := 0
		var getenv func(string) string
		if !nilGetenv {
			getenv = func(key string) string {
				envLookups++
				if key == EnvConfigPath {
					return envVal
				}
				return ""
			}
		}

		sel := SelectSource(LoadOptions{ConfigFilePath: flagPath}, getenv)
		if sel.Problem == nil {
			if err := sel.Validate(); err != nil {
				rt.Fatalf("SelectSource().Validate() error = %v", err)
			}
		}

		if flagPath != "" {
			if sel.Kind != ConfigSourceFlag || sel.Path != flagPath || sel.Problem != nil {
				rt.Fatalf("flag selection = %+v, want kind=flag path=%q problem=nil", sel, flagPath)
			}
			if envLookups != 0 {
				rt.Fatalf("SelectSource called getenv %d times when flag was set", envLookups)
			}
			return
		}

		if nilGetenv || envVal == "" {
			if sel.Kind != ConfigSourceImplicit || sel.Path != "" || sel.Problem != nil {
				rt.Fatalf("implicit selection = %+v, want kind=implicit path=\"\" problem=nil", sel)
			}
			return
		}

		if sel.Kind != ConfigSourceEnv {
			rt.Fatalf("env selection kind = %s, want env", sel.Kind)
		}
		if envVal == "   " {
			if sel.Problem == nil {
				rt.Fatal("whitespace INVOWK_CONFIG produced Problem=nil")
			}
			return
		}
		if !filepath.IsAbs(envVal) {
			if !errors.Is(sel.Problem, ErrConfigEnvNotAbsolute) {
				rt.Fatalf("relative INVOWK_CONFIG Problem = %v, want ErrConfigEnvNotAbsolute", sel.Problem)
			}
			return
		}
		if sel.Problem != nil || sel.Path != types.FilesystemPath(envVal) {
			rt.Fatalf("abs env selection = %+v, want path=%q problem=nil", sel, envVal)
		}
	})
}
