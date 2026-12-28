// Command loosebox runs AI coding agents inside isolated Lima VMs.
package main

import (
	"os"

	"github.com/loosebox/loosebox/internal/cli"

	// Registered agents. Add new agents here — nothing else needs to change.
	_ "github.com/loosebox/loosebox/internal/agent/antigravity"
	_ "github.com/loosebox/loosebox/internal/agent/claude"
	_ "github.com/loosebox/loosebox/internal/agent/codex"
)

func main() {
	os.Exit(cli.Execute())
}
