// SPDX-License-Identifier: MPL-2.0

package invowkfile

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/invowk/invowk/pkg/containerargs"
	"github.com/invowk/invowk/pkg/types"
)

const (
	// RuntimeNative executes commands using the system's default shell
	RuntimeNative RuntimeMode = types.RuntimeNative
	// RuntimeVirtualSh executes commands using mvdan/sh with u-root utilities
	RuntimeVirtualSh RuntimeMode = types.RuntimeVirtualSh
	// RuntimeVirtualLua executes commands using an embedded Lua interpreter
	RuntimeVirtualLua RuntimeMode = types.RuntimeVirtualLua
	// RuntimeContainer executes commands inside a disposable container
	RuntimeContainer RuntimeMode = types.RuntimeContainer

	// BinaryLookupModeHost resolves allowed host binaries using the command environment PATH.
	BinaryLookupModeHost BinaryLookupMode = "host"
	// BinaryLookupModeStrict resolves allowed host binaries only from Invowk's fixed safe directories.
	BinaryLookupModeStrict BinaryLookupMode = "strict"

	// VirtualFilesystemAccessRestricted limits VM-managed filesystem operations to safe roots and named paths.
	VirtualFilesystemAccessRestricted VirtualFilesystemAccess = "restricted"
	// VirtualFilesystemAccessFull allows VM-managed filesystem operations to access normalized host paths.
	VirtualFilesystemAccessFull VirtualFilesystemAccess = "full"

	// EnvInheritNone disables host environment inheritance
	EnvInheritNone EnvInheritMode = "none"
	// EnvInheritAllow inherits only allowlisted host environment variables
	EnvInheritAllow EnvInheritMode = "allow"
	// EnvInheritAll inherits all host environment variables (filtered for invowk vars)
	EnvInheritAll EnvInheritMode = "all"

	// PlatformLinux represents Linux operating system
	PlatformLinux PlatformType = "linux"
	// PlatformMac represents macOS operating system
	PlatformMac PlatformType = "macos"
	// PlatformWindows represents Windows operating system
	PlatformWindows PlatformType = "windows"

	// InterpreterAuto is the special value for automatic shebang detection.
	// When interpreter is empty or set to "auto", invowk will parse the shebang
	// from the script content to determine the interpreter.
	InterpreterAuto = "auto"
)

