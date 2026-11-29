# The Feynman plugin

[Feynman](https://feynman.is) is an open-source (MIT) research agent CLI developed by Companion and built on the Pi agent runtime and alphaXiv. Mark Go Go connects to your installed Feynman through `feynman --mode rpc` ([setup guide](https://feynman.is/docs/getting-started/setup)).

In windows at least 1180 pt wide it appears as a resizable second page beside the document; narrower windows show it as a drawer.

- **Chat**: run workflows and commands from the **Actions** button or by typing `/`; choose the model and thinking level, attach papers or images, and inspect tool calls and citations.
- **Files**: open reports and drafts Feynman produced.
- **alphaXiv**: manage paper context.
- **Review**: compare, accept, or reject proposed Markdown edits; an accepted edit can be undone in one step.

Switching documents within a workspace keeps the conversation and any unsent draft.

## Configuration

Before Feynman starts, the app links the credentials, models, memory, MCP configuration, skills, prompts, extensions, packages, and sessions already in `~/.feynman` into its own profile, without overwriting private files already there. Once linked, session and global MCP changes are shared with the command-line Feynman. The project trust list is kept separately by the app, denies by default, and approves only work folders the app manages. On Windows this step uses symbolic links, which need Developer Mode or the symlink privilege; if linking fails, the app does not fall back to copying.
