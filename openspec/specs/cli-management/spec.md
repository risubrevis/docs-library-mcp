# cli-management Specification

## Purpose

Provides a command-line interface for humans and AI agents to run the server, import and export documentation libraries, and manage library and section state through discoverable, machine-readable commands.

## Requirements

### Requirement: Exhaustive help at every command level
The CLI MUST print exhaustive help when --help is passed at the root and at every command and nested subcommand level. Help MUST list the usage line, available subcommands, command purpose, and every accepted flag so that users and agents can discover the full interface without external documentation.

#### Scenario: Root help lists all commands
- **WHEN** --help is passed to the root command
- **THEN** all available commands and global flags are listed with descriptions

#### Scenario: Help on a nested subcommand
- **WHEN** --help is passed to a nested subcommand such as lib, lib delete, or section move
- **THEN** its usage line, purpose, and every accepted flag are printed

### Requirement: serve runs the combined HTTP server on a configurable address
The serve command MUST start the HTTP server hosting the SPA, the HTTP API, and the MCP endpoint together. The listen address MUST default to 127.0.0.1:8765 and MUST be overridable with --addr; the database path MUST default to the XDG location and MUST be overridable with --db.

#### Scenario: Default address and database
- **WHEN** serve is run without --addr or --db
- **THEN** the server listens on 127.0.0.1:8765 and serves the SPA, API, and MCP from the default XDG database

#### Scenario: Custom listening address
- **WHEN** serve is run with --addr set to a custom host:port
- **THEN** the server listens on that address and serves the same SPA, API, and MCP endpoints

### Requirement: stdio command serves MCP over stdin/stdout
The stdio command MUST run the MCP server over stdin and stdout against the configured database, exposing the same tools and behavior as the HTTP server.

#### Scenario: MCP over stdio
- **WHEN** the stdio command is run with a database path
- **THEN** MCP requests are served from stdin/stdout with the same tools as the HTTP server

### Requirement: verify validates library markdown without writing
The verify command MUST validate a Markdown library file against the library format and report every error and warning it finds without writing anything. With --strict, warnings MUST be treated as errors and MUST cause failure; with --json, the validation report MUST be emitted as valid JSON.

#### Scenario: File with errors is rejected
- **WHEN** verify is run on a file containing structural violations
- **THEN** all violations are reported and the command exits non-zero without writing anything

#### Scenario: Strict mode escalates warnings
- **WHEN** verify --strict is run on a file whose only issues are warnings
- **THEN** each warning is treated as an error and the command exits non-zero

### Requirement: import validates markdown before writing anything
The import command MUST validate the provided Markdown file before performing any write. If the file is invalid, the command MUST report the validation errors and exit non-zero without creating or modifying any library or section.

#### Scenario: Invalid file aborts with no side effects
- **WHEN** import is run with a file that fails validation
- **THEN** the validation errors are reported, the exit code is non-zero, and nothing is written to the database

#### Scenario: Valid file creates the library
- **WHEN** import is run with a valid file
- **THEN** the library and its sections are created in the database

### Requirement: import honors metadata, state, and conflict options
The import command MUST accept --id, --name, --version, and --description to override metadata, MUST import the library in an inactive state when --inactive is given, and MUST resolve an existing library id according to the --replace or --upsert strategy chosen.

#### Scenario: Explicit metadata is stored
- **WHEN** import is run with --id, --name, --version, and --description
- **THEN** the resulting library uses those values instead of values derived from the file

#### Scenario: Inactive import
- **WHEN** import is run with --inactive
- **THEN** the resulting library is stored in an inactive state

### Requirement: export writes a library as markdown
The export command MUST serialize the requested library, including its sections, into the library Markdown format, writing to stdout by default and to the file given with -o. An unknown library id MUST cause a clear error and a non-zero exit.

#### Scenario: Export to a file
- **WHEN** export is run with a library id and -o file.md
- **THEN** the complete library is written to file.md in the library Markdown format

#### Scenario: Non-existent library id
- **WHEN** export is run with a library id that does not exist
- **THEN** an error is printed and the command exits non-zero

### Requirement: lib list shows active libraries by default
The lib list command MUST list libraries with their identifiers and metadata. By default it MUST show only active libraries; --all MUST additionally include inactive ones. With --json the listing MUST be emitted as valid JSON.

#### Scenario: Default listing hides inactive libraries
- **WHEN** lib list is run on a database containing active and inactive libraries
- **THEN** only the active libraries are shown

#### Scenario: --all includes inactive libraries
- **WHEN** lib list --all is run
- **THEN** both active and inactive libraries are shown, distinguishable by their state

### Requirement: lib show displays library details with optional tree
The lib show command MUST display the full details of the requested library and MUST additionally render the complete section hierarchy when --tree is given. An unknown library id MUST produce an error and a non-zero exit.

#### Scenario: Details are shown
- **WHEN** lib show is run with an existing library id
- **THEN** its metadata and state are displayed

#### Scenario: --tree renders the section hierarchy
- **WHEN** lib show --tree is run with an existing library id
- **THEN** the full section hierarchy of the library is displayed as a tree

### Requirement: lib update changes metadata and ordering
The lib update command MUST apply the provided --name, --version, and --description changes to the library and MUST reposition the library in the overall listing when --order N is given.

#### Scenario: Metadata changes are persisted
- **WHEN** lib update is run with --name, --version, or --description
- **THEN** the modified values are stored and shown by subsequent lib show and lib list

#### Scenario: Ordering is applied
- **WHEN** lib update is run with --order N
- **THEN** the library is repositioned to the requested position

### Requirement: lib enable and lib disable toggle library state
The lib enable and lib disable commands MUST switch the given library between active and inactive states, and the change MUST persist so that subsequent commands observe the new state.