var (
	// ErrInvalidRuntimeMode is returned when a RuntimeMode value is not one of the defined modes.
	ErrInvalidRuntimeMode = types.ErrInvalidRuntimeMode
	// ErrInvalidEnvInheritMode is returned when an EnvInheritMode value is not one of the defined modes.
	ErrInvalidEnvInheritMode = errors.New("invalid env inherit mode")
	// ErrInvalidPlatform is returned when a PlatformType value is not one of the defined platforms.
	ErrInvalidPlatform = errors.New("invalid platform type")
	// ErrInvalidContainerImage is the sentinel error wrapped by InvalidContainerImageError.
	ErrInvalidContainerImage = errors.New("invalid container image")
	// ErrInvalidContainerName is the sentinel error wrapped by InvalidContainerNameError.
	ErrInvalidContainerName = containerargs.ErrInvalidContainerName

	// ErrInvalidPlatformConfig is the sentinel error wrapped by InvalidPlatformConfigError.
	ErrInvalidPlatformConfig = errors.New("invalid platform config")

	// ErrInvalidRuntimeConfig is the sentinel error wrapped by InvalidRuntimeConfigError.
	ErrInvalidRuntimeConfig = errors.New("invalid runtime config")
	// ErrInvalidRuntimePersistentConfig is the sentinel error wrapped by InvalidRuntimePersistentConfigError.
	ErrInvalidRuntimePersistentConfig = errors.New("invalid runtime persistent config")
	// ErrInvalidBinaryLookupMode is returned when BinaryLookupMode is not recognized.
	ErrInvalidBinaryLookupMode = errors.New("invalid binary lookup mode")
	// ErrInvalidVirtualFilesystemAccess is returned when virtual filesystem access is not recognized.
	ErrInvalidVirtualFilesystemAccess = errors.New("invalid virtual filesystem access")
	// ErrInvalidAllowedBinary is returned when an allowed binary entry is invalid.
	ErrInvalidAllowedBinary = errors.New("invalid allowed binary")
	// ErrInvalidLuaCPULimit is returned when a Lua CPU limit is invalid.
	ErrInvalidLuaCPULimit = errors.New("invalid lua CPU limit")
	// ErrInvalidMemoryLimit is returned when a Lua memory limit is invalid.
	ErrInvalidMemoryLimit = errors.New("invalid memory limit")

	// ErrInterpreterNotAllowed is returned when a script selects an interpreter
	// that the chosen runtime cannot execute. Callers can use errors.Is to detect
	// this condition programmatically.
	ErrInterpreterNotAllowed = errors.New("interpreter not allowed for virtual runtime")

	// containerImageRegex validates container image name format.
	// Format: [registry[:port]/][namespace/]name[:tag][@digest]
	containerImageRegex = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9._:/-]*[a-zA-Z0-9])?(:[a-zA-Z0-9._-]+)?(@sha256:[a-fA-F0-9]{64})?$`)

	// shellInterpreters maps shell interpreter base names to true.
	// These interpreters are compatible with the virtual runtime (mvdan/sh).
	shellInterpreters = map[string]bool{
		"sh": true, "bash": true, "zsh": true, "dash": true,
		"ash": true, "ksh": true, "mksh": true,
	}

	// luaInterpreters maps Lua interpreter base names to true.
	luaInterpreters = map[string]bool{
		"lua": true, "lua5.4": true, "lua5.5": true, "luajit": true,
	}

	// interpreterExtensions maps interpreter base names to typical file extensions.
	// Used when creating temporary script files to ensure proper syntax highlighting
	// and interpreter behavior.
	interpreterExtensions = map[string]string{
		"python": ".py", interpreterPython3: ".py", "python2": ".py",
		"ruby": ".rb", "perl": ".pl", "node": ".js",
		"bash": ".sh", "sh": ".sh", "zsh": ".zsh",
		"fish": ".fish", "pwsh": ".ps1", "powershell": ".ps1",
		"php": ".php", "lua": ".lua", "Rscript": ".R",
	}
)

type (
	// RuntimeMode represents the execution runtime type.
	//
	//goplint:enum-cue=#RuntimeType
	RuntimeMode = types.RuntimeMode

	// EnvInheritMode defines how host environment variables are inherited.
	//
	//goplint:enum-cue=#EnvInheritMode
	EnvInheritMode string

	// PlatformType represents a target platform type.
	//
	//goplint:enum-cue=#PlatformType
	PlatformType string

	// InvalidRuntimeModeError is returned when a RuntimeMode value is not recognized.
	InvalidRuntimeModeError = types.InvalidRuntimeModeError

	// InvalidEnvInheritModeError is returned when an EnvInheritMode value is not recognized.
	// It wraps ErrInvalidEnvInheritMode for errors.Is() compatibility.
	InvalidEnvInheritModeError struct {
		Value EnvInheritMode
	}

	// InvalidPlatformError is returned when a PlatformType value is not recognized.
	// It wraps ErrInvalidPlatform for errors.Is() compatibility.
	InvalidPlatformError struct {
		Value PlatformType
	}

	// ContainerImage represents a container image reference (e.g., "debian:stable-slim").
	// The zero value ("") is valid for non-container runtimes where no image is needed.
	// For container runtimes, validation of the image value is done at the CUE schema level
	// and by the container engine. IsValid() checks basic structural validity.
	ContainerImage string
	// ContainerName is a portable Docker/Podman container name.
	// The zero value ("") is valid when no explicit name is configured.
	ContainerName = containerargs.ContainerName

	// InvalidContainerImageError is returned when a ContainerImage value is
	// non-empty but whitespace-only (structurally invalid).
	InvalidContainerImageError struct {
		Value ContainerImage
	}
	// InvalidContainerNameError is returned when a ContainerName value is invalid.
	InvalidContainerNameError = containerargs.InvalidContainerNameError

	// InvalidPlatformConfigError is returned when a PlatformConfig has invalid fields.
	// It wraps ErrInvalidPlatformConfig for errors.Is() compatibility and collects
	// field-level validation errors.
	InvalidPlatformConfigError struct {
		FieldErrors []error
	}

	// InvalidRuntimeConfigError is returned when a RuntimeConfig has invalid fields.
	// It wraps ErrInvalidRuntimeConfig for errors.Is() compatibility and collects
	// field-level validation errors.
	InvalidRuntimeConfigError struct {
		FieldErrors []error
	}

	// InvalidRuntimePersistentConfigError is returned when a RuntimePersistentConfig has invalid fields.
	// It wraps ErrInvalidRuntimePersistentConfig for errors.Is() compatibility.
	InvalidRuntimePersistentConfigError struct {
		FieldErrors []error
	}

	// BinaryLookupMode controls how allowed host binaries are resolved by virtual runtimes.
	//
	//goplint:enum-cue=#BinaryLookupMode
	BinaryLookupMode string

	// VirtualFilesystemAccess controls VM-managed filesystem access for virtual runtimes.
	//
	//goplint:enum-cue=#VirtualFilesystemAccess
	VirtualFilesystemAccess string

	// InvalidBinaryLookupModeError is returned when BinaryLookupMode is not recognized.
	InvalidBinaryLookupModeError struct {
		Value BinaryLookupMode
	}

	// InvalidVirtualFilesystemAccessError is returned when VirtualFilesystemAccess is not recognized.
	InvalidVirtualFilesystemAccessError struct {
		Value VirtualFilesystemAccess
	}

	// AllowedBinary identifies a host binary that a virtual runtime may execute.
	AllowedBinary string

	// InvalidAllowedBinaryError is returned when AllowedBinary is malformed.
	InvalidAllowedBinaryError struct {
		Value AllowedBinary
	}

	// LuaCPULimit is an optional golua CPU quota value. Zero means unlimited.
	LuaCPULimit uint64

	// InvalidLuaCPULimitError is returned when a LuaCPULimit is invalid.
	InvalidLuaCPULimitError struct {
		Value LuaCPULimit
	}

	// MemoryLimit is an optional byte-size string for Lua memory quotas.
	MemoryLimit string

	// InvalidMemoryLimitError is returned when MemoryLimit is malformed.
	InvalidMemoryLimitError struct {
		Value MemoryLimit
	}

	//goplint:validate-all
	//
	// RuntimePersistentConfig configures persistent container targeting for a container runtime.
	RuntimePersistentConfig struct {
		// CreateIfMissing allows Invowk to create a managed persistent container when the target name is missing.
		CreateIfMissing bool `json:"create_if_missing,omitempty"`
		// Name optionally sets the persistent container target name.
		Name ContainerName `json:"name,omitempty"`
	}

	//goplint:validate-all
	//
	// RuntimeConfig represents a runtime configuration with type-specific options
	RuntimeConfig struct {
		// Name specifies the runtime type (required)
		Name RuntimeMode `json:"name"`
		// EnvInheritMode controls host environment inheritance (optional)
		// Allowed values: "none", "allow", "all"
		EnvInheritMode EnvInheritMode `json:"env_inherit_mode,omitempty"`
		// EnvInheritAllow lists host env vars to allow. When non-empty,
		// EnvInheritMode must be EnvInheritAllow.
		EnvInheritAllow []EnvVarName `json:"env_inherit_allow,omitempty"`
		// EnvInheritDeny lists host env vars to block (applies to any mode)
		EnvInheritDeny []EnvVarName `json:"env_inherit_deny,omitempty"`
		// AllowedBinaries lists host binaries a virtual runtime may execute.
		AllowedBinaries []AllowedBinary `json:"allowed_binaries,omitempty"`
		// BinaryLookupMode controls how allowed host binaries are resolved.
		BinaryLookupMode BinaryLookupMode `json:"binary_lookup_mode,omitempty"`
		// CPULimit sets the optional virtual-lua CPU quota. Zero means unlimited.
		CPULimit LuaCPULimit `json:"cpu_limit,omitempty"`
		// MemoryLimit sets the optional virtual-lua memory quota.
		MemoryLimit MemoryLimit `json:"memory_limit,omitempty"`
		// DependsOn specifies dependencies validated inside the container environment.
		// Only valid when Name is RuntimeContainer. For native/virtual runtimes, CUE schema
		// rejects this field; Go structural validation provides defense-in-depth.
		// Only the selected runtime's DependsOn is validated at execution time.
		DependsOn *DependsOn `json:"depends_on,omitempty"`
		// EnableHostSSH enables SSH access from container back to host (container only)
		// Only valid when Name is "container". Default: false
		EnableHostSSH bool `json:"enable_host_ssh,omitempty"`
		// WorkspaceMount configures the /workspace bind-mount for container execution (container only)
		WorkspaceMount *WorkspaceMountConfig `json:"workspace_mount,omitempty"`
		// Containerfile specifies the path to Containerfile/Dockerfile (container only)
		// Mutually exclusive with Image
		Containerfile ContainerfilePath `json:"containerfile,omitempty"`
		// Image specifies a pre-built container image to use (container only)
		// Mutually exclusive with Containerfile
		Image ContainerImage `json:"image,omitempty"`
		// Volumes specifies volume mounts in "host:container" format (container only)
		Volumes []VolumeMountSpec `json:"volumes,omitempty"`
		// Ports specifies port mappings in "host:container" format (container only)
		Ports []PortMappingSpec `json:"ports,omitempty"`
		// Persistent configures persistent container targeting (container only)
		Persistent *RuntimePersistentConfig `json:"persistent,omitempty"`
	}

	//goplint:validate-all
	//
	// PlatformConfig represents a platform configuration
	PlatformConfig struct {
		// Name specifies the platform type (required)
		Name PlatformType `json:"name"`
		// Virtual contains platform-specific settings for virtual runtimes.
		Virtual *PlatformVirtualConfig `json:"virtual,omitempty"`
	}

	// ShebangInfo contains parsed shebang information from a script.
	ShebangInfo struct {
		// Interpreter is the interpreter path or command name (e.g., "/bin/bash", "python3")
		Interpreter string
		// Args contains additional arguments to pass to the interpreter (e.g., ["-u"] for python3 -u)
		Args []string
		// Found indicates whether a valid shebang was detected
		Found bool
	}
)

// CommandString returns the parsed interpreter command and arguments as display text.
//
//goplint:ignore -- display helper returns user-facing command text from parsed fields.
func (s ShebangInfo) CommandString() string {
	if !s.Found || strings.TrimSpace(s.Interpreter) == "" {
		return ""
	}
	parts := make([]string, 0, len(s.Args)+1)
	parts = append(parts, s.Interpreter)
	parts = append(parts, s.Args...)
	return strings.Join(parts, " ")
}

// AllPlatformNames returns all supported platform types in canonical order.
// Useful for iteration where a complete platform list is needed (e.g., aggregation, validation).
func AllPlatformNames() []PlatformType {
	return []PlatformType{PlatformLinux, PlatformMac, PlatformWindows}
}

// AllPlatformConfigs returns PlatformConfig entries for all supported platforms.
// Intended for use in test fixtures where platform selection is not the concern being tested,
// ensuring tests are portable across all CI runners.
func AllPlatformConfigs() []PlatformConfig {
	return []PlatformConfig{
		{Name: PlatformLinux},
		{Name: PlatformMac},
		{Name: PlatformWindows},
	}
}

// FindRuntimeConfig returns the RuntimeConfig matching the given mode from a slice,
// or nil if not found. Useful when you have a bare []RuntimeConfig without the
// enclosing Implementation.
func FindRuntimeConfig(runtimes []RuntimeConfig, mode RuntimeMode) *RuntimeConfig {
	for i := range runtimes {
		if runtimes[i].Name == mode {
			return &runtimes[i]
		}
	}
	return nil
}

// Error implements the error interface for InvalidEnvInheritModeError.
func (e *InvalidEnvInheritModeError) Error() string {
	return fmt.Sprintf("invalid env_inherit_mode %q (valid: none, allow, all)", e.Value)
}

// Unwrap returns the sentinel error for errors.Is() compatibility.
func (e *InvalidEnvInheritModeError) Unwrap() error {
	return ErrInvalidEnvInheritMode
}

// Error implements the error interface for InvalidPlatformError.
func (e *InvalidPlatformError) Error() string {
	return fmt.Sprintf("invalid platform type %q (valid: linux, macos, windows)", e.Value)
}

// Unwrap returns the sentinel error for errors.Is() compatibility.
func (e *InvalidPlatformError) Unwrap() error {
	return ErrInvalidPlatform
}

// String returns the string representation of the EnvInheritMode.
func (m EnvInheritMode) String() string { return string(m) }

// Validate returns nil if the EnvInheritMode is one of the defined env inherit modes,
// or a validation error if it is not.
//
//goplint:nonzero
func (m EnvInheritMode) Validate() error {
	switch m {
	case EnvInheritNone, EnvInheritAllow, EnvInheritAll:
		return nil
	default:
		return &InvalidEnvInheritModeError{Value: m}
	}
}

// String returns the string representation of the PlatformType.
func (p PlatformType) String() string { return string(p) }

// Validate returns nil if the PlatformType is one of the defined platform types,
// or a validation error if it is not.
// Note: uses "macos" not "darwin" — this is the CUE/invowk convention.
//
//goplint:nonzero
func (p PlatformType) Validate() error {
	switch p {
	case PlatformLinux, PlatformMac, PlatformWindows:
		return nil
	default:
		return &InvalidPlatformError{Value: p}
	}
}

// Error implements the error interface.
func (e *InvalidContainerImageError) Error() string {
	return fmt.Sprintf("invalid container image %q (must not be empty or whitespace-only)", e.Value)
}

// Unwrap returns ErrInvalidContainerImage so callers can use errors.Is for programmatic detection.
func (e *InvalidContainerImageError) Unwrap() error { return ErrInvalidContainerImage }

// Validate returns nil if the ContainerImage is structurally valid,
// or a validation error if it is not.
// The zero value ("") is valid — it means no image is specified (non-container runtimes).
// Non-empty values are checked for: whitespace-only, length (≤512), injection
// characters, and format (registry/namespace/image:tag pattern).
func (i ContainerImage) Validate() error {
	if i == "" {
		return nil
	}
	if strings.TrimSpace(string(i)) == "" {
		return &InvalidContainerImageError{Value: i}
	}

	// [CUE-VALIDATED] Image length also enforced by CUE schema (#RuntimeConfigContainer.image MaxRunes(512))
	if len(i) > 512 {
		return fmt.Errorf("invalid container image %q (name too long: %d chars, max 512)", i, len(i))
	}

	s := string(i)
	if strings.ContainsAny(s, ";&|`$(){}[]<>\\'\"\n\r\t") {
		return fmt.Errorf("invalid container image %q (contains invalid characters)", i)
	}

	if !containerImageRegex.MatchString(s) {
		return fmt.Errorf("invalid container image %q (invalid format)", i)
	}

	return nil
}

