# Ghost Switch

Ghost Switch lets AI agents request work on remote machines while keeping local SSH connection details private.

## Language

**AI agent**:
The software requesting remote work on a user's behalf.
_Avoid_: SSH agent

**Connection details**:
The local information used to reach and authenticate to a remote machine, including its address, login name, and the location of any identity files.

**Host alias**:
An explicit local nickname for an SSH destination.
_Avoid_: Hostname, address

**Public alias**:
The name an AI agent can discover and use for a granted destination. It defaults to the host alias unless the user chooses a replacement.

**Host discovery**:
Finding the public aliases an AI agent currently has permission to use. Discovery does not test whether an SSH connection will succeed.

**Grant**:
The user's permission for all connected AI agents to discover a public alias and run arbitrary remote commands against its approved destination.
_Avoid_: Login, credential

**Approved destination**:
The host, remote account, port, and connection route the user authorized for an alias.

**Destination fingerprint**:
A value used to detect changes to an approved destination. It is distinct from the server's SSH host key fingerprint.

**Remote command**:
A command intended to run on the destination machine under the user's remote account.

**Shell session**:
An interactive remote shell that preserves state, such as the working directory, across requests from the same client.

**Job**:
A remote command that continues while the requesting client does other work. The client can check progress, read output, or request cancellation.
