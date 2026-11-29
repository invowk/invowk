// SPDX-License-Identifier: MPL-2.0

package agentcmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"

	"github.com/invowk/invowk/internal/app/modulesync"
	"github.com/invowk/invowk/internal/llm"
	"github.com/invowk/invowk/pkg/fspath"
	"github.com/invowk/invowk/pkg/invowkfile"
	"github.com/invowk/invowk/pkg/types"
)

const (
	defaultInvowkfileName = "invowkfile.cue"
	generatedCommandPath  = "generated-command.cue"
	defaultRepairAttempts = 1
)

var jsonFencePattern = regexp.MustCompile("(?s)```(?:json)?\\s*\\n(.+?)\\n\\s*```")

type (
	// CreateOptions configures LLM-assisted command creation.
	CreateOptions struct {
		Name        invowkfile.CommandName
		Description string
		TargetPath  string
		FromFile    string
		DryRun      bool
		PrintOnly   bool
		Completer   llm.Completer
		// RepairAttempts is the number of validation-feedback retries after the
		// initial generation attempt. Zero uses the default bounded retry count.
		RepairAttempts int
		// EditLocks serializes writes against concurrent module/agent edits when set.
		EditLocks modulesync.EditLocks
	}

	// ChangeOptions configures LLM-assisted command changes.
	ChangeOptions struct {
		Name        invowkfile.CommandName
		Description string
		TargetPath  string
		FromFile    string
		DryRun      bool
		PrintOnly   bool
		Completer   llm.Completer
		// RepairAttempts is the number of validation-feedback retries after the
		// initial generation attempt. Zero uses the default bounded retry count.
		RepairAttempts int
		// EditLocks serializes writes against concurrent module/agent edits when set.
		EditLocks modulesync.EditLocks
	}

	// RemoveOptions configures deterministic command removal.
	RemoveOptions struct {
		Name       invowkfile.CommandName
		TargetPath string
		DryRun     bool
		EditLocks  modulesync.EditLocks
	}

	// CommandResult contains the validated command and resulting file content.
	CommandResult struct {
		Operation   AuthoringOperation
		CommandName invowkfile.CommandName
		CommandCUE  string
		TargetPath  string
		Summary     string
		Content     string
		Diff        string
		Changed     bool
	}

	// CreateResult contains the validated generated command and resulting file content.
	CreateResult = CommandResult

	// ChangeResult contains the validated changed command and resulting file content.
	ChangeResult = CommandResult

	// RemoveResult contains the deterministic removal result and resulting file content.
	RemoveResult = CommandResult

	commandGenerationOptions struct {
		Operation       AuthoringOperation
		Name            invowkfile.CommandName
		Description     string
		TargetPath      string
		Existing        string
		ExistingCommand string
		TargetExists    bool
		PrintOnly       bool
		Completer       llm.Completer
		RepairAttempts  int
	}

	generationResponse struct {
		CommandCUE string `json:"command_cue"`
		Summary    string `json:"summary"`
	}
)

// CreateCommand asks an LLM for one command, validates it, and optionally patches the target file.
func CreateCommand(ctx context.Context, opts CreateOptions) (*CreateResult, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}

	description, err := loadDescription(opts.Description, opts.FromFile)
	if err != nil {
		return nil, err
	}

	targetPath := opts.TargetPath
	if targetPath == "" {
		targetPath = defaultInvowkfileName
	}

	existing, exists, err := readTarget(targetPath)
	if err != nil {
		return nil, err
	}
	if exists && strings.TrimSpace(existing) != "" {
		if _, parseErr := parseInvowkfileForTarget(existing, targetPath); parseErr != nil {
			return nil, fmt.Errorf("validate existing %s: %w", targetPath, parseErr)
		}
	}

	if _, found, findErr := FindCommandCUE(existing, targetPath, opts.Name); findErr != nil {
		return nil, findErr
	} else if found {
		return nil, fmt.Errorf("command %q already exists; use `invowk agent cmd change %s` to modify it", opts.Name, opts.Name)
	}

	result, err := commandGenerationOptions{
		Operation:      OperationCreate,
		Name:           opts.Name,
		Description:    description,
		TargetPath:     targetPath,
		Existing:       existing,
		TargetExists:   exists,
		PrintOnly:      opts.PrintOnly,
		Completer:      opts.Completer,
		RepairAttempts: opts.RepairAttempts,
	}.generateValidCommand(ctx)
	if err != nil {
		return nil, err
	}

	if opts.PrintOnly {
		return result, nil
	}
	if opts.DryRun {
		result.Diff = BuildUnifiedDiff(targetPath, existing, result.Content, exists)
		return result, nil
	}
	if err := writeInvowkfileSafe(ctx, opts.EditLocks, targetPath, existing, exists, result.Content); err != nil {
		return nil, err
	}

	return result, nil
}

