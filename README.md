# Ghost Switch

Give AI agents SSH access through a local MCP server.

- **Choose destinations.** Review your OpenSSH aliases and grant access under public names like `db1`.
- **Work remotely.** Run commands, manage background jobs, keep interactive shells open and transfer files.
- **Revoke across clients.** Clients share grants. Each owns its jobs, shells and output.

## Install or upgrade

The installer provides both `gsw` and `ghost-switch`. Install OpenSSH and curl first. Both installers verify the binary checksum and preserve settings and grants on upgrade. Add your home directory’s `.local/bin` to PATH for future terminals.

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

For manual setup, run `gsw setup`. Merge the printed `mcpServers` entry into each client’s configuration and restart the client. For clients with a form, use the printed executable path and one argument, `mcp`. Ask the agent to list available hosts.

**A grant permits arbitrary commands with the remote account’s full privileges.** Ghost Switch keeps local connection details out of MCP. Public aliases, unredacted remote output and transferred content can reach the AI provider. Restrict independent local tools separately if the agent must be unable to read SSH files or change grants.

## Common commands

```sh
gsw version
gsw config
gsw config set ssh-config /path/to/config
gsw config reset ssh-config
gsw history --host staging
gsw history clear
gsw revoke db1
gsw revoke --all
```

Changing the selected config clears grants. A changed destination or route requires fresh approval. Revocation disconnects active work but detached remote processes may survive.

Command output uses a rolling buffer. If older bytes were discarded, `truncated` is true. For ongoing progress, run `exec` with `async: true` and poll `job_status` using the job ID and each `next_offset` as the next `offset`. The minimum `response-bytes` is 4.

## Development

Develop on `main` and build with `go build .`. The entry point delegates to `internal/cli`. Start at [MCP registration](internal/mcp/server.go) to trace a tool call into `internal/remote`. Grant checks live in `internal/access`, OpenSSH handling in `internal/ssh`, and SQLite storage in `internal/store`.

Run `CGO_ENABLED=0 go test -count=1 ./...` to exercise the installed binary through the CLI and MCP. The tests in `tests/feature` use isolated homes and disposable SSH endpoints.

## Releases

Run `sh scripts/release/package.sh v0.0.0` to rehearse locally with a fresh `dist/` directory. Pushing a `vMAJOR.MINOR.PATCH` tag on a commit from main triggers verification. GitHub Actions publishes only after feature tests, the Windows installer check and all six CGO-free builds pass.

[MIT license](LICENSE)