// String returns the string representation of the ContainerImage.
func (i ContainerImage) String() string { return string(i) }

// Validate returns nil if the RuntimePersistentConfig has valid fields.
func (p RuntimePersistentConfig) Validate() error {
	var errs []error
	appendOptionalValidation(&errs, p.Name, p.Name != "")
	if len(errs) > 0 {
		return &InvalidRuntimePersistentConfigError{FieldErrors: errs}
	}
	return nil
}

// Error implements the error interface for InvalidRuntimePersistentConfigError.
func (e *InvalidRuntimePersistentConfigError) Error() string {
	return types.FormatFieldErrors("runtime persistent config", e.FieldErrors)
}

// Unwrap returns ErrInvalidRuntimePersistentConfig for errors.Is() compatibility.
func (e *InvalidRuntimePersistentConfigError) Unwrap() error {
	return errors.Join(ErrInvalidRuntimePersistentConfig, errors.Join(e.FieldErrors...))
}

// Error implements the error interface for InvalidBinaryLookupModeError.
func (e *InvalidBinaryLookupModeError) Error() string {
	return fmt.Sprintf("invalid binary_lookup_mode %q (valid: host, strict)", e.Value)
}

// Unwrap returns ErrInvalidBinaryLookupMode for errors.Is() compatibility.
func (e *InvalidBinaryLookupModeError) Unwrap() error { return ErrInvalidBinaryLookupMode }

