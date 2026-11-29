// SPDX-License-Identifier: MPL-2.0

package cmd

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/invowk/invowk/internal/app/commandsvc"
	"github.com/invowk/invowk/pkg/invowkfile"
)

const dryRunFieldFmt = "  %s %s\n"

// renderDryRun prints the resolved execution context without executing.
// It shows the command name, source, runtime, platform, working directory,
// script content, and environment variables — everything a user needs to
// understand what invowk would do.
func renderDryRun(w io.Writer, plan commandsvc.DryRunPlan) {
	fmt.Fprintln(w, TitleStyle.Render("Dry Run"))
	fmt.Fprintln(w)

	// Command metadata.
	fmt.Fprintf(w, dryRunFieldFmt, VerboseHighlightStyle.Render("Command:"), plan.CommandName)
	fmt.Fprintf(w, dryRunFieldFmt, VerboseHighlightStyle.Render("Source:"), plan.SourceID)
	fmt.Fprintf(w, dryRunFieldFmt, VerboseHighlightStyle.Render("Runtime:"), string(plan.Runtime))
	fmt.Fprintf(w, dryRunFieldFmt, VerboseHighlightStyle.Render("Platform:"), string(plan.Platform))

	if plan.WorkDir != "" {
		fmt.Fprintf(w, dryRunFieldFmt, VerboseHighlightStyle.Render("WorkDir:"), plan.WorkDir)
	}
	renderDryRunCapabilities(w, plan)

	if err := plan.Script.Validate(); err != nil {
		fmt.Fprintln(w)
		return
	}

	if plan.Timeout != "" {
		fmt.Fprintf(w, dryRunFieldFmt, VerboseHighlightStyle.Render("Timeout:"), plan.Timeout)
	}
	if plan.Runtime == invowkfile.RuntimeContainer && plan.PersistentContainerMode != "" {
		fmt.Fprintf(w, dryRunFieldFmt, VerboseHighlightStyle.Render("Container:"), plan.PersistentContainerMode)
	}
	if plan.PersistentContainerMode == "persistent" {
		fmt.Fprintf(w, dryRunFieldFmt, VerboseHighlightStyle.Render("ContainerName:"), plan.PersistentContainerName)
		fmt.Fprintf(w, dryRunFieldFmt, VerboseHighlightStyle.Render("ContainerNameSource:"), plan.PersistentContainerNameSource)
		fmt.Fprintf(w, dryRunFieldFmt, VerboseHighlightStyle.Render("CreateIfMissing:"), strconv.FormatBool(plan.PersistentContainerCreateIfMissing))
	}
	renderDryRunContainerMounts(w, plan)
	renderDryRunVirtualSafety(w, plan)

	// Script content.
	fmt.Fprintln(w)
	fmt.Fprintln(w, VerboseHighlightStyle.Render("  Script:"))
	if plan.Script.IsFile() {
		fmt.Fprintf(w, "    (file: %s)\n", *plan.Script.File)
	} else {
		for line := range strings.SplitSeq(string(plan.Script.Content), "\n") {
			fmt.Fprintf(w, "    %s\n", line)
		}
	}
	renderDryRunInterpreter(w, plan)

	// Environment variables, split into metadata (INVOWK_*/ARG*) and user-defined.
	invowkVars := make(map[string]string)
	userVars := make(map[string]string)
	for k, v := range plan.Env {
		if strings.HasPrefix(k, "INVOWK_") || isArgEnvVar(k) {
			invowkVars[k] = v
		} else {
			userVars[k] = v
		}
	}
	if len(invowkVars) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, VerboseHighlightStyle.Render("  Environment (INVOWK_* / ARG*):"))
		for _, k := range slices.Sorted(maps.Keys(invowkVars)) {
			fmt.Fprintf(w, "    %s=%s\n", k, invowkVars[k])
		}
	}
	if len(userVars) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, VerboseHighlightStyle.Render("  Environment (user-defined):"))
		for _, k := range slices.Sorted(maps.Keys(userVars)) {
			fmt.Fprintf(w, "    %s=%s\n", k, userVars[k])
		}
	}

	if plan.DependencyValidationSkipped {
		fmt.Fprintln(w, SubtitleStyle.Render("  Note: dependency validation (tools, cmds, filepaths, capabilities, custom checks, env vars) is not performed in dry-run mode."))
	}
	fmt.Fprintln(w)
}

