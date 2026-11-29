package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/desktop"
	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/egoist/mygo"
)

var (
	ErrSaveConflict          = errors.New("markgogo: the file changed on disk")
	ErrSaveReadOnly          = errors.New("markgogo: the file is read only")
	ErrMoveNeedsConfirmation = errors.New("markgogo: the move destination already exists")
	ErrMoveDestinationOpened = errors.New("markgogo: the move destination is open in another tab")
	ErrDocumentClosed        = errors.New("markgogo: the document is no longer open")
)

const markdownExtension = ".md"

type ClosePlan struct {
	Silent, Prompt []DocumentInfo
}

func (p ClosePlan) NeedsDecision() bool { return len(p.Prompt) > 0 }

func (p ClosePlan) Documents() []DocumentInfo {
	out := make([]DocumentInfo, 0, len(p.Prompt)+len(p.Silent))
	out = append(out, p.Prompt...)
	return append(out, p.Silent...)
}

type CloseSelection struct {
	Silent, Save, Discard []string
}

func SelectClose(plan ClosePlan, save bool, keep []bool) CloseSelection {
	sel := CloseSelection{Silent: infoIDs(plan.Silent)}
	for i, doc := range plan.Prompt {
		if save && (i >= len(keep) || keep[i]) {
			sel.Save = append(sel.Save, doc.ID)
			continue
		}
		sel.Discard = append(sel.Discard, doc.ID)
	}
	return sel
}

func infoIDs(docs []DocumentInfo) []string {
	ids := make([]string, 0, len(docs))
	for _, doc := range docs {
		ids = append(ids, doc.ID)
	}
	return ids
}

func (h *Service) SetAutosave(a mygo.Autosave) {
	h.mu.Lock()
	h.autosave = a
	h.mu.Unlock()
}

func (h *Service) AutosavesInPlace() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.autosave == mygo.AutosaveInPlace
}

func (h *Service) CloseTargetIDs(ctx context.Context, kind, workspaceID string) ([]string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch kind {
	case "closeRoot":
		w := h.workspaceByIDLocked(workspaceID)
		if w == nil {
			return nil, errNoWorkspace
		}
		return slices.Clone(w.tabs), nil
	case "closeDocument":
		if workspaceID == "" {
			return nil, nil
		}
		return []string{workspaceID}, nil
	case "closeWorkspace", "":
		win := desktop.Window(ctx)
		if win == nil {
			return nil, errNoWorkspace
		}
		return h.windowTabsLocked(win), nil
	}
	return nil, nil
}

func (h *Service) windowTabsLocked(win *mygo.Window) []string {
	seenWorkspace, seenDoc := map[string]bool{}, map[string]bool{}
	var ids []string
	collect := func(w *workspace) {
		if w == nil || w.id == "" || seenWorkspace[w.id] {
			return
		}
		seenWorkspace[w.id] = true
		for _, id := range w.tabs {
			if id == "" || seenDoc[id] {
				continue
			}
			seenDoc[id] = true
			ids = append(ids, id)
		}
	}
	for _, id := range h.workspaceOrder {
		if w := h.workspaceByIDLocked(id); w != nil && w.win == win {
			collect(w)
		}
	}
	for _, w := range h.byWindow {
		if w != nil && w.win == win {
			collect(w)
		}
	}
	for _, w := range h.byWorkspace {
		if w != nil && w.win == win {
			collect(w)
		}
	}
	return ids
}

func (h *Service) ClosePreflight(ctx context.Context, ids []string) (ClosePlan, error) {
	var plan ClosePlan
	if len(ids) == 0 {
		w, err := h.workspaceOf(ctx)
		if err != nil {
			return plan, err
		}
		h.mu.Lock()
		ids = slices.Clone(w.tabs)
		h.mu.Unlock()
	}
	for _, id := range ids {
		s, err := h.docSession(id)
		if err != nil {
			continue
		}
		if !s.documentState().Edited {
			continue
		}
		info := h.closeInfo(s)
		if h.autosavesInPlace(info) && !h.changedOnDisk(s) && !h.hasSaveError(s) {
			plan.Silent = append(plan.Silent, info)
			continue
		}
		plan.Prompt = append(plan.Prompt, info)
	}
	return plan, nil
}

func (h *Service) closeInfo(s *docSession) DocumentInfo {
	info := s.info()
	readOnly, deleted := h.fileState(s)
	if readOnly {
		info.ReadOnly = true
	}
	if deleted {
		info.Deleted = true
	}
	return info
}

