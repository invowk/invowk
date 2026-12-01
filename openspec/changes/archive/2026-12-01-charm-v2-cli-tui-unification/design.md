# Design

## Context

See `proposal.md` for motivation and scope. Current codebase state:
- `cmd/invowk/root.go:13,149-189` imports `github.com/charmbracelet/fang` (`v1.0.0`) and delegates execution with `fang.WithVersion` and `fang.WithErrorHandler`. `cmd/invowk/color_test.go:13,273` and `cmd/invowk/signals_unix_test.go:17` also import `fang` v1.
- `cmd/invowk/color.go:375-401` defines `forceFangHelpColor()` which mutates `CLICOLOR_FORCE=1` and unsets `NO_COLOR` for `--ivk-color=always` help invocations because `fang`'s internal `colorprofile.NewWriter(c.OutOrStdout(), os.Environ())` reads process environment directly (`fang v2.0.1` `fang.go` retains this same `os.Environ()` reader).
- `cmd/invowk/issue_render.go:12,39-57` and `internal/tui/format.go:10,164-178` import `github.com/charmbracelet/glamour` (`v1.0.0`). `cmd/invowk/color.go:227-241` maps `config.ColorSchemeAuto` to `glamourThemeAuto` (`"auto"`), and `cmd/invowk/app.go:288-304` works around `glamour` v1's `os.Stdout.Fd()` check by substituting `"dark"` on non-TTY stdout.
- Meanwhile, `cmd/invowk/tui_format.go:84-94` passes `GlamourTheme: formatTheme` (including `"notty"` when `--ivk-color=never`) to `tui.Format(...)`, yet `internal/tui/format.go:164-178` ignores `opts.GlamourTheme` and unconditionally passes `glamour.WithAutoStyle()`. `internal/tui/tui_format_test.go:202-212` only inspects the builder struct field without calling `Format()`.
- `internal/tui/theme_colors.go:5-16` is the sole remaining direct `github.com/charmbracelet/lipgloss` v1 import in the repository (4 `const` hex colors passed to `charm.land/lipgloss/v2` callers across `internal/tui/*.go`); `cmd/invowk/styles.go:5-22` already uses `var` with `charm.land/lipgloss/v2`.
- `internal/tui/embeddable.go:17-18,504-588` is the sole consumer of `github.com/muesli/reflow` (`truncate.String` at `:514`, `ansi.IsTerminator` at `:563`, `ansi.Marker` at `:574`), and `getANSISuffix` (`:554-588`) counts runes (`visibleCount++`) rather than display cell width.
- `internal/sshserver/server_lifecycle.go:16,498-519` is the sole consumer of `github.com/charmbracelet/keygen` (`v0.5.4`), using `keygen.New` with `keygen.Ed25519` and `keygen.WithWrite()`.

## Goals / Non-Goals

**Goals:**
- Migrate `fang`, `glamour`, `lipgloss` v1, `muesli/reflow`, and `keygen` onto `charm.land/*` / `charmbracelet/x/ansi`, eliminating the deprecated Charm v1 tree from `go.mod`.
- Fix `invowk tui format --theme` and Invowk-side `"auto"` theme resolution cleanly under `glamour/v2.1.0`.
- Adopt `fang.WithColorSchemeFunc` aligned with Invowk's palette (`cmd/invowk/styles.go:10-22`) without breaking non-TTY color suppression or quiet `*ExitError` handling.

**Non-Goals:**
- Adding `--inline-links` (`ansi.HyperlinkModeInline`) or Kitty/Sixel image flags (`WithImageProtocol`, `WithRemoteImages`) to `invowk tui format` (deferred to keep CLI flags lean and avoid URL-hiding/tracking-pixel surprises).
- Upgrading `charm.land/ssh` (`v0.4.3`) or removing the `readyListener`/`serveGate` workaround in `internal/sshserver/server_lifecycle.go:44-53` (`charm.land/wish/v2` and `x/vt` upgrades live in `release-ci-security-deps-hygiene`).

