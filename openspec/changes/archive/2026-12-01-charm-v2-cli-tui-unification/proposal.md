# Proposal

## Why

Invowk already uses `charm.land/*/v2` for `bubbles`, `bubbletea`, `lipgloss`, `log`, and `wish`, yet three deprecated v1 dependencies (`github.com/charmbracelet/fang`, `github.com/charmbracelet/glamour`, `github.com/charmbracelet/lipgloss`) plus `github.com/muesli/reflow` keep the deprecated Charm v1 dependency tree (`bubbletea` v1, `bubbles` v0.21, `termenv`) alive in `go.mod`. In addition, `internal/tui/format.go` currently ignores `FormatOptions.GlamourTheme`, silently dropping `--theme` and `"notty"` styling in `invowk tui format`.

## What Changes

- Migrate `github.com/charmbracelet/fang` (`v1.0.0`) to `charm.land/fang/v2` (`v2.0.1`), aligning help and error color schemes with Invowk's palette via `fang.WithColorSchemeFunc` while preserving `--ivk-color` and quiet `*ExitError` behavior.
- Migrate `github.com/charmbracelet/glamour` (`v1.0.0`) to `charm.land/glamour/v2` (`v2.1.0`), replacing removed `WithAutoStyle()` / `"auto"` style with Invowk-side terminal-background detection (defaulting to `"dark"` on non-TTY streams and `"notty"` when color is disabled), gaining default OSC 8 hyperlinks and `lipgloss.Wrap` Unicode/CJK wrapping, and fixing `invowk tui format --theme` (`FormatOptions.GlamourTheme` was previously ignored).
- Remove direct dependency on `github.com/charmbracelet/lipgloss` (`v1.1.1-0...`) by migrating `internal/tui/theme_colors.go` to `charm.land/lipgloss/v2`.
- Remove `github.com/muesli/reflow` (`v0.3.0`) by migrating modal overlay truncation/ANSI suffix handling in `internal/tui/embeddable.go` to `github.com/charmbracelet/x/ansi` (already in `go.mod`).
- Keep `github.com/charmbracelet/keygen` (`v0.5.4`) in `internal/sshserver/server_lifecycle.go` (upstream `charm.land/keygen@v0.5.4` `go.mod` still declares `module github.com/charmbracelet/keygen`, so Go rejects importing `charm.land/keygen`, and `charm.land/wish/v2` also requires `github.com/charmbracelet/keygen v0.5.4`).
- Keep `invowk tui format` CLI flags unchanged (explicitly deferring `--inline-links` / `HyperlinkModeInline` and Kitty/Sixel image protocol flags).

## Capabilities

### New Capabilities
- None.

### Modified Capabilities
- `cli-output-styling`: Resolve `ui.color_scheme: "auto"` in Invowk instead of relying on Glamour's removed `"auto"` style, align `fang/v2` help/error styling with Invowk's color controls, and honor `--theme` and `--ivk-color=never` in `invowk tui format`.

## Impact

- Affected code: `go.mod`, `go.sum`, `cmd/invowk/root.go`, `cmd/invowk/color.go`, `cmd/invowk/app.go`, `cmd/invowk/issue_render.go`, `cmd/invowk/service_error.go`, `cmd/invowk/tui_format.go`, `cmd/invowk/color_test.go`, `cmd/invowk/issue_render_test.go`, `cmd/invowk/signals_unix_test.go`, `internal/tui/theme_colors.go`, `internal/tui/format.go`, `internal/tui/main_test.go`, `internal/tui/tui_format_test.go`, `internal/tui/embeddable.go`, `internal/tui/embeddable_test.go`, `tests/cli/testdata/tui_format.txtar`.
- Upstream-blocked residual `github.com/charmbracelet/*` modules: `github.com/charmbracelet/x/exp/charmtone` (indirect via `charm.land/fang/v2`) and `github.com/charmbracelet/keygen` (`v0.5.4` `go.mod` still declares `module github.com/charmbracelet/keygen` and is also required by `charm.land/wish/v2`); all other Charm v1 direct/indirect modules (`fang` v1, `glamour` v1, `lipgloss` v1, `bubbles` v0.21, `bubbletea` v1, `muesli/reflow`) are removed.
