# Spec Delta

## MODIFIED Requirements

### Requirement: ui.color_scheme selects the theme orthogonally to color enablement
When color is enabled, Invowk SHALL resolve `ui.color_scheme` (`"auto"`, `"dark"`, or `"light"`) to a concrete Glamour v2 style (`"dark"` or `"light"`, detecting TTY background for `"auto"` and falling back to `"dark"` when stdout is not a TTY); when color is disabled, Glamour rendering SHALL use `"notty"` regardless of `ui.color_scheme`.

#### Scenario: Light color scheme applied when color is enabled
- **WHEN** `ui.color_scheme` is `"light"` and color is enabled (`--ivk-color=always` or TTY)
- **THEN** Glamour-rendered issue catalog entries SHALL use the `"light"` style instead of hardcoding `"dark"`

#### Scenario: Auto color scheme resolves without Glamour v1 auto style
- **WHEN** `ui.color_scheme` is `"auto"` and color is enabled on a non-TTY stream
- **THEN** Invowk SHALL resolve `"auto"` to `"dark"` before calling Glamour v2 instead of passing `"auto"` as a Glamour style path

#### Scenario: Color scheme applies to fang help and error rendering
- **WHEN** `fang` renders CLI help or error framing
- **THEN** `fang`'s color scheme SHALL adapt to Light/Dark background and respect explicit `ui.color_scheme` (`"dark"`/`"light"`) when loaded without emitting ANSI when color is disabled

## ADDED Requirements

### Requirement: Markdown format command honors requested theme
`invowk tui format` SHALL pass its resolved theme (`--theme`, or `"notty"` when `--ivk-color=never`) to the Glamour v2 markdown/code formatter instead of unconditionally overriding it with an automatic style.

#### Scenario: Explicit theme flag selects Glamour style
- **WHEN** the user runs `invowk tui format --type markdown --theme light`
- **THEN** output SHALL be rendered using Glamour's `"light"` style rather than ignoring `--theme`

#### Scenario: --ivk-color=never selects notty style in tui format
- **WHEN** the user runs `invowk --ivk-color=never tui format --type markdown` without `--theme`
- **THEN** the formatter SHALL receive `"notty"` and emit plain text without ANSI escapes