## Decisions

### 1. Migrate `fang` v1 -> `charm.land/fang/v2 v2.0.1` while keeping `forceFangHelpColor()`
- **Choice**: Update imports in `cmd/invowk/root.go:13`, `cmd/invowk/color_test.go:13`, and `cmd/invowk/signals_unix_test.go:17`, keep `forceFangHelpColor()` (`cmd/invowk/color.go:375-401`), and pass `fang.WithColorSchemeFunc` in `executeWithFang` (`cmd/invowk/root.go:149-154`).
- **Rationale**: Inspected upstream `fang v2.0.1/fang.go`: `Execute` still builds `colorprofile.NewWriter(root.ErrOrStderr(), os.Environ())` and `helpFunc` reads `os.Environ()`, so `forceFangHelpColor()` remains required for `--ivk-color=always` on non-TTY streams. Upstream `fang v2.0.1/theme.go` `mustColorscheme` defaults `isDark = false` (light) when `os.Stdout` is not a terminal; our `WithColorSchemeFunc` adapts Invowk's palette (`cmd/invowk/styles.go:10-22`) via `lipgloss.LightDarkFunc`, overriding to dark/light when `ui.color_scheme` is explicitly configured and defaulting to dark when non-TTY color is forced.
- **Alternative considered**: Removing `forceFangHelpColor()` or keeping `fang`'s default Charmtone theme — rejected because the first breaks `TestFangHelp_ColorControl_*` and the second ignores Invowk's purple/blue/amber identity and `ui.color_scheme`.

