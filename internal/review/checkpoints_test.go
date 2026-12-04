package review

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type fakeDocLookup struct {
	doc     CheckpointDoc
	err     error
	dataDir string
}

func (f fakeDocLookup) CheckpointDocument(context.Context, string, string) (CheckpointDoc, error) {
	return f.doc, f.err
}

func (f fakeDocLookup) UserDataDir() string {
	return f.dataDir
}

func TestCheckpointHostUsesDocumentLookupSeam(t *testing.T) {
	root := t.TempDir()
	if err := exec.Command("git", "init", "--quiet", root).Run(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "draft.md")
	const text = "# Draft\n\nBody.\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	dirtyHost := NewCheckpointHost(fakeDocLookup{
		doc: CheckpointDoc{WorkspaceRoot: root, Path: path, Content: text, Edited: true},
	})
	if _, err := dirtyHost.Create(context.Background(), "doc-1", path, text, "Initial draft", "user"); err == nil {
		t.Fatal("Create accepted an edited document")
	}

	host := NewCheckpointHost(fakeDocLookup{
		doc: CheckpointDoc{WorkspaceRoot: root, Path: path, Content: text},
	})
	created, err := host.Create(context.Background(), "doc-1", path, text, "Before Feynman edit", "feynman")
	if err != nil || len(created.Checkpoints) != 1 {
		t.Fatalf("Create = %v, %v; want 1 checkpoint", created, err)
	}
	if created.Checkpoint.Label != "Before Feynman edit" || created.Checkpoint.Source != "feynman" || created.Checkpoint.Backend != "git" || created.Checkpoint.CreatedAt <= 0 {
		t.Fatalf("Create metadata = %+v; want label/source/backend/createdAt", created.Checkpoint)
	}
	listed, err := host.List(context.Background(), "doc-1", path)
	if err != nil || len(listed) != 1 || listed[0] != created.Checkpoint {
		t.Fatalf("List = %+v, %v; want [%+v]", listed, err, created.Checkpoint)
	}
	got, err := host.Read(context.Background(), "doc-1", path, created.Checkpoint.ID)
	if err != nil || got != text {
		t.Fatalf("Read = %q, %v; want %q", got, err, text)
	}
}

