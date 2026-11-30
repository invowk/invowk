// SPDX-License-Identifier: MPL-2.0

package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/invowk/invowk/pkg/invowkfile"
)

const (
	// EnvVarStateBinPath is set to the most recent host binary resolved by a virtual runtime.
	EnvVarStateBinPath    = "INVOWK_STATE_BIN_PATH"
	virtualStrictBin      = "/bin"
	virtualStrictLocalBin = "/usr/local/bin"
	virtualStrictUsrBin   = "/usr/bin"
)

var errVirtualHostBinaryDenied = errors.New("virtual host binary denied")

type virtualHostBinaryPolicy struct {
	allowed  []string
	mode     invowkfile.BinaryLookupMode
	workDir  string
	envPath  string
	pathext  string
	stateEnv map[string]string
}

func selectedRuntimeConfig(ctx *ExecutionContext) *invowkfile.RuntimeConfig {
	if ctx == nil || ctx.SelectedImpl == nil {
		return nil
	}
	return invowkfile.FindRuntimeConfig(ctx.SelectedImpl.Runtimes, ctx.SelectedRuntime)
}

func hostBinaryPolicy(ctx *ExecutionContext, env map[string]string) *virtualHostBinaryPolicy {
	cfg := selectedRuntimeConfig(ctx)
	return newVirtualHostBinaryPolicy(
		allowedBinaryStrings(cfg),
		binaryLookupMode(cfg),
		ctx.EffectiveWorkDir(),
		env,
	)
}

//goplint:ignore -- virtual binary policy wraps validated runtime config strings and raw PATH/workdir values.
func newVirtualHostBinaryPolicy(
	allowed []string,
	mode invowkfile.BinaryLookupMode,
	workDir string,
	env map[string]string,
) *virtualHostBinaryPolicy {
	if mode == "" {
		mode = invowkfile.BinaryLookupModeHost
	}
	return &virtualHostBinaryPolicy{
		allowed:  append([]string(nil), allowed...),
		mode:     mode,
		workDir:  workDir,
		envPath:  env["PATH"],
		pathext:  env["PATHEXT"],
		stateEnv: env,
	}
}

func allowedBinaryStrings(cfg *invowkfile.RuntimeConfig) []string {
	if cfg == nil {
		return nil
	}
	allowed := make([]string, 0, len(cfg.AllowedBinaries))
	for _, binary := range cfg.AllowedBinaries {
		allowed = append(allowed, binary.String())
	}
	return allowed
}

func binaryLookupMode(cfg *invowkfile.RuntimeConfig) invowkfile.BinaryLookupMode {
	if cfg == nil || cfg.BinaryLookupMode == "" {
		return invowkfile.BinaryLookupModeHost
	}
	return cfg.BinaryLookupMode
}

func (p *virtualHostBinaryPolicy) resolve(name string) (string, error) {
	return p.resolveFromDir(p.workDir, name)
}

func (p *virtualHostBinaryPolicy) resolveFromDir(dir, name string) (string, error) {
	if len(p.allowed) == 0 {
		return "", virtualPolicyDenyError(errVirtualHostBinaryDenied, name)
	}
	path, fromLookupDir, err := p.lookup(dir, name)
	if err != nil {
		return "", err
	}
	if p.allows(name, path, fromLookupDir) {
		if p.stateEnv != nil {
			p.stateEnv[EnvVarStateBinPath] = path
		}
		return path, nil
	}
	return "", virtualPolicyDenyError(errVirtualHostBinaryDenied, name)
}

func (p *virtualHostBinaryPolicy) lookup(dir, name string) (resolved string, fromLookupDir bool, err error) {
	if isPathQualifiedBinary(name) {
		candidate := resolvePathQualifiedBinary(dir, p.workDir, name)
		info, err := os.Stat(candidate)
		if err != nil {
			return "", false, err
		}
		if info.IsDir() {
			return "", false, fmt.Errorf("%q is a directory", name)
		}
		if !isExecutable(info) {
			return "", false, fmt.Errorf("%w: %q is not executable", errVirtualHostBinaryDenied, name)
		}
		return candidate, false, nil
	}
	for _, lookupDir := range p.lookupDirs() {
		for _, candidate := range candidateExecutablePaths(lookupDir, name, p.pathext) {
			info, err := os.Stat(candidate)
			if err == nil && !info.IsDir() && isExecutable(info) {
				return candidate, true, nil
			}
		}
	}
	return "", false, fmt.Errorf("%q: executable file not found in virtual binary lookup path", name)
}

