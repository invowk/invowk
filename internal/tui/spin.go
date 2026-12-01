// SPDX-License-Identifier: MPL-2.0

package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/invowk/invowk/pkg/types"

	bspinner "charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	// SpinnerLine is a simple line spinner.
	SpinnerLine SpinnerType = iota
	// SpinnerDot is a dot spinner.
	SpinnerDot
	// SpinnerMiniDot is a mini dot spinner.
	SpinnerMiniDot
	// SpinnerJump is a jumping spinner.
	SpinnerJump
	// SpinnerPulse is a pulsing spinner.
	SpinnerPulse
	// SpinnerPoints is a points spinner.
	SpinnerPoints
	// SpinnerGlobe is a globe spinner.
	SpinnerGlobe
	// SpinnerMoon is a moon phases spinner.
	SpinnerMoon
	// SpinnerMonkey is a monkey spinner.
	SpinnerMonkey
	// SpinnerMeter is a meter spinner.
	SpinnerMeter
	// SpinnerHamburger is a hamburger spinner.
	SpinnerHamburger
	// SpinnerEllipsis is an ellipsis spinner.
	SpinnerEllipsis
)

// ErrInvalidSpinnerType is the sentinel error wrapped by InvalidSpinnerTypeError.
var ErrInvalidSpinnerType = errors.New("invalid spinner type")

// All type declarations consolidated in a single block.
type (
	// SpinnerType represents the type of spinner animation.
	SpinnerType int

	// InvalidSpinnerTypeError is returned when a SpinnerType value is not
	// one of the defined spinner types.
	InvalidSpinnerTypeError struct {
		Value SpinnerType
	}

	//goplint:validate-all
	//
	// SpinOptions configures the Spin component.
	SpinOptions struct {
		// Title is the text displayed next to the spinner.
		Title string
		// Type specifies the spinner animation type.
		Type SpinnerType
		// Config holds common TUI configuration.
		Config Config
	}

	//goplint:validate-all
	//
	// SpinCommandOptions configures an embeddable spin component with a caller-owned action.
	// Request-scoped cancellation is passed to NewSpinModel instead of being stored here.
	SpinCommandOptions struct {
		// Title is the text displayed next to the spinner.
		Title string
		// Run is the caller-owned action command that completes the spinner.
		Run tea.Cmd
		// Type specifies the spinner animation type.
		Type SpinnerType
		// Config holds common TUI configuration.
		Config Config
	}

	// spinModel implements EmbeddableComponent for spinner with command execution.
	spinModel struct {
		title    string
		run      tea.Cmd
		done     bool
		forModal bool
		result   SpinResult
		width    TerminalDimension
		height   TerminalDimension
		spinner  int
		frames   []string
	}

	// spinnerTickMsg is sent to animate the spinner.
	spinnerTickMsg struct{}

	// spinnerDoneMsg is sent when the command completes.
	spinnerDoneMsg struct {
		result SpinResult
	}

	// SpinBuilder provides a fluent API for building Spin prompts.
	SpinBuilder struct {
		opts   SpinOptions
		action func()
		ctx    context.Context
	}

	// spinActionModel displays a spinner while waiting for a completion signal.
	spinActionModel struct {
		title   types.DescriptionText
		spinner bspinner.Model
		doneCh  <-chan struct{}
		stopCh  <-chan struct{}
		done    bool
	}

	// actionSpinnerFunc draws the spinner on terminal until doneCh is closed
	// and leaves terminal open (runSpinnerProgram); tests inject a failing one.
	actionSpinnerFunc func(terminal componentTerminal, opts SpinOptions, doneCh <-chan struct{}) error

	// spinActionDeps holds what spinWithAction needs besides its inputs; tests
	// inject a fake terminal, a fake spinner and a short cancel wait.
	spinActionDeps struct {
		resolve    resolveTerminalFunc
		spinner    actionSpinnerFunc
		cancelWait time.Duration
	}
)