// ChangeCommand asks an LLM to update one existing command and optionally patches the target file.
func ChangeCommand(ctx context.Context, opts ChangeOptions) (*ChangeResult, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}

	description, err := loadDescription(opts.Description, opts.FromFile)
	if err != nil {
		return nil, err
	}

	targetPath := opts.TargetPath
	if targetPath == "" {
		targetPath = defaultInvowkfileName
	}

	existing, exists, err := readTarget(targetPath)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("command %q does not exist in %s; use `invowk agent cmd create %s` to add it", opts.Name, targetPath, opts.Name)
	}
	if strings.TrimSpace(existing) != "" {
		if _, parseErr := parseInvowkfileForTarget(existing, targetPath); parseErr != nil {
			return nil, fmt.Errorf("validate existing %s: %w", targetPath, parseErr)
		}
	}

	existingCommand, found, err := FindCommandCUE(existing, targetPath, opts.Name)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("command %q does not exist in %s; use `invowk agent cmd create %s` to add it", opts.Name, targetPath, opts.Name)
	}

	result, err := commandGenerationOptions{
		Operation:       OperationChange,
		Name:            opts.Name,
		Description:     description,
		TargetPath:      targetPath,
		Existing:        existing,
		ExistingCommand: existingCommand,
		TargetExists:    exists,
		PrintOnly:       opts.PrintOnly,
		Completer:       opts.Completer,
		RepairAttempts:  opts.RepairAttempts,
	}.generateValidCommand(ctx)
	if err != nil {
		return nil, err
	}

	if opts.PrintOnly {
		return result, nil
	}
	if opts.DryRun {
		result.Diff = BuildUnifiedDiff(targetPath, existing, result.Content, exists)
		return result, nil
	}
	if err := writeInvowkfileSafe(ctx, opts.EditLocks, targetPath, existing, exists, result.Content); err != nil {
		return nil, err
	}

	return result, nil
}

// RemoveCommand removes one command from the target invowkfile without invoking an LLM.
func RemoveCommand(ctx context.Context, opts RemoveOptions) (*RemoveResult, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("remove command: %w", err)
	}

	targetPath := opts.TargetPath
	if targetPath == "" {
		targetPath = defaultInvowkfileName
	}

	existing, exists, err := readTarget(targetPath)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("command %q does not exist in %s", opts.Name, targetPath)
	}

	removedCommand, content, err := RemoveCommandFromInvowkfile(existing, opts.Name, targetPath)
	if err != nil {
		return nil, err
	}
	result := &CommandResult{
		Operation:   OperationRemove,
		CommandName: opts.Name,
		CommandCUE:  removedCommand,
		TargetPath:  targetPath,
		Summary:     fmt.Sprintf("Removed command %q.", opts.Name),
		Content:     content,
		Changed:     content != existing,
	}
	if opts.DryRun {
		result.Diff = BuildUnifiedDiff(targetPath, existing, content, exists)
		return result, nil
	}
	if err := applyInvowkfileRemovalSafe(ctx, opts.EditLocks, targetPath, existing, content); err != nil {
		return nil, err
	}
	return result, nil
}

// Validate verifies option invariants that cannot be represented by Cobra alone.
func (opts CreateOptions) Validate() error {
	if err := opts.Name.Validate(); err != nil {
		return err
	}
	if opts.Completer == nil {
		return errors.New("LLM completer is required")
	}
	return validateDescriptionInput(opts.Description, opts.FromFile)
}

// Validate verifies option invariants that cannot be represented by Cobra alone.
func (opts ChangeOptions) Validate() error {
	if err := opts.Name.Validate(); err != nil {
		return err
	}
	if opts.Completer == nil {
		return errors.New("LLM completer is required")
	}
	return validateDescriptionInput(opts.Description, opts.FromFile)
}

