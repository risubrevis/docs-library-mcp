package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/risubrevis/docs-library-mcp/internal/parser"
)

type verifyOptions struct {
	strict bool
	json   bool
}

type libraryMetaJSON struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Active      bool     `json:"active"`
}

type statsJSON struct {
	SectionCount    int    `json:"section_count"`
	AvgChunkSize    int    `json:"avg_chunk_size"`
	MaxChunkSize    int    `json:"max_chunk_size"`
	MaxNestingDepth int    `json:"max_nesting_depth"`
	HeadingTree     string `json:"heading_tree"`
}

// cliVerifyReport is the CLI's own verify --json shape; the api package
// keeps a different one for /api/import/verify, so the names stay greppably
// distinct while both emit JSON without a database write.
type cliVerifyReport struct {
	OK       bool            `json:"ok"`
	Library  libraryMetaJSON `json:"library"`
	Errors   []string        `json:"errors"`
	Warnings []string        `json:"warnings"`
	Stats    statsJSON       `json:"stats"`
}

func newVerifyCmd() *cobra.Command {
	opts := verifyOptions{}
	cmd := &cobra.Command{
		Use:   "verify <file.md>",
		Short: "Validate a Markdown documentation file without touching the database",
		Long: `Parses the file exactly as import would and reports validation errors, warnings, and import statistics.

Verify is a dry run: it never writes to storage.

Exit status: 0 when the document has no errors (warnings alone pass without --strict); non-zero when the document has errors, or when --strict escalates warnings to errors.`,
		Example: `docs-library-mcp verify ./vue.md --strict
  docs-library-mcp verify ./vue.md --json`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runVerify(cmd, args[0], opts)
		},
	}
	cmd.Flags().BoolVar(&opts.strict, "strict", false, "treat warnings, such as empty sections, as errors")
	cmd.Flags().BoolVar(&opts.json, "json", false, "emit the report as machine-readable JSON")
	return cmd
}

func runVerify(cmd *cobra.Command, path string, opts verifyOptions) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	result, err := parser.Parse(path, string(content), opts.strict)
	if err != nil {
		if opts.json {
			if writeErr := writeJSON(cmd, failedVerifyReport(err)); writeErr != nil {
				return writeErr
			}
		}
		return fmt.Errorf("parse %s: %w", path, err)
	}

	if opts.json {
		if err := writeJSON(cmd, newCliVerifyReport(result)); err != nil {
			return err
		}
	} else {
		printVerifyReport(cmd.OutOrStdout(), result)
	}

	if len(result.Errors) > 0 {
		return fmt.Errorf("verify %s: %d validation error(s)", path, len(result.Errors))
	}
	return nil
}

func newCliVerifyReport(result *parser.ParseResult) cliVerifyReport {
	return cliVerifyReport{
		OK:       len(result.Errors) == 0,
		Library:  newLibraryMetaJSON(result.Library),
		Errors:   nonNilStrings(result.Errors),
		Warnings: nonNilStrings(result.Warnings),
		Stats:    newStatsJSON(result.Stats),
	}
}

// failedVerifyReport keeps --json machine-readable even when the document
// cannot be parsed at all, such as unclosed frontmatter.
func failedVerifyReport(parseErr error) cliVerifyReport {
	return cliVerifyReport{
		Library:  libraryMetaJSON{Tags: []string{}},
		Errors:   []string{parseErr.Error()},
		Warnings: []string{},
	}
}

func newLibraryMetaJSON(meta parser.LibraryMeta) libraryMetaJSON {
	return libraryMetaJSON{
		ID:          meta.ID,
		Name:        meta.Name,
		Version:     meta.Version,
		Description: meta.Description,
		Tags:        nonNilStrings(meta.Tags),
		Active:      meta.IsActive,
	}
}

func newStatsJSON(stats parser.ImportStats) statsJSON {
	return statsJSON{
		SectionCount:    stats.SectionCount,
		AvgChunkSize:    stats.AvgChunkSize,
		MaxChunkSize:    stats.MaxChunkSize,
		MaxNestingDepth: stats.MaxNestingDepth,
		HeadingTree:     stats.HeadingTree,
	}
}

func printVerifyReport(out io.Writer, result *parser.ParseResult) {
	printLibraryMeta(out, result.Library)
	stats := result.Stats
	fmt.Fprintf(out, "sections: %d\n", stats.SectionCount)
	fmt.Fprintf(out, "avg chunk size: %d\n", stats.AvgChunkSize)
	fmt.Fprintf(out, "max chunk size: %d\n", stats.MaxChunkSize)
	fmt.Fprintf(out, "max nesting depth: %d\n", stats.MaxNestingDepth)

	fmt.Fprintln(out)
	fmt.Fprintln(out, "heading tree:")
	if stats.HeadingTree != "" {
		fmt.Fprintln(out, stats.HeadingTree)
	}

	printIssues(out, "errors", result.Errors)
	printIssues(out, "warnings", result.Warnings)
}

func printLibraryMeta(out io.Writer, meta parser.LibraryMeta) {
	fmt.Fprintf(out, "name: %s\n", meta.Name)
	if meta.ID != "" {
		fmt.Fprintf(out, "id: %s\n", meta.ID)
	}
	if meta.Version != "" {
		fmt.Fprintf(out, "version: %s\n", meta.Version)
	}
}
