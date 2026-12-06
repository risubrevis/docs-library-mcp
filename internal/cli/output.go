package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// writeJSON emits one indented JSON document on stdout. HTML escaping stays
// off so documentation content remains readable in diffs and pipes.
func writeJSON(cmd *cobra.Command, payload any) error {
	encoder := json.NewEncoder(cmd.OutOrStdout())
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(payload)
}

// printIssues renders a labeled validation block; "none" replaces the list so
// human readers see explicitly that a category is empty.
func printIssues(out io.Writer, label string, issues []string) {
	fmt.Fprintf(out, "%s:\n", label)
	if len(issues) == 0 {
		fmt.Fprintln(out, "  none")
		return
	}
	for _, issue := range issues {
		fmt.Fprintf(out, "  - %s\n", issue)
	}
}

// activeStateLabel renders the enable/disable state of a library or section
// so listings and trees distinguish the two at a glance.
func activeStateLabel(active bool) string {
	if active {
		return "active"
	}
	return "inactive"
}

func nonNilStrings(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}