// Validate verifies option invariants that cannot be represented by Cobra alone.
func (opts RemoveOptions) Validate() error {
	return opts.Name.Validate()
}

func validateDescriptionInput(description, fromFile string) error {
	if strings.TrimSpace(description) == "" && fromFile == "" {
		return errors.New("command description is required")
	}
	if strings.TrimSpace(description) != "" && fromFile != "" {
		return errors.New("description arguments and --from-file are mutually exclusive")
	}
	return nil
}

// LoadDescription returns the inline or file-backed command description.
func (opts CreateOptions) LoadDescription() (string, error) {
	return loadDescription(opts.Description, opts.FromFile)
}

// LoadDescription returns the inline or file-backed command description.
func (opts ChangeOptions) LoadDescription() (string, error) {
	return loadDescription(opts.Description, opts.FromFile)
}

func loadDescription(description, fromFile string) (string, error) {
	if fromFile == "" {
		return strings.TrimSpace(description), nil
	}
	data, err := os.ReadFile(fromFile)
	if err != nil {
		return "", fmt.Errorf("read description file: %w", err)
	}
	loaded := strings.TrimSpace(string(data))
	if loaded == "" {
		return "", errors.New("description file is empty")
	}
	return loaded, nil
}

func (opts commandGenerationOptions) generateValidCommand(ctx context.Context) (*CommandResult, error) {
	systemPrompt := BuildCommandSystemPrompt(opts.Operation)
	userPrompt := BuildCommandUserPrompt(CommandUserPromptOptions{
		Operation:       opts.Operation,
		Name:            opts.Name,
		Description:     opts.Description,
		TargetPath:      opts.TargetPath,
		Existing:        opts.Existing,
		ExistingCommand: opts.ExistingCommand,
	})
	attempts := opts.maxGenerationAttempts()
	var previousResponse string
	var lastErr error

	for attempt := 1; attempt <= attempts; attempt++ {
		if attempt > 1 {
			userPrompt = BuildCommandRepairPrompt(CommandUserPromptOptions{
				Operation:       opts.Operation,
				Name:            opts.Name,
				Description:     opts.Description,
				TargetPath:      opts.TargetPath,
				Existing:        opts.Existing,
				ExistingCommand: opts.ExistingCommand,
			}, previousResponse, lastErr)
		}

		raw, err := opts.complete(ctx, systemPrompt, userPrompt)
		if err != nil {
			return nil, fmt.Errorf("LLM completion failed: %w", err)
		}
		previousResponse = raw

		result, err := opts.resultFromResponse(raw)
		if err == nil {
			return result, nil
		}
		lastErr = err
	}

	return nil, fmt.Errorf("generated command invalid after %d attempt(s): %w", attempts, lastErr)
}

func (opts commandGenerationOptions) complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	if structured, ok := opts.Completer.(llm.StructuredCompleter); ok {
		raw, err := structured.CompleteJSONSchema(ctx, systemPrompt, userPrompt, llm.JSONSchemaFormat{
			Name:        "invowk_command_generation",
			Description: "Generated Invowk command object and summary.",
			Schema:      GenerationResponseSchema(),
			Strict:      true,
		})
		if err == nil {
			return raw, nil
		}
		if !errors.Is(err, llm.ErrStructuredOutputUnsupported) {
			return "", err
		}
	}
	return opts.Completer.Complete(ctx, systemPrompt, userPrompt)
}

func (opts commandGenerationOptions) resultFromResponse(raw string) (*CommandResult, error) {
	resp, err := ParseGenerationResponse(raw)
	if err != nil {
		return nil, err
	}

	command, commandCUE, err := ValidateCommandCUEInModule(resp.CommandCUE, detectModuleDirForInvowkfile(opts.TargetPath))
	if err != nil {
		return nil, err
	}
	if command.Name != opts.Name {
		return nil, fmt.Errorf("generated command name %q does not match requested name %q", command.Name, opts.Name)
	}

	result := &CommandResult{
		Operation:   opts.Operation,
		CommandName: command.Name,
		CommandCUE:  commandCUE,
		TargetPath:  opts.TargetPath,
		Summary:     resp.Summary,
	}
	if opts.PrintOnly {
		return result, nil
	}

	replace := opts.Operation == OperationChange
	content, err := PatchInvowkfile(opts.Existing, opts.TargetExists, commandCUE, command.Name, replace, opts.TargetPath)
	if err != nil {
		return nil, err
	}
	result.Content = content
	result.Changed = content != opts.Existing
	return result, nil
}

