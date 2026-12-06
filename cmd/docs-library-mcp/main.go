// Command docs-library-mcp serves bundled documentation over MCP, fully offline.
package main

import (
	"os"

	"github.com/risubrevis/docs-library-mcp/internal/cli"
)

// version and commit are stamped at build time via:
//
//	-ldflags "-X main.version=... -X main.commit=..."
var (
	version = "dev"
	commit  = "unknown"
)

// Every failure funnels through one mapping so scripts and agents can branch
// on a stable exit-code contract: 0 success, 1 operational failure, 2 usage.
func main() {
	if err := cli.Execute(version, commit); err != nil {
		os.Exit(cli.ExitCode(err))
	}
}
