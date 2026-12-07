# distribution-and-ops Specification

## Purpose

Defines how the application is installed, uninstalled, stored on disk, and released: XDG-compliant data, config, and state locations; the install and uninstall scripts and their privilege behavior; and the automated cross-platform release build.

## Requirements

### Requirement: XDG Base Directory layout
The application MUST store its database, configuration, and runtime state per the XDG Base Directory specification: the database as docs-library-mcp/docs.db beneath the XDG data directory, its configuration as docs-library-mcp/config.yaml beneath the XDG config directory, and its runtime state beneath the XDG state directory. XDG_DATA_HOME, XDG_CONFIG_HOME, and XDG_STATE_HOME MUST be honored when set.

#### Scenario: Default database location
- **WHEN** the application first runs with no XDG overrides
- **THEN** the database file is created at ~/.local/share/docs-library-mcp/docs.db

#### Scenario: Default config location
- **WHEN** the application starts with no XDG overrides
- **THEN** its configuration is read from ~/.config/docs-library-mcp/config.yaml

#### Scenario: XDG_DATA_HOME overrides the data location
- **WHEN** XDG_DATA_HOME is set in the environment
- **THEN** the database is stored in the docs-library-mcp subdirectory of that value instead of ~/.local/share

#### Scenario: Required directories auto-created
- **WHEN** the application first runs and its required directories do not exist
- **THEN** they are created automatically with mode 0750

### Requirement: Installation script
An install script MUST be runnable in a single remote shell invocation (a piped curl or wget command), MUST detect the machine architecture, MUST download the latest release artifact for that architecture from GitHub Releases, and MUST verify the artifact's SHA256 checksum before installing anything.

#### Scenario: Detect amd64 architecture
- **WHEN** the script runs on a linux/amd64 machine
- **THEN** it downloads and installs the linux-amd64 release artifact

#### Scenario: Detect arm64 architecture
- **WHEN** the script runs on a linux/arm64 machine
- **THEN** it downloads and installs the linux-arm64 release artifact

#### Scenario: Download the latest release
- **WHEN** the script runs without a version override
- **THEN** it resolves and downloads the latest published release from GitHub Releases

#### Scenario: Checksum mismatch aborts installation
- **WHEN** the computed SHA256 checksum of the downloaded artifact does not match the published checksum
- **THEN** the script aborts with a clear error and leaves the system unchanged

#### Scenario: Unsupported architecture fails clearly
- **WHEN** the script runs on an architecture it does not support
- **THEN** it exits with a clear error message and installs nothing

### Requirement: User-level installation default
Without root privileges, the install script MUST perform a user-level installation: the binary in ~/.local/bin, the service unit in the user's systemd directory, and the service enabled and started through the user's own systemd instance.

#### Scenario: Install without sudo
- **WHEN** the script runs on a machine where it has no root privileges
- **THEN** the binary is placed at ~/.local/bin/docs-library-mcp and the user service is enabled and running, without requiring sudo at any point

#### Scenario: User service unit installed
- **WHEN** a user-level installation completes
- **THEN** the service unit file exists at ~/.config/systemd/user/docs-library-mcp.service and the user systemd daemon picks it up

### Requirement: System-level installation flag
When invoked with the system-level flag, the install script MUST install the binary to /usr/local/bin/docs-library-mcp, place the service unit under /etc/systemd/system, reload the systemd manager, and enable and start the system service.

#### Scenario: System install placement
- **WHEN** the script is invoked with the system-level flag and root privileges
- **THEN** the binary resides at /usr/local/bin/docs-library-mcp and the unit file at /etc/systemd/system/docs-library-mcp.service

#### Scenario: System service active
- **WHEN** a system-level installation completes
- **THEN** the system service is enabled and active

