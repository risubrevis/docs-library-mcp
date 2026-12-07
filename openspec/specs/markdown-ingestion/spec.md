# markdown-ingestion Specification

## Purpose

Defines the single-file Markdown documentation format with YAML frontmatter and the verify, import, and export behavior around it — heading-based section trees, code-fence-safe chunking, and round-trip fidelity — so an entire documentation library can be authored, validated, and exchanged as one portable file.

## Requirements

### Requirement: Frontmatter metadata with required name
The import format SHALL begin with YAML frontmatter carrying the library metadata: name (required), version (optional), description (optional), tags (optional array), active (optional, defaulting to true), and id (optional). When id is absent the system MUST generate it from the name and version using the standard identifier convention. A document without a name MUST be rejected.

#### Scenario: Missing required name fails validation
- **WHEN** a Markdown file is verified or imported whose frontmatter has no name field
- **THEN** validation reports an error and the document is refused

#### Scenario: Active defaults to true
- **WHEN** a file is imported whose frontmatter omits the active field
- **THEN** the imported library and its sections are active

#### Scenario: Identifier generated when absent
- **WHEN** a file is imported whose frontmatter omits the id field
- **THEN** the library identifier is generated from the name and version, matching the identifier convention for created libraries

### Requirement: Heading-based section tree
The document body MUST be structured by Markdown headings from level 1 through level 6. Each heading MUST become a section in the library's tree, nested under the nearest preceding shallower heading, and each resulting section SHALL carry a breadcrumb built from its ancestor headings plus a heading level matching its nesting depth.

#### Scenario: Nested headings produce a nested tree with breadcrumbs
- **WHEN** a document contains "Reactivity" (level 1), "Watchers" (level 2), and "watchEffect" (level 3) in sequence
- **THEN** the import produces "watchEffect" as a child of "Watchers", which is a child of "Reactivity", with breadcrumb "Reactivity > Watchers > watchEffect"

#### Scenario: Consecutive same-level headings become siblings
- **WHEN** two level-2 headings follow one another under the same level-1 heading
- **THEN** both become sibling sections of the same parent