// Error implements the error interface.
func (e *InvalidSpinnerTypeError) Error() string {
	return fmt.Sprintf("invalid spinner type %d (valid: %s)",
		e.Value, strings.Join(SpinnerTypeNames(), ", "))
}

// Unwrap returns ErrInvalidSpinnerType so callers can use errors.Is for programmatic detection.
func (e *InvalidSpinnerTypeError) Unwrap() error { return ErrInvalidSpinnerType }

// Validate returns nil if the SpinnerType is one of the defined spinner types,
// or a validation error if it is not.
func (t SpinnerType) Validate() error {
	switch t {
	case SpinnerLine, SpinnerDot, SpinnerMiniDot, SpinnerJump,
		SpinnerPulse, SpinnerPoints, SpinnerGlobe, SpinnerMoon,
		SpinnerMonkey, SpinnerMeter, SpinnerHamburger, SpinnerEllipsis:
		return nil
	default:
		return &InvalidSpinnerTypeError{Value: t}
	}
}

// String returns the name of the SpinnerType (e.g., "line", "dot").
// Unknown values return "unknown(<N>)" for diagnostic safety.
func (t SpinnerType) String() string {
	names := SpinnerTypeNames()
	if int(t) >= 0 && int(t) < len(names) {
		return names[t]
	}
	return fmt.Sprintf("unknown(%d)", t)
}

// ParseSpinnerType parses a string into a SpinnerType.
// Returns an error if the string does not match any known spinner type name.
func ParseSpinnerType(s string) (SpinnerType, error) {
	switch s {
	case spinnerLineName:
		return SpinnerLine, nil
	case spinnerDotName:
		return SpinnerDot, nil
	case spinnerMiniDotName:
		return SpinnerMiniDot, nil
	case spinnerJumpName:
		return SpinnerJump, nil
	case spinnerPulseName:
		return SpinnerPulse, nil
	case spinnerPointsName:
		return SpinnerPoints, nil
	case spinnerGlobeName:
		return SpinnerGlobe, nil
	case spinnerMoonName:
		return SpinnerMoon, nil
	case spinnerMonkeyName:
		return SpinnerMonkey, nil
	case spinnerMeterName:
		return SpinnerMeter, nil
	case spinnerHamburgerName:
		return SpinnerHamburger, nil
	case spinnerEllipsisName:
		return SpinnerEllipsis, nil
	default:
		return 0, fmt.Errorf("unknown spinner type %q (valid: %s)", s, strings.Join(SpinnerTypeNames(), ", "))
	}
}

// SpinnerTypeNames returns the list of available spinner type names.
func SpinnerTypeNames() []string {
	return []string{
		spinnerLineName, spinnerDotName, spinnerMiniDotName, spinnerJumpName, spinnerPulseName, spinnerPointsName,
		spinnerGlobeName, spinnerMoonName, spinnerMonkeyName, spinnerMeterName, spinnerHamburgerName, spinnerEllipsisName,
	}
}

// NewSpinModel creates an embeddable spinner component.
func NewSpinModel(ctx context.Context, opts SpinCommandOptions) *spinModel {
	return newSpinModel(ctx, opts, false)
}

// NewSpinModelForModal creates an embeddable spinner component configured for
// modal overlay rendering inside the interactive viewer.
func NewSpinModelForModal(ctx context.Context, opts SpinCommandOptions) *spinModel {
	return newSpinModel(ctx, opts, true)
}

func newSpinModel(_ context.Context, opts SpinCommandOptions, forModal bool) *spinModel {
	if opts.Run == nil {
		return &spinModel{
			title:    opts.Title,
			done:     true,
			forModal: forModal,
			frames:   getSpinnerType(opts.Type).Frames,
		}
	}

	return &spinModel{
		title:    opts.Title,
		run:      opts.Run,
		forModal: forModal,
		frames:   getSpinnerType(opts.Type).Frames,
	}
}

// Init implements tea.Model.
func (m *spinModel) Init() tea.Cmd {
	if m.run == nil {
		return nil
	}
	// Start the command and spinner tick
	return tea.Batch(
		m.run,
		m.tick(),
	)
}

