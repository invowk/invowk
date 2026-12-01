#!/usr/bin/env bash
# SPDX-License-Identifier: MPL-2.0
#
# Discovers native Go fuzz targets (`func Fuzz*`) across selected packages and
# runs each target individually with `-run=^$` so ordinary unit tests never
# re-run during fuzzing.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

GO_CMD="${GO_CMD:-go}"
FUZZ_TIME="${FUZZ_TIME:-5s}"
FUZZ_TARGET="${FUZZ_TARGET:-Fuzz}"
FUZZ_PKG="${FUZZ_PKG:-./...}"

die() {
	printf 'ERROR: %s\n' "$*" >&2
	exit 1
}

discover_targets_in_dir() {
	local dir="$1"
	local -a test_files=()

	shopt -s nullglob
	test_files=("$dir"/*_test.go)
	shopt -u nullglob
	if [[ "${#test_files[@]}" -eq 0 ]]; then
		return 0
	fi

	sed -n 's/^func \(Fuzz[A-Za-z0-9_]*\)(.*/\1/p' "${test_files[@]}" |
		sort -u
}

main() {
	local pkg_line
	local pkg_import
	local pkg_dir
	local target
	local matched=0
	local -a pkg_patterns=()
	local -a pkg_entries=()
	local -a targets=()

	command -v "$GO_CMD" >/dev/null 2>&1 || die "$GO_CMD is required"

	cd "$REPO_ROOT"
	read -r -a pkg_patterns <<<"$FUZZ_PKG"
	[[ "${#pkg_patterns[@]}" -gt 0 ]] || die "FUZZ_PKG must not be empty"

	mapfile -t pkg_entries < <("$GO_CMD" list -f '{{.ImportPath}}|{{.Dir}}' "${pkg_patterns[@]}")

	for pkg_line in "${pkg_entries[@]}"; do
		pkg_import="${pkg_line%%|*}"
		pkg_dir="${pkg_line#*|}"
		[[ -d "$pkg_dir" ]] || continue

		mapfile -t targets < <(discover_targets_in_dir "$pkg_dir")
		for target in "${targets[@]}"; do
			if [[ "$target" =~ $FUZZ_TARGET ]]; then
				matched=$((matched + 1))
				printf '==> fuzz: %s %s (-fuzztime=%s)\n' "$pkg_import" "$target" "$FUZZ_TIME"
				"$GO_CMD" test -run='^$' -fuzz="^${target}$" -fuzztime="$FUZZ_TIME" "$pkg_import"
			fi
		done
	done

	if [[ "$matched" -eq 0 ]]; then
		die "no fuzz targets matched FUZZ_TARGET=${FUZZ_TARGET} in FUZZ_PKG=${FUZZ_PKG}"
	fi
	printf 'Completed %d fuzz target(s).\n' "$matched"
}

main "$@"