#### Scenario: Disabling hides a library from default flows
- **WHEN** lib disable is run on an active library
- **THEN** the library is stored as inactive and no longer appears in the default lib list

#### Scenario: Enabling restores a library
- **WHEN** lib enable is run on a disabled library
- **THEN** the library is stored as active and appears again in the default lib list

### Requirement: lib delete requires confirmation unless --force
The lib delete command MUST remove the requested library and its sections and MUST require an explicit confirmation, which --force skips. When confirmation is requested but cannot be obtained because the execution context is non-interactive (non-TTY), the command MUST fail with a non-zero exit and leave the library untouched.

#### Scenario: --force deletes without prompting
- **WHEN** lib delete --force is run with an existing library id
- **THEN** the library and its sections are deleted immediately with no confirmation prompt

#### Scenario: Non-TTY without --force fails safely
- **WHEN** lib delete is run without --force in a non-interactive context
- **THEN** the command fails with a non-zero exit and the library is not deleted

### Requirement: section list enumerates a library's sections
The section list command MUST list the sections of the requested library, including each section's identifier and title, reflecting its hierarchy and current state. An unknown library id MUST produce an error and a non-zero exit.

#### Scenario: Sections are enumerated
- **WHEN** section list is run with an existing library id
- **THEN** all of that library's sections are listed with identifiers and titles

### Requirement: section enable and section disable toggle sections
The section enable and section disable commands MUST switch an individual section between active and inactive states within its library, and the change MUST persist so subsequent commands observe the new state.

#### Scenario: Disabling a section
- **WHEN** section disable is run on an active section id
- **THEN** the section is stored as inactive within its library

#### Scenario: Enabling a section
- **WHEN** section enable is run on a disabled section id
- **THEN** the section is stored as active within its library

### Requirement: section move repositions sections
The section move command MUST reposition a section: --up or --down MUST move it by one position among its siblings, and --parent sid MUST move it to become a child of the given section.

#### Scenario: Reordering among siblings
- **WHEN** section move --up or section move --down is run on a section
- **THEN** the section changes position within its sibling list

#### Scenario: Reparenting
- **WHEN** section move --parent sid is run on a section
- **THEN** the section becomes a child of the given section

### Requirement: section delete removes a section
The section delete command MUST remove the requested section from its library, prompting for confirmation by default and deleting it immediately without prompting when --force is given.

#### Scenario: Deletion with --force
- **WHEN** section delete --force is run on an existing section id
- **THEN** the section is deleted immediately with no confirmation prompt

### Requirement: --json produces machine-readable output
Every data-returning command that supports --json MUST, when the flag is given, print its result as valid machine-readable JSON on stdout instead of the human-oriented rendering.

#### Scenario: JSON output is valid
- **WHEN** any command supporting --json is run with the flag
- **THEN** its output on stdout is valid JSON representing the same data

### Requirement: Commands report outcomes through exit codes
Every CLI command MUST exit with code 0 on success and a non-zero code on failure, printing a clear error message when a command fails, for example when a referenced library id does not exist.

#### Scenario: Successful command
- **WHEN** a command completes its requested operation
- **THEN** the process exits with code 0

#### Scenario: Failed command
- **WHEN** a command targets a non-existent library id
- **THEN** an error message is printed and the process exits non-zero

### Requirement: --db selects the database path
Every command that accesses the database MUST accept --db and MUST read and write the database at the given path, in place of the default XDG location when the flag is absent.

#### Scenario: Explicit database path
- **WHEN** a command is run with --db pointing to a database path
- **THEN** all reads and writes are performed against that path

#### Scenario: Default XDG database
- **WHEN** a command that accesses the database is run without --db
- **THEN** the operating system's XDG data location is used

### Requirement: version reports build and path information
The version command MUST print the build version, the commit the binary was built from, and the XDG paths used for the default database and configuration.

#### Scenario: Build information is shown
- **WHEN** the version command is run
- **THEN** the build version, commit, and default XDG paths are printed

### Requirement: upgrade command updates the binary in place
The upgrade command MUST check for a newer release on GitHub, download the matching architecture binary, verify its SHA256, atomically replace the running binary, and restart the local systemd service afterwards by default — probing both the user-level and system-level docs-library-mcp unit. It MUST accept --check to perform a check-only run and --no-restart to skip the service restart after a successful upgrade.

#### Scenario: Already up to date
- **WHEN** upgrade is run and the current version is not older than the latest release
- **THEN** the command reports "already up to date" and exits zero without downloading

#### Scenario: Upgrade installs newer version
- **WHEN** upgrade is run and a newer release is available
- **THEN** the binary is downloaded, checksum-verified, atomically replaced, and the new version is printed

#### Scenario: Check-only flag
- **WHEN** upgrade --check is run
- **THEN** the command prints whether an update is available without downloading or modifying the binary

#### Scenario: Upgrade restarts the active service by default
- **WHEN** upgrade is run, the upgrade succeeds, and a systemd service is active
- **THEN** the service is restarted and the restart status is reported

#### Scenario: Upgrade with no active service
- **WHEN** the upgrade succeeds and no systemd service is active
- **THEN** the binary is replaced and the command notes that no service was found to restart

#### Scenario: --no-restart skips the service restart
- **WHEN** upgrade --no-restart is run, the upgrade succeeds, and a systemd service is active
- **THEN** the binary is replaced, the service is left untouched, and no restart state is reported

#### Scenario: Checksum failure aborts safely
- **WHEN** the downloaded checksum does not match the binary
- **THEN** the current binary is left unchanged and the command exits non-zero with a clear error
