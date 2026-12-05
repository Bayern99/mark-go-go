# Mark Go Go

[中文](README.md) · [Credits and licenses](ACKNOWLEDGMENTS.en.md)

**A native Markdown editor written in Go and built on [MyGo](https://github.com/egoist/mygo).** It lets an AI agent on your own machine turn a document into a reading view whose every item can be checked against its source.

[Download](#install) · [How GenUI works](#genui-a-reading-view-you-can-check-against-the-source) · [Run from source](#run-from-source) · [Changelog](CHANGELOG.md)

![Mark Go Go: the GenUI reading view of a Markdown document, made of a summary card, a table, and a chart](docs/images/readme/hero-genui.png)

<sub>The actual macOS interface.</sub>

## Why this project exists

Markdown is everywhere: notes, documentation, and the plans and reports that agents write. There are many tools for writing it, yet reading a long document still means scrolling from top to bottom.

Generative UI offers another way to read. [OpenUI](https://github.com/thesysdev/openui) defines a language in which a model outputs interface directly, so a long document can become cards, tables, and charts. Its official runtimes all live in the browser; Mark Go Go implements OpenUI Lang 1.0 in Go and renders it natively with MyGo, with no WebView.

Research, reading, and writing can therefore share one window: the document in the middle, the reading view and the [Feynman](https://feynman.is) research panel beside it, and the source always the same ordinary `.md` file on disk.

## What it is built on

- **[MyGo](https://github.com/egoist/mygo)**: the window and widget foundation. The whole interface is drawn directly by Go, without Electron, a WebView, or Node.js.
- **[OpenUI Lang 1.0](https://github.com/thesysdev/openui) and [A2UI 1.0](https://github.com/google/A2UI)**: the language and file envelope of GenUI views. Parsing, evaluation, and rendering are reimplemented here in Go and pass the upstream 1.0 conformance fixtures.
- **[Feynman](https://feynman.is), [Pi](https://github.com/earendil-works/pi), [Codex](https://github.com/openai/codex), Antigravity**: CLIs installed on your machine. The app ships no model and stores no third-party credentials.

Interface references, fonts, icons, and everything else are listed in [Credits and licenses](ACKNOWLEDGMENTS.en.md).

## GenUI: a reading view you can check against the source

1. In the center of the document, switch from **Preview** to **GenUI** and choose **Generate**.
2. The app hands this one document to the local agent you picked. Each generation runs in its own temporary directory, and the agent receives only this document.
3. The agent writes cards, tables, and charts in OpenUI Lang, and the view appears card by card.
4. The result is saved only after it passes format validation, as `.<filename>.genui.json` beside the document. Not one byte of the Markdown source changes.
5. When the source changes, cards whose sections changed are marked out of date. You can regenerate just those cards, or go back to the previous view.

![The source of a GenUI card: click the source to preview the excerpt, then Open in Markdown to jump back to the document](docs/images/readme/genui-source.png)

- **Read-only.** AI organizes the document; it does not rewrite it. Turn GenUI off and the document returns to Preview, with saved views left on disk.
- **Sourced.** Every card points to the section it is based on. Hover or focus a card to show its source button; click the source to preview the excerpt, then Open in Markdown to jump back to the document.
- **No vendor lock-in.** Codex, Pi, Antigravity, or any ACP agent can be the backend, and the four are equals.
- **An open format.** A view is a plain JSON file in a [documented format](docs/genui/view-format.md). Other agents can write one with `markgogo genui write`.

The parser, the expression evaluator, the fifty-component catalog, and the native renderer for OpenUI Lang are all Go code: [language module](internal/openuilang/) · [component catalog](internal/genuikit/) · [native reader](internal/nativegenui/). The reasoning is in [ADR 0011](docs/adr/0011-openui-lang-statements-in-a2ui.md) and [ADR 0018](docs/adr/0018-genui-backends-and-orchestrator.md); installing and signing in to the four backends is covered in [GenUI backends](docs/genui/backends.en.md).

## Everything else

### The editor

Edit directly in the rendered **Preview**, or press `⌘E` for the raw **Markdown** source. Both views share one text buffer and one undo history. Saving rewrites only the blocks you edited and keeps the original bytes of everything else.

Preview supports heading section folds, math, Mermaid diagrams, footnotes, and tables with resizable columns. Notes are written into the document as `<!-- note: … -->` comments, so any Markdown tool still shows them.

### Research panel (Feynman, off by default)

Talk to your installed Feynman on a second page beside the document: literature search, review, writing, and citation checks. The conversation belongs to the folder workspace and carries on as you switch documents.

Every change Feynman suggests to the text arrives as a proposal that you compare, accept, or reject, and an accepted change can be undone in one step. The app reuses the Feynman configuration you already have on the command line and shares sessions with it. Details are in [The Feynman plugin](docs/feynman.en.md).

![The research panel and proposal review: Feynman's proposed edit shown in the document, waiting to be accepted or rejected](docs/images/readme/feynman-review.png)

### Git checkpoints (off by default)

Save local snapshots of a single document, compare them with the current text, or restore an earlier version. Inside a Git repository, snapshots are separate local refs that leave your branches and index alone.

### External agents (off by default)

Once the local channel is on, agents running in your terminal, such as Codex or Pi, can use the `markgogo` command to read the current workspace, propose edits, create documents, or write reading views. Proposed edits reach the document only after you accept them. The channel is a Unix socket in the user data directory, with no network port and no token. Commands and protocol are in [External agents and markgogo](docs/external-agents.en.md).

### Workspaces and the sixteen Spaces

One window can hold several folder workspaces, with open documents listed vertically in the sidebar, and the `⌘K` Command Bar searches documents, files, headings, and commands. Each workspace can pick a Space. There are sixteen, drawn from traditional Chinese Wu Xing colours, each with a light and a dark scheme, to tell folders apart.

![Settings / Appearance: the gallery of sixteen Spaces](docs/images/readme/appearance-spaces.png)

| Shortcut | Action |
|---|---|
| `⌘K` / `⌘T` | Command Bar |
| `⌘E` | Switch between Preview and Markdown source |
| `⌘0` / `⌥⌘0` | Hide or show the sidebar / the research panel |
| `⌘,` | Settings |
| `Ctrl+Tab` | Cycle recent documents |

## Install

Download `mark-go-go-<version>-arm64.dmg` from [Releases](https://github.com/Bayern99/mark-go-go/releases) and drag the app into Applications.

The package is ad hoc signed and not notarized by Apple. macOS blocks the first launch; go to System Settings → Privacy & Security and choose Open Anyway.

Open a folder of Markdown files to begin. GenUI is on by default, but it needs at least one agent CLI installed and signed in on your machine; see [GenUI backends](docs/genui/backends.en.md).

## Know before you start

- **Platforms**: releases are published for macOS on Apple silicon only. CI runs the full automated test suite on Linux, which has not been verified on real hardware; Windows is not supported.
- **AI**: the app provides no model, account, or subscription. AI features call CLIs you install and sign in to yourself, and each provider's terms govern usage and data handling.
- **Where your documents go**: the app does not send documents to any service on its own. Document content goes to the local agent you configured only when you turn on GenUI, Feynman, or the external channel and actually use them. Remote images referenced in Markdown are downloaded over HTTPS for display.
- **What is not here**: cloud sync, collaboration, an account system.
- **Verification**: every commit runs formatting checks, `mygo vet`, and `-race` tests for every package in CI. Historical acceptance records from a real Mac are in [docs/acceptance.md](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/acceptance.md).

## Run from source

You need the Go version declared in [go.mod](go.mod). Node.js is not required.

```sh
go tool mygo dev      # run locally
go tool mygo build    # package for the current platform
scripts/verify.sh     # the same checks as CI: gofmt, repo invariants & comment ratchet, mygo vet, and every package's tests (-race, except the few CI runs without it)
```

## Documentation

- [ARCHITECTURE.md](ARCHITECTURE.md): code entry points and package boundaries.
- [DESIGN.md](DESIGN.md): the interface specification (Portrait 2.0) and its test contracts.
- [GLOSSARY.md](GLOSSARY.md): product terms.
- [docs/adr/](docs/adr/): technical decision records.
- [docs/genui/view-format.md](docs/genui/view-format.md) · [docs/genui/backends.en.md](docs/genui/backends.en.md): the reading view format and backends.
- [docs/external-agents.en.md](docs/external-agents.en.md) · [docs/feynman.en.md](docs/feynman.en.md): external agents and the Feynman plugin.
- [CHANGELOG.md](CHANGELOG.md) · [LICENSE](LICENSE)