func (opts commandGenerationOptions) maxGenerationAttempts() int {
	repairAttempts := opts.RepairAttempts
	if repairAttempts == 0 {
		repairAttempts = defaultRepairAttempts
	}
	if repairAttempts < 0 {
		repairAttempts = 0
	}
	return repairAttempts + 1
}

// ParseGenerationResponse parses the model's JSON-only response.
func ParseGenerationResponse(raw string) (generationResponse, error) {
	var resp generationResponse
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &resp); err == nil {
		return validateGenerationResponse(resp)
	}

	matches := jsonFencePattern.FindStringSubmatch(raw)
	if len(matches) >= 2 {
		if err := json.Unmarshal([]byte(matches[1]), &resp); err == nil {
			return validateGenerationResponse(resp)
		}
	}

	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start >= 0 && end > start {
		if err := json.Unmarshal([]byte(raw[start:end+1]), &resp); err == nil {
			return validateGenerationResponse(resp)
		}
	}

	return generationResponse{}, errors.New("could not extract generated command JSON")
}

// ValidateCommandCUE validates that commandCUE is exactly one standalone command object.
func ValidateCommandCUE(commandCUE string) (invowkfile.Command, string, error) {
	return ValidateCommandCUEInModule(commandCUE, "")
}

// ValidateCommandCUEInModule validates that commandCUE is exactly one command
// object, passing modulePath so module-scoped script.file commands validate.
func ValidateCommandCUEInModule(commandCUE string, modulePath types.FilesystemPath) (invowkfile.Command, string, error) {
	commandCUE = strings.TrimSpace(commandCUE)
	if commandCUE == "" {
		return invowkfile.Command{}, "", errors.New("command_cue is empty")
	}

	expr, err := parser.ParseExpr(generatedCommandPath, commandCUE)
	if err != nil {
		return invowkfile.Command{}, "", fmt.Errorf("parse generated command: %w", err)
	}
	if hasTopLevelCmdsField(expr) {
		return invowkfile.Command{}, "", errors.New("command_cue must be one command object, not a cmds list")
	}

	formatted, err := formatCommandObject(commandCUE)
	if err != nil {
		return invowkfile.Command{}, "", err
	}

	wrapped := wrapCommandObject(formatted)
	var inv *invowkfile.Invowkfile
	if modulePath != "" {
		inv, err = invowkfile.ParseBytesInModule([]byte(wrapped), generatedCommandPath, modulePath)
	} else {
		inv, err = invowkfile.ParseBytes([]byte(wrapped), generatedCommandPath)
	}
	if err != nil {
		return invowkfile.Command{}, "", fmt.Errorf("validate generated command: %w", err)
	}
	if len(inv.Commands) != 1 {
		return invowkfile.Command{}, "", fmt.Errorf("generated %d commands; expected exactly 1", len(inv.Commands))
	}
	return inv.Commands[0], formatted, nil
}

func hasTopLevelCmdsField(expr ast.Expr) bool {
	structLit, ok := expr.(*ast.StructLit)
	if !ok {
		return false
	}
	for _, decl := range structLit.Elts {
		field, isField := decl.(*ast.Field)
		if !isField {
			continue
		}
		label, _, err := ast.LabelName(field.Label)
		if err == nil && label == cmdsFieldName {
			return true
		}
	}
	return false
}

func writeInvowkfileSafe(ctx context.Context, locks modulesync.EditLocks, targetPath, expected string, expectedExists bool, content string) (err error) {
	unlock, err := lockTargetProjectIfConfigured(ctx, locks, targetPath)
	if err != nil {
		return err
	}
	defer func() {
		if unlockErr := unlock(); unlockErr != nil {
			err = errors.Join(err, unlockErr)
		}
	}()

	return writeInvowkfileSafeLocked(locks, targetPath, expected, expectedExists, content)
}

