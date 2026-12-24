# Image module

Dagger module for Docker image lifecycle: lint, build, push, and CI pipeline generation.

## Local test

For local testing:

```bash
dagger call -m dagger/image lint --source . --dockerfile fixtures/Dockerfile
dagger call -m dagger/image build --source . --dockerfile fixtures/Dockerfile push --repository-name disaster37/test --registry-url ttl.sh --version 1m
```

## Functions

### `Ci` — Full CI pipeline

Runs lint and build as a single CI entrypoint.

| Arg | Default | Description |
|-----|---------|-------------|
| `source` | (required) | Source directory |
| `dockerfile` | `Dockerfile` | Dockerfile path |

### `Scan` — Vulnerability scan of the built image (opt-in)

Scans the **actual built container** (exported as a Docker-compatible tarball
via `AsTarball`, scanned with `trivy image --input`) with the exact
digest-pinned trivy release and the digest-pinned trivy-db snapshot.
Vulnerability mode only (`--scanners=vuln`); no registry push or mutable tag
is involved. The scan runs as the pinned image's default user with no
privileged capabilities and no Docker socket; the tarball is mounted at a
fixed path. This makes the previously documented `Scan` capability real.

| Arg | Default | Description |
|-----|---------|-------------|
| `severity` | `HIGH,CRITICAL` | Comma-separated allow-list: `LOW`, `MEDIUM`, `HIGH`, `CRITICAL`. |
| `timeout` | `600` | Overall deadline in seconds, valid range 1..3600 (trivy native `--timeout`). |
| `db-repository` | pinned snapshot below | Optional trivy-db override; must be digest-pinned (`repo@sha256:...`), floating tags are rejected. Use a reviewed digest to adopt a newer vulnerability DB without a code change. The DB cache volume is keyed by the effective digest. |

Returns `ScanResult { Report, Findings }`: `Findings == true` means
vulnerabilities were found (not an error — gate explicitly); a non-nil error
means the scan did not complete (invalid severity, DB download failure,
timeout, malformed report). The normalized report keeps only target plus
vulnerability ID/package/installed/fixed version/severity/title, re-filtered
to the requested severities.

```bash
dagger api call -m /path/to/dagger-library-go/image \
  build --source /path/to/source --dockerfile Dockerfile \
  scan --severity HIGH,CRITICAL --timeout 600 \
  report --output=/tmp/trivy.json
```

Reviewed pins (2026-12-24): trivy image
`aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36`
(latest stable tag per Docker Hub API; digest via `imagetools inspect`);
trivy-db snapshot
`ghcr.io/aquasecurity/trivy-db:2@sha256:76557f9b5a777611e527f3334203d4fd0957989ea83d0961db1b796cf62acecf`
(GHCR manifest digest; the DB repo only publishes floating tags, so the
digest is the only immutable ref). **The default DB snapshot is frozen at the
2026-12-24 state** — newer CVEs are not detected until a newer digest is
adopted via the `db-repository` argument (reviewed, digest-pinned) or a
reviewed pin bump. The DB cache volume is keyed by the effective digest. The pinned-DB
workflow was verified by scanning an alpine:3.16.0 archive (13 HIGH/CRITICAL
findings, exit 10 with `--exit-code 10`); a DB download failure exits
non-zero and is operational, never clean.

### `GenerateCi` — Generate CI pipeline files

Generates a CI pipeline file for GitHub Actions, Jenkins, or GitLab CI.

| Arg | Default | Description |
|-----|---------|-------------|
| `ci` | (required) | `github`, `jenkins`, or `gitlab` |
| `branches` | `["main"]` | Branches that trigger the pipeline |
| `daggerVersion` | current | Dagger CLI version |
| `registry` | auto | OCI registry URL (GitHub default: `ghcr.io`) |
| `repository` | auto | Repository path (GitHub default: `${{ github.repository }}`) |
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
dagger call -m dagger/image generate-ci --ci github --registry ghcr.io --repository myorg/myimage export --path .

# Generate Jenkins pipeline
dagger call -m dagger/image generate-ci --ci jenkins --registry ghcr.io --repository myorg/myimage --registry-credential my-creds --git-token-credential my-token export --path .

# Generate GitLab CI pipeline
dagger call -m dagger/image generate-ci --ci gitlab --registry ghcr.io --repository myorg/myimage --registry-username-var REGISTRY_USER --registry-password-var REGISTRY_PASS --git-token-var GIT_TOKEN export --path .
```