// String returns the string representation of the BinaryLookupMode.
func (m BinaryLookupMode) String() string { return string(m) }

// Validate returns nil if the BinaryLookupMode is recognized. The zero value
// is valid and means the runtime default, currently host.
func (m BinaryLookupMode) Validate() error {
	if m == "" {
		return nil
	}
	switch m {
	case BinaryLookupModeHost, BinaryLookupModeStrict:
		return nil
	default:
		return &InvalidBinaryLookupModeError{Value: m}
	}
}

// Error implements the error interface for InvalidVirtualFilesystemAccessError.
func (e *InvalidVirtualFilesystemAccessError) Error() string {
	return fmt.Sprintf("invalid virtual.filesystem.access %q (valid: restricted, full)", e.Value)
}

// Unwrap returns ErrInvalidVirtualFilesystemAccess for errors.Is() compatibility.
func (e *InvalidVirtualFilesystemAccessError) Unwrap() error {
	return ErrInvalidVirtualFilesystemAccess
}

// String returns the string representation of the VirtualFilesystemAccess.
func (a VirtualFilesystemAccess) String() string { return string(a.Effective()) }

// Effective returns the configured access mode, defaulting the zero value to restricted.
func (a VirtualFilesystemAccess) Effective() VirtualFilesystemAccess {
	if a == "" {
		return VirtualFilesystemAccessRestricted
	}
	return a
}

