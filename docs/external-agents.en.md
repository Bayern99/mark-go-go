# External agents and the `markgogo` command

**Settings / External Agents** hands one window's workspace to an agent you run in your terminal.

- **The `markgogo` command**: the app package carries this standalone command-line program at `Contents/Resources/markgogo`. **Install** creates a link to it in `~/.local/bin`, and **Uninstall** removes only that link. No sudo is needed, no shell profile is changed, and files other programs put there are left alone. When the app runs straight from source there is no bundled program and the page shows `Not in this build`; build it by hand from a checkout with `go build -o ~/.local/bin/markgogo ./cmd/markgogo`. `go install …@latest` cannot build it, because `go.mod` uses `replace` to point at the bundled MyGo.
- **The local channel**: off by default. When on, the app exchanges JSON-RPC messages, one per line, on `ipc.sock` in its user data folder. The folder is `0700` and the socket `0600`, so only your own account can connect. The channel opens no network port and uses no token. The page shows whether it is listening and the source and time of the most recent external call. Turning it off stops listening and removes the socket.
- **Connecting**: the page provides a prompt and a `SKILL.md` for Codex, Pi, and other agents. An agent that can run shell commands calls `markgogo` directly. A client that only speaks MCP can register `{"command":"markgogo","args":["mcp"]}`, which forwards MCP over standard input and output to the same socket. A sandboxed client such as Codex may not be allowed to reach a Unix socket; grant that access on the client side.
- **Commands**: `status`, `read` (sections, line ranges, notes), `propose`, `new`, `open`, `genui format`, `genui write`, `checkpoint`, `agent-prompt`, `mcp`. `read`, `genui format`, and `agent-prompt` work without the app running.
- **When changes take effect**: only edit proposals (`markgogo propose`, MCP tool `propose_edit`) go to the review queue and change the document after you accept them. The other writes take effect immediately:
  - `markgogo new` (`create_document`) creates a document and never overwrites an existing file;
  - `markgogo genui write` (`write_genui_view`) validates and then replaces the reading view;
  - `markgogo checkpoint` (`create_checkpoint`) snapshots a saved document; when the text matches the newest checkpoint of that document it writes nothing and returns that checkpoint with `created: false`.
- **Protocol**: the channel speaks MCP `2026-07-28` (`server/discover` and a per-request `_meta` version) and also accepts the `2025-11-25` `initialize` handshake from older clients.

The reading view format is in [the GenUI view format](genui/view-format.md); the local agents that generate a view are in [GenUI backends](genui/backends.en.md).
