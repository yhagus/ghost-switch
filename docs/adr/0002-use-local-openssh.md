# Delegate connections to local OpenSSH

Ghost Switch uses the system SSH client to preserve the user's authentication and jump host setup without handling private key contents in Go. Ghost Switch controls client options and rejects configuration it cannot safely evaluate or bind to an approved destination. This limits compatibility with dynamic configurations because even evaluating a rule such as `Match exec` can run a local program.
