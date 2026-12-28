# Golang module

Dagger module for Go project lifecycle: build, test, lint, format, vulnerability scanning, and CI pipeline generation.

## Quick start

```bash
dagger call -m github.com/disaster37/dagger-library-go/golang@2.0.18 --src . ci export --path .
```

## Functions

### `New` — Initialize

| Arg | Required | Default | Description |
|-----|----------|---------|-------------|
| `base` | no | auto (from go.mod) | Custom Go container |
| `version` | no | auto | Go version when no go.mod |
| `src` | no | caller's current directory | Source directory (`+defaultPath="."`), required only when it differs from the workspace |

### `Ci` — Full CI pipeline

Runs lint, test, and build as a single CI entrypoint.

| Arg | Default | Description |
|-----|---------|-------------|
| `main` | — | Path to main.go |
| `out` | — | Binary output name |
| `os` | — | Target OS |
| `arch` | — | Target arch |
| `ldflags` | `["-s", "-w"]` | Linker flags |

### `Gosec` — SAST scan (opt-in)

Scans the Go source with the exact pinned gosec release
(`github.com/securego/gosec/v2/cmd/gosec@v2.30.0`, installed with
`GOTOOLCHAIN=local`; requires a Go toolchain >= 1.26). The source is
re-mounted read-only and `GOFLAGS=-mod=readonly` makes the loader fail rather
than update `go.mod`/`go.sum`.

| Arg | Default | Description |
|-----|---------|-------------|
| `timeout` | `600` | Overall deadline in seconds, valid range 1..3600 (coreutils `timeout` wrapper). |

Returns `ScanResult { Report, Findings }`: `Findings == true` means issues
were found (not an error — gate explicitly); a non-nil error means the scan
did not complete (install failure, timeout, loader errors, malformed report).
The normalized report keeps only `rule_id`, `file`, `line`, `column`,
`severity`, `confidence`; source excerpts and suppressed issues are dropped.

```bash
dagger api call -m /path/to/dagger-library-go/golang \
  --src /path/to/source gosec --timeout 600 \
  report --output=/tmp/gosec.json
```

Pin evidence (2026-12-24): `go mod download -json github.com/securego/gosec/v2@v2.30.0`
→ Sum `h1:67aF6LHa7SAL6QEc4es857GrXTT50gUqmrl0XPhtDx0=`,
GoModSum `h1:qQn/kd9spDGy4yCVezLnzPkUuHPhm6jiIcBANad01Sw=`, origin commit
`5eb1d104ef85ff2c905c877eb600e8c1dee33a22` (tag v2.30.0).

### `CheckGosec` — Dagger check

`CheckGosec` is a zero-input `// +check` wrapper around `Gosec`. It uses the
same 600-second deadline, returns operational errors unchanged, and returns a
generic error when a completed scan reports findings. Check errors never
include report content.

```bash
dagger check -l
dagger check
```

The check is eligible because `New` now accepts `src` with
`+defaultPath="."`. Existing callers that pass `src` explicitly are unchanged.
Use `Gosec` directly when a normalized report is required.

### `GenerateCi` — Generate CI pipeline files

Generates a CI pipeline file for GitHub Actions, Jenkins, or GitLab CI.

| Arg | Default | Description |
|-----|---------|-------------|
| `ci` | (required) | `github`, `jenkins`, or `gitlab` |
| `branches` | `["main"]` | Branches that trigger the pipeline |
| `daggerVersion` | current | Dagger CLI version |
| `defaultBranch` | `main` | Branch used for tag commits |
| `moduleRef` | auto (current version) | Configurable module reference |
| `registryUsernameKey` | — | GitHub secret name for username |
| `registryPasswordKey` | — | GitHub secret name for password |
| `registryCredential` | — | Jenkins credential ID for registry |
| `gitTokenCredential` | — | Jenkins credential ID for git token |
| `registryUsernameVar` | — | GitLab CI/CD variable name for registry username |
| `registryPasswordVar` | — | GitLab CI/CD variable name for registry password |
| `gitTokenVar` | — | GitLab CI/CD variable name for git token |

```bash
# Generate GitHub Actions workflow
dagger call -m dagger/golang --src . generate-ci --ci github export --path .

# Generate Jenkins pipeline
dagger call -m dagger/golang --src . generate-ci --ci jenkins --registry-credential my-creds --git-token-credential my-token export --path .

# Generate GitLab CI pipeline
dagger call -m dagger/golang --src . generate-ci --ci gitlab --registry-username-var REGISTRY_USER --registry-password-var REGISTRY_PASS --git-token-var GIT_TOKEN export --path .
```
