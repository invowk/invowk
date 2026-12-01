# Spec Delta

## MODIFIED Requirements

### Requirement: Optional pinned everystate TLA+ engine
`formal/manifest.toml` SHALL optionally declare `[tools.everystate]` pinned to an exact stable release version (`0.4.6`) with per-platform archive and extracted binary SHA-256 checksums, and `scripts/formal.py` SHALL verify the extracted binary checksum before every `everystate` run and fetch it lazily only when requested. Prebuilt `everystate` invocations SHALL run with in-memory state storage (`-workers 1`) and SHALL NOT pass `-store sqlite:` because upstream release archives are built without the `sqlite` feature.

#### Scenario: Lazy fetch avoids unused downloads
- **WHEN** `scripts/formal.py fetch` or `make formal` runs with the default `tlc` engine
- **THEN** `scripts/formal.py` SHALL NOT download `everystate` unless `--tool everystate` or `--tla-engine everystate|both` is requested

#### Scenario: Checksum mismatch fails closed
- **WHEN** a cached or downloaded `everystate` archive or binary fails SHA-256 verification
- **THEN** `scripts/formal.py` SHALL delete the artifact and exit non-zero before checking any specification

#### Scenario: Prebuilt archive retains single-binary extraction and in-memory execution
- **WHEN** `scripts/formal.py` extracts and runs `everystate` `0.4.6`
- **THEN** `safe_extract_tar_gz_binary` SHALL continue enforcing a single regular `everystate` / `everystate.exe` binary member
- **THEN** `run_everystate` SHALL invoke `everystate` without `-store` flags