### 2. Resolve `"auto"` theme in Invowk for `glamour/v2 v2.1.0` and wire `opts.GlamourTheme`
- **Choice**: Replace `glamour.WithAutoStyle()` and `"auto"` passthrough (removed in `glamour/v2`, confirmed in `UPGRADE_GUIDE_V2.md` and `styles/styles.go`) with Invowk-side resolution:
  - In `cmd/invowk/color.go:227-241` and `cmd/invowk/app.go:288-304`, resolve `config.ColorSchemeAuto` via `lipgloss.HasDarkBackground(os.Stdin, os.Stdout)` when both stdin/stdout allow terminal detection, falling back to `glamourThemeDark` (`"dark"`) on non-TTY streams (replacing `app.go:297-302`'s v1 workaround), and returning `glamourThemeNotty` (`"notty"`) whenever color is disabled.
  - In `internal/tui/format.go:164-178`, honor `opts.GlamourTheme` via `glamour.WithStylePath(...)`: map `""` and `"auto"` to the same concrete `"dark"`/`"light"` default, and pass explicit style names (`"dark"`, `"light"`, `"notty"`, `"ascii"`, `"dracula"`, `"tokyo-night"`, `"pink"`) or file paths through to `glamour.WithStylePath`.
  - Keep Glamour v2's default hyperlink mode (OSC 8 clickable links that preserve visible URLs) rather than `ansi.HyperlinkModeInline`, because `cmd/invowk/issue_render.go:67-74` and plain-text/CI diagnostics rely on URLs remaining visible in output.
- **Rationale**: Fixes the silent `--theme` bug in `cmd/invowk/tui_format.go:89-94` and avoids `glamour/v2` runtime `"auto: style not found"` / file-open errors.
- **Alternative considered**: Adding `--inline-links` or `--image-protocol` CLI flags to `invowk tui format` — rejected per maintainer decision (`2026-12-01`) to avoid premature flag/test surface bloat.

### 3. Eliminate `github.com/charmbracelet/lipgloss` v1 via `internal/tui/theme_colors.go`
- **Choice**: Switch `internal/tui/theme_colors.go:5-16` to `charm.land/lipgloss/v2` and change the 4 `const` declarations to `var` (`lipgloss.Color` in v2 returns `color.Color`, matching `cmd/invowk/styles.go:8-22`; `gochecknoglobals` is not enabled in `.golangci.toml:31-252`).
- **Alternative considered**: Storing hex strings and wrapping at call sites — rejected as unnecessary churn across 10+ files in `internal/tui/`.

### 4. Replace `github.com/muesli/reflow` with `github.com/charmbracelet/x/ansi`
- **Choice**: In `internal/tui/embeddable.go:514,554-588`, replace `truncate.String(baseLine, uint(startX))` with `ansi.Truncate(baseLine, startX, "")` and replace `getANSISuffix` (`muesli/reflow/ansi`) with `ansi.TruncateLeft(baseLine, overlayEnd, "")` (or equivalent `x/ansi` cell-width helper from `github.com/charmbracelet/x/ansi`, already in `go.mod:19`), verifying ANSI reset boundaries around `compositeLineANSI:533-548`.
- **Rationale**: Removes `muesli/reflow` and fixes rune-vs-display-cell counting (`visibleCount++` at `:584`) for CJK and wide emoji overlays.
- **Alternative considered**: Copying `reflow/ansi` marker/terminator helpers locally — rejected because `x/ansi` is already a direct dependency and handles grapheme widths natively.

### 5. Retain `github.com/charmbracelet/keygen` (`v0.5.4`, upstream-blocked)
- **Choice**: Retain `github.com/charmbracelet/keygen v0.5.4` in `internal/sshserver/server_lifecycle.go:16` rather than migrating to `charm.land/keygen`.
- **Rationale**: `charm.land/keygen@v0.5.4` (latest tag; `charm.land/keygen/v2` does not exist) still declares `module github.com/charmbracelet/keygen` in its `go.mod`, so Go rejects requiring/importing `charm.land/keygen`. Additionally, `charm.land/wish/v2@v2.0.5` requires `github.com/charmbracelet/keygen v0.5.4`. Recorded as an explicit upstream-blocked residual `github.com/charmbracelet/*` module alongside `github.com/charmbracelet/x/exp/charmtone`.

## Risks / Trade-offs

- [Risk: `glamour/v2` `"auto"` removal breaks `TestIssueRender_ColorSchemes` (`cmd/invowk/issue_render_test.go:127-212`) or `cli_color_and_quiet_exit.txtar`] -> Mitigation: Update `resolveGlamourStyle` contract + unit tests explicitly so `"auto"` resolves to `"dark"`/`"light"` and `"notty"` remains unchanged.
- [Risk: `ansi.TruncateLeft` preserves pre-cut SGR codes differently from `getANSISuffix` after `ansiReset` (`embeddable.go:533`)] -> Mitigation: Check exact ANSI reset/color isolation in `internal/tui/embeddable_test.go` with styled + CJK/emoji base lines.
- [Risk: `fang.WithColorSchemeFunc` affects `TestFangHelp_ColorControl_*` or `TestFangErrorHandler_QuietExitError` (`cmd/invowk/color_test.go:270-436`)] -> Mitigation: Ensure `WithColorSchemeFunc` emits zero ANSI when colorprofile writer strips color and test both `color_test.go` and CLI color `.txtar` tests.
- [Residual findings per `go-dependency-maintenance`]: `github.com/charmbracelet/x/exp/charmtone` remains indirect via `charm.land/fang/v2`, and `github.com/charmbracelet/keygen` (`v0.5.4`) remains direct/indirect via `charm.land/wish/v2` because upstream `charm.land/keygen@v0.5.4` still declares `module github.com/charmbracelet/keygen`; document both explicitly rather than claiming all `github.com/charmbracelet/*` modules are gone.

## Maintainer decisions

- `2026-12-01`: Keep `invowk tui format` flags lean (no `--inline-links` and no Kitty/Sixel image flags); adopt OSC 8 default links (preserving visible URLs) and `lipgloss.Wrap` improvements automatically.
- `2026-12-01`: Fix the existing `FormatOptions.GlamourTheme` / `--theme` bug in `internal/tui/format.go` alongside the `glamour/v2` migration.

## Open questions

- None.
