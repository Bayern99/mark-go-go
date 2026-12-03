# GenUI backends

AI settings live in two places that do different jobs:

- **Settings / Plugins / GenUI**: choose which agent generates a reading view for the current document. The agent receives only that document, and the app validates the view it produces before saving it.
- **Settings / External Agents**: let an agent you run in your terminal read and edit the whole workspace. See [External agents and markgogo](../external-agents.en.md).

Each plugin is switched on or off in **Settings / Plugins** or from the Command Bar. GenUI starts on; Feynman and Git start off. Turning GenUI off returns documents to Preview without deleting saved views.

Four backends are available, and none is the designated default vendor. On first use and when a window regains focus, the app lightly probes for installed commands in the order `codex-acp`, `pi`, `agy`; Codex requires both `codex-acp` and `codex`. This step only resolves paths and starts no process. If nothing is found, GenUI shows **Not set up** without selecting a backend or model; an explicit user choice is never replaced by automatic probing. **Check again** also resolves paths only. **Test & Refresh** reads only the command version and the model list and never sends document content. Model and reasoning effort are chosen in **Settings / Plugins / GenUI**; the command and arguments are edited under **Advanced**.

| Backend | Install | Sign in | Notes |
|---|---|---|---|
| Codex | `codex-acp`, which runs the underlying `codex`. Point `CODEX_PATH` at `codex` if needed; check with `codex-acp --version` | `codex login`, or **Sign in in Terminal** in the settings page | Connects over ACP; model and reasoning effort follow the options the session declares |
| Pi | Install `pi` so your terminal can run it | Choose a model in the settings page, then run `pi auth login <provider>` in Terminal | Talks to `pi --mode rpc` directly, without ACP. Each generation starts a new process and loads the guard extension the app ships, which limits reads to that generation's temporary folder and writes to its `out.json`. Without a confirmed guard it does not generate |
| Antigravity | Install the Antigravity CLI that provides `agy` | `agy acp --login` | Connects over ACP |
| Custom ACP | Any agent that speaks ACP over standard input and output | Use that agent's own sign-in command | Fill in the command and arguments under **Advanced** |

Each generation runs in its own temporary folder, and the result replaces the current view only after it passes format validation. The view format is described in [view-format.md](view-format.md).
