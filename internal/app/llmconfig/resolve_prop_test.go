// SPDX-License-Identifier: MPL-2.0

package llmconfig

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/invowk/invowk/internal/config"
)

// TestResolve_Prop_PrecedenceAndValidation verifies that Resolve enforces
// flag > env > config > defaults precedence, fails closed with ErrMissingLLMConfig
// when required with no backend configured, and always produces a valid Resolved.
func TestResolve_Prop_PrecedenceAndValidation(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	defaults := Defaults{
		BaseURL:     "https://default.example/v1",
		Model:       "default-model",
		Timeout:     30 * time.Second,
		Concurrency: DefaultConcurrency,
	}

	rapid.Check(t, func(rt *rapid.T) {
		cfg := config.DefaultConfig()
		cfgProvider := rapid.SampledFrom([]config.LLMProvider{"", config.LLMProviderClaude, config.LLMProviderCodex}).Draw(rt, "cfgProvider")
		cfgBaseURL := rapid.SampledFrom([]config.LLMBaseURL{"", "https://cfg.example/v1"}).Draw(rt, "cfgBaseURL")
		cfgModel := rapid.SampledFrom([]config.LLMModelName{"", "cfg-model"}).Draw(rt, "cfgModel")
		cfg.LLM = config.LLMConfig{
			Provider: cfgProvider,
			Model:    cfgModel,
			API: config.LLMAPIConfig{
				BaseURL: cfgBaseURL,
			},
		}

		envURL := rapid.SampledFrom([]string{"", "https://env.example/v1"}).Draw(rt, "envURL")
		envModel := rapid.SampledFrom([]string{"", "env-model"}).Draw(rt, "envModel")
		envKey := rapid.SampledFrom([]string{"", "env-secret"}).Draw(rt, "envKey")
		envConc := rapid.IntRange(0, 4).Draw(rt, "envConc")

		flagProvider := rapid.SampledFrom([]config.LLMProvider{"", config.LLMProviderGemini}).Draw(rt, "flagProvider")
		flagEnable := rapid.Bool().Draw(rt, "flagEnable")
		useDefault := rapid.Bool().Draw(rt, "useDefault")
		changeURL := rapid.Bool().Draw(rt, "changeURL")
		changeModel := rapid.Bool().Draw(rt, "changeModel")
		changeKey := rapid.Bool().Draw(rt, "changeKey")

		opts := ResolveOptions{
			UseConfiguredDefault: useDefault,
			Defaults:             defaults,
			Flags: FlagValues{
				Enable:   flagEnable,
				Provider: flagProvider,
				BaseURL:  "https://flag.example/v1",
				Model:    "flag-model",
				APIKey:   "flag-secret",
				Changed: ChangedFlags{
					BaseURL: changeURL,
					Model:   changeModel,
					APIKey:  changeKey,
				},
			},
			Getenv: func(k string) string {
				switch k {
				case "INVOWK_LLM_URL":
					return envURL
				case "INVOWK_LLM_MODEL":
					return envModel
				case "INVOWK_LLM_API_KEY":
					return envKey
				case "INVOWK_LLM_CONCURRENCY":
					if envConc > 0 {
						return strconv.Itoa(envConc)
					}
				}
				return ""
			},
		}

		got, err := Resolve(ctx, &testLoader{cfg: cfg}, opts)
		hasConfiguredMode := cfgProvider != "" || cfg.LLM.API.HasConfig()
		if flagProvider == "" && !flagEnable && !useDefault {
			if err != nil || got.Mode != ModeNone {
				rt.Fatalf("Resolve(not requested) = (%+v, %v), want ModeNone, nil", got, err)
			}
			return
		}
		if flagProvider == "" && !flagEnable && !hasConfiguredMode {
			if !errors.Is(err, ErrMissingLLMConfig) {
				rt.Fatalf("Resolve() error = %v, want ErrMissingLLMConfig", err)
			}
			return
		}

		if err != nil {
			rt.Fatalf("Resolve() unexpected error = %v", err)
		}
		if validateErr := got.Validate(); validateErr != nil {
			rt.Fatalf("Resolved.Validate() error = %v", validateErr)
		}

		if flagProvider != "" && (got.Mode != ModeProvider || got.Provider != flagProvider) {
			rt.Fatalf("Mode/Provider = (%v, %q), want (provider, %q)", got.Mode, got.Provider, flagProvider)
		}
		if changeURL && got.APIConfig.BaseURL != "https://flag.example/v1" {
			rt.Fatalf("BaseURL = %q, want flag override", got.APIConfig.BaseURL)
		}
		if !changeURL && envURL != "" && got.APIConfig.BaseURL != config.LLMBaseURL(envURL) {
			rt.Fatalf("BaseURL = %q, want env override %q", got.APIConfig.BaseURL, envURL)
		}
		if changeModel && got.APIConfig.Model != "flag-model" {
			rt.Fatalf("Model = %q, want flag override", got.APIConfig.Model)
		}
		if changeKey && got.APIConfig.APIKey != "flag-secret" {
			rt.Fatalf("APIKey = %q, want flag override", got.APIConfig.APIKey)
		}
	})
}
