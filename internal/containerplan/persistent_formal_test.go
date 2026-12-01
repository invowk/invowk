// SPDX-License-Identifier: MPL-2.0

package containerplan

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/invowk/invowk/pkg/containerargs"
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
			if len(plan.Name()) > containerargs.MaxContainerNameLength {
				rt.Fatalf("derived name %q exceeds max length %d", plan.Name(), containerargs.MaxContainerNameLength)
			}
		}
	})

	cmdOnly := CommandNamespace("build")
	invA := invowkfile.FilesystemPath(filepath.Join("ws-a", "invowkfile.cue"))
	invB := invowkfile.FilesystemPath(filepath.Join("ws-b", "invowkfile.cue"))
	reqA, err := NewPersistentRequest(WithCommandName(&cmdOnly), WithInvowkfilePath(&invA))
	if err != nil {
		t.Fatalf("NewPersistentRequest(reqA) error = %v", err)
	}
	reqB, err := NewPersistentRequest(WithCommandName(&cmdOnly), WithInvowkfilePath(&invB))
	if err != nil {
		t.Fatalf("NewPersistentRequest(reqB) error = %v", err)
	}
	if DerivePersistentName(reqA) == DerivePersistentName(reqB) {
		t.Fatalf("DerivePersistentName failed to distinguish invowkfile paths: %q", DerivePersistentName(reqA))
	}

	punctOnly := CommandNamespace("!!!")
	reqEmptySlug, err := NewPersistentRequest(WithCommandFullName(&punctOnly))
	if err != nil {
		t.Fatalf("NewPersistentRequest(punctOnly) error = %v", err)
	}
	if got := string(DerivePersistentName(reqEmptySlug)); !strings.Contains(got, "-cmd-") {
		t.Fatalf("DerivePersistentName(empty slug) = %q, want -cmd- fallback", got)
	}

	longNS := CommandNamespace(strings.Repeat("segment.", 20) + "run")
	reqLong, err := NewPersistentRequest(WithCommandFullName(&longNS), WithInvowkfilePath(&invA))
	if err != nil {
		t.Fatalf("NewPersistentRequest(longNS) error = %v", err)
	}
	longName := DerivePersistentName(reqLong)
	if len(longName) > containerargs.MaxContainerNameLength {
		t.Fatalf("DerivePersistentName(long) len = %d, want <= %d", len(longName), containerargs.MaxContainerNameLength)
	}
	if err := longName.Validate(); err != nil {
		t.Fatalf("DerivePersistentName(long).Validate() error = %v", err)
	}
}
