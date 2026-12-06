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

func main() {
	if err := cli.Execute(version, commit); err != nil {
		os.Exit(1)
	}
}
