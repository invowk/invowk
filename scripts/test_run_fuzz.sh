#!/usr/bin/env bash
# SPDX-License-Identifier: MPL-2.0

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

PASS=0
FAIL=0

record_pass() {
	PASS=$((PASS + 1))
}

record_fail() {
	local desc="$1"
	local detail="$2"

	FAIL=$((FAIL + 1))
	printf 'FAIL: %s\n  %s\n' "$desc" "$detail" >&2
}

assert_status() {
	local desc="$1"
	local expected="$2"
	local actual="$3"

	if [[ "$expected" -eq "$actual" ]]; then
		record_pass
	else
		record_fail "$desc" "expected status: $expected; actual status: $actual"
	fi
}

assert_file_contains() {
	local desc="$1"
	local needle="$2"
	local file="$3"

	if grep -Fq -- "$needle" "$file"; then
		record_pass
	else
		record_fail "$desc" "missing text in $file: $needle"
	fi
}

assert_file_not_contains() {
	local desc="$1"
	local needle="$2"
	local file="$3"

	if grep -Fq -- "$needle" "$file"; then
		record_fail "$desc" "unexpected text in $file: $needle"
	else
		record_pass
	fi
}

write_fake_go() {
	local path="$1"
	local log="$2"
	local pkg_a="$3"
	local pkg_b="$4"

	cat >"$path" <<EOF
#!/usr/bin/env bash
set -euo pipefail
if [[ "\${1:-}" == "list" ]]; then
	printf 'example.com/mod/pkga|%s\n' "$pkg_a"
	printf 'example.com/mod/pkgb|%s\n' "$pkg_b"
	exit 0
fi
if [[ "\${1:-}" == "test" ]]; then
	printf '%s\n' "\$*" >>"$log"
	exit 0
fi
printf 'unexpected go subcommand: %s\n' "\$*" >&2
exit 9
EOF
	chmod +x "$path"
}

test_discovers_and_skips_unit_tests() {
	local tmp
	local pkg_a
	local pkg_b
	local fake_go
	local log
	local output
	local status

	tmp="$(mktemp -d)"
	pkg_a="$tmp/pkga"
	pkg_b="$tmp/pkgb"
	mkdir -p "$pkg_a" "$pkg_b"
	cat >"$pkg_a/a_fuzz_test.go" <<'EOF'
package pkga
import "testing"
func TestUnitOnly(t *testing.T) {}
func FuzzAlpha(f *testing.F) {}
func FuzzBeta(f *testing.F) {}
EOF
	cat >"$pkg_b/b_test.go" <<'EOF'
package pkgb
import "testing"
func TestNoFuzzHere(t *testing.T) {}
EOF

	fake_go="$tmp/go"
	log="$tmp/go-test.log"
	output="$tmp/output.log"
	write_fake_go "$fake_go" "$log" "$pkg_a" "$pkg_b"

	set +e
	(
		cd "$REPO_ROOT"
		GO_CMD="$fake_go" FUZZ_TIME="7s" FUZZ_PKG="./pkga" ./scripts/run-fuzz.sh
	) >"$output" 2>&1
	status=$?
	set -e

	assert_status "runs discovered fuzz targets" 0 "$status"
	assert_file_contains "passes -run=^$ for FuzzAlpha" "test -run=^$ -fuzz=^FuzzAlpha$ -fuzztime=7s example.com/mod/pkga" "$log"
	assert_file_contains "passes -run=^$ for FuzzBeta" "test -run=^$ -fuzz=^FuzzBeta$ -fuzztime=7s example.com/mod/pkga" "$log"
	assert_file_not_contains "skips package without fuzz targets" "example.com/mod/pkgb" "$log"
	assert_file_contains "reports completion count" "Completed 2 fuzz target(s)." "$output"
	rm -rf "$tmp"
}

test_filters_target_and_fails_on_no_match() {
	local tmp
	local pkg_a
	local pkg_b
	local fake_go
	local log
	local output
	local status

	tmp="$(mktemp -d)"
	pkg_a="$tmp/pkga"
	pkg_b="$tmp/pkgb"
	mkdir -p "$pkg_a" "$pkg_b"
	cat >"$pkg_a/a_fuzz_test.go" <<'EOF'
package pkga
import "testing"
func FuzzAlpha(f *testing.F) {}
func FuzzBeta(f *testing.F) {}
EOF

	fake_go="$tmp/go"
	log="$tmp/go-test.log"
	output="$tmp/output.log"
	write_fake_go "$fake_go" "$log" "$pkg_a" "$pkg_b"

	set +e
	(
		cd "$REPO_ROOT"
		GO_CMD="$fake_go" FUZZ_TARGET="FuzzBeta" ./scripts/run-fuzz.sh
	) >"$output" 2>&1
	status=$?
	set -e

	assert_status "runs single filtered fuzz target" 0 "$status"
	assert_file_contains "runs only FuzzBeta" "test -run=^$ -fuzz=^FuzzBeta$ -fuzztime=5s example.com/mod/pkga" "$log"
	assert_file_not_contains "omits FuzzAlpha when filtered" "FuzzAlpha" "$log"

	set +e
	(
		cd "$REPO_ROOT"
		GO_CMD="$fake_go" FUZZ_TARGET="FuzzDoesNotExist" ./scripts/run-fuzz.sh
	) >"$output" 2>&1
	status=$?
	set -e

	assert_status "fails when no fuzz targets match" 1 "$status"
	assert_file_contains "explains zero match" "no fuzz targets matched" "$output"
	rm -rf "$tmp"
}

test_discovers_and_skips_unit_tests
test_filters_target_and_fails_on_no_match

printf '\n%d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
