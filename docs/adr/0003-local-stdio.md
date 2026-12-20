# Run one local MCP process per client

Each client launches `ghost-switch mcp` over standard input and output so users can connect multiple clients without operating a network service. The processes share local SQLite settings with the management CLI.
