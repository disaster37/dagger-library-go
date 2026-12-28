# Security module

Standalone, versionless Dagger module providing language-neutral security
scanners with normalized, allow-listed JSON reports:

- **Gitleaks** — secret detection on the working tree or local Git history.
- **Semgrep** — multi-language SAST with a caller-supplied, reviewed rules file.

All scanners run against a **read-only source mount** with **digest-pinned
tool images**, enforce an **overall deadline**, and never return raw scanner
output. This module has no `VERSION` file and no `GenerateCi`; like `codecov`
and `git-module` it becomes referenceable only when a maintainer creates an
explicit semver tag (see CONTRIBUTING.md).

## Result and error semantics

Every scan returns `ScanResult { Report, Findings }` or an error:

| Result | Meaning |
|---|---|
| `result != nil, err == nil, Findings == false` | Scan completed; normalized clean report available. |
| `result != nil, err == nil, Findings == true` | Scan completed and found issues. **Not** an infrastructure error — export `Report` and gate explicitly. |
| `result == nil, err != nil` | Invalid input, unavailable pinned tool/DB, timeout, scanner crash, or malformed/missing report. Never silently treated as clean. |

Reports are normalized to allow-listed fields only. Secret values, source
excerpts, author metadata, fingerprints, and all unknown scanner fields are
dropped (scanners additionally run with redaction/metrics disabled as defense
in depth). Raw reports and captured logs are deleted from the scan container
before the result is returned; a scan whose raw artifacts cannot be destroyed
fails closed.

## `Gitleaks`

```bash
dagger api call -m /path/to/dagger-library-go/security \
  --src /path/to/source gitleaks --timeout 600 \
  report --output=/tmp/gitleaks.json
```

| Arg | Default | Description |
|-----|---------|-------------|
| `history` | `false` | Scan local Git history (`gitleaks git`) instead of the working tree (`gitleaks dir`). Requires the source to contain `.git`; nothing is fetched or cloned. |
| `config` | bundled rules | Optional reviewed Gitleaks config file, mounted read-only at a fixed path. |
| `timeout` | `600` | Overall deadline in seconds, valid range 1..3600 (native `--timeout`). |

- Exit 0 = clean, exit 10 = findings (dedicated `--exit-code`), anything else
  is operational. Findings are always confirmed by parsing the report.
- Runs as a non-root user (uid 65532) with `--redact=100`; the normalized
  report keeps only `rule_id`, `file`, line/column locations, and optional
  `commit`.
- Source files must be world-readable for the non-root scan user.

## `CheckGitleaks` — Dagger check

`CheckGitleaks` is a zero-input `// +check` wrapper around `Gitleaks`. It scans
only the working tree with bundled rules and a 600-second deadline. Operational
errors are returned unchanged; a completed scan with findings returns a generic
check error without report content.

```bash
dagger check -l
dagger check
```

The check is eligible because `New` accepts `+defaultPath="."`. Use `Gitleaks`
directly when a normalized report or a local-history scan is required.

## `Semgrep`

```bash
dagger api call -m /path/to/dagger-library-go/security \
  --src /path/to/source semgrep \
  --config /path/to/reviewed-rules.yaml --timeout 600 \
  report --output=/tmp/semgrep.json
```

| Arg | Default | Description |
|-----|---------|-------------|
| `config` | (required) | Reviewed Semgrep YAML rules file. **No registry default** (`auto`, `p/default`) is ever used; treat rules content as code and review it. |
| `timeout` | `600` | Overall deadline in seconds, valid range 1..3600. Enforced by a coreutils `timeout` wrapper; semgrep's own `--timeout` is per file and is aligned to the same budget. |

- Metrics are disabled (`--metrics=off` and `SEMGREP_SEND_METRICS=off`); no API
  token is used. Runs as the image's non-root user with a writable `HOME=/tmp`.
- Semgrep exits zero on findings in this mode, so findings are determined by
  parsing the report; a non-empty `errors` array is an operational failure.
- The normalized report keeps only `check_id`, `path`, and start/end
  line/column; `extra` (messages, source lines, metavars, metadata) is dropped.

## Reviewed pins

All references are exact and immutable; no `@latest`, floating tags, or
runtime latest-release resolution is used anywhere in this module.

| Item | Pin | Evidence (2026-12-24) |
|---|---|---|
| Gitleaks image | `zricethezav/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f` | Docker Hub API: v8.30.1 latest stable tag; `docker buildx imagetools inspect` resolved the index digest; `version` on the pinned image printed `v8.30.1`. Flags verified against the pinned image's `dir --help`/`git --help`. |
| Semgrep image | `semgrep/semgrep:1.190.0-nonroot@sha256:450e7629f8bf35e13a25f1a0824c8cfebdebd08e7325823d8ac2cc8be189de45` | Docker Hub API: 1.190.0 latest stable tag; `imagetools inspect` resolved the index digest; `--version` printed `1.190.0`; default user uid 1000 `semgrep`. |

## Limitations

- Engine-backed integration tests could not be run in the authoring
  environment (engine connection unavailable); scanner CLI behavior, report
  schemas, exit codes, redaction, and non-root/read-only execution were
  verified directly against the digest-pinned images with synthetic fixtures
  instead. Pure helper unit tests run without an engine:
  `go test ./internal/scan/...`.
- Network access is required for the initial image pull; a download failure
  is an operational error, never a clean scan.