// Update implements tea.Model.
func (m *spinModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinnerTickMsg:
		if !m.done {
			m.spinner = (m.spinner + 1) % len(m.frames)
			cmd := m.tick()
			return m, cmd
		}
	case spinnerDoneMsg:
		m.done = true
		m.result = msg.result
		return m, nil
	case tea.KeyPressMsg:
		if msg.String() == keyCtrlC {
			m.done = true
			return m, nil
		}
	}
	return m, nil
}

// View implements tea.Model.
func (m *spinModel) View() tea.View {
	if m.done {
		return tea.NewView("")
	}

	frame := m.frames[m.spinner]
	spinnerStyle := lipgloss.NewStyle().Foreground(modalColorPrimary)
	titleStyle := lipgloss.NewStyle().Foreground(modalColorForeground)

	content := spinnerStyle.Render(frame) + " " + titleStyle.Render(m.title)

	// Constrain the view to the configured width to prevent overflow in modal overlays
	if m.width > 0 {
		content = lipgloss.NewStyle().MaxWidth(int(m.width)).Render(content)
	}
	v := tea.NewView(content)
	if !m.forModal {
		v.ProgramStatus = statusForTUIComponent(ComponentTypeSpin, programStatusMeta{
			title: types.DescriptionText(m.title), //goplint:ignore -- display label
		})
	}
	return v
}

// IsDone implements EmbeddableComponent.
func (m *spinModel) IsDone() bool {
	return m.done
}

// Result implements EmbeddableComponent.
func (m *spinModel) Result() (any, error) {
	return m.result, nil
}

// Cancelled implements EmbeddableComponent.
func (m *spinModel) Cancelled() bool {
	return false
}

// SetSize implements EmbeddableComponent.
func (m *spinModel) SetSize(width, height TerminalDimension) {
	m.width = width
	m.height = height
}

// tick returns a command that sends a spinnerTickMsg after a short delay.
func (m *spinModel) tick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(_ time.Time) tea.Msg {
		return spinnerTickMsg{}
	})
}

// SpinWithAction displays a spinner while running action, and returns only
// once the action has ended, except after the bounded wait below.
//
// The action receives a context derived from ctx, which SpinWithAction
// cancels when the spinner stops before the action ended:
//   - without a terminal, the action runs synchronously, without a spinner,
//     and SpinWithAction returns nil;
//   - when the action ends, the spinner stops and SpinWithAction returns nil;
//   - when the spinner stops first (Ctrl+C, SIGINT or a Bubble Tea quit),
//     the action's context is cancelled and SpinWithAction waits for the
//     action up to SpinCancelWait: it returns ErrSpinCancelled when the
//     action ended, or ErrSpinActionStillRunning when it did not;
//   - when the spinner fails to draw, the action keeps running and
//     SpinWithAction waits for it, then returns the spinner error.
//
// Whenever a terminal was opened, an error from closing it is joined to the
// result, so a nil result above becomes that close error; callers classify
// the result with errors.Is.
func SpinWithAction(ctx context.Context, opts SpinOptions, action func(context.Context)) error {
	if err := opts.Validate(); err != nil {
		return err
	}

	return spinWithAction(ctx, opts, action, spinActionDeps{
		resolve:    resolveComponentTerminal,
		spinner:    runSpinnerProgram,
		cancelWait: SpinCancelWait,
	})
}

