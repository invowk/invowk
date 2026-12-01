# Spec Delta

## MODIFIED Requirements

### Requirement: Canonical Bencher Metric Format payload
The benchmark pipeline SHALL emit classic BMF (v0) JSON containing Invowk release and maintainer performance metrics and upload it via `bencher run --adapter json` under the pinned Bencher `0.6.19` CLI/action while retaining BMF v0 compatibility for the existing `invowk` project.

#### Scenario: BMF payload is generated
- **WHEN** the benchmark data command runs
- **THEN** it SHALL write a valid BMF JSON object containing startup latency, Go benchmark latency, Go benchmark memory usage, Go benchmark allocation counts, build time, and binary size

#### Scenario: Stable Go benchmark identity is preserved
- **WHEN** raw Go benchmark output contains a row such as `BenchmarkCUEParsing-24`
- **THEN** the BMF emitter SHALL use `go/BenchmarkCUEParsing` as the benchmark identity so CPU-count suffixes do not split historical series

#### Scenario: Lower and upper values preserve spread
- **WHEN** multiple samples exist for a metric
- **THEN** the BMF metric SHALL set `value` to the mean, `lower_value` to the minimum, and `upper_value` to the maximum when those values are available

#### Scenario: Invalid BMF fails validation
- **WHEN** a generated BMF payload is empty, malformed, or contains non-finite metric values
- **THEN** validation SHALL fail with an actionable error

### Requirement: Website and documentation
The repository `README.md` and documentation website SHALL point users to Invowk performance history in Bencher, including a `main`-branch Bencher status badge in `README.md` that does not hardcode an ephemeral Go-version testbed name.

#### Scenario: User opens performance page
- **WHEN** a visitor opens the performance page
- **THEN** the page SHALL explain that release performance is tracked in Bencher by release tag and link to the Bencher performance page

#### Scenario: Maintainer reads benchmark documentation
- **WHEN** a maintainer reads benchmark history documentation
- **THEN** it SHALL explain `make bench-bmf`, the BMF output path, the release-tag Bencher branch model, and pull-request regression guardrails

#### Scenario: README exposes Bencher status badge
- **WHEN** a user views `README.md`
- **THEN** it SHALL display the Bencher status badge (`https://api.bencher.dev/v0/projects/invowk/badge?branch=main`) linked to `https://bencher.dev/perf/invowk`

### Requirement: GitHub Actions integration
Benchmark tracking SHALL be integrated with GitHub Actions using the synchronized `bencherdev/bencher@v0.6.19` (`version: 0.6.19`) pin without relying on committed release benchmark assets.

#### Scenario: Supported GitHub-hosted runner is pinned
- **WHEN** benchmark workflows run on GitHub-hosted runners
- **THEN** they SHALL use a pinned supported Ubuntu runner label and a matching Bencher testbed name

#### Scenario: Runner can be upgraded
- **WHEN** GitHub publishes an `ubuntu-26.04` runner label
- **THEN** maintainers SHALL be able to upgrade benchmark jobs by changing the runner label and Bencher testbed name without changing the BMF schema

#### Scenario: Bencher credentials are secret
- **WHEN** GitHub Actions uploads benchmark data to Bencher
- **THEN** it SHALL read the API token from `BENCHER_API_TOKEN` and SHALL NOT store the token in repository files