func (h *Service) noteSaveError(s *docSession, err error) {
	if s == nil {
		return
	}
	msg := ""
	if err != nil && !errors.Is(err, mygo.ErrCanceled) {
		msg = actionMessage(err)
	}
	h.mu.Lock()
	s.saveError = msg
	h.mu.Unlock()
}

func (h *Service) hasSaveError(s *docSession) bool {
	if s == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return s.saveError != ""
}

func (h *Service) fileState(s *docSession) (readOnly, deleted bool) {
	if s == nil {
		return false, false
	}
	path := s.currentPath()
	if path == "" {
		return false, false
	}
	info, err := os.Stat(path)
	if err != nil {
		return false, true
	}
	if s.doc != nil {
		return s.doc.IsReadOnly(), false
	}
	return info.Mode().Perm()&0o200 == 0, false
}

func (h *Service) autosavesInPlace(info DocumentInfo) bool {
	return h.AutosavesInPlace() && info.Path != "" && !info.ReadOnly && !info.Conflict && !info.Deleted
}

func (h *Service) ResolveClose(ctx context.Context, sel CloseSelection) ([]DocumentInfo, error) {
	var unsaved []DocumentInfo
	for _, id := range append(slices.Clone(sel.Silent), sel.Save...) {
		if err := h.SaveForClose(ctx, id); err != nil {
			if errors.Is(err, mygo.ErrCanceled) {
				return unsaved, err
			}
			unsaved = append(unsaved, h.failedInfo(id, err))
		}
	}
	return unsaved, nil
}

func (h *Service) failedInfo(id string, err error) DocumentInfo {
	info := DocumentInfo{ID: id}
	if s, docErr := h.docSession(id); docErr == nil {
		info = h.closeInfo(s)
	}
	if errors.Is(err, ErrSaveConflict) {
		info.Conflict = true
	}
	if errors.Is(err, ErrSaveReadOnly) {
		info.ReadOnly = true
	}
	if info.ActionError == "" {
		info.ActionError = actionMessage(err)
	}
	return info
}

func (h *Service) CommitClose(ctx context.Context, sel CloseSelection) error {
	for _, id := range sel.Discard {
		s, err := h.docSession(id)
		if err != nil {
			return err
		}
		if s.doc != nil {
			s.doc.SetEdited(false)
		} else {
			h.mu.Lock()
			s.edited = false
			h.mu.Unlock()
		}
		h.noteSaveError(s, nil)
		h.noteAction(s, nil)
	}
	return nil
}

func (h *Service) RestoreDirty(ctx context.Context, ids []string) {
	for _, id := range ids {
		s, err := h.docSession(id)
		if err != nil || s.closed {
			continue
		}
		if s.doc != nil {
			s.doc.SetEdited(true)
		} else {
			h.mu.Lock()
			s.edited = true
			h.mu.Unlock()
		}
	}
}

func (h *Service) DiscardDocument(ctx context.Context, documentID string) error {
	return h.CommitClose(ctx, CloseSelection{Discard: []string{documentID}})
}

func (h *Service) SaveAnyway(ctx context.Context, documentID string) error {
	s, err := h.docSession(documentID)
	if err != nil {
		return err
	}
	if err := h.rejectPathChange(s); err != nil {
		return err
	}
	if err := s.doc.SaveAnyway(); err != nil {
		h.noteSaveError(s, err)
		h.noteAction(s, err)
		return err
	}
	h.recordDisk(s)
	h.migrateIfNeeded(s)
	h.noteSaveError(s, nil)
	h.noteAction(s, nil)
	return nil
}

func (h *Service) SaveForClose(ctx context.Context, documentID string) error {
	s, err := h.docSession(documentID)
	if err != nil {
		return err
	}
	state := h.closeInfo(s)
	if state.Path == "" {
		err = h.saveAsDocument(s)
		h.noteSaveError(s, err)
		h.noteAction(s, err)
		return err
	}
	if state.ReadOnly || s.doc != nil && s.doc.IsReadOnly() {
		return ErrSaveReadOnly
	}
	if state.Conflict || state.Deleted || h.changedOnDisk(s) || s.doc != nil && s.doc.HasConflict() {
		return ErrSaveConflict
	}
	if s.doc == nil {
		return ErrDocumentClosed
	}
	return h.SaveAnyway(ctx, documentID)
}

func (h *Service) RenameTo(ctx context.Context, documentID, name string) error {
	s, err := h.docSession(documentID)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if err := ValidateDocumentName(name); err != nil {
		return err
	}
	if err := h.rejectPathChange(s); err != nil {
		return err
	}
	if err := s.doc.Rename(name); err != nil {
		h.noteAction(s, err)
		return err
	}
	h.recordDisk(s)
	h.migrateIfNeeded(s)
	h.noteAction(s, nil)
	return nil
}