// spinWithAction resolves the terminal before it starts the action, so the
// action runs exactly once whatever the outcome. deps.cancelWait bounds the
// wait after a cancellation (SpinWithAction documents the outcomes).
// spinWithAction closes the terminal itself once the spinner has stopped, so
// that a failure to close it is joined to the outcome and never decides it.
func spinWithAction(ctx context.Context, opts SpinOptions, action func(context.Context), deps spinActionDeps) error {
	actionCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	terminal, err := deps.resolve(ComponentTypeSpin)
	if errors.Is(err, ErrNoTerminal) {
		action(actionCtx)
		return nil
	}
	if err != nil {
		return err
	}

	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		action(actionCtx)
	}()

	spinErr := deps.spinner(terminal, opts, doneCh)
	closeErr := terminal.Close()
	if spinErr != nil && !errors.Is(spinErr, tea.ErrInterrupted) {
		// A drawing failure, not a cancellation: the action keeps running.
		<-doneCh
		return errors.Join(spinErr, closeErr)
	}

	select {
	case <-doneCh:
		return closeErr
	default:
	}

	// The spinner stopped before the action ended: cancel it and wait, bounded.
	cancel()
	timer := time.NewTimer(deps.cancelWait)
	defer timer.Stop()
	select {
	case <-doneCh:
		return errors.Join(ErrSpinCancelled, closeErr)
	case <-timer.C:
		return errors.Join(ErrSpinActionStillRunning, closeErr)
	}
}

// SpinWithContext displays a spinner until the context is cancelled.
// Without a terminal it waits for the cancellation without a spinner.
func SpinWithContext(ctx context.Context, opts SpinOptions) error {
	if err := opts.Validate(); err != nil {
		return err
	}
	return spinWithContext(ctx, opts, resolveComponentTerminal)
}

// spinWithContext shows the spinner on the terminal that resolve selects until
// ctx is cancelled.
func spinWithContext(ctx context.Context, opts SpinOptions, resolve resolveTerminalFunc) error {
	terminal, err := resolve(ComponentTypeSpin)
	if errors.Is(err, ErrNoTerminal) {
		<-ctx.Done()
		return nil
	}
	if err != nil {
		return err
	}

	doneCh := make(chan struct{})
	go func() {
		<-ctx.Done()
		close(doneCh)
	}()

	return runActionSpinner(terminal, opts, doneCh)
}

// NewSpin creates a new SpinBuilder with default options.
func NewSpin() *SpinBuilder {
	return &SpinBuilder{
		opts: SpinOptions{
			Type:   SpinnerLine,
			Config: DefaultConfig(),
		},
	}
}

// Title sets the title displayed next to the spinner.
func (b *SpinBuilder) Title(title string) *SpinBuilder {
	b.opts.Title = title
	return b
}

// Type sets the spinner animation type.
func (b *SpinBuilder) Type(t SpinnerType) *SpinBuilder {
	b.opts.Type = t
	return b
}

// TypeString sets the spinner type by name.
// Unknown names are silently ignored, keeping the current type.
func (b *SpinBuilder) TypeString(t string) *SpinBuilder {
	if parsed, err := ParseSpinnerType(t); err == nil {
		b.opts.Type = parsed
	}
	return b
}

// Theme sets the visual theme.
func (b *SpinBuilder) Theme(theme Theme) *SpinBuilder {
	b.opts.Config.Theme = theme
	return b
}

// Accessible enables accessible mode.
func (b *SpinBuilder) Accessible(accessible bool) *SpinBuilder {
	b.opts.Config.Accessible = accessible
	return b
}

// Action sets the action to run while the spinner is displayed.
// Run gives it no way to see a cancellation: when the user stops the spinner
// early, Run waits for the action up to SpinCancelWait and then returns
// ErrSpinActionStillRunning while the action goes on.
func (b *SpinBuilder) Action(action func()) *SpinBuilder {
	b.action = action
	return b
}

// Context sets a context that controls when the spinner stops. With an
// Action, it is instead the parent of the context the action runs under.
func (b *SpinBuilder) Context(ctx context.Context) *SpinBuilder {
	b.ctx = ctx
	return b
}

// Run executes the spinner with the configured action or context. With an
// action, it runs SpinWithAction under the Context (context.Background() when
// none is set); with only a context, it runs SpinWithContext.
func (b *SpinBuilder) Run() error {
	if b.action != nil {
		ctx := b.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		action := b.action
		return SpinWithAction(ctx, b.opts, func(context.Context) { action() })
	}
	if b.ctx != nil {
		return SpinWithContext(b.ctx, b.opts)
	}
	// If no action or context, just return immediately
	return nil
}