// Validate returns nil if the virtual filesystem access mode is recognized.
// The zero value is valid and means restricted.
func (a VirtualFilesystemAccess) Validate() error {
	if a == "" {
		return nil
	}
	switch a {
	case VirtualFilesystemAccessRestricted, VirtualFilesystemAccessFull:
		return nil
	default:
		return &InvalidVirtualFilesystemAccessError{Value: a}
	}
}

// Error implements the error interface for InvalidAllowedBinaryError.
func (e *InvalidAllowedBinaryError) Error() string {
	return fmt.Sprintf("invalid allowed binary %q: must not be empty or whitespace-only", e.Value)
}

// Unwrap returns ErrInvalidAllowedBinary for errors.Is() compatibility.
func (e *InvalidAllowedBinaryError) Unwrap() error { return ErrInvalidAllowedBinary }

// String returns the string representation of the AllowedBinary.
func (b AllowedBinary) String() string { return string(b) }

// Validate returns nil if the AllowedBinary entry is structurally valid.
// Use "*" to allow any resolved host binary.
//
//goplint:nonzero
func (b AllowedBinary) Validate() error {
	if strings.TrimSpace(string(b)) == "" {
		return &InvalidAllowedBinaryError{Value: b}
	}
	return nil
}

// Error implements the error interface for InvalidLuaCPULimitError.
func (e *InvalidLuaCPULimitError) Error() string {
	return fmt.Sprintf("invalid lua CPU limit %d", e.Value)
}