### Requirement: Headings inside fenced code blocks are content
Headings that appear inside fenced code blocks (opened with ``` or ~~~) MUST be treated as plain text and MUST NOT act as structural headings that split or create sections.

#### Scenario: Hash inside a code fence does not create a heading
- **WHEN** a line beginning with "#" occurs inside a fenced code block
- **THEN** it remains part of the enclosing section's content and no additional section is created for it

### Requirement: Fenced code block integrity
Fenced code blocks MUST remain whole: the ingestion SHALL NOT split a fenced code block across two or more sections, and a code fence opened in a section's content SHALL be closed within that same section's content.

#### Scenario: Long content with a code block keeps the block whole
- **WHEN** a heading's content contains a fenced code block long enough to be a candidate for splitting
- **THEN** the entire code block stays within a single section's content

### Requirement: Introduction section from leading prose
Text appearing before the first heading MUST be captured as an introduction section (for example titled "Overview") at the top of the tree rather than discarded.

#### Scenario: Leading prose becomes the introduction section
- **WHEN** an imported file starts with several paragraphs before its first heading
- **THEN** those paragraphs are stored as one introduction section at the tree root with that prose as its content

#### Scenario: No leading prose creates no introduction
- **WHEN** the document body starts directly with the first heading
- **THEN** no empty introduction section is added

### Requirement: Verify command validates without writing
The verify command MUST validate a document without modifying stored data. It SHALL report frontmatter validation problems, detect unclosed fenced code blocks as errors, and detect empty sections (headings with no content) as warnings. Verify MUST exit with a non-zero status when the document contains errors.

#### Scenario: Unclosed code fence is a validation error
- **WHEN** a file contains a fenced code block that is never closed
- **THEN** verify reports an error for that block and exits with a non-zero status

#### Scenario: Empty section is a warning
- **WHEN** a heading has no content beneath it before the next heading
- **THEN** verify reports the section as empty with a warning and, unless strict mode is enabled, still exits with a zero status

#### Scenario: Verify never modifies stored data
- **WHEN** verify is run against any file
- **THEN** stored libraries and sections are unchanged after the run

### Requirement: Verify dry-run statistics
Verify SHALL report statistics describing what an import would produce: the total section count, the heading tree, average and maximum chunk sizes, and the maximum nesting depth, without writing to storage.

#### Scenario: Statistics describe the would-be import
- **WHEN** verify runs on a document that would produce multiple sections of varying length
- **THEN** the report states the section count, shows the heading tree, and gives average and maximum chunk sizes together with the maximum nesting depth

### Requirement: Strict mode treats warnings as errors
Verify MUST support a strict mode in which warnings are elevated to errors and cause a non-zero exit status.

#### Scenario: Strict mode fails on warnings only
- **WHEN** verify runs in strict mode on a document whose only problems are warnings, such as empty sections
- **THEN** verify exits with a non-zero status

#### Scenario: Non-strict mode passes on warnings only
- **WHEN** verify runs without strict mode on the same document
- **THEN** verify exits with a zero status

### Requirement: JSON output for automation
The verify and import commands MUST support a JSON output mode that emits the same outcome — errors, warnings, statistics, or import result — as a machine-readable JSON document.

#### Scenario: Verify JSON output
- **WHEN** verify runs with JSON output enabled on a document containing warnings
- **THEN** it emits a machine-readable JSON document describing the warnings and statistics

#### Scenario: Import JSON output
- **WHEN** import runs with JSON output enabled
- **THEN** it emits a machine-readable JSON document describing the import result

### Requirement: Import validates before writing
The import command MUST run the same validation as verify before writing anything, and MUST refuse to import a document that has validation errors. Warnings MUST NOT block the import unless strict mode is requested.

#### Scenario: Import blocked by validation errors
- **WHEN** import is given a file with an unclosed code fence
- **THEN** nothing is imported and the command fails

#### Scenario: Warnings do not block a normal import
- **WHEN** import runs on a file whose only problems are warnings, such as empty sections
- **THEN** the import completes and the warnings are reported in the output

### Requirement: Import conflict handling
Import MUST resolve collisions with an existing library according to the selected mode: default mode MUST fail when the library identifier already exists; replace mode MUST remove the existing library together with its sections and import the file in their place; upsert mode MUST update the existing library's sections to match the file and create the library when it does not exist.

#### Scenario: Default mode fails on an existing library
- **WHEN** import runs without conflict flags for a library whose identifier already exists
- **THEN** the import fails without modifying the existing library

#### Scenario: Replace mode overwrites the existing library
- **WHEN** import runs with replace mode for an existing library identifier
- **THEN** the previous library's sections are removed and the file's sections are stored in their place

#### Scenario: Upsert mode updates or creates
- **WHEN** import runs with upsert mode
- **THEN** an existing library's sections are updated to match the file, and a missing library is created

### Requirement: Import activation and flag precedence
Import MUST honor CLI flags over frontmatter values when both specify the same property. The inactive flag MUST import the library as deactivated; without activation flags, the frontmatter active value (defaulting to true) decides the library's initial activation state.

#### Scenario: Inactive flag overrides frontmatter
- **WHEN** import runs with the inactive flag on a file whose frontmatter declares active: true
- **THEN** the imported library is deactivated

#### Scenario: Frontmatter governs when no flags are given
- **WHEN** import runs without activation flags and the frontmatter declares active: false
- **THEN** the imported library is deactivated

### Requirement: Export reconstructs the source document
The export command MUST produce a single-file Markdown document for a library, containing YAML frontmatter with the library metadata (identifier, name, version, description, tags, active state) and a body that reconstructs the section hierarchy as headings at the correct levels, each followed by its section content.

#### Scenario: Exported body mirrors the section tree
- **WHEN** a library with nested sections is exported
- **THEN** the output contains headings whose levels match each section's heading level, nested and ordered as in the stored tree, each followed by its content

#### Scenario: Exported frontmatter enables re-import
- **WHEN** a library is exported
- **THEN** the frontmatter carries the library's name, version, description, tags, and active state so the file can be imported without external metadata

### Requirement: Round-trip fidelity
Exporting a library and re-importing the result MUST reproduce an equivalent library with the same section tree — titles, breadcrumbs, contents, and ordering — without losing sections, reordering content, or corrupting code blocks.

#### Scenario: Import, export, import yields the same tree
- **WHEN** a library is imported, exported to Markdown, and the exported file is imported again
- **THEN** the re-imported library has a section tree with the same titles, breadcrumbs, contents, and ordering as the original

#### Scenario: Code-fence headings survive a round trip
- **WHEN** a document contains headings inside fenced code blocks
- **THEN** after export and re-import those lines remain inside code block content and no spurious sections appear
