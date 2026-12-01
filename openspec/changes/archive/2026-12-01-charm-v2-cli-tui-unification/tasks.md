# Tasks

## 1. Remove `lipgloss` v1, `muesli/reflow`, and Legacy `keygen` Import

- [x] 1.1 Convert `internal/tui/theme_colors.go` from `github.com/charmbracelet/lipgloss` (`const`) to `charm.land/lipgloss/v2` (`var`) and confirm `go test ./internal/tui/...` builds cleanly.
- [x] 1.2 Replace `github.com/muesli/reflow` in `internal/tui/embeddable.go` (`truncate.String` and `getANSISuffix`) with `github.com/charmbracelet/x/ansi` cell-width-aware truncation/slicing and add overlay tests in `internal/tui/embeddable_test.go` covering ANSI SGR boundaries and wide CJK/emoji runes.
- [x] 1.3 Verify `charm.land/keygen` (`v0.5.4`) status: upstream `v0.5.4` `go.mod` still declares `module github.com/charmbracelet/keygen` (and `charm.land/wish/v2` requires it), so retain `github.com/charmbracelet/keygen v0.5.4` in `internal/sshserver/server_lifecycle.go` (upstream-blocked residual) and verify `go test -race ./internal/sshserver/...` passes.
- [x] 1.4 Narrowest check: `go test -race ./internal/tui/... ./internal/sshserver/...` passes.

## 2. Migrate `glamour` to `charm.land/glamour/v2` (`v2.1.0`) and Fix `--theme`

- [x] 2.1 Update `cmd/invowk/issue_render.go`, `cmd/invowk/color.go`, and `cmd/invowk/app.go` to `charm.land/glamour/v2` (`v2.1.0`), replacing removed `"auto"` style with Invowk-side background detection (falling back to `"dark"` on non-TTY and `"notty"` when color is disabled), and update `cmd/invowk/issue_render_test.go` accordingly.
- [x] 2.2 Wire `opts.GlamourTheme` via `glamour.WithStylePath` in `internal/tui/format.go` (resolving `""`/`"auto"` cleanly and honoring `--theme` and `"notty"`), add unit tests in `internal/tui/tui_format_test.go` exercising `Format()` with `"light"`, `"dark"`, and `"notty"`, and add `--theme` + `--ivk-color=never` assertions to `tests/cli/testdata/tui_format.txtar`.
- [x] 2.3 Narrowest check: `go test -run 'TestIssueRender|TestFormat' ./cmd/invowk/... ./internal/tui/...` and `go test ./tests/cli/... -run TestCLI/tui_format` pass.

## 3. Migrate `fang` to `charm.land/fang/v2` (`v2.0.1`)

- [x] 3.1 Update imports in `cmd/invowk/root.go`, `cmd/invowk/color_test.go`, and `cmd/invowk/signals_unix_test.go` to `charm.land/fang/v2`, keeping `forceFangHelpColor()` and quiet `*ExitError` handling intact.
- [x] 3.2 Add `fang.WithColorSchemeFunc` in `cmd/invowk/root.go` using Invowk's palette (`cmd/invowk/styles.go`) with Light/Dark adaptation and `ui.color_scheme` / non-TTY dark fallback, and verify `TestFangHelp_ColorControl_*` and `TestFangErrorHandler_QuietExitError` pass.
- [x] 3.3 Narrowest check: `go test -race ./cmd/invowk/...` and `go test ./tests/cli/... -run 'TestCLI/cli_color'` pass.

## 4. Tidy Graph & Completion Gates

- [x] 4.1 Run `make tidy` and verify `github.com/charmbracelet/fang`, `github.com/charmbracelet/glamour`, `github.com/charmbracelet/lipgloss`, `github.com/charmbracelet/bubbles`, `github.com/charmbracelet/bubbletea`, and `github.com/muesli/reflow` are absent from `go.mod`; record upstream-blocked residual `github.com/charmbracelet/x/exp/charmtone` and `github.com/charmbracelet/keygen` findings in change notes.
- [x] 4.2 Review changed Go code for reuse/clarity and run all completion gates from `.agents/rules/checklist.md`: `make lint`, `make test`, `make check-baseline`, `make check-file-length`, `make sonar-local`, `make check-windows-build`, and `make vulncheck`.
