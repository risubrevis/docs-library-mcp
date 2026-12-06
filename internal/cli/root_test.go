package cli

import (
	"strings"
	"testing"
)

// TestRootHelpDiscoversDocumentCommands guards the agent-facing contract
// (design D9): every command and flag is discoverable through --help alone.
func TestRootHelpDiscoversDocumentCommands(t *testing.T) {
	cases := []struct {
		args     []string
		contains []string
	}{
		{
			args: []string{"--help"},
			contains: []string{
				"verify", "import", "export", "lib", "section",
			},
		},
		{
			args:     []string{"verify", "--help"},
			contains: []string{"file.md", "--strict", "--json", "never writes to storage"},
		},
		{
			args: []string{"import", "--help"}, contains: []string{
				"--id", "--name", "--version", "--description",
				"--replace", "--upsert", "--inactive", "--json", "--db",
			},
		},
		{
			args:     []string{"export", "--help"},
			contains: []string{"library-id", "-o", "--output", "--db"},
		},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			stdout, _, err := runCLI(t, tc.args...)
			if err != nil {
				t.Fatalf("help %v returned error: %v", tc.args, err)
			}
			for _, want := range tc.contains {
				if !strings.Contains(stdout, want) {
					t.Errorf("help output missing %q\n%s", want, stdout)
				}
			}
		})
	}
}

func TestUnknownSubcommandFails(t *testing.T) {
	_, _, err := runCLI(t, "does-not-exist")
	if err == nil {
		t.Error("unknown subcommand must fail with an error, got none")
	}
}
