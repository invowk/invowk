# Spec Delta

## ADDED Requirements

### Requirement: OpenSpec router skill stays compatible with skill-package validation
When `@fission-ai/openspec` updates generate or refresh `.agents/skills/openspec/` alongside `.agents/skills/openspec-*/`, repository skill validation and indexing SHALL exclude the OpenSpec-managed router skill from Invowk-authored `agents/openai.yaml` metadata rules and enforce exact index synchronization in `AGENTS.md`.

#### Scenario: Skill package validator excludes OpenSpec router skill
- **WHEN** `scripts/check-skill-packages.py` and `make check-agent-docs` run after upgrading OpenSpec to `2.2.0`
- **THEN** `.agents/skills/openspec/` SHALL be excluded alongside `openspec-*` and `speckit.*` without suppressing validation for Invowk-authored skills
- **AND** `AGENTS.md` and `.agents/rules/version-pinning.md` SHALL index and track `.agents/skills/openspec/` cleanly
