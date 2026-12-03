# Tasks

## 1. Finalize Curated Allowlist and Binary-Size Audit

- [ ] 1.1 Verify `migrate-virtual-utils-to-turtle` is archived and resolve Tier 2 host-metadata utilities (`id`, `logname`, `nproc`, `uname`, `whoami`), `xargs -p` policy, and the binary-size ceiling from C1 Spike B in `design.md`.
- [ ] 1.2 Audit all allowlisted `charm.land/turtle/coreutils/programs/*` packages in the pinned Turtle version for direct `os.*`, `os/exec`, or `syscall` bypasses, and verify the allowlist excludes `which` and Tier 3 tools with an automated unit test + `go build .`.

## 2. Implement `virtualUtilityExecBridge` (`coreutils.Runtime.Exec`)

- [ ] 2.1 Implement `virtualUtilityExecBridge` routing nested invocations (`xargs`, `env`, `timeout`, `time`, `find -exec`/`-execdir`) through the utility registry (including `nestedBuilders`: `echo`, `false`, `printf`, `pwd`, `test`, `true`) when `virtual.utilities.enabled: true` and falling back to `virtualHostBinaryPolicy.resolveFromDir` otherwise.
- [ ] 2.2 Enforce `StripProgramResumeToken` (`OSC7577_TOKEN`), `INVOWK_STATE_BIN_PATH` / `invowk.state.bin_path` updates, `opts.Dir` validation, and `virtual.utilities.enabled: false` isolation across both `ShRuntime` and `LuaRuntime`, and verify with `go test -race ./internal/runtime/ -run "TestVirtual.*Nested|TestVirtualBinaryPolicy"`.

## 3. Register Curated Utilities, Tests, Mirrors, and Docs

- [ ] 3.1 Register the audited Tier 1 (and any approved Tier 2) utilities plus `nestedBuilders` in the shared virtual utility registry, adding `xargs -p` guard logic if configured in 1.1, and verify unit tests pass across Linux and Windows (`make check-windows-build`).
- [ ] 3.2 Add unit and CLI testscript coverage (with `native_*.txtar` mirrors where applicable) for `sed -i`, `diff`, `patch`, `zip`/`unzip`, `sha256sum`, `chmod`, `readlink`, `xargs`, `find -exec`, `env`, `timeout`, `which` exclusion, and `virtual-lua` parity, then verify `go test -race ./internal/runtime/... && make test-cli`.
- [ ] 3.3 Update `website/docs/runtime-modes/virtual.mdx` and `README.md` with the expanded built-in utility catalog, explicit exclusions (`which`, etc.), and nested execution rules, then verify `cd website && npm run build`.

## 4. Completion Gates

- [ ] 4.1 Run `.agents/rules/checklist.md` code hygiene and static checks: `make tidy`, `make license-check`, `make lint`, `make check-baseline`, `make check-file-length`, `make check-windows-build`, and `make sonar-local`, fixing all reported issues.
- [ ] 4.2 Run the full test suite (`make test`) and verify all tests pass without skipped or relaxed assertions.
- [ ] 4.3 Run `/learn` to record durable lessons across rules, skills, and memorials, then re-verify `make check-agent-docs`.

## Workflow follow-up

- Archive `expand-virtual-utils-catalog` via `/openspec-archive-change` once implementation and all completion gates pass.
