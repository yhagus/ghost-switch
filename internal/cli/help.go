package cli

import "fmt"

func help(version string) {
	fmt.Printf(`gsw %s · Ghost Switch

Access
  gsw hosts                       Discover SSH destinations
  gsw grants                      List active public and local aliases
  gsw allow [--yes] HOST...       Grant access to one or more hosts
  gsw allow --as PUBLIC HOST      Grant access under a public alias
  gsw revoke PUBLIC... | --all    Revoke grants and disconnect active work

MCP
  gsw setup                       Print a manual registration snippet
  gsw setup --interactive         Choose a global MCP client
  gsw setup CLIENT [--protect]    Register claude, codex or opencode
  gsw protect [CLIENT]            Restrict local access to SSH files
  gsw protect --status            Check user-level protection rules
                                  Protection disables OpenCode v2 shell and grep
                                  and requires Claude Code's command sandbox
  gsw setup --status              Inspect global registrations
  gsw setup --remove              Choose a global registration to remove
  gsw mcp                         Serve MCP over standard input and output

Management
  gsw status                      Show configuration, grants and registrations
  gsw config                      Show settings
  gsw config set KEY VALUE        Change a setting
  gsw config reset KEY            Restore a default
  gsw history [--host HOST]       Show execution history
  gsw history clear               Clear execution history
  gsw doctor [HOST]               Diagnose SSH configuration or connectivity

Utilities
  gsw update                      Install the latest regular release
  gsw update --check              Check for updates without installing
  gsw version, --version, -v      Show installed version
  gsw --licenses                  Show third-party licenses
  gsw help, --help, -h            Show this help
`, version)
}