func renderDryRunContainerMounts(w io.Writer, plan commandsvc.DryRunPlan) {
	if plan.Runtime != invowkfile.RuntimeContainer {
		return
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, VerboseHighlightStyle.Render("  Container Mounts:"))
	if plan.ContainerWorkspaceMountEnabled {
		mode := "rw"
		if plan.ContainerWorkspaceReadonly {
			mode = "ro"
		}
		target := string(plan.ContainerWorkspaceTarget)
		if target == "" {
			target = "/workspace"
		}
		selinux := plan.ContainerWorkspaceSELinuxLabel.Effective()
		fmt.Fprintf(w, "    WorkspaceMount: %s -> %s (%s, selinux=%s)\n", plan.ContainerWorkspaceHostRoot, target, mode, selinux)
	} else {
		fmt.Fprintln(w, "    WorkspaceMount: disabled")
	}
	if plan.ContainerWorkDir != "" {
		fmt.Fprintf(w, "    ContainerWorkDir: %s\n", plan.ContainerWorkDir)
	} else {
		fmt.Fprintln(w, "    ContainerWorkDir: (image default)")
	}
	if len(plan.ContainerResolvedVolumes) > 0 {
		fmt.Fprintln(w, "    Volumes:")
		for _, v := range plan.ContainerResolvedVolumes {
			fmt.Fprintf(w, "      - %s\n", v)
		}
	}
}

func renderDryRunVirtualSafety(w io.Writer, plan commandsvc.DryRunPlan) {
	if plan.Runtime != invowkfile.RuntimeVirtualSh && plan.Runtime != invowkfile.RuntimeVirtualLua {
		return
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, VerboseHighlightStyle.Render("  Virtual Safety:"))
	fmt.Fprintf(w, "    HostBinaries: %s\n", dryRunAllowedBinaries(plan.AllowedBinaries))
	mode := plan.BinaryLookupMode
	if mode == "" {
		mode = invowkfile.BinaryLookupModeHost
	}
	fmt.Fprintf(w, "    BinaryLookupMode: %s\n", mode)
	access := plan.VirtualFilesystemAccess.Effective()
	fmt.Fprintln(w, "    VirtualFilesystem:")
	fmt.Fprintf(w, "      Access: %s\n", access)
	if len(plan.VirtualFilesystemPaths) > 0 {
		fmt.Fprintln(w, "      Paths:")
		for _, name := range slices.Sorted(maps.Keys(plan.VirtualFilesystemPaths)) {
			fmt.Fprintf(w, "        %s=%s\n", name, plan.VirtualFilesystemPaths[name])
		}
	}
	if plan.Runtime == invowkfile.RuntimeVirtualLua {
		if plan.LuaCPULimit != 0 {
			fmt.Fprintf(w, "    LuaCPULimit: %d\n", plan.LuaCPULimit)
		}
		if plan.LuaMemoryLimit != "" {
			fmt.Fprintf(w, "    LuaMemoryLimit: %s\n", plan.LuaMemoryLimit)
		}
	}
}

func dryRunAllowedBinaries(allowed []invowkfile.AllowedBinary) string {
	if len(allowed) == 0 {
		return "deny-all"
	}
	values := make([]string, 0, len(allowed))
	for _, binary := range allowed {
		values = append(values, binary.String())
	}
	return strings.Join(values, ", ")
}

func renderDryRunCapabilities(w io.Writer, plan commandsvc.DryRunPlan) {
	lines := formatCapabilityLines(plan.HostCapabilities, plan.RuntimeCapabilities)
	if len(lines) == 0 {
		return
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, VerboseHighlightStyle.Render("  Required Capabilities:"))
	for _, line := range lines {
		fmt.Fprintf(w, "    %s\n", line)
	}
}