// Unwrap returns ErrInvalidLuaCPULimit for errors.Is() compatibility.
func (e *InvalidLuaCPULimitError) Unwrap() error { return ErrInvalidLuaCPULimit }

// String returns the string representation of the LuaCPULimit.
func (l LuaCPULimit) String() string { return fmt.Sprintf("%d", l) }

// Validate returns nil. LuaCPULimit is unsigned, so all decoded values are valid.
func (l LuaCPULimit) Validate() error { return nil }

// Error implements the error interface for InvalidMemoryLimitError.
func (e *InvalidMemoryLimitError) Error() string {
	return fmt.Sprintf("invalid memory limit %q: must be a byte count with optional K, M, or G suffix", e.Value)
}

// Unwrap returns ErrInvalidMemoryLimit for errors.Is() compatibility.
func (e *InvalidMemoryLimitError) Unwrap() error { return ErrInvalidMemoryLimit }

// String returns the string representation of the MemoryLimit.
func (m MemoryLimit) String() string { return string(m) }

// Validate returns nil if MemoryLimit is empty or a simple byte-size string.
func (m MemoryLimit) Validate() error {
	raw := strings.TrimSpace(string(m))
	if raw == "" {
		return nil
	}
	if !regexp.MustCompile(`^\d+([KkMmGg][Bb]?)?$`).MatchString(raw) {
		return &InvalidMemoryLimitError{Value: m}
	}
	return nil
}

// Validate returns nil if the PlatformConfig has valid fields,
// or an error collecting all field-level validation failures.
// Delegates to Name.Validate() (nonzero).
func (p PlatformConfig) Validate() error {
	var errs []error
	if err := p.Name.Validate(); err != nil {
		errs = append(errs, err)
	}
	appendOptionalValidation(&errs, p.Virtual, p.Virtual != nil)
	if len(errs) > 0 {
		return &InvalidPlatformConfigError{FieldErrors: errs}
	}
	return nil
}

// VirtualFilesystem returns this platform's virtual filesystem config.
// Missing nested config means restricted access with no named paths.
func (p PlatformConfig) VirtualFilesystem() VirtualFilesystemConfig {
	if p.Virtual == nil || p.Virtual.Filesystem == nil {
		return VirtualFilesystemConfig{}
	}
	return *p.Virtual.Filesystem
}

// Error implements the error interface for InvalidPlatformConfigError.
func (e *InvalidPlatformConfigError) Error() string {
	return types.FormatFieldErrors("platform config", e.FieldErrors)
}

// Unwrap returns ErrInvalidPlatformConfig for errors.Is() compatibility.
func (e *InvalidPlatformConfigError) Unwrap() error { return ErrInvalidPlatformConfig }

// Validate returns nil if the RuntimeConfig has valid fields,
// or an error collecting all field-level validation failures.
// Delegates to Name.Validate() (nonzero), and validates all
// zero-value-valid fields only when non-empty/non-nil.
//
//goplint:ignore -- helper-based Sonar refactor keeps optional-field validation local and field-order stable.
func (rc RuntimeConfig) Validate() error {
	var errs []error
	appendFieldError(&errs, rc.Name.Validate())
	appendOptionalValidation(&errs, rc.EnvInheritMode, rc.EnvInheritMode != "")
	appendEachValidation(&errs, rc.EnvInheritAllow)
	appendEachValidation(&errs, rc.EnvInheritDeny)
	appendEachValidation(&errs, rc.AllowedBinaries)
	appendOptionalValidation(&errs, rc.BinaryLookupMode, rc.BinaryLookupMode != "")
	appendOptionalValidation(&errs, rc.CPULimit, rc.CPULimit != 0)
	appendOptionalValidation(&errs, rc.MemoryLimit, rc.MemoryLimit != "")
	appendOptionalValidation(&errs, rc.DependsOn, rc.DependsOn != nil)
	appendOptionalValidation(&errs, rc.WorkspaceMount, rc.WorkspaceMount != nil)
	appendOptionalValidation(&errs, rc.Containerfile, rc.Containerfile != "")
	appendOptionalValidation(&errs, rc.Image, rc.Image != "")
	appendEachValidation(&errs, rc.Volumes)
	appendEachValidation(&errs, rc.Ports)
	appendOptionalValidation(&errs, rc.Persistent, rc.Persistent != nil)
	appendRuntimeConfigInvariantErrors(&errs, rc)
	if len(errs) > 0 {
		return &InvalidRuntimeConfigError{FieldErrors: errs}
	}
	return nil
}