### Requirement: Post-installation guidance
After a successful installation the script MUST print the current service status, the web UI address (http://127.0.0.1:8765 by default), and a ready-to-paste MCP client configuration JSON snippet.

#### Scenario: Successful install output
- **WHEN** the installation script completes successfully
- **THEN** its output includes the service status, the web UI URL, and the MCP client configuration JSON snippet

### Requirement: Uninstallation script
An uninstall script MUST stop and disable the installed service (user and/or system as present), remove the systemd unit file and the binary, and preserve the database and configuration by default. It MUST also remove stored data and configuration when invoked with the purge flag.

#### Scenario: Service and program files removed
- **WHEN** the uninstall script runs
- **THEN** the service is stopped and disabled, and the unit file and binary are removed

#### Scenario: Database preserved by default
- **WHEN** the uninstall script runs without the purge flag
- **THEN** the database and configuration files remain on disk

#### Scenario: Purge removes all data
- **WHEN** the uninstall script runs with the purge flag
- **THEN** the database, configuration, and runtime state are removed along with the program files

#### Scenario: Interactive purge prompt
- **WHEN** the uninstall script runs in an interactive terminal (TTY) without the purge flag
- **THEN** it asks whether stored data should also be purged, and keeps the data when the user declines

### Requirement: Automated release workflow
The repository MUST provide an automated release workflow triggered by pushing a version tag starting with "v" and by manual dispatch. It MUST build the web frontend, embed the built assets into the server binary, produce static self-contained binaries for linux-amd64 and linux-arm64, and publish a GitHub Release containing the binaries and a SHA256 checksums.txt file.

#### Scenario: Tag push produces a release
- **WHEN** a tag matching v* is pushed
- **THEN** the workflow builds and publishes a release with linux-amd64 and linux-arm64 binaries

#### Scenario: Manual dispatch
- **WHEN** the workflow is started manually via workflow_dispatch
- **THEN** it performs the same build and release steps

#### Scenario: Checksums file
- **WHEN** a release is published
- **THEN** checksums.txt lists the SHA256 checksum of each published artifact

#### Scenario: Frontend embedded in binary
- **WHEN** a released binary is run
- **THEN** the web UI is served without any separate frontend download

### Requirement: Continuous integration testing pipeline
The repository MUST provide a CI workflow that runs on every push and pull request. It MUST run Go vetting, static building with CGO disabled, all Go tests with the race detector enabled, frontend linting and building, and frontend component tests. It MUST enforce per-package coverage thresholds and block merges on any test failure.

#### Scenario: Push triggers CI
- **WHEN** code is pushed to any branch
- **THEN** the CI workflow runs all test steps

#### Scenario: Pull request blocked on test failure
- **WHEN** a pull request has failing tests
- **THEN** the CI check fails and the pull request cannot merge

#### Scenario: Pull request passes with all tests green
- **WHEN** all tests pass and every package meets its coverage threshold
- **THEN** the CI check passes

#### Scenario: Coverage threshold enforcement
- **WHEN** a package's coverage drops below its threshold
- **THEN** the CI check fails with a message identifying the package and its coverage

#### Scenario: Race detector catches data races
- **WHEN** a data race exists in concurrent code
- **THEN** go test -race fails the CI check

#### Scenario: Frontend tests run in CI
- **WHEN** the CI workflow runs
- **THEN** frontend lint, build, and Vitest component tests all execute

#### Scenario: Release workflow runs tests before publishing
- **WHEN** a version tag is pushed
- **THEN** the release workflow runs the full test suite before cross-compilation and release publication, and aborts on any test failure

### Requirement: Self-update via upgrade command
The CLI MUST provide an upgrade command that checks for a newer release on GitHub, downloads the matching binary for the current architecture, verifies its SHA256 checksum, atomically replaces the running binary, and optionally restarts the local systemd service. The command MUST refuse to overwrite the current binary if the checksum does not match or the download is interrupted.

#### Scenario: No newer release available
- **WHEN** upgrade is run and the current version equals or exceeds the latest GitHub release
- **THEN** the command reports that the binary is already up to date and exits zero without downloading anything

#### Scenario: Newer release downloaded and installed
- **WHEN** upgrade is run and a newer release exists
- **THEN** the matching architecture binary and checksums.txt are downloaded, the SHA256 is verified, the current binary is atomically replaced, and the new version is reported

#### Scenario: Check-only mode
- **WHEN** upgrade --check is run
- **THEN** the command reports whether a newer release is available, comparing the current build version against the latest GitHub release, without downloading or modifying anything

#### Scenario: Checksum mismatch aborts the upgrade
- **WHEN** the downloaded binary's SHA256 does not match the value in checksums.txt
- **THEN** the upgrade is aborted, the current binary is left unchanged, and an error is reported

#### Scenario: Service restart after upgrade
- **WHEN** upgrade --restart is run and a systemd service is active for the application
- **THEN** the service is restarted after the binary is replaced, and the restart is reported

#### Scenario: Restart skipped when no service is running
- **WHEN** upgrade --restart is run and no systemd service is active for the application
- **THEN** the binary is replaced and the command notes that no service was found to restart
