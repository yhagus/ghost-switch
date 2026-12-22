# Ghost Switch

Ghost Switch is a Go binary that lets AI agents run remote commands using the user's existing SSH setup. Each client launches its own local MCP server over stdio. The CLI is the only management interface.

Version 1 uses the official Go MCP SDK (`github.com/modelcontextprotocol/go-sdk`), `modernc.org/sqlite`, system OpenSSH, and the Go standard library for CLI parsing and logging. Release builds run without CGO.

## Local controls

The CLI manages settings and grants. The SSH config path defaults to `~/.ssh/config`. A user-private directory holds `~/.ghost-switch/ghost-switch.db`. SQLite stores settings, grants, destination fingerprints, and audit metadata. Never copy SSH configuration contents or private keys into the database.

| Command | Purpose |
| --- | --- |
| `ghost-switch config` | Show local settings |
| `ghost-switch config set ssh-config PATH` | Select the SSH config file |
| `ghost-switch config reset ssh-config` | Restore the default path |
| `ghost-switch hosts` | Inspect hosts and grants locally |
| `ghost-switch allow ALIAS...` | Grant access to one or more aliases |
| `ghost-switch allow ALIAS --as NAME` | Expose a single host under a public alias |
| `ghost-switch revoke ALIAS...` | Withdraw access to one or more aliases |
| `ghost-switch revoke --all` | Withdraw all grants |
| `ghost-switch history [--host ALIAS]` | Inspect execution metadata |
| `ghost-switch history clear` | Clear execution metadata |
| `ghost-switch doctor` | Diagnose installation, configuration, and connectivity locally |
| `ghost-switch setup` | Print an MCP configuration snippet without editing client files |
| `ghost-switch mcp` | Serve one MCP client over stdio |
| `ghost-switch version` | Print the installed version |

## Access

Discover explicit aliases automatically in the selected config and its included files. Wildcard rules can affect a connection but do not create discoverable aliases. New aliases start without grants. Reject unsafe dynamic rules such as `Match exec` before evaluation. If Ghost Switch cannot verify the destination and every jump in the route, deny access and explain the problem locally.

Before granting access, show the local alias, public alias, resolved host, user, port, and route in the terminal. Warn that all clients sharing these settings gain unrestricted command execution as the remote user. Require confirmation, defaulting to no. For automation, `allow --yes` skips the prompt while retaining validation.

For example, after `ghost-switch allow client-production-db --as db1`, MCP lists and accepts only `db1` for that grant. Without `--as`, the host alias becomes the public alias. Each public alias must identify exactly one grant. Changes to the approved destination or selected config require [reauthorization](adr/0004-require-reauthorization-on-destination-changes.md).

Revocation or invalidation ends active connections for the affected grants across all MCP processes. Detached remote processes may continue after a disconnect.

Use unattended authentication with strict host key checking. Users establish trust and unlock credentials locally. Never relay SSH authentication prompts to agents. Disable local, remote, and dynamic port forwarding and SSH agent forwarding. Keep configured jump hosts available as part of the approved route.

These controls apply to Ghost Switch's MCP interface. An agent with separate local shell or file access may still read SSH files or change grants. Users who need to prevent that access must isolate those capabilities separately.

## Default SSH behavior for AI agents

When Ghost Switch is connected, guide the AI agent to use it by default for SSH host discovery, remote commands, interactive shells, and file transfers. Put this guidance in MCP server instructions and use familiar SSH terms in tool descriptions. Preserve tool names and schemas. Setup should leave global agent instruction files untouched.

- For questions such as “Which servers can I SSH into?”, call `list_hosts` and report the approved public aliases. Test connectivity only when the user requests it.
- For work on a named server, call `list_hosts` first unless the public alias is already known from this conversation. Ghost Switch still checks the grant when the agent uses the alias.
- If the list is empty or a destination is missing, suggest that the user review grants. If a tool fails, report the failure. Never grant access on the agent's own behalf.
- Use native SSH or inspect local SSH configuration only when the user explicitly requests that action. An empty result or an error does not authorize either fallback.

## MCP tools

Version 1 targets Linux, macOS, and BSD remote hosts. Settings, grants, diagnostics, and history are local CLI operations only.

| Tool | Behavior |
| --- | --- |
| `list_hosts` | List authorized public aliases |
| `exec` | Run a command synchronously or start a background job |
| `job_status` | Check progress and retrieve incremental output |
| `job_cancel` | Request cancellation |
| `shell_open` | Open a persistent interactive shell |
| `shell_write` | Send shell input |
| `shell_read` | Read incremental shell output |
| `shell_close` | End the shell session |
| `upload` | Write content from MCP to a remote path |
| `download` | Return content from a remote path through MCP |

Clients may work on the same host concurrently. Only the owning MCP process can access its jobs, sessions, and output. Close sessions when the process exits. Coordination of remote changes belongs to the user and agents.

Transfer text and binary content in chunks without accepting local file paths. Return remote output without redaction, even when it reveals infrastructure details. Keep local SSH diagnostics private and return sanitized connection errors.

Keep job state and output in memory. Page large results across responses. When a job or shell buffer fills, discard the oldest bytes and explicitly report truncation. Never write command output to disk.

## Configurable defaults

| Setting | Default |
| --- | --- |
| Connection timeout | 15 seconds |
| Synchronous command timeout | 60 seconds |
| Background job timeout | 30 minutes |
| Idle shell timeout | 15 minutes |
| Output per response | 32 KiB, with incremental retrieval |
| Output retained per job or shell session | 4 MiB |
| Concurrent connections per client | 5 |
| Audit retention | 30 days, with automatic expiry |

## Local audit

Record only the host alias, timestamp, duration, and exit status for executions in SQLite. Exclude command text, output, and connection details.

## Feature tests

Use disposable SSH fixtures, test credentials, and temporary databases. Never depend on the developer's SSH files. Cover observable behavior with a small set of feature tests. Skip unit tests, implementation-mirroring mocks, and coverage quotas.

- Install and upgrade the binary while preserving CLI settings.
- Discover aliases, confirm grants, and revoke active access across clients.
- Run remote commands and check that MCP discovery and connection errors keep local details private.
- Exercise interactive sessions, background jobs, cancellation, output limits, and client isolation.
- Transfer content in chunks and verify local files are inaccessible through transfer tools.
- Change a destination or config path and verify access requires a new grant. Reject unsafe config without running local hooks.

## Distribution

Develop on `main` only. A version tag on main triggers GitHub Actions to run feature tests, build for macOS, Linux, and Windows on amd64 and arm64, generate checksums and installers, and publish a GitHub release.

Follow the cx installer pattern with curl, release-specific checksums, and a default destination of `~/.local/bin`. Re-running the installer replaces the binary and preserves the database. No npm dependency, background update checks, automatic updates, or telemetry.

Use the MIT license. Keep the README short with bold feature bullets, platform quick starts, manual MCP setup, and common commands. Include the privacy boundary and link to the [glossary](../GLOSSARY.md).

Deliver and verify the complete v1 implementation, documentation, and release workflow locally. Creating a version tag and publishing a release require a separate explicit instruction.

## Decisions

- [Grant access by host alias](adr/0001-grant-access-by-alias.md)
- [Delegate connections to local OpenSSH](adr/0002-use-local-openssh.md)
- [Run one local MCP process per client](adr/0003-local-stdio.md)
- [Require reauthorization when a destination changes](adr/0004-require-reauthorization-on-destination-changes.md)
