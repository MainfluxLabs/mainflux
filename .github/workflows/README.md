# CI/CD Workflows

This directory contains GitHub Actions workflows for automated building, testing, and releasing of MainfluxLabs Docker images.

## Security Workflow

The `security.yml` workflow scans the code for known vulnerabilities in its dependencies and in the Go standard library using [govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck).

### Trigger

The workflow runs on every pull request to `master` and on every push to `master`. The pull request run blocks a vulnerable dependency before it is merged. The push run publishes the security status of `master`.

### Jobs

#### govulncheck

Runs on `ubuntu-latest` with the same Go version as the release images, so that the scanned standard library matches the one that builds the shipped binaries. It reports only the vulnerabilities that are reachable from the code and fails when any is found.

### Dependency updates

The `dependabot.yml` configuration opens weekly pull requests that update the Go modules, the GitHub Actions, and the Docker base images, and the security workflow then scans each of those pull requests.

## Release Workflow

The `release.yml` workflow automates the process of building and pushing Docker images to Docker Hub when a new version tag is pushed.

### Trigger

The workflow is triggered when a tag matching the pattern `v*` is pushed:

```bash
git tag v<version>
git push origin v<version>
```

### Jobs

#### 1. Lint and Test

Runs on `ubuntu-latest` with the latest Go 1.27 patch release:

- Code formatting check (`go fmt`)
- Static analysis (`go vet`)
- Unit tests (`go test`)

#### 2. Build and Push

Runs after successful lint and test:

- Logs into Docker Hub
- Builds Docker images for all services
- Pushes images with both version tag and `latest` tag

### Setup

Before using this workflow, configure the following repository secrets:

1. Go to **Settings** → **Secrets and variables** → **Actions**
2. Add the following secrets:

| Secret | Description |
|--------|-------------|
| `DOCKERHUB_USERNAME` | Your Docker Hub username |
| `DOCKERHUB_TOKEN` | Docker Hub access token with **Read & Write** permissions |

### Creating a Release

```bash
# Create a version tag
git tag v<version>

# Push the tag to trigger the workflow
git push origin v<version>
```

### Adding New Architectures

To build for additional architectures, modify the `Makefile` to include the desired platforms in the build configuration.