func ValidateDocumentName(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("enter a file name")
	case name == "." || name == ".." || strings.ContainsAny(name, `/\\`):
		return fmt.Errorf("the name cannot contain a path separator")
	case !fsutil.MarkdownName(name):
		return fmt.Errorf("use an .md or .markdown extension")
	}
	return nil
}

func MoveTarget(doc DocumentInfo, directory string) string {
	if directory == "" {
		return ""
	}
	name := doc.Name
	if doc.Path != "" {
		return filepath.Join(directory, filepath.Base(doc.Path))
	}
	if name == "" {
		return ""
	}
	return filepath.Join(directory, name+markdownExtension)
}

func (h *Service) MoveToFolder(ctx context.Context, documentID, directory string, replace bool) error {
	s, err := h.docSession(documentID)
	if err != nil {
		return err
	}
	if err := h.rejectPathChange(s); err != nil {
		return err
	}
	if directory == "" {
		return fmt.Errorf("markgogo: choose a folder to move the document into")
	}
	info := s.info()
	target := MoveTarget(info, directory)
	if target == "" {
		return fmt.Errorf("markgogo: the document has no name to move")
	}
	if fsutil.SameFile(target, info.Path) {
		return nil
	}
	displaced := ""
	if existing, statErr := os.Lstat(target); statErr == nil {
		if existing.IsDir() {
			return fmt.Errorf("markgogo: move destination is a folder")
		}
		if !replace {
			return ErrMoveNeedsConfirmation
		}
		if err := h.rejectOpenPath(documentID, target); err != nil {
			return err
		}
		if displaced, err = displaceFile(target); err != nil {
			return err
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	if err := s.doc.MoveTo(directory); err != nil {
		if restoreErr := restoreFile(displaced, target, info.Path == "" || fsutil.SameFile(s.currentPath(), info.Path)); restoreErr != nil {
			err = fmt.Errorf("%w (original destination preserved at %s: %v)", err, displaced, restoreErr)
		}
		h.noteAction(s, err)
		return err
	}
	dropFile(displaced)
	h.recordDisk(s)
	h.migrateIfNeeded(s)
	h.noteAction(s, nil)
	return nil
}

func (h *Service) rejectOpenPath(documentID, target string) error {
	canon := fsutil.CanonicalPath(target)
	h.mu.Lock()
	defer h.mu.Unlock()
	if owner := h.claims[canon]; owner != "" && owner != documentID {
		return ErrMoveDestinationOpened
	}
	for id, sess := range h.byID {
		if id == documentID || sess == nil {
			continue
		}
		if fsutil.SameFile(sess.currentPath(), target) {
			return ErrMoveDestinationOpened
		}
	}
	return nil
}

func displaceFile(path string) (string, error) {
	temp, err := os.CreateTemp(filepath.Dir(path), ".markgogo-replace-*")
	if err != nil {
		return "", err
	}
	name := temp.Name()
	if err := temp.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	if err := os.Rename(path, name); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

func restoreFile(displaced, destination string, sourceIntact bool) error {
	if displaced == "" {
		return nil
	}
	if _, err := os.Lstat(destination); err == nil {
		if !sourceIntact {
			return fmt.Errorf("destination %s is occupied", destination)
		}
		if err := os.Remove(destination); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(displaced, destination)
}

func dropFile(displaced string) {
	if displaced != "" {
		_ = os.Remove(displaced)
	}
}

func (h *Service) ChooseFolder(ctx context.Context) (string, error) {
	w, _ := h.workspaceOf(ctx)
	var parent *mygo.Window
	if w != nil {
		parent = w.win
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: "Move to Folder", ButtonLabel: "Move", Directory: true, CreateDirectories: true})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", mygo.ErrCanceled
	}
	return paths[0], nil
}

func (h *Service) OpenFiles(ctx context.Context) error {
	var parent *mygo.Window
	if w, err := h.workspaceOf(ctx); err == nil && w != nil {
		parent = w.win
	}
	pick := h.OpenFilePanel
	if pick == nil {
		pick = mygo.Dialog.Open
	}
	paths, err := pick(mygo.OpenDialogOptions{Parent: parent, Title: "Open Markdown", Filters: []mygo.FileFilter{{Name: "Markdown Document", Extensions: []string{"md", "markdown"}}}, Multiple: true})
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return mygo.ErrCanceled
	}
	for _, path := range paths {
		if _, err := h.Open(ctx, path); err != nil {
			return err
		}
	}
	return nil
}