func appendRuntimeConfigInvariantErrors(errs *[]error, rc RuntimeConfig) {
	if len(rc.EnvInheritAllow) > 0 && rc.EnvInheritMode != EnvInheritAllow {
		*errs = append(*errs, errors.New(`env_inherit_allow requires env_inherit_mode: "allow"`))
	}

	if rc.Name != RuntimeContainer {
		appendVirtualRuntimeFieldErrors(errs, rc)
		appendNonContainerRuntimeFieldErrors(errs, rc)
		return
	}

	// Parsed CUE configs model source selection as closed runtime variants.
	// Go keeps the same invariant for direct RuntimeConfig construction and
	// as defense-in-depth after decode.
	if rc.Containerfile != "" && rc.Image != "" {
		*errs = append(*errs, errors.New("containerfile and image are mutually exclusive"))
	}
	if rc.Containerfile == "" && rc.Image == "" {
		*errs = append(*errs, errors.New("container runtime requires either containerfile or image"))
	}
}

func appendVirtualRuntimeFieldErrors(errs *[]error, rc RuntimeConfig) {
	isVirtual := rc.Name == RuntimeVirtualSh || rc.Name == RuntimeVirtualLua
	if !isVirtual {
		if len(rc.AllowedBinaries) > 0 {
			*errs = append(*errs, errors.New("allowed_binaries is only valid for virtual runtimes"))
		}
		if rc.BinaryLookupMode != "" {
			*errs = append(*errs, errors.New("binary_lookup_mode is only valid for virtual runtimes"))
		}
	}
	if rc.Name != RuntimeVirtualLua {
		if rc.CPULimit != 0 {
			*errs = append(*errs, errors.New("cpu_limit is only valid for virtual-lua runtime"))
		}
		if rc.MemoryLimit != "" {
			*errs = append(*errs, errors.New("memory_limit is only valid for virtual-lua runtime"))
		}
	}
}

func appendNonContainerRuntimeFieldErrors(errs *[]error, rc RuntimeConfig) {
	if rc.DependsOn != nil {
		*errs = append(*errs, errors.New("depends_on is only valid for container runtime"))
	}
	if rc.EnableHostSSH {
		*errs = append(*errs, errors.New("enable_host_ssh is only valid for container runtime"))
	}
	if rc.WorkspaceMount != nil {
		*errs = append(*errs, errors.New("workspace_mount is only valid for container runtime"))
	}
	if rc.Containerfile != "" {
		*errs = append(*errs, errors.New("containerfile is only valid for container runtime"))
	}
	if rc.Image != "" {
		*errs = append(*errs, errors.New("image is only valid for container runtime"))
	}
	if len(rc.Volumes) > 0 {
		*errs = append(*errs, errors.New("volumes is only valid for container runtime"))
	}
	if len(rc.Ports) > 0 {
		*errs = append(*errs, errors.New("ports is only valid for container runtime"))
	}
	if rc.Persistent != nil {
		*errs = append(*errs, errors.New("persistent is only valid for container runtime"))
	}
}

// Error implements the error interface for InvalidRuntimeConfigError.
func (e *InvalidRuntimeConfigError) Error() string {
	return types.FormatFieldErrors("runtime config", e.FieldErrors)
}

// Unwrap returns ErrInvalidRuntimeConfig for errors.Is() compatibility.
func (e *InvalidRuntimeConfigError) Unwrap() error {
	return errors.Join(ErrInvalidRuntimeConfig, errors.Join(e.FieldErrors...))
}

// ParseShebang extracts interpreter information from script content.
// It parses the first line looking for a shebang (#!) pattern.
//
// Supported formats:
//   - #!/bin/bash           -> Interpreter: "/bin/bash", Args: []
//   - #!/usr/bin/env python3 -> Interpreter: "python3", Args: []
//   - #!/usr/bin/env -S python3 -u -> Interpreter: "python3", Args: ["-u"]
//   - #!/usr/bin/perl -w    -> Interpreter: "/usr/bin/perl", Args: ["-w"]
//   - #! /bin/sh            -> Interpreter: "/bin/sh", Args: [] (space after #! allowed)
//
// If no valid shebang is found, returns ShebangInfo{Found: false}.
func ParseShebang(content string) ShebangInfo {
	// Get first line
	firstLine, _, _ := strings.Cut(content, "\n")
	// Also handle Windows-style line endings
	firstLine = strings.TrimSuffix(firstLine, "\r")
	firstLine = strings.TrimSpace(firstLine)

	// Check for shebang prefix
	if !strings.HasPrefix(firstLine, "#!") {
		return ShebangInfo{Found: false}
	}

	// Extract the part after #!
	shebang := strings.TrimSpace(strings.TrimPrefix(firstLine, "#!"))
	if shebang == "" {
		return ShebangInfo{Found: false}
	}

	// Split into parts
	parts := strings.Fields(shebang)
	if len(parts) == 0 {
		return ShebangInfo{Found: false}
	}

	interpreter := parts[0]
	args := parts[1:]

	// Handle /usr/bin/env specially (finds interpreter in PATH)
	if interpreter == interpreterUsrBinEnv || interpreter == interpreterBinEnv {
		return parseEnvShebang(args)
	}

	return ShebangInfo{
		Interpreter: interpreter,
		Args:        args,
		Found:       true,
	}
}

