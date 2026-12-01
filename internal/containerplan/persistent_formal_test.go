// SPDX-License-Identifier: MPL-2.0

package containerplan

import (
	"path/filepath"
	"testing"

	"github.com/invowk/invowk/pkg/invowkfile"
	"pgregory.net/rapid"
)

// TestPersistentContainer_PlanBinding binds PersistentContainer.tla's ResolvePlan
// to ResolvePersistentTarget across random combinations of CLI override,
// config name, create_if_missing, and command identity.
func TestPersistentContainer_PlanBinding(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(rt *rapid.T) {
		hasOverride := rapid.Bool().Draw(rt, "hasOverride")
		hasConfig := rapid.Bool().Draw(rt, "hasConfig")
		hasCfgName := hasConfig && rapid.Bool().Draw(rt, "hasCfgName")
		createIfMissing := hasConfig && rapid.Bool().Draw(rt, "createIfMissing")

		var override invowkfile.ContainerName
		if hasOverride {
			override = "cli-override"
		}
		var cfg *invowkfile.RuntimePersistentConfig
		if hasConfig {
			cfg = &invowkfile.RuntimePersistentConfig{
				CreateIfMissing: createIfMissing,
			}
			if hasCfgName {
				cfg.Name = "cfg-target"
			}
		}

		fullName := CommandNamespace("io.example build")
		invPath := invowkfile.FilesystemPath(filepath.Join("workspace", "invowkfile.cue"))
		req, err := NewPersistentRequest(
			WithCommandFullName(&fullName),
			WithInvowkfilePath(&invPath),
			WithContainerNameOverride(override),
			WithConfig(cfg),
		)
		if err != nil {
			rt.Fatalf("NewPersistentRequest() error = %v", err)
		}

		plan := ResolvePersistentTarget(req)
		if err := plan.Validate(); err != nil {
			rt.Fatalf("plan.Validate() error = %v", err)
		}

		if !hasOverride && !hasConfig {
			if plan.Requested() || plan.Mode() != PersistentModeEphemeral {
				rt.Fatalf("expected ephemeral plan, got %+v", plan)
			}
			return
		}

		if !plan.Requested() || plan.Mode() != PersistentModePersistent {
			rt.Fatalf("expected persistent plan, got %+v", plan)
		}
		if plan.CreateIfMissing() != createIfMissing {
			rt.Fatalf("CreateIfMissing = %v, want %v", plan.CreateIfMissing(), createIfMissing)
		}

		switch {
		case hasOverride:
			if plan.NameSource() != PersistentNameSourceCLI || plan.Name() != override {
				rt.Fatalf("CLI override plan = (%q, %q), want (%q, %q)", plan.NameSource(), plan.Name(), PersistentNameSourceCLI, override)
			}
		case hasCfgName:
			if plan.NameSource() != PersistentNameSourceConfig || plan.Name() != "cfg-target" {
				rt.Fatalf("config plan = (%q, %q), want (%q, cfg-target)", plan.NameSource(), plan.Name(), PersistentNameSourceConfig)
			}
		default:
			if plan.NameSource() != PersistentNameSourceDerived || plan.Name() != DerivePersistentName(req) {
				rt.Fatalf("derived plan = (%q, %q), want derived %q", plan.NameSource(), plan.Name(), DerivePersistentName(req))
			}
		}
	})
}
