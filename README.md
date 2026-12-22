# Ghost Switch

Give AI agents SSH access through a local MCP server. Works on macOS, Linux, and Windows.

## Features

- **Public aliases** — Give agents a name like `db1` while keeping your SSH host alias private.
- **Remote commands** — Run commands, keep interactive shells open, and transfer files.
- **[Background jobs](docs/guide.md#jobs-and-output)** — Check progress, read output, or cancel a running command. Each client sees only its own jobs, shell sessions, and output.
- **[Shared grants](docs/guide.md#grants-and-public-aliases)** — Grant or revoke access across all connected clients at once.
- **[SSH file protection](docs/guide.md#restrict-local-access-to-ssh-files)** — Optionally restrict local access to SSH files in Claude Code, Codex, or OpenCode.

**Each grant lets every connected agent run arbitrary commands with the remote account’s full privileges.** Ghost Switch keeps local connection details out of MCP. Public aliases, unredacted remote output, and transferred content can reach the AI provider. Restrict local tools separately.

## Quick start

Install OpenSSH and curl first. Make sure `ssh` and `curl` are on your `PATH`.

**macOS and Linux**

```sh
curl -fsSL https://github.com/yhagus/ghost-switch/releases/latest/download/install.sh | sh
```

**Windows** (PowerShell)

```powershell
irm https://github.com/yhagus/ghost-switch/releases/latest/download/install.ps1 | iex
```

Add `~/.local/bin` to your `PATH` (`%USERPROFILE%\.local\bin` on Windows). Replace `staging` with a host alias from your SSH config.

```sh
gsw hosts                  # List local host aliases
ssh staging exit           # Verify the host key and unlock credentials
gsw doctor staging         # Check that SSH works without prompts
gsw allow --as db1 staging # Review the destination and grant access as db1
gsw setup --interactive    # Choose Claude Code, Codex, or OpenCode
```

For [manual setup](docs/guide.md#manual-setup), run `gsw setup` and copy the printed MCP entry into your client’s configuration.

Restart the client and ask your agent to list available hosts. It should see `db1`.

## Useful commands

```sh
# Access and history
gsw status                 # Show SSH config, grants, and client registrations
gsw grants                 # Match public aliases to local host aliases
gsw history --host staging # Show execution history for a local host alias
gsw revoke db1             # Revoke access for all clients and disconnect active work

# MCP clients
gsw setup codex            # Register Ghost Switch globally for Codex
gsw setup --status         # Check global registrations
gsw setup --remove         # Remove a registration and keep shared grants
gsw protect --status       # Check user-level SSH file protection rules

# Updates
gsw version                # Show the installed version
gsw update --check         # Check for a newer release
gsw update                 # Install it, then restart connected clients
```

Run `gsw doctor` to check your setup or `gsw --help` to see all commands.

[Install and upgrade](docs/guide.md#install) · [User guide](docs/guide.md) · [Glossary](GLOSSARY.md) · [Development](docs/guide.md#development) · [MIT license](LICENSE) · [Third-party notices](internal/licenses/THIRD_PARTY_LICENSES.txt)