//goplint:ignore -- inspects raw command invocation string from virtual shell or Lua.
func isPathQualifiedBinary(name string) bool {
	return filepath.IsAbs(name) || filepath.VolumeName(name) != "" || strings.ContainsAny(name, `/\`)
}

//goplint:ignore -- resolves raw relative executable invocation against the caller's working directory.
func resolvePathQualifiedBinary(dir, fallbackDir, name string) string {
	if filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return name
	}
	baseDir := dir
	if baseDir == "" {
		baseDir = fallbackDir
	}
	if baseDir == "" {
		return name
	}
	return filepath.Join(baseDir, name)
}

func (p *virtualHostBinaryPolicy) lookupDirs() []string {
	if p.mode == invowkfile.BinaryLookupModeStrict {
		if runtime.GOOS == goosWindows {
			return []string{`C:\Windows\System32`}
		}
		return []string{virtualStrictLocalBin, virtualStrictUsrBin, virtualStrictBin}
	}
	if p.envPath == "" {
		return nil
	}
	dirs := filepath.SplitList(p.envPath)
	for i, dir := range dirs {
		if dir == "" {
			dirs[i] = p.workDir
		}
	}
	return dirs
}

func candidateExecutablePaths(dir, name, pathext string) []string {
	if runtime.GOOS != goosWindows || filepath.Ext(name) != "" {
		return []string{filepath.Join(dir, name)}
	}
	exts := filepath.SplitList(pathext)
	if len(exts) == 0 {
		exts = []string{".com", ".exe", ".bat", ".cmd"}
	}
	candidates := make([]string, 0, len(exts)+1)
	candidates = append(candidates, filepath.Join(dir, name))
	for _, ext := range exts {
		if ext == "" {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		candidates = append(candidates, filepath.Join(dir, name+ext))
	}
	return candidates
}

func isExecutable(info os.FileInfo) bool {
	if runtime.GOOS == goosWindows {
		return true
	}
	return info.Mode()&0o111 != 0
}

func (p *virtualHostBinaryPolicy) allows(name, resolved string, fromLookupDir bool) bool {
	resolvedReal, err := filepath.EvalSymlinks(resolved)
	if err != nil {
		return false
	}

	var resolvedDirInLookup bool
	if !fromLookupDir {
		resolvedDirInLookup = p.dirInLookupDirs(filepath.Dir(resolvedReal))
	}

	for _, allowed := range p.allowed {
		if p.allowsEntry(allowed, name, resolved, resolvedReal, fromLookupDir, resolvedDirInLookup) {
			return true
		}
	}
	return false
}

func (p *virtualHostBinaryPolicy) allowsEntry(allowed, name, resolved, resolvedReal string, fromLookupDir, resolvedDirInLookup bool) bool {
	switch {
	case allowed == "*":
		// BinaryLookupModeStrict with ["*"]: path-qualified invocations are
		// admitted only when the physically resolved binary resides in a strict dir.
		return fromLookupDir || p.mode == invowkfile.BinaryLookupModeHost || resolvedDirInLookup
	case filepath.IsAbs(allowed):
		allowedReal, err := filepath.EvalSymlinks(allowed)
		return err == nil && sameCleanPath(allowedReal, resolvedReal)
	case fromLookupDir:
		return sameBinaryName(allowed, name) || sameBinaryName(allowed, filepath.Base(resolved))
	default:
		// Path-qualified invocation matched against a bare allowlist entry:
		// require the physically resolved directory to lie in lookupDirs()
		// (PATH in host mode, hardcoded system dirs in strict mode) and the
		// binary name to match physically (or via a symlink inside lookupDirs).
		return resolvedDirInLookup && p.matchesBarePathQualified(allowed, resolved, resolvedReal)
	}
}

func (p *virtualHostBinaryPolicy) matchesBarePathQualified(allowed, resolved, resolvedReal string) bool {
	if sameBinaryName(allowed, filepath.Base(resolvedReal)) {
		return true
	}
	if sameBinaryName(allowed, filepath.Base(resolved)) {
		// Allow system symlinks whose link directory is itself in lookupDirs()
		// (for example /bin/sh -> /usr/bin/bash on Linux), while blocking
		// masquerading symlinks planted outside lookupDirs (./git -> /usr/bin/env).
		linkDirReal, err := filepath.EvalSymlinks(filepath.Dir(resolved))
		return err == nil && p.dirInLookupDirs(linkDirReal)
	}
	return false
}

func (p *virtualHostBinaryPolicy) dirInLookupDirs(targetDir string) bool {
	for _, dir := range p.lookupDirs() {
		if dir == "" {
			continue
		}
		if dir == "." && p.workDir != "" {
			dir = p.workDir
		}
		dirReal, err := filepath.EvalSymlinks(dir)
		if err != nil {
			continue
		}
		if sameCleanPath(dirReal, targetDir) {
			return true
		}
	}
	return false
}

//goplint:ignore -- compares raw executable basename strings using platform case sensitivity.
func sameBinaryName(a, b string) bool {
	if runtime.GOOS == goosWindows {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func sameCleanPath(a, b string) bool {
	if runtime.GOOS == goosWindows {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