// getSpinnerType converts SpinnerType to bubbles spinner frames.
func getSpinnerType(t SpinnerType) bspinner.Spinner {
	switch t {
	case SpinnerLine:
		return bspinner.Line
	case SpinnerDot:
		return bspinner.Dot
	case SpinnerMiniDot:
		return bspinner.MiniDot
	case SpinnerJump:
		return bspinner.Jump
	case SpinnerPulse:
		return bspinner.Pulse
	case SpinnerPoints:
		return bspinner.Points
	case SpinnerGlobe:
		return bspinner.Globe
	case SpinnerMoon:
		return bspinner.Moon
	case SpinnerMonkey:
		return bspinner.Monkey
	case SpinnerMeter:
		return bspinner.Meter
	case SpinnerHamburger:
		return bspinner.Hamburger
	case SpinnerEllipsis:
		return bspinner.Ellipsis
	default:
		return bspinner.Line
	}
}

// Init implements tea.Model for spinActionModel.
func (m spinActionModel) Init() tea.Cmd {
	return tea.Batch(
		func() tea.Msg { return m.spinner.Tick() },
		waitForSpinDone(m.doneCh, m.stopCh),
	)
}

// Update implements tea.Model for spinActionModel.
func (m spinActionModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case bspinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case spinnerDoneMsg:
		m.done = true
		return m, tea.Quit
	case tea.KeyPressMsg:
		// Ctrl+C reports an interrupt, the same path as a SIGINT, so that
		// SpinWithAction cancels the action instead of abandoning it.
		if msg.String() == keyCtrlC {
			m.done = true
			return m, tea.Interrupt
		}
	}
	return m, nil
}

// View implements tea.Model for spinActionModel.
func (m spinActionModel) View() tea.View {
	if m.done {
		return tea.NewView("")
	}
	content := m.spinner.View()
	if m.title != "" {
		content += " " + m.title.String()
	}
	v := tea.NewView(content)
	v.ProgramStatus = statusForTUIComponent(ComponentTypeSpin, programStatusMeta{title: m.title})
	return v
}

// runActionSpinner displays a spinner on terminal until doneCh is closed, then
// closes terminal.
func runActionSpinner(terminal componentTerminal, opts SpinOptions, doneCh <-chan struct{}) error {
	err := runSpinnerProgram(terminal, opts, doneCh)
	return errors.Join(err, terminal.Close())
}

// runSpinnerProgram displays a spinner on terminal until doneCh is closed, and
// returns the Bubble Tea program's own result. It leaves terminal open.
func runSpinnerProgram(terminal componentTerminal, opts SpinOptions, doneCh <-chan struct{}) error {
	title := types.DescriptionText(opts.Title)
	if err := title.Validate(); err != nil {
		return err
	}
	stopCh := make(chan struct{})
	defer close(stopCh)

	model := spinActionModel{
		title: title,
		spinner: bspinner.New(
			bspinner.WithSpinner(getSpinnerType(opts.Type)),
			bspinner.WithStyle(lipgloss.NewStyle().Foreground(modalColorPrimary)),
		),
		doneCh: doneCh,
		stopCh: stopCh,
	}

	program := tea.NewProgram(model, terminal.programOptions()...)
	finalModel, err := program.Run()
	if needsSpinnerStatusClear(finalModel, err) {
		writeClearProgramStatus(terminal.out)
	}
	return err
}

func needsSpinnerStatusClear(finalModel tea.Model, runErr error) bool {
	if runErr != nil {
		return true
	}
	sm, ok := finalModel.(spinActionModel)
	return !ok || !sm.done
}

// waitForSpinDone waits for completion or program teardown and returns a done message.
func waitForSpinDone(doneCh, stopCh <-chan struct{}) tea.Cmd {
	return func() tea.Msg {
		select {
		case <-doneCh:
			return spinnerDoneMsg{}
		case <-stopCh:
			return nil
		}
	}
}