//goplint:ignore -- CLI rendering helper formats capability display lines.
func formatCapabilityLines(hostCaps, runtimeCaps []invowkfile.CapabilityDependency) []string {
	var lines []string
	seenHost := make(map[string]bool)
	for _, capDep := range hostCaps {
		formatted := formatCapabilityDependency(capDep)
		if formatted == "" || seenHost[formatted] {
			continue
		}
		seenHost[formatted] = true
		lines = append(lines, formatted)
	}
	seenRuntime := make(map[string]bool)
	for _, capDep := range runtimeCaps {
		formatted := formatCapabilityDependency(capDep)
		if formatted == "" || seenRuntime[formatted] {
			continue
		}
		seenRuntime[formatted] = true
		lines = append(lines, "container: "+formatted)
	}
	return lines
}

//goplint:ignore -- CLI rendering helper formats a capability dependency alternative list.
func formatCapabilityDependency(capDep invowkfile.CapabilityDependency) string {
	if len(capDep.Alternatives) == 0 {
		return ""
	}
	alts := make([]string, len(capDep.Alternatives))
	for i, alt := range capDep.Alternatives {
		alts[i] = string(alt)
	}
	return strings.Join(alts, " | ")
}

// isArgEnvVar checks if a key matches the ARG1, ARG2, ..., ARGC pattern
// used by the positional argument projection system.
func isArgEnvVar(k string) bool {
	if k == "ARGC" {
		return true
	}
	rest, ok := strings.CutPrefix(k, "ARG")
	if !ok || rest == "" {
		return false
	}
	// Remaining chars must all be digits (ARG1, ARG2, ..., ARG99, etc.)
	for _, c := range rest {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func renderDryRunInterpreter(w io.Writer, plan commandsvc.DryRunPlan) {
	if plan.ScriptInterpreter.Provenance() == "" {
		return
	}
	fmt.Fprintf(w, "    Interpreter: %s\n", dryRunInterpreterDescription(plan.Runtime, plan.ScriptInterpreter))
	diagnostics := plan.ScriptInterpreter.Diagnostics()
	for i := range diagnostics {
		diag := diagnostics[i]
		fmt.Fprintf(w, "    warning: %s\n", diag.Message())
	}
}

//goplint:ignore -- CLI rendering helper returns human-readable display text.
func dryRunInterpreterDescription(runtime invowkfile.RuntimeMode, analysis invowkfile.ScriptInterpreterAnalysis) string {
	effective := analysis.Effective()
	if runtime == invowkfile.RuntimeVirtualSh && (!effective.Found || invowkfile.IsShellInterpreter(effective.Interpreter)) {
		return dryRunVirtualInterpreterDescription(analysis)
	}
	if runtime == invowkfile.RuntimeVirtualLua {
		return "embedded Lua interpreter (virtual-lua)"
	}
	switch analysis.Provenance() {
	case invowkfile.ScriptInterpreterProvenanceExplicit:
		return "explicit: " + effective.CommandString()
	case invowkfile.ScriptInterpreterProvenanceShebang:
		return "shebang-detected: " + effective.CommandString()
	case invowkfile.ScriptInterpreterProvenanceDefaultShell:
		return "default shell behavior"
	default:
		return "default shell behavior"
	}
}

//goplint:ignore -- CLI rendering helper returns human-readable display text.
func dryRunVirtualInterpreterDescription(analysis invowkfile.ScriptInterpreterAnalysis) string {
	effective := analysis.Effective()
	switch analysis.Provenance() {
	case invowkfile.ScriptInterpreterProvenanceExplicit:
		return "virtual shell (embedded mvdan/sh; explicit shell-compatible interpreter: " + effective.CommandString() + ")"
	case invowkfile.ScriptInterpreterProvenanceShebang:
		return "virtual shell (embedded mvdan/sh; shell-compatible shebang: " + effective.CommandString() + ")"
	case invowkfile.ScriptInterpreterProvenanceDefaultShell:
		return "virtual shell (embedded mvdan/sh; default shell behavior)"
	default:
		return "virtual shell (embedded mvdan/sh; default shell behavior)"
	}
}
