# Ghost Switch user guide

[Back to Ghost Switch](../README.md)

## Install

Install OpenSSH and curl first. The installers provide both `gsw` and `ghost-switch`. They verify the binary checksum and preserve settings and grants on upgrade.

**macOS and Linux** (amd64 or arm64)

```sh
curl -fsSL https://github.com/yhagus/ghost-switch/releases/latest/download/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"
```

**Windows PowerShell** (amd64 or arm64)

```powershell
irm https://github.com/yhagus/ghost-switch/releases/latest/download/install.ps1 | iex
$env:Path = "$env:USERPROFILE\.local\bin;$env:Path"
```

The commands above update `PATH` for the current terminal. Add `~/.local/bin` on macOS and Linux or `%USERPROFILE%\.local\bin` on Windows to your `PATH` for future terminals.

### Upgrade

Run `gsw update --check` to check for a newer release or `gsw update` to install it. Ghost Switch checks only on request. It verifies the size and SHA-256 digest before replacing the executable. Settings, grants, history and client registrations stay in place. Restart connected clients to use the new version.

For versions before v0.3.0, rerun the [installer](#install).

## Grants and public aliases

**A grant permits arbitrary commands with the remote account’s full privileges.** Ghost Switch keeps local connection details out of MCP. Public aliases, unredacted remote output and transferred content can reach the AI provider. Restrict independent local tools separately if the agent must be unable to read SSH files or change grants.

Run `gsw hosts` to list local host aliases. By default, the public alias matches the host alias. To show agents `db1` instead of `staging`, use `--as` and review the destination before confirming.

```sh
gsw allow --as db1 staging
gsw grants
```

Only the local CLI shows how public aliases map to host aliases. All connected clients share grants. Run `gsw revoke db1` to disconnect active work for that grant or `gsw revoke --all` to revoke every grant. Detached remote processes may survive.

Changes to the host, remote account, port, or connection route require fresh approval. Switching the selected SSH config file clears all grants.

```sh
gsw config                            # Show current settings
gsw config set ssh-config /path/to/config
gsw config reset ssh-config           # Restore the default path
```

## Connect a client

Replace `staging` with a host alias from your SSH config. Verify the host key locally and unlock credentials so SSH works without prompts.

```sh
gsw hosts
ssh staging exit
gsw doctor staging
gsw allow --as db1 staging
gsw setup --interactive
```

Review the destination before confirming a grant. Choose a client for global MCP registration. Each choice uses the installed client CLI and the absolute path of Ghost Switch. Repeat for additional clients.

| Command | Default user configuration |
| --- | --- |
| `gsw setup claude` | `~/.claude.json` |
| `gsw setup codex` | `~/.codex/config.toml` |
| `gsw setup opencode` | `~/.config/opencode/opencode.json` |

Use `gsw setup --status` to inspect global registrations without starting any servers. This checks the configured command and arguments. It does not test connectivity. The check respects `CLAUDE_CONFIG_DIR`, `CODEX_HOME` and `XDG_CONFIG_HOME`.

Run `gsw setup --remove` to select a client and confirm removal. Claude Code and Codex use their own CLIs. For OpenCode, Ghost Switch removes the selected entry from the global JSON or JSONC file. Removing a registration leaves shared grants in place. Use `gsw revoke` to end access.

### Manual setup

Run `gsw setup` and merge the printed `mcpServers` entry into each client’s configuration. For clients with a form, use the printed executable path and one argument, `mcp`. Restart the client and ask the agent to list available hosts.

## Restrict local access to SSH files

Choose protection when prompted by `gsw setup --interactive`, or run `gsw protect` to pick a client without changing its MCP registration. Press Enter at the confirmation prompt to skip protection. The following commands apply rules directly, without prompting.

```sh
gsw setup codex --protect    # Register and apply rules
gsw protect claude           # Apply rules only
gsw protect opencode         # Disables OpenCode v2 shell and grep across projects
gsw protect --status         # Inspect user settings for all three clients
```

Each choice changes that client's user settings across projects. Restart the client afterward. The rules cover `~/.ssh`, `~/.ghost-switch` and the selected SSH config. Ghost Switch writes paths into client settings without copying SSH file contents. Protect any separate includes or keys outside those locations yourself. After changing the selected config or a symlink target, rerun `gsw protect CLIENT`. Earlier restrictions remain in place.

| Client | What changes |
| --- | --- |
| [Claude Code](https://code.claude.com/docs/en/settings-reference) | Adds Read and Edit denials in `~/.claude/settings.json` and restricts sandbox reads and writes. Requires the command sandbox, disables unsandboxed retries and turns off automatic approval of sandboxed Bash commands. Check sandbox prerequisites first. |
| [Codex](https://developers.openai.com/codex/permissions) | Selects a `ghost-switch` permission profile extending `:workspace` in `~/.codex/config.toml`. Requires permission profile support. Resolve legacy sandbox settings or an existing default profile manually. Escalated commands have separate controls. |
| [OpenCode v2](https://opencode.ai/docs/permissions/) | **Disables the local shell and grep across projects.** Shell commands run with the user's filesystem access, and grep permissions match the search expression. OpenCode checks project files using relative paths, so restrictions can also block unrelated files with matching paths, including a project-root file with the same name as a custom SSH config. Later agent rules can override global settings. |

`gsw protect --status` checks the rules in user settings only. Review project overrides, other tools and MCP servers separately. For enforced isolation, run the agent under a separate OS account or in a VM without access to the files. Removing an MCP registration keeps protection in place. To undo protection, restore your previous client settings or remove the added rules and restore the previous sandbox settings.

## Jobs and output

Each client can access only its own jobs, shell sessions, and output. Command output uses a rolling buffer. If older bytes were discarded, `truncated` is true. For ongoing progress, run `exec` with `async: true` and poll `job_status` using the job ID and each `next_offset` as the next `offset`. The minimum `response-bytes` is 4.

## CLI reference

Run `gsw`, `gsw help`, `gsw -h`, or `gsw --help` for the command list. Use `gsw status` for the selected SSH configuration, active grants, and global registrations.

```sh
gsw history --host staging   # Show execution history for a host alias
gsw history clear            # Clear all execution history
gsw version                  # Also -v or --version
gsw --licenses               # Show third-party licenses
```

## Development

Develop on `main` and build with `go build .`. The entry point delegates to `internal/cli`. Start at [MCP registration](../internal/mcp/server.go) to trace a tool call into `internal/remote`. Grant checks live in `internal/access`, OpenSSH handling in `internal/ssh`, and SQLite storage in `internal/store`.

Run `CGO_ENABLED=0 go test -count=1 ./...` to exercise the installed binary through the CLI and MCP. The tests in `tests/feature` use isolated homes and disposable SSH endpoints.

After changing dependencies, run `go mod download` and `python3 scripts/licenses/generate.py` from the repository root to refresh the embedded notices.

## Releases

Run `sh scripts/release/package.sh v0.0.0` to rehearse locally with a fresh `dist/` directory. Pushing a `vMAJOR.MINOR.PATCH` tag on a commit from main triggers verification. GitHub Actions publishes only after feature tests, the Windows installer check and all six CGO-free builds pass.
