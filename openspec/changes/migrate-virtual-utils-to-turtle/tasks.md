# Tasks

## 1. Spike B — Empirical Go/No-Go Validation

- [ ] 1.1 Create an isolated disposable worktree/branch and measure `invowk` binary sizes and build times across three builds: current `u-root` baseline, 28 baseline `charm.land/turtle/coreutils/programs/*` imports, and ~80 curated `coreutils/programs/*` imports; record the measurements in `design.md`.
- [ ] 1.2 Prototype `invowkPolicyFS` (`fsx.FS`) in the spike branch and verify trailing-separator / no-follow behavior (`rm -f link/`, `mv link/ x`, `ln -sf t dir/`, `ln -sf t dir/.`) against `internal/runtime/virtual_path_nofollow_test.go` on Linux and Windows cross-build (`make check-windows-build`).
- [ ] 1.3 Run `internal/runtime/virtual_path_derived_test.go` and `tests/cli/testdata/virtual_uroot*.txtar` against the spike prototype, classifying every failure between expected breaking changes (`[uroot]` prefix removal, strict flags, `cp -P` / `tar -x` semantics) and implementation gaps (`ln`, `tar -c`, `FsPath()`).
- [ ] 1.4 Assess upstream `charm.land/turtle` release cadence and bugfix churn, resolve open questions in `design.md` (package rename `internal/vutils` vs `internal/virtualutils`, trailing-separator shim if needed, Go/No-Go threshold), and verify `go test ./internal/runtime/ -run TestVirtualPath` passes in the spike before proceeding to Group 2.

## 2. Introduce `invowkPolicyFS` (`fsx.FS`) and Turtle Registry Adapter (28 Utilities)

- [ ] 2.1 Add pinned versions of `charm.land/turtle/coreutils` and `charm.land/turtle/fsx` to `go.mod` and verify `go mod tidy` succeeds cleanly without conflicts.
- [ ] 2.2 Implement `invowkPolicyFS` (`fsx.FS` + `fs.StatFS` + `fsx.ChownFS`, omitting `fsx.SyncFS`) delegating follow operations to `virtualPathValidator.validate` and no-follow operations to `virtualPathValidator.validateNoFollow`, and verify with unit tests covering every interface method under both `restricted` and `full` access (including dangling symlinks and Windows junctions).
- [ ] 2.3 Implement the 28-utility registry adapter with `coreutils.Runtime.Exec = nil` (fail-closed), standard POSIX/GNU diagnostics (no `[uroot]` prefix), `*coreutils.ExitError` exit code propagation, and any trailing-separator pre-check shim required by Spike B; verify with unit tests covering `go test -race ./internal/uroot/...` (or renamed package `./internal/vutils/...`).

## 3. Integrate with `ShRuntime` and `LuaRuntime` & Remove `u-root`

- [ ] 3.1 Wire `ShRuntime` (`internal/runtime/sh.go`) and `LuaRuntime` (`internal/runtime/lua.go`) to invoke the `invowkPolicyFS`-backed registry (propagating `*coreutils.ExitError.Code` in `runVirtualUtility`) and verify parity with `go test -race ./internal/runtime/ -run "TestVirtual|TestSh|TestLua"`.
- [ ] 3.2 Delete the 12 `u-root` wrappers, 16 custom utility implementations, `internal/uroot/registry_operands.go`, `internal/uroot/registry_derived.go`, and their obsolete unit tests; remove `github.com/u-root/u-root` from `go.mod` and verify `go mod why github.com/u-root/u-root` reports no production usage.
- [ ] 3.3 Apply any agreed package rename (`internal/uroot/` -> `internal/vutils/` if decided in 1.4), run `go test -race ./internal/runtime/ -run "TestVirtual|TestSh|TestLua"`, and confirm all virtual path, no-follow, `cd`, and Lua utility tests pass.

## 4. Update Formal Comments, CLI Tests, Mirrors, Docs, and Agent Guidance

- [ ] 4.1 Update prose comments in `formal/alloy/VirtualPathHarness.als` that mention `internal/uroot/registry_derived.go`, and verify `python3 scripts/formal.py correspondence` passes with zero drift.
- [ ] 4.2 Update `tests/cli/testdata/virtual_uroot*.txtar` (and matching `native_*.txtar` mirrors where applicable) for dropped `[uroot]` prefixes, strict flag errors, `cp -P`, and `tar -x` stdin/pipe support, then verify `make test-cli` passes (including `TestShRuntimeMirrorCoverage` and `TestVirtualNativeCommandPathAlignment`).
- [ ] 4.3 Update `website/docs/runtime-modes/virtual.mdx`, `.agents/rules/windows.md`, `.agents/skills/uroot/`, and `AGENTS.md` to reflect `charmbracelet/turtle`, per-operation `invowkPolicyFS` enforcement, and updated package/diagnostic behavior, then verify `make check-agent-docs && cd website && npm run build`.

## 5. Completion Gates

- [ ] 5.1 Run `.agents/rules/checklist.md` code hygiene and static checks: `make tidy`, `make license-check`, `make lint`, `make check-baseline`, `make check-file-length`, `make check-windows-build`, and `make sonar-local`, fixing all reported issues.
- [ ] 5.2 Run the full test suite (`make test`) and verify all tests pass without skipped or relaxed assertions.
- [ ] 5.3 Run `/learn` to capture durable lessons across rules, skills, and memorials, then re-verify `make check-agent-docs`.

## Workflow follow-up

- Archive `migrate-virtual-utils-to-turtle` via `/openspec-archive-change` once implementation and all completion gates pass, unblocking `expand-virtual-utils-catalog`.