func TestGitCheckpointSupportsLabelsProvenanceAndLegacyRawBlobs(t *testing.T) {
	root := t.TempDir()
	if err := exec.Command("git", "init", "--quiet", root).Run(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "notes.md")
	const legacyText = "# Legacy\n\nRaw blob content.\n"
	if err := os.WriteFile(path, []byte(legacyText), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	doc, err := openCheckpointFile(ctx, root, path, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	legacyOID, err := checkpointGit(ctx, root, legacyText, "hash-object", "-w", "--no-filters", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	const legacyID = "1700000000000000"
	if _, err := checkpointGit(ctx, root, "", "update-ref", "--no-deref", doc.prefix+legacyID, strings.TrimSpace(legacyOID), ""); err != nil {
		t.Fatal(err)
	}

	const updatedText = "# Updated\n\nWith provenance.\n"
	if err := os.WriteFile(path, []byte(updatedText), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := doc.create(ctx, updatedText, "Before MCP edit", "mcp"); err != nil {
		t.Fatal(err)
	}

	checkpoints, err := doc.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(checkpoints) != 2 {
		t.Fatalf("len(checkpoints) = %d; want 2", len(checkpoints))
	}
	if checkpoints[0].Label != "Before MCP edit" || checkpoints[0].Source != "mcp" || checkpoints[0].Backend != "git" {
		t.Fatalf("newest checkpoint = %+v; want label 'Before MCP edit', source 'mcp', backend 'git'", checkpoints[0])
	}
	if checkpoints[1].ID != legacyID || checkpoints[1].Label != "" || checkpoints[1].Source != "user" || checkpoints[1].Backend != "git" || checkpoints[1].CreatedAt != 1700000000000 {
		t.Fatalf("legacy checkpoint = %+v; want backward-compatible metadata", checkpoints[1])
	}

	gotNewest, err := doc.read(ctx, checkpoints[0].ID)
	if err != nil || gotNewest != updatedText {
		t.Fatalf("read newest = %q, %v; want %q", gotNewest, err, updatedText)
	}
	gotLegacy, err := doc.read(ctx, legacyID)
	if err != nil || gotLegacy != legacyText {
		t.Fatalf("read legacy = %q, %v; want %q", gotLegacy, err, legacyText)
	}

	const lookalike = `{"markgogoCheckpoint":"markgogo-checkpoint-v1","content":"Document text, not metadata."}` + "\n"
	const lookalikeID = "1700000000000001"
	oid, err := checkpointGit(ctx, root, lookalike, "hash-object", "-w", "--no-filters", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checkpointGit(ctx, root, "", "update-ref", "--no-deref", doc.prefix+lookalikeID, strings.TrimSpace(oid), ""); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadCheckpoint(ctx, root, path, lookalikeID, t.TempDir()); err != nil || got != lookalike {
		t.Fatalf("legacy lookalike was not read verbatim: %q, %v", got, err)
	}
}

func TestDocumentCheckpointPreservesContentsBranchAndStaging(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "core.hooksPath=/dev/null", "-c", "user.name=Test", "-c", "user.email=test@example.invalid"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "--quiet")
	write("draft.md", "committed\n")
	write("notes.md", "other\n")
	git("add", ".")
	git("commit", "-qm", "first")
	write("draft.md", "previously staged\n")
	write("notes.md", "unrelated staging\n")
	git("add", ".")
	const first = "saved draft\r\n\r\n"
	write("draft.md", first)
	head, index, status := git("rev-parse", "HEAD"), git("ls-files", "--stage"), git("status", "--porcelain")
	ctx := context.Background()
	doc, err := openCheckpointFile(ctx, root, filepath.Join(root, "draft.md"), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := doc.create(ctx, first, "", "user"); err != nil {
		t.Fatal(err)
	}
	versions, err := doc.list(ctx)
	if err != nil || len(versions) != 1 {
		t.Fatalf("history %v: %v", versions, err)
	}
	write("draft.md", "later\n")
	if _, _, err := doc.create(ctx, first, "", "user"); err == nil {
		t.Fatal("checkpoint accepted a stale document buffer")
	}
	if _, _, err := doc.create(ctx, "later\n", "Second save", "user"); err != nil {
		t.Fatal(err)
	}
	restored, err := doc.read(ctx, versions[0].ID)
	if err != nil || restored != first {
		t.Fatalf("read historical bytes %q: %v", restored, err)
	}
	current, err := os.ReadFile(filepath.Join(root, "draft.md"))
	if err != nil || string(current) != "later\n" || git("rev-parse", "HEAD") != head || git("ls-files", "--stage") != index || git("status", "--porcelain") != status {
		t.Fatal("checkpoint or preview changed the current file, branch, or staging")
	}
}

func TestCheckpointInNewRepositoryGuardsIgnoredAndReplacedDocuments(t *testing.T) {
	root := t.TempDir()
	if err := exec.Command("git", "init", "--quiet", root).Run(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for name, value := range map[string]string{".gitignore": "Research/\n", "draft.md": "new\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ignored := filepath.Join(root, "Research", "paper.md")
	if err := os.Mkdir(filepath.Dir(ignored), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ignored, []byte("new\n"), 0600); err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	if _, err := openCheckpointFile(ctx, root, ignored, dataDir); err == nil {
		t.Fatal("offered to record a Git-ignored document")
	}
	path := filepath.Join(root, "draft.md")
	doc, err := openCheckpointFile(ctx, root, path, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := doc.create(ctx, "new\n", "", ""); err != nil {
		t.Fatal("explicit checkpoint of an untracked document:", err)
	}
	if _, err := doc.read(ctx, "../../heads/main"); err == nil {
		t.Fatal("accepted a revision outside this document's checkpoints")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(ignored, path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := doc.create(ctx, "new\n", "", ""); err == nil {
		t.Fatal("recorded a document replaced by a symlink")
	}
}

func TestGitIgnoreRuleCoversExistingDocumentCheckpoints(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	if err := exec.Command("git", "init", "--quiet", root).Run(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "paper.md")
	if err := os.WriteFile(path, []byte("paper"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("git", "-C", root, "add", "paper.md").Run(); err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	doc, err := openCheckpointFile(ctx, root, path, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := doc.create(ctx, "paper", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("paper.md\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openCheckpointFile(ctx, root, path, dataDir); err == nil {
		t.Fatal("plugin exposed checkpoints of a document now covered by ignore rules")
	}
}

func TestLocalCheckpointRemainsReadableAfterGitInit(t *testing.T) {
	root, data := t.TempDir(), t.TempDir()
	path := filepath.Join(root, "draft.md")
	const initial = "# Initial\n"
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	lookup := &fakeDocLookup{dataDir: data, doc: CheckpointDoc{WorkspaceRoot: root, Path: path, Content: initial}}
	host := NewCheckpointHost(lookup)
	old, err := host.Create(ctx, "doc", path, initial, "Before init", "user")
	if err != nil || len(old.Checkpoints) != 1 {
		t.Fatalf("local create: %+v, %v", old, err)
	}
	if out, err := exec.Command("git", "init", "--quiet", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %s: %v", out, err)
	}
	const edited = "# Initial\n\nEdited after the first commit.\n"
	if err := os.WriteFile(path, []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	lookup.doc.Content = edited
	current, err := host.Create(ctx, "doc", path, edited, "After init", "user")
	if err != nil || len(current.Checkpoints) != 2 || current.Checkpoints[0].Backend != "git" || current.Checkpoints[1] != old.Checkpoint {
		t.Fatalf("expected Git and earlier local snapshots: %+v, %v", current, err)
	}
	if text, err := host.Read(ctx, "doc", path, old.Checkpoint.ID); err != nil || text != initial {
		t.Fatalf("read earlier local snapshot: %q, %v", text, err)
	}
}

func TestNonGitCheckpointFallbackAndCapAtFiftyEntries(t *testing.T) {
	root := t.TempDir()
	dataDir := t.TempDir()
	path := filepath.Join(root, "draft.md")
	const v1 = "# Non-Git Draft\n\nFirst revision.\n"
	if err := os.WriteFile(path, []byte(v1), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	lookup := &fakeDocLookup{
		dataDir: dataDir,
		doc:     CheckpointDoc{WorkspaceRoot: root, Path: path, Content: v1},
	}
	host := NewCheckpointHost(lookup)

	initial, err := host.List(ctx, "doc-non-git", path)
	if err != nil || len(initial) != 0 {
		t.Fatalf("initial List = %+v, %v; want empty slice", initial, err)
	}

	afterV1, err := host.Create(ctx, "doc-non-git", path, v1, "Initial snapshot", "user")
	if err != nil || len(afterV1.Checkpoints) != 1 || !afterV1.Created {
		t.Fatalf("Create v1 = %+v, %v; want 1 checkpoint", afterV1, err)
	}
	if afterV1.Checkpoint.Label != "Initial snapshot" || afterV1.Checkpoint.Source != "user" || afterV1.Checkpoint.Backend != "local" {
		t.Fatalf("v1 metadata = %+v; want local snapshot metadata", afterV1.Checkpoint)
	}

	wsEntries, err := os.ReadDir(root)
	if err != nil || len(wsEntries) != 1 || wsEntries[0].Name() != "draft.md" {
		t.Fatalf("workspace entries = %v, %v; want only draft.md", wsEntries, err)
	}

	const v2 = "# Non-Git Draft\n\nSecond revision.\n"
	if err := os.WriteFile(path, []byte(v2), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := host.Create(ctx, "doc-non-git", path, v1, "Stale", "user"); err == nil {
		t.Fatal("Create accepted stale buffer when on-disk file had changed")
	}

	lookup.doc.Content = v2
	afterV2, err := host.Create(ctx, "doc-non-git", path, v2, "Before Feynman edit", "feynman")
	if err != nil || len(afterV2.Checkpoints) != 2 {
		t.Fatalf("Create v2 = %+v, %v; want 2 checkpoints", afterV2, err)
	}
	if afterV2.Checkpoint.Label != "Before Feynman edit" || afterV2.Checkpoint.Source != "feynman" || afterV2.Checkpoint.Backend != "local" {
		t.Fatalf("v2 metadata = %+v", afterV2.Checkpoint)
	}
	if afterV2.Checkpoints[1].ID != afterV1.Checkpoint.ID {
		t.Fatalf("expected newest-first ordering, got %+v", afterV2.Checkpoints)
	}

	gotV1, err := host.Read(ctx, "doc-non-git", path, afterV1.Checkpoint.ID)
	if err != nil || gotV1 != v1 {
		t.Fatalf("Read v1 = %q, %v; want %q", gotV1, err, v1)
	}
	gotV2, err := host.Read(ctx, "doc-non-git", path, afterV2.Checkpoint.ID)
	if err != nil || gotV2 != v2 {
		t.Fatalf("Read v2 = %q, %v; want %q", gotV2, err, v2)
	}

	checkpointsRoot := filepath.Join(dataDir, "checkpoints")
	docDirs, err := os.ReadDir(checkpointsRoot)
	if err != nil || len(docDirs) != 1 {
		t.Fatalf("checkpointsRoot dirs = %v, %v; want 1 docKey dir", docDirs, err)
	}
	docDir := filepath.Join(checkpointsRoot, docDirs[0].Name())
	if _, err := os.Stat(filepath.Join(docDir, "index.json")); err != nil {
		t.Fatalf("expected index.json in %s: %v", docDir, err)
	}

	allIDs := []string{afterV1.Checkpoint.ID, afterV2.Checkpoint.ID}
	for i := 3; i <= 55; i++ {
		body := fmt.Sprintf("# Revision %d\n", i)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		lookup.doc.Content = body
		list, err := host.Create(ctx, "doc-non-git", path, body, fmt.Sprintf("Rev %d", i), "mcp")
		if err != nil {
			t.Fatalf("Create #%d: %v", i, err)
		}
		allIDs = append(allIDs, list.Checkpoint.ID)
	}

	capped, err := host.List(ctx, "doc-non-git", path)
	if err != nil {
		t.Fatal(err)
	}
	if len(capped) != 50 {
		t.Fatalf("len(capped) = %d; want 50", len(capped))
	}
	if capped[0].Label != "Rev 55" || capped[49].Label != "Rev 6" {
		t.Fatalf("capped range = [%s .. %s]; want [Rev 55 .. Rev 6]", capped[0].Label, capped[49].Label)
	}
	for _, prunedID := range allIDs[:5] {
		if _, err := host.Read(ctx, "doc-non-git", path, prunedID); err == nil {
			t.Fatalf("expected pruned checkpoint %s to be unavailable", prunedID)
		}
	}
	gotOldestRetained, err := host.Read(ctx, "doc-non-git", path, capped[49].ID)
	if err != nil || gotOldestRetained != "# Revision 6\n" {
		t.Fatalf("Read oldest retained = %q, %v; want %q", gotOldestRetained, err, "# Revision 6\n")
	}
	gotNewestRetained, err := host.Read(ctx, "doc-non-git", path, capped[0].ID)
	if err != nil || gotNewestRetained != "# Revision 55\n" {
		t.Fatalf("Read newest retained = %q, %v; want %q", gotNewestRetained, err, "# Revision 55\n")
	}
}

func TestCheckpointsRecordTheContentHashAndLeaveOlderSnapshotsAlone(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if err := exec.Command("git", "init", "--quiet", root).Run(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "notes.md")
	const text = "# Notes\n\nHashed body.\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	host := NewCheckpointHost(&fakeDocLookup{dataDir: t.TempDir(), doc: CheckpointDoc{WorkspaceRoot: root, Path: path, Content: text}})
	created, err := host.Create(ctx, "doc", path, text, "Hashed", "user")
	if err != nil || created.Checkpoint.ContentHash != ContentHash(text) {
		t.Fatalf("Create = %+v, %v; want the content hash", created, err)
	}
	listed, err := host.List(ctx, "doc", path)
	if err != nil || len(listed) != 1 || listed[0].ContentHash != ContentHash(text) {
		t.Fatalf("List = %+v, %v; want the stored hash", listed, err)
	}

	const legacyID = "1700000000000000"
	const legacyText = "Older body.\n"
	legacy, err := json.Marshal(checkpointPayload{Format: checkpointPayloadFormat, ID: legacyID, CreatedAt: createdAtFromID(legacyID), Label: "Legacy", Content: legacyText})
	if err != nil {
		t.Fatal(err)
	}
	file, err := openCheckpointFile(ctx, root, path, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	object, err := checkpointGit(ctx, root, string(legacy), "hash-object", "-w", "--no-filters", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checkpointGit(ctx, root, "", "update-ref", "--no-deref", file.prefix+legacyID, strings.TrimSpace(object), ""); err != nil {
		t.Fatal(err)
	}
	listed, err = host.List(ctx, "doc", path)
	if err != nil || len(listed) != 2 {
		t.Fatalf("List with the older payload = %+v, %v; want both snapshots", listed, err)
	}
	if listed[1].ID != legacyID || listed[1].ContentHash != "" {
		t.Fatalf("older payload = %+v; want it listed without a content hash", listed[1])
	}
	diffs, err := host.DiffStats(ctx, "doc", path, text)
	if err != nil {
		t.Fatal(err)
	}
	if diffs[created.Checkpoint.ID] != (CheckpointDiff{Identical: true}) {
		t.Fatalf("hashed snapshot diff = %+v; want it marked identical without reading", diffs[created.Checkpoint.ID])
	}
	if diffs[legacyID] != (CheckpointDiff{Added: 1, Removed: 3}) {
		t.Fatalf("older payload diff = %+v; want the read comparison against the current text", diffs[legacyID])
	}

	localRoot, localData := t.TempDir(), t.TempDir()
	localPath := filepath.Join(localRoot, "draft.md")
	const localText = "# Local\n\nBody.\n"
	if err := os.WriteFile(localPath, []byte(localText), 0o600); err != nil {
		t.Fatal(err)
	}
	localHost := NewCheckpointHost(&fakeDocLookup{dataDir: localData, doc: CheckpointDoc{WorkspaceRoot: localRoot, Path: localPath, Content: localText}})
	if local, err := localHost.Create(ctx, "doc", localPath, localText, "Local", "user"); err != nil || local.Checkpoint.ContentHash != ContentHash(localText) {
		t.Fatalf("local Create = %+v, %v; want the content hash", local, err)
	}
	dirs, err := os.ReadDir(filepath.Join(localData, "checkpoints"))
	if err != nil || len(dirs) != 1 {
		t.Fatalf("checkpoint directories = %v, %v; want one document", dirs, err)
	}
	indexPath := filepath.Join(localData, "checkpoints", dirs[0].Name(), "index.json")
	index, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	var entries []Checkpoint
	if err := json.Unmarshal(index, &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ContentHash != ContentHash(localText) {
		t.Fatalf("local index = %+v; want the stored content hash", entries)
	}
	entries[0].ContentHash = ""
	olderIndex, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(indexPath, olderIndex, 0o600); err != nil {
		t.Fatal(err)
	}
	listedLocal, err := localHost.List(ctx, "doc", localPath)
	if err != nil || len(listedLocal) != 1 || listedLocal[0].ContentHash != "" {
		t.Fatalf("List of an index without hashes = %+v, %v; want it left without one", listedLocal, err)
	}
	if after, err := os.ReadFile(indexPath); err != nil || string(after) != string(olderIndex) {
		t.Fatalf("List rewrote the older index: %q, %v", after, err)
	}
}

func TestCheckpointDiffStatsReportChangesAgainstTheCurrentText(t *testing.T) {
	root, dataDir := t.TempDir(), t.TempDir()
	path := filepath.Join(root, "draft.md")
	ctx := context.Background()
	const current = "One\nTwo\nThree\n"
	const shorter = "One\nThree\n"
	const longer = "One\nTwo\nThree\nFour\nFive\n"
	lookup := &fakeDocLookup{dataDir: dataDir, doc: CheckpointDoc{WorkspaceRoot: root, Path: path}}
	host := NewCheckpointHost(lookup)
	create := func(text, label string) CheckpointCreation {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		lookup.doc.Content = text
		creation, err := host.Create(ctx, "doc", path, text, label, "user")
		if err != nil {
			t.Fatal(err)
		}
		return creation
	}
	shorterSnapshot := create(shorter, "Two lines")
	longerSnapshot := create(longer, "Five lines")
	sameSnapshot := create(current, "Current")

	diffs, err := host.DiffStats(ctx, "doc", path, current)
	if err != nil {
		t.Fatal(err)
	}
	if len(diffs) != 3 {
		t.Fatalf("diffs = %+v; want one entry per snapshot", diffs)
	}
	if diffs[sameSnapshot.Checkpoint.ID] != (CheckpointDiff{Identical: true}) {
		t.Fatalf("same snapshot = %+v; want it marked identical", diffs[sameSnapshot.Checkpoint.ID])
	}
	if diffs[shorterSnapshot.Checkpoint.ID] != (CheckpointDiff{Removed: 1}) {
		t.Fatalf("shorter snapshot = %+v; want one removed line", diffs[shorterSnapshot.Checkpoint.ID])
	}
	if diffs[longerSnapshot.Checkpoint.ID] != (CheckpointDiff{Added: 2}) {
		t.Fatalf("longer snapshot = %+v; want two added lines", diffs[longerSnapshot.Checkpoint.ID])
	}
}

func TestCreatingTheSameTextAgainReusesTheNewestCheckpoint(t *testing.T) {
	root := t.TempDir()
	if err := exec.Command("git", "init", "--quiet", root).Run(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "draft.md")
	const text = "# Draft\n\nBody.\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	lookup := &fakeDocLookup{doc: CheckpointDoc{WorkspaceRoot: root, Path: path, Content: text}}
	host := NewCheckpointHost(lookup)

	first, err := host.Create(ctx, "doc", path, text, "Before edits", "user")
	if err != nil || !first.Created || len(first.Checkpoints) != 1 {
		t.Fatalf("first Create = %+v, %v; want one new checkpoint", first, err)
	}

	repeated, err := host.Create(ctx, "doc", path, text, "Another label", "mcp")
	if err != nil {
		t.Fatal(err)
	}
	if repeated.Created {
		t.Fatal("saving the same text again wrote a second snapshot")
	}
	if repeated.Checkpoint.ID != first.Checkpoint.ID || repeated.Checkpoint.Label != "Before edits" || repeated.Checkpoint.Source != "user" {
		t.Fatalf("reused checkpoint = %+v; want the first one unchanged", repeated.Checkpoint)
	}
	if len(repeated.Checkpoints) != 1 {
		t.Fatalf("checkpoints after the repeated save = %d; want 1", len(repeated.Checkpoints))
	}

	for range 55 {
		if _, err := host.Create(ctx, "doc", path, text, "Again", "user"); err != nil {
			t.Fatal(err)
		}
	}
	capped, err := host.List(ctx, "doc", path)
	if err != nil || len(capped) != 1 {
		t.Fatalf("List after 56 identical saves = %+v, %v; want the one snapshot", capped, err)
	}

	changed := text + "\n"
	if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	lookup.doc.Content = changed
	next, err := host.Create(ctx, "doc", path, changed, "Trailing line", "user")
	if err != nil || !next.Created || len(next.Checkpoints) != 2 {
		t.Fatalf("Create with a trailing line = %+v, %v; want a second snapshot", next, err)
	}
	if next.Checkpoint.ID == first.Checkpoint.ID || next.Checkpoints[0].ID != next.Checkpoint.ID {
		t.Fatalf("new snapshot = %+v; want a new id at the top", next.Checkpoints)
	}
}

func TestCreateCheckpointReusesTheNewestLocalSnapshot(t *testing.T) {
	root, dataDir := t.TempDir(), t.TempDir()
	path := filepath.Join(root, "draft.md")
	const text = "# Non-Git Draft\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	first, err := CreateCheckpoint(ctx, root, path, text, "Before edits", "mcp", dataDir)
	if err != nil || !first.Created || len(first.Checkpoints) != 1 || first.Checkpoint.Backend != "local" {
		t.Fatalf("first CreateCheckpoint = %+v, %v; want one new local snapshot", first, err)
	}
	repeated, err := CreateCheckpoint(ctx, root, path, text, "Again", "mcp", dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if repeated.Created || repeated.Checkpoint.ID != first.Checkpoint.ID || len(repeated.Checkpoints) != 1 {
		t.Fatalf("repeated CreateCheckpoint = %+v, %v; want the first snapshot reused", repeated, err)
	}
	if got, err := ReadCheckpoint(ctx, root, path, repeated.Checkpoint.ID, dataDir); err != nil || got != text {
		t.Fatalf("Read of the reused checkpoint = %q, %v; want %q", got, err, text)
	}
}