// parseEnvShebang handles the special case of #!/usr/bin/env
// which is used to find the interpreter in PATH.
func parseEnvShebang(args []string) ShebangInfo {
	if len(args) == 0 {
		return ShebangInfo{Found: false}
	}

	// Handle -S flag (split string mode, common on BSD/macOS)
	// Example: #!/usr/bin/env -S python3 -u
	if args[0] == "-S" {
		if len(args) < 2 {
			return ShebangInfo{Found: false}
		}
		return ShebangInfo{
			Interpreter: args[1],
			Args:        args[2:],
			Found:       true,
		}
	}

	// Skip other env flags (rare, but handle gracefully)
	// Look for the first non-flag argument as the interpreter
	interpreterIdx := 0
	for i, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			interpreterIdx = i
			break
		}
		// If all args are flags, we can't find an interpreter
		if i == len(args)-1 {
			return ShebangInfo{Found: false}
		}
	}

	return ShebangInfo{
		Interpreter: args[interpreterIdx],
		Args:        args[interpreterIdx+1:],
		Found:       true,
	}
}

// ParseInterpreterString parses an interpreter specification string.
// The string may contain the interpreter and arguments, e.g., "python3 -u".
//
// This is used when the interpreter is explicitly specified (not "auto").
// Returns ShebangInfo{Found: false} if the spec is empty or "auto".
func ParseInterpreterString(spec InterpreterSpec) ShebangInfo {
	specStr := strings.TrimSpace(string(spec))
	if specStr == "" || specStr == InterpreterAuto {
		return ShebangInfo{Found: false}
	}

	parts := strings.Fields(specStr)
	if len(parts) == 0 {
		return ShebangInfo{Found: false}
	}

	// Handle env-based specifications (e.g., "/usr/bin/env python3")
	if parts[0] == interpreterUsrBinEnv || parts[0] == interpreterBinEnv || parts[0] == interpreterEnv {
		return parseEnvShebang(parts[1:])
	}

	return ShebangInfo{
		Interpreter: parts[0],
		Args:        parts[1:],
		Found:       true,
	}
}

// IsShellInterpreter returns true if the interpreter is a POSIX-compatible shell
// that can potentially be handled by the virtual runtime (mvdan/sh).
// Note: Even for shell interpreters, the virtual runtime uses mvdan/sh,
// so shell-specific features may not be fully supported.
func IsShellInterpreter(interpreter string) bool {
	base := filepath.Base(interpreter)
	// Handle Windows executable extensions
	base = strings.TrimSuffix(base, ".exe")
	return shellInterpreters[base]
}

// IsLuaInterpreter returns true if the interpreter is a Lua-compatible interpreter.
func IsLuaInterpreter(interpreter string) bool {
	base := filepath.Base(interpreter)
	base = strings.TrimSuffix(base, ".exe")
	return luaInterpreters[base]
}

// GetExtensionForInterpreter returns the typical file extension for an interpreter.
// Returns empty string if the interpreter is not recognized.
func GetExtensionForInterpreter(interpreter string) string {
	base := filepath.Base(interpreter)
	// Handle Windows executable extensions
	base = strings.TrimSuffix(base, ".exe")
	if ext, ok := interpreterExtensions[base]; ok {
		return ext
	}
	return ""
}

// ResolveInterpreter resolves the effective interpreter for a script.
// If the interpreter field is empty, it defaults to "auto".
// If "auto" (or empty), it parses the shebang from the script content.
// Otherwise, it parses the explicit interpreter string.
//
// Parameters:
//   - interpreter: the script interpreter value (may be empty, "auto", or explicit)
//   - scriptContent: the resolved script content (needed for shebang parsing)
//
// Returns the parsed ShebangInfo. If Found is false, the caller should use
// the default shell-based execution.
func ResolveInterpreter(interpreter InterpreterSpec, scriptContent string) ShebangInfo {
	// Empty interpreter defaults to auto-detect from shebang
	if interpreter == "" || interpreter == InterpreterAuto {
		return ParseShebang(scriptContent)
	}

	// Parse explicit interpreter string — interpreter is already the typed value,
	// no intermediate string conversion needed.
	return ParseInterpreterString(interpreter)
}