func writeInvowkfileSafeLocked(locks modulesync.EditLocks, targetPath, expected string, expectedExists bool, content string) error {
	if targetDir := filepath.Dir(targetPath); targetDir != "." {
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			return fmt.Errorf("create target directory: %w", err)
		}
	}
	target, err := fspath.InspectWritableTarget(targetPath)
	if err != nil {
		return fmt.Errorf("write %s: %w", targetPath, err)
	}
	if err := verifyExpectedInvowkfileLocked(locks, targetPath, expected, expectedExists); err != nil {
		return err
	}
	perm := moduleFilePerm
	if target.Exists {
		perm = target.Perm
	}
	if err := fspath.AtomicWriteFile(target.Path, []byte(content), perm); err != nil {
		return fmt.Errorf("write %s: %w", targetPath, err)
	}
	return nil
}

func applyInvowkfileRemovalSafe(ctx context.Context, locks modulesync.EditLocks, targetPath, expected, content string) (err error) {
	unlock, err := lockTargetProjectIfConfigured(ctx, locks, targetPath)
	if err != nil {
		return err
	}
	defer func() {
		if unlockErr := unlock(); unlockErr != nil {
			err = errors.Join(err, unlockErr)
		}
	}()

	if content != "" {
		return writeInvowkfileSafeLocked(locks, targetPath, expected, true, content)
	}
	target, err := fspath.InspectWritableTarget(targetPath)
	if err != nil {
		return fmt.Errorf("remove empty %s: %w", targetPath, err)
	}
	if target.WasSymlink {
		return fmt.Errorf("refusing to remove symlinked invowkfile %s", targetPath)
	}
	if err := verifyExpectedInvowkfileLocked(locks, targetPath, expected, true); err != nil {
		return err
	}
	if err := os.Remove(targetPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove empty %s: %w", targetPath, err)
	}
	return nil
}

func verifyExpectedInvowkfileLocked(locks modulesync.EditLocks, targetPath, expected string, expectedExists bool) error {
	if locks.Locker == nil {
		return nil
	}
	current, exists, readErr := readTarget(targetPath)
	if readErr != nil {
		return readErr
	}
	if exists != expectedExists || current != expected {
		return fmt.Errorf("%s changed concurrently while the operation ran; nothing was written; run the command again", targetPath)
	}
	return nil
}

func lockTargetProjectIfConfigured(ctx context.Context, locks modulesync.EditLocks, targetPath string) (func() error, error) {
	if locks.Locker == nil {
		return func() error { return nil }, nil
	}
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return nil, fmt.Errorf("resolve %s for project lock: %w", targetPath, err)
	}
	projectDir := filepath.Dir(absTarget)
	if mkdirErr := os.MkdirAll(projectDir, 0o755); mkdirErr != nil {
		return nil, fmt.Errorf("create project directory %s for lock: %w", projectDir, mkdirErr)
	}
	resolver, err := modulesync.NewResolver(types.FilesystemPath(projectDir), "", modulesync.WithEditLocks(locks)) //goplint:ignore -- project directory resolved from targetPath.
	if err != nil {
		return nil, fmt.Errorf("prepare the project lock of %s: %w", projectDir, err)
	}
	unlock, err := resolver.LockProject(ctx)
	if err != nil {
		return nil, fmt.Errorf("take the project lock of %s: %w", projectDir, err)
	}
	return func() error {
		if unlockErr := unlock(); unlockErr != nil {
			return fmt.Errorf("release the project lock of %s: %w", projectDir, unlockErr)
		}
		return nil
	}, nil
}

func validateGenerationResponse(resp generationResponse) (generationResponse, error) {
	if strings.TrimSpace(resp.CommandCUE) == "" {
		return generationResponse{}, errors.New("LLM response missing command_cue")
	}
	return resp, nil
}

func readTarget(path string) (content string, exists bool, err error) {
	target, err := fspath.InspectWritableTarget(path)
	if err != nil {
		return "", false, fmt.Errorf("read %s: %w", path, err)
	}
	if !target.Exists {
		return "", false, nil
	}
	data, err := os.ReadFile(target.Path)
	if err != nil {
		return "", false, fmt.Errorf("read %s: %w", path, err)
	}
	return string(data), true, nil
}
