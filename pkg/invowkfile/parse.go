// SPDX-License-Identifier: MPL-2.0

package invowkfile

import (
	_ "embed" // required for go:embed invowkfile_schema.cue
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/invowk/invowk/pkg/cueutil"
	"github.com/invowk/invowk/pkg/invowkmod"
)

var (
	//go:embed invowkfile_schema.cue
	invowkfileSchema string
	// Compile the embedded invowkfile schema lazily once so CLI commands that never
	// parse invowkfiles pay zero init cost while repeated parses skip schema and
	// stdlib ("strings") recompilation.
	compiledInvowkfileSchema = sync.OnceValues(func() (*cueutil.CompiledSchema, error) {
		return cueutil.CompileSchema([]byte(invowkfileSchema), "#Invowkfile")
	})

	// ErrModuleInvowkfileUnavailable is returned when a loaded module has no
	// command-bearing invowkfile.cue to parse.
	ErrModuleInvowkfileUnavailable = errors.New("module invowkfile unavailable")

	// ErrUnsupportedInvowkVersion is re-exported for callers inspecting invowk_version failures.
	ErrUnsupportedInvowkVersion = invowkmod.ErrUnsupportedInvowkVersion

	// Ensure Invowkfile satisfies the typed module command contract.
	_ invowkmod.ModuleCommands = (*Invowkfile)(nil)
)

type (
	// Module represents a loaded invowk module, ready for use.
	// This is a type alias for invowkmod.Module.
	Module = invowkmod.Module

	// UnsupportedInvowkVersionError is re-exported from pkg/invowkmod for invowkfile callers.
	UnsupportedInvowkVersionError = invowkmod.UnsupportedInvowkVersionError
)

// SchemaCUE returns the embedded invowkfile.cue schema used for validation.
func SchemaCUE() string {
	return invowkfileSchema
}

// Parse reads and parses an invowkfile from the given path.
func Parse(path FilesystemPath) (*Invowkfile, error) {
	pathStr := string(path)
	data, err := os.ReadFile(pathStr)
	if err != nil {
		return nil, fmt.Errorf("failed to read invowkfile at %s: %w", path, err)
	}

	return ParseBytes(data, pathStr)
}

// ParseBytes parses invowkfile content from bytes using the lazily precompiled
// #Invowkfile schema.
func ParseBytes(data []byte, path string) (*Invowkfile, error) {
	return parseBytes(data, path, "", nil)
}

// ParseBytesInModule parses invowkfile content from bytes within a module
// boundary so module-scoped features such as script.file validate cleanly.
//
//goplint:ignore -- public CUE parser boundary matches ParseBytes filename string while requiring typed FilesystemPath module boundary.
func ParseBytesInModule(data []byte, path string, modulePath FilesystemPath) (*Invowkfile, error) {
	return parseBytes(data, path, modulePath, nil)
}

//goplint:ignore -- internal CUE parser boundary reuses public ParseBytes raw bytes and filename.
func parseBytes(data []byte, path string, modulePath FilesystemPath, metadata *ModuleMetadata) (*Invowkfile, error) {
	if err := invowkmod.CheckInvowkVersionCUE(data, path); err != nil {
		return nil, err
	}

	if errs := runtimeSchemaPreflightValidationErrors(data, path); len(errs) > 0 {
		return nil, errs
	}

	schema, err := compiledInvowkfileSchema()
	if err != nil {
		return nil, err
	}

	result, err := cueutil.ParseAndDecodeCompiled[Invowkfile](
		schema,
		data,
		cueutil.WithFilename(path),
	)
	if err != nil {
		return nil, invowkmod.AnnotateFieldNotAllowedHint(err)
	}

	inv := result.Value
	filePath := FilesystemPath(path)
	if err := filePath.Validate(); err != nil {
		return nil, fmt.Errorf("invowkfile path: %w", err)
	}
	inv.FilePath = filePath
	if modulePath != "" {
		if err := modulePath.Validate(); err != nil {
			return nil, fmt.Errorf("module path: %w", err)
		}
		inv.ModulePath = modulePath
		inv.Metadata = metadata
	}

	// Validate and collect all errors
	if errs := inv.Validate(); len(errs) > 0 {
		// Return ValidationErrors which implements error interface
		return nil, errs
	}

	return inv, nil
}

// ParseInvowkmod reads and parses module metadata from invowkmod.cue at the given path.
// This is a wrapper for invowkmod.ParseInvowkmod.
func ParseInvowkmod(path FilesystemPath) (*Invowkmod, error) {
	return invowkmod.ParseInvowkmod(path)
}

// ParseInvowkmodBytes parses module metadata content from bytes.
// This is a wrapper for invowkmod.ParseInvowkmodBytes.
func ParseInvowkmodBytes(data []byte, path FilesystemPath) (*Invowkmod, error) {
	return invowkmod.ParseInvowkmodBytes(data, path)
}

// ParseModule reads and parses a complete module from the given module directory.
// It loads invowkmod.cue for module metadata (name, version, requires) and optionally
// invowkfile.cue for command definitions. Modules without invowkfile.cue are marked as
// library-only — they provide scripts and files for other modules to reference via
// `requires` but contribute no commands to the CLI.
//
// The modulePath should be the path to the module directory (ending in .invowkmod).
// Returns a Module with Metadata from invowkmod.cue and Commands from invowkfile.cue.
func ParseModule(modulePath FilesystemPath) (*Module, error) {
	result, err := invowkmod.Load(modulePath)
	if err != nil {
		return nil, fmt.Errorf("module at %s: %w", modulePath, err)
	}

	// Parse invowkfile.cue (optional - may be a library-only module)
	invowkfilePath := filepath.Join(string(result.Path), "invowkfile.cue")
	if _, statErr := os.Stat(invowkfilePath); statErr == nil {
		inv, parseErr := ParseLoadedModuleInvowkfile(result)
		if parseErr != nil {
			return nil, parseErr
		}
		result.Commands = inv
	} else {
		result.IsLibraryOnly = true
	}

	return result, nil
}

// ParseLoadedModuleInvowkfile parses a command-bearing invowkfile.cue for an
// already loaded module and attaches the module's validated metadata and path.
func ParseLoadedModuleInvowkfile(module *Module) (*Invowkfile, error) {
	if module == nil {
		return nil, errors.New("module is nil")
	}
	if module.InvowkfilePath() == "" {
		return nil, ErrModuleInvowkfileUnavailable
	}

	data, err := os.ReadFile(string(module.InvowkfilePath()))
	if err != nil {
		return nil, fmt.Errorf("failed to read invowkfile at %s: %w", module.InvowkfilePath(), err)
	}
	metadata, err := NewModuleMetadataFromInvowkmod(module.Metadata)
	if err != nil {
		return nil, fmt.Errorf("module metadata at %s: %w", module.Path, err)
	}

	return parseBytes(data, string(module.InvowkfilePath()), module.Path, metadata)
}

// ParseEnvInheritMode parses a string into an EnvInheritMode.
func ParseEnvInheritMode(value string) (EnvInheritMode, error) {
	if value == "" {
		return "", nil
	}
	mode := EnvInheritMode(value)
	if err := mode.Validate(); err != nil {
		return "", err
	}
	return mode, nil
}

// ParseRuntimeMode parses a string into a RuntimeMode.
// Returns zero value ("") for empty input, which serves as the "no override" sentinel.
func ParseRuntimeMode(value string) (RuntimeMode, error) {
	if value == "" {
		return "", nil
	}
	mode := RuntimeMode(value)
	if err := mode.Validate(); err != nil {
		return "", err
	}
	return mode, nil
}
