# Mark Go Go

[中文](README.md) · [Credits and licenses](ACKNOWLEDGMENTS.en.md)

Mark Go Go is a native Markdown editor written in Go on [MyGo](https://github.com/egoist/mygo). A local AI agent turns a Markdown document into a GenUI reading view where every card links back to the document section it summarizes.

[Download](#install) · [How GenUI works](#turn-a-document-into-a-genui-reading-view) · [Run from source](#run-from-source) · [Changelog](CHANGELOG.md)

![Mark Go Go showing a GenUI reading view with a summary card, a table, and a chart](docs/images/readme/hero-genui.png)

<sub>This screenshot shows the macOS interface.</sub>

## Why this project exists

Many tools exist for writing Markdown, yet reading a long report or plan still means scrolling from top to bottom.

Generative UI offers another way to read. [OpenUI](https://github.com/thesysdev/openui) defines a language that lets a model output cards, tables, and charts. Its official runtimes and component libraries all run in a browser. Mark Go Go rewrites the OpenUI Lang 1.0 runtime and all 50 OpenUI components in Go on MyGo, without a WebView.

Research, reading, and writing happen in one window. The document stays in the center, with the reading view and the [Feynman](https://feynman.is) research panel beside it. The file on disk stays an ordinary `.md` file.

## What it is built on

- **[MyGo](https://github.com/egoist/mygo).** Go draws the entire interface without Electron, a WebView, or Node.js.
- **[OpenUI Lang 1.0](https://github.com/thesysdev/openui) and [A2UI 1.0](https://github.com/google/A2UI).** These standards define the reading view language and JSON wrapper format. Mark Go Go rewrites the parser, expression evaluator, and all 50 OpenUI components in Go, including cards, tables, charts, SVG, and form controls, with named optional arguments, templates, `@Where` filtering, and `@Submit` form rule validation. The implementation passes the upstream 1.0 conformance fixtures.
- **[Feynman](https://feynman.is), [Pi](https://github.com/earendil-works/pi), [Codex](https://github.com/openai/codex), and Antigravity.** These CLIs run locally. The app ships no model and stores no third-party credentials.

See [Credits and licenses](ACKNOWLEDGMENTS.en.md) for interface references, fonts, and icons.

## Turn a document into a GenUI reading view

1. Switch the center pane from Edit or Read to GenUI, then choose Generate.
2. The app passes only this document to the selected local agent. Each run uses its own temporary directory.
3. The agent writes cards, tables, and charts in OpenUI Lang. The reading view appears card by card.
4. The app runs deterministic local canonicalization and hard validation gates before saving the output as `.<filename>.genui.json` beside the document. The Markdown file does not change by a single byte.
5. Editing the document marks cards tied to changed sections as out of date. Refresh stale cards in one click, refine selected statement blocks with Adjust…, or restore the previous reading view.

![A GenUI card showing its source preview popover and the Open in Markdown action](docs/images/readme/genui-source.png)

- **Read-only.** The agent organizes the document without editing it. Turning GenUI off returns the pane to Edit and leaves the saved reading view on disk.
- **Verifiable.** Every card links back to the document section it summarizes. Hover or focus a card to reveal its source button. Click the source button to preview the excerpt, then click Open in Markdown to jump to that section. Sources also support verbatim quote and table-cell anchors so derived numbers inside popovers jump back to their exact source cells.
- **Vendor-neutral.** Codex, Pi, Antigravity, or any ACP agent works as a backend with equal support.
- **Open file format.** Each reading view is a plain JSON file described in [the view format guide](docs/genui/view-format.md). External agents can also write one with `markgogo genui write`.

Three Go packages contain this implementation: [language module](internal/openuilang/), [component catalog](internal/genuikit/), and [native reader](internal/nativegenui/). [ADR 0011](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0011-openui-lang-statements-in-a2ui.md) and [ADR 0018](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/adr/0018-genui-backends-and-orchestrator.md) record the design decisions. [GenUI backends](docs/genui/backends.en.md) explains how to install and sign in to the four backends.

## Everything else

### The editor

The view switch at the top of the document offers `Read`, `Edit`, `Source`, and `GenUI`. Read hides the insertion caret and locks editing to prevent accidental changes while keeping click/drag selection follow-along, copy, link opening, and heading folds. Edit directly in the rendered Edit view, or press `⌘E` to switch between Edit and Source (the Markdown source). All views share one text buffer and one undo history. Saving rewrites only the edited blocks and preserves the original bytes of the rest of the file.

In Read or Edit, press `⌘⇧F` (or click the focus button in the page bar) to toggle Focus Mode and dim surrounding text. Choose Paragraph or Sentence under Settings → Editor → Focus scope.

![Mark Go Go in Read view with Focus Mode dimming surrounding paragraphs around the active passage](docs/images/readme/focus-reading.png)

Edit and Read support heading folds, math, Mermaid diagrams, footnotes, and resizable table columns. The editor stores inline notes as `<!-- note: ... -->` HTML comments inside the Markdown file so any Markdown editor can read them.

### Research panel

This panel is off by default. It opens beside the document to run a local Feynman CLI for literature search, review, writing, and citation checks. Each conversation stays scoped to the workspace and remains open across document switches.

Every edit Feynman suggests appears as a proposal to compare, accept, or reject. One undo step reverts an accepted change. The app uses the existing Feynman CLI configuration and shares its sessions. Read [Feynman setup](docs/feynman.en.md) for configuration details.

![The research panel beside a document showing a proposed edit from Feynman waiting for review](docs/images/readme/feynman-review.png)

### Git checkpoints

This feature is off by default. Save local snapshots of a single document, compare a snapshot with the current text, or restore an earlier version. Inside a Git repository, the app stores snapshots as separate local refs without modifying branches or the index.

### External agents

This feature is off by default. Once the local channel is on, terminal agents such as Codex or Pi can run `markgogo` to read the current workspace, propose edits, create documents, or write a reading view. Proposed edits reach the Markdown file only after approval. The local channel uses a Unix socket in the user data directory, with no network port and no token. Read [External agents and markgogo](docs/external-agents.en.md) for commands and protocol details.

### Workspaces and the 16 Spaces

One window can open multiple folder workspaces. The sidebar lists open documents vertically, and the `⌘K` Command Bar searches documents, files, headings, and commands.

Each workspace can use one of 16 Spaces drawn from traditional Chinese Wu Xing colors. Every Space has a light scheme and a dark scheme to distinguish workspaces.

![The Appearance pane in Settings showing the gallery of 16 Spaces](docs/images/readme/appearance-spaces.png)

| Shortcut | Action |
|---|---|
| `⌘K` or `⌘T` | Open the Command Bar |
| `⌘E` | Switch between Edit and Source (Markdown source) |
| `⌘⇧F` | Toggle Focus Mode in Read or Edit |
| `⌘0` | Hide or show the sidebar |
| `⌥⌘0` | Hide or show the research panel |
| `⌘,` | Open Settings |
| `Ctrl+Tab` | Cycle through recent documents |

## Install

1. Download `mark-go-go-<version>-arm64.dmg` from [Releases](https://github.com/Bayern99/mark-go-go/releases) and drag the app into Applications.
2. Releases are signed with a fixed self-signed certificate and not notarized by Apple, so macOS blocks the first launch of each new download. Open System Settings, go to Privacy & Security, and choose Open Anyway. Do not choose Move to Trash. Each newly downloaded version needs this once. Leave Gatekeeper on.
3. Install and sign in to at least one agent CLI, then choose a backend in Settings. An installed backend may already be preselected; click that backend card again to save it as your choice. See [GenUI backends](docs/genui/backends.en.md).
4. macOS then asks whether to allow access to Documents and Downloads. Choose Allow. Agent CLIs read the project settings they keep in those folders when they start. Mark Go Go does not scan or read other files in Documents and Downloads; it only reads and writes the workspace and documents you open. After an upgrade signed with the same certificate, macOS keeps the existing permission. The first upgrade from an older ad-hoc build, a certificate change, or an agent that opens Desktop or another protected folder may ask again.
5. If you chose Don't Allow, open System Settings → Privacy & Security → Files and Folders → Mark Go Go and turn access back on. You can also add Mark Go Go to Full Disk Access to cover every location at once. If generation stays silent for 90 seconds, the app stops early and points you here.

Open a folder of Markdown files to begin. GenUI is on by default. Signing details are in [macOS signing](docs/macos-signing.md).

## Before starting

- **macOS on Apple silicon only.** Releases ship only for Apple silicon Macs. CI tests the repository on Linux and runs native window and platform checks on macOS. We have not verified the app on physical Linux hardware. Mark Go Go does not support Windows.
- **Local AI CLIs only.** The app provides no model, account, or subscription. Its AI features call locally installed and signed-in CLIs, under each provider's terms for usage and data handling.
- **Local-first document access.** The app does not send documents to any service on its own. Document content goes to the configured local agent only after enabling and invoking GenUI, the research panel, or the local channel. The app downloads remote images referenced in Markdown over HTTPS to display them.
- **No cloud features.** Mark Go Go has no cloud sync, no real-time collaboration, and no account system.
- **Automated checks.** CI runs formatting checks, `mygo vet`, and `-race` tests for every package on each commit. See [docs/acceptance.md](https://github.com/Bayern99/mark-go-go/blob/4a31cd76ab0947a700ef23084969350a6d0d6a25/docs/acceptance.md) for historical acceptance records from a real Mac.

## Run from source

Building from source requires the Go version declared in [go.mod](go.mod) and does not require Node.js.

```sh
go tool mygo dev      # run locally
go tool mygo build    # build a package for the current platform
MARKGOGO_SIGN_IDENTITY="Mark Go Go Local Signing" go tool mygo build
scripts/verify.sh fast ./...  # run formatting, go vet, and everyday tests
scripts/verify.sh     # check formatting and modules, run repository tests, go vet, Staticcheck, mygo vet, build, and the full race suite
```

A source build is ad-hoc signed by default, so macOS asks for folder permission again after every rebuild. To keep the grant, run `scripts/setup-signing.sh` once and set `MARKGOGO_SIGN_IDENTITY`. If you run the executable from Terminal, macOS attributes folder access to Terminal, not to Mark Go Go.

## Documentation

- [DESIGN.md](DESIGN.md) states the interface information principles.
- [docs/macos-signing.md](docs/macos-signing.md) documents the local self-signed certificate and release builds.
- [docs/genui/view-format.md](docs/genui/view-format.md) and [docs/genui/backends.en.md](docs/genui/backends.en.md) document the reading view format and backends.
- [docs/external-agents.en.md](docs/external-agents.en.md) and [docs/feynman.en.md](docs/feynman.en.md) cover external agents and the research panel.
- [CHANGELOG.md](CHANGELOG.md) and [LICENSE](LICENSE) contain the release history and license.
