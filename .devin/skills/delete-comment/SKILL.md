---
name: delete-comment
description: Sweep code comments out of Mark Go Go. Classify every comment as Tautology, Stale, Excuse or Decision Record, delete it, file an issue for each Excuse, move each Decision Record into an ADR, and tighten the comment ratchet. Use when asked to delete, audit or clean up comments, or when the comment ratchet test asks for a sweep.
---

# Delete comments

`AGENTS.md` keeps two kinds of comment in code: tool directives and licences. Everything else goes. Names, types and tests carry intent. Decisions live in `docs/adr/`. Hacks are tracked as issues.

## Scope

- In scope: every file the ratchet test scans. That is Mark Go Go's own Go code, including tests, plus `scripts/`, `internal/pigenui/guard/*.js|*.mjs` and `.github/workflows/*.yml`.
- Out of scope: `third_party/` (vendored MyGo, kept identical to upstream plus the patches in `docs/mygo-document-groups.md`), `testdata/`, `node_modules/`, `web/dist/`, `build/`, generated files (`// Code generated ... DO NOT EDIT.`).
- Kept without asking: Go directives (`//go:`, `//line`, `//nolint`, `//lint:`, `// +build`, `//export`), shebangs, `# shellcheck` and other tool directives, licence and copyright headers.

## Steps

1. Inventory. Run `go test . -run TestCommentRatchet -v` from the repository root. It lists each file and how many comments the baseline still allows there. Pick a slice: one package, or about 150 comments.
2. Classify each comment in the slice. Read the code around it, and `git log -L` when its history matters. Use exactly one label:
   - **Tautology**: says what the next lines already say, by name, type or plain reading. This includes doc comments that restate the identifier ("Foo returns the foo").
   - **Stale**: names code, files, flags, behaviour or issues that no longer exist or no longer behave that way. Check before calling it stale. A reference that is still true is not stale.
   - **Excuse**: explains away a workaround, a known gap, a TODO, a "for now", a "temporary", a "this is a hack because", a deliberate wait or retry that hides a race, or a duplicated path kept to avoid a refactor. The code needs fixing, and the comment lets it stay.
   - **Decision Record**: records a non-obvious choice that a reader cannot recover from the code and that would be wrong to undo. Examples: a constraint from a platform or a framework, a trade-off with a named alternative, an ordering or locking rule, a compatibility promise, or a threshold chosen from measurement.
   When unsure between Tautology and Decision Record, ask: would deleting it let a competent maintainer make a plausible mistake? If yes, it is a Decision Record. When unsure between Decision Record and Excuse, ask: is the constraint the world's, or ours? Ours means Excuse.
3. Act.
   - Tautology, Stale: delete.
   - Excuse: delete, and file one issue per distinct hack with `gh issue create -R Bayern99/mark-go-go`. Title it as the fix ("Replace the polling wait in X with a completion event"). In the body, give the location, the removed comment verbatim and what a fix needs. Label it `needs-triage` (see `docs/agents/triage-labels.md`). Group several comments about the same hack into one issue.
   - Decision Record: delete, and move the decision into the ADR that owns that subsystem. Add it as a short entry under a `## 代码层决定` section: what is decided, why, and the file it governs. Create a new numbered ADR only when no existing ADR covers the subsystem. Follow the language and style of the neighbouring ADRs. No em dashes.
   - If deleting a comment leaves code that cannot be understood, rename or extract instead. Do not reword the comment.
4. Tighten. Run `go test . -run TestCommentRatchet -args -update`. This lowers the baseline in `testdata/comment-baseline.txt`, and it refuses to raise any count. Then run `gofmt -l` on the touched files and the tests for each touched package.
5. Report the counts per label, the issues filed, the ADR sections touched, and the comment lines removed (`git diff --numstat`).

## Never

- Never raise a baseline count, and never add a file to the baseline.
- Never touch `third_party/`.
- Never delete a directive or a licence header.
- Never rewrite a comment into a shorter comment. It is deleted or it moves.
