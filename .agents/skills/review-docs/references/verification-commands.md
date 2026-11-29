# Verification Commands Reference

Run these automated checks BEFORE manual review to catch mechanical issues.
Record every result as PASS, FAIL, or BLOCKED. A missing command or unavailable environment is
BLOCKED, not a passing review. Any BLOCKED result makes the final audit INCOMPLETE.

## Contents

- [0. Deterministic Run Setup](#0-deterministic-run-setup)
- [1. Documentation Parity](#1-documentation-parity)
- [2. Website Build](#2-website-build)
- [3. Website Typecheck](#3-website-typecheck)
- [4. Version Asset Validation](#4-version-asset-validation)
- [5. Live Documentation Ownership](#5-live-documentation-ownership)
- [5a. Deterministic i18n Stale-Prose Candidate Set](#5a-deterministic-i18n-stale-prose-candidate-set)
- [6. Diagram Readability](#6-diagram-readability)
- [7. D2 Syntax Validation](#7-d2-syntax-validation)
- [7a. Rendered Diagram Manifest Validation](#7a-rendered-diagram-manifest-validation)
- [8. Agent Docs Integrity](#8-agent-docs-integrity)
- [9. Container Image Policy Check](#9-container-image-policy-check)
- [10. CUE Snippet Schema Spot-Check](#10-cue-snippet-schema-spot-check)
- [11. Dual-Prefix Config Snippet Check](#11-dual-prefix-config-snippet-check)
- [11a. LLM-Facing CLI Output Spot-Check](#11a-llm-facing-cli-output-spot-check)
- [12. Programmatic Results and Context Artifact](#12-programmatic-results-and-context-artifact)
- [Execution Order](#execution-order)

## 0. Deterministic Run Setup

```bash
export LC_ALL=C
date +%F
git rev-parse HEAD
git status --short
```

HEAD and porcelain status are diagnostic only. `review_docs.py prepare` records a content hash of
all tracked and untracked repository files; `snapshot-verify` is the authoritative stability gate.

## 1. Documentation Parity

```bash
(cd website && npm run docs:parity)
```

**What it checks**: File parity between `docs/` and `i18n/pt-BR/.../current/`, plus
`<Snippet id="...">` and `<Diagram id="...">` reference parity between locales.

**Expected**: Exit 0, "All checks passed".

**Failure triage**: Lists missing files, mismatched snippet IDs, or missing diagram references.
Check `website/docs-parity-exceptions.json` for known exceptions. If the gap is intentional
(e.g., a page only exists in English), add an exception with justification.

## 2. Website Build

```bash
(cd website && npm run build)
```

**What it checks**: Full build of all locales. Catches broken links (`onBrokenLinks: 'throw'`),
missing MDX imports, syntax errors, and unresolved snippet/diagram references.

**Expected**: Exit 0, successful build for all locales (en + pt-BR).

**Failure triage**: Read the build error. Common causes: broken internal links, missing
`<Snippet>` import statement in MDX, unescaped `${...}` in snippet data, or new page not
added to `sidebars.ts`.

## 3. Website Typecheck

```bash
(cd website && npm run typecheck)
```

**What it checks**: TypeScript correctness for Docusaurus config, snippet aggregation, custom
components, and page code.

**Expected**: Exit 0.

**Failure triage**: Fix TypeScript errors in website source files. Common causes: stale snippet
imports, removed snippet data exports, or component prop drift.

## 4. Version Asset Validation

```bash
node scripts/validate-version-assets.mjs
```

**What it checks**: Current and versioned snippet/diagram asset registries are internally
consistent without manually reviewing frozen versioned docs.

**Expected**: Exit 0.

**Failure triage**: Regenerate or repair version asset snapshots with the repository's version
asset scripts. Do not hand-edit frozen versioned docs unless explicitly backporting.

## 5. Live Documentation Ownership

Validate exact page ownership, checklist IDs, source paths/globs, counts, and inventories before
spawning subagents:

```bash
.agents/skills/review-docs/scripts/review_docs.py validate
```

**What it checks**: Every live website page has exactly one literal ownership entry, one
non-mechanical semantic check, and at least one resolvable source of truth. It rejects missing or
stale pages, duplicate or case-colliding paths, unknown/cross-surface checks, policy-only owners,
excluded versioned docs, empty source lists, and source globs that match nothing. It also validates
contiguous checklist IDs and registered simplification IDs.

**Expected**: JSON summary with current derived counts and exit 0.

**Failure triage**: Add a semantic checklist check or repair
`references/doc-ownership.json`. Never satisfy coverage with a broad directory claim or a
mechanical navigation/policy check.

## 5a. Deterministic i18n Stale-Prose Candidate Set

Use this command for S4-C05:

```bash
.agents/skills/review-docs/scripts/review_docs.py i18n-candidates --days 60 --limit 3
```

The tool reads the latest commit epoch for each exact English/pt-BR pair with `git log --follow`.
It selects a page only when the English page is strictly more than 60 days newer than its locale
mirror, sorts by descending lag then path, and takes three. Missing mirrors remain structural
parity failures. Missing history, shallow-history gaps, or uncommitted locale-pair changes are
BLOCKED; the tool never substitutes file mtimes or today's date.

Only produce a finding when a selected page has an exact factual mismatch and satisfies the
Finding Admission Gate. General translation quality concerns remain uncounted candidates.

## 6. Diagram Readability

```bash
./scripts/check-diagram-readability.sh
```

**What it checks**: Five guardrails on all flowcharts in `docs/diagrams/flowcharts/`:
explicit `direction:` setting, `Start:` node exists, `Start` has `shape: oval`,
at least one `Start -> ...` edge, and explicit labels on every edge leaving a decision diamond.

**Expected**: Exit 0, all flowcharts pass.

**Failure triage**: Fix the D2 source file to meet the readability requirements. Use the
`/d2-diagrams` skill for guidance.

## 7. D2 Syntax Validation

```bash
while IFS= read -r f; do
  echo "=== $f ==="
  d2 validate "$f" 2>&1
done < <(LC_ALL=C find docs/diagrams -path '*/experiments/*' -prune -o -type f -name '*.d2' -print | LC_ALL=C sort)
```

**What it checks**: D2 syntax validity for every live diagram source file from the inventory.

**Expected**: All files validate without errors.

**Failure triage**: Fix D2 syntax errors. Common issues: unquoted labels with special characters,
missing closing braces, invalid `vars` blocks.

## 7a. Rendered Diagram Manifest Validation

```bash
make check-diagram-renders
```

**What it checks**: Committed rendered SVG manifests and source hashes are current, without
rerendering diagrams.

**Expected**: Exit 0, no stale, missing, or orphaned rendered diagrams.

**Failure triage**: Run `make render-diagrams`, review the D2/SVG changes, then rerun this check.

## 8. Agent Docs Integrity

```bash
make check-agent-docs
```

**What it checks** (`scripts/check-agent-docs.sh`):

- AGENTS.md rule, skill, agent and command indexes match the filesystem;
- the `.agents/runbooks/README.md` and `.agents/memorials/README.md` indexes match their
  directories;
- no non-canonical `.claude` alias references (plus an advisory, non-failing duplicate-policy
  scan);
- the skill-package validator (`scripts/check-skill-packages.py`) and its tests
  (`scripts/test_check_skill_packages.py`);
- this skill's own contract: `.agents/skills/review-docs/scripts/review_docs.py validate` and
  `test_review_docs.py`.

A broken review-docs checklist, ownership contract or README locator therefore fails this gate
too.

**Expected**: Exit 0, no drift detected.

**Failure triage**: Read which section failed. Update the matching index (AGENTS.md or a
README index) to the current filesystem state, fix the skill frontmatter or `agents/openai.yaml`,
or repair the review-docs contract per §5.

## 9. Container Image Policy Check

```bash
grep -rn 'ubuntu:\|alpine:\|mcr.microsoft.com' README.md website/docs/ \
  website/src/components/Snippet/data/ \
  website/i18n/pt-BR/docusaurus-plugin-content-docs/current/ docs/architecture/ \
  || echo "Container image policy: PASS"
```

**What it checks**: No prohibited container images (Ubuntu, Alpine, Windows) in any live/current
documentation surface covered by the review: README, current website docs, snippet data, current
pt-BR docs, and architecture prose. Frozen versioned snapshots are validated by version
asset checks and are not manually reviewed by this gate.

**Expected**: No matches (all PASS), or only language-specific images like `golang:1.27`,
`python:3-slim` in language-specific runtime demos.

**Failure triage**: Replace with `debian:stable-slim`. See `AGENTS.md` "Hard invariants"
(container bullet).

## 10. CUE Snippet Schema Spot-Check

This is a manual review — no single command catches all drift patterns. The most effective
approach is:

```bash
# Find all CUE snippets with implementation blocks
grep -n 'implementations:' website/src/components/Snippet/data/*.ts

# Cross-check: each should have a nearby platforms: field
# (unless it's a partial/fragment snippet)
```

Then apply the full pattern checklist from `references/cue-drift-patterns.md`:
- `implementations:` blocks have `platforms:`
- `cmds` uses list syntax `[{...}]` not map syntax `{...}`
- `runtimes`/`platforms` are struct lists not string arrays
- Module requires use `git_url` not `git`
- Version constraints have no `v` prefix
- Config `includes` paths end with `.invowkmod`

## 11. Dual-Prefix Config Snippet Check

```bash
# List all config-related snippet IDs
grep -n "'config/" website/src/components/Snippet/data/config.ts
grep -n "'reference/config/" website/src/components/Snippet/data/config.ts
```

**What to check**: For each `config/X` snippet, verify a corresponding `reference/config/X`
exists with equivalent content (adapted for its page context). Common drift: one prefix
gets updated after a config change but the other is forgotten.

## 11a. LLM-Facing CLI Output Spot-Check

Used by SA-12 (`§S12: LLM-Facing CLI Outputs and Prompts`) alongside reading source code:

```bash
# Inspect live LLM-facing CLI outputs directly
go run . agent guide
for t in runtimes modules config security cli; do go run . agent guide "$t"; done
go run . agent guide --format json | jq '{topic, size: (.content | length), commands: (.commands | length)}'
go run . agent schema
go run . agent audit prompt --format json | jq 'keys'
go run . agent cmd prompt --format json | jq '{target, schemas: (.schemas | keys), ops: [.operations[].operation]}'
go run . agent mod prompt --format json | jq '{target, schemas: (.schemas | keys), ops: [.operations[].operation]}'

# Run targeted prompt, guide, schema, and Cobra-tree sync tests
go test -race ./internal/agentcmd/... ./internal/audit/... ./cmd/invowk/... \
  -run 'Test(RenderGuide|RenderSchema|RenderAuditPrompt|PromptCatalog|AgentGuide|SystemPrompt|BuildUserPrompt)'
```

**What to check**: Every field, enum, default, runtime detail (`virtual-lua` `arg`/`...`, no `invowk.args`), non-sandbox invariant, Linux-only `debian:stable-slim` rule, command tree entry, and exit code emitted by live commands matches the current CUE schemas and runtime code.

## 12. Programmatic Results and Context Artifact

Write the nine gate results to an external JSON file. Use `FAIL` when the command ran and found a
problem; use `BLOCKED` when the command or required environment was unavailable.

```json
{
  "docs-parity": {"status": "PASS", "detail": "All checks passed", "exit_code": 0},
  "container-policy": {"status": "PASS", "detail": "No prohibited images", "exit_code": 0},
  "diagram-readability": {"status": "PASS", "detail": "All checks passed", "exit_code": 0},
  "d2-validate": {"status": "PASS", "detail": "All sources valid", "exit_code": 0},
  "diagram-renders": {"status": "PASS", "detail": "Manifest current", "exit_code": 0},
  "check-agent-docs": {"status": "PASS", "detail": "Indexes current", "exit_code": 0},
  "version-assets": {"status": "PASS", "detail": "Snapshots valid", "exit_code": 0},
  "website-typecheck": {"status": "PASS", "detail": "Typecheck passed", "exit_code": 0},
  "website-build": {"status": "PASS", "detail": "Build passed", "exit_code": 0}
}
```

Generate canonical context outside the repository:

```bash
mkdir -p /tmp/review-docs/results
.agents/skills/review-docs/scripts/review_docs.py prepare \
  --checks /tmp/review-docs/checks.json \
  --output /tmp/review-docs/context.json
```

The command revalidates ownership, embeds sorted live inventories, computes the i18n candidate
set, records HEAD, and hashes tracked plus untracked repository content. Audit outputs inside the
repository are rejected so the tool cannot invalidate its own snapshot.

## Execution Order

Commands and their order: `SKILL.md` Step 1, after the §0 setup. Additionally run the §10, §11, and
§11a manual/spot checks while the website build runs (or during SA-3/SA-7/SA-12); the build runs last because it is slowest and
also catches issues from earlier steps. Finish with the §12 checks JSON and `prepare`.
