# Grant access by host alias

Agents need to select destinations without receiving the user's SSH configuration. Ghost Switch denies access by default and exposes only the public alias for each grant through MCP, checking permission for both discovery and execution. All clients sharing the local settings can use each grant to run arbitrary remote commands with the remote account's privileges.

## Consequences

Public aliases, unredacted remote output, and transferred content may reach the agent's provider. The user can replace a sensitive host alias with a public name when granting access. Ghost Switch withholds local SSH diagnostics and returns sanitized connection errors. Agents with separate local shell or file access need external isolation to prevent direct access to the configuration or changes to grants.
