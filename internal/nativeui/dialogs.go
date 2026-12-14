package nativeui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/export/pandoc"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type windowDialog struct {
	kind, id, root string
	open, busy     bool
	openSig        *ui.Signal[bool]
	pointer        bool
	keys           portrait.KeyTrigger
	mountedIn      *ui.Context
	plan           workspace.ClosePlan
	docs           []workspace.DocumentInfo
	ids            []string
	selected       []bool
	folders        []workspace.NavEntry
	value, dir     string
	valueSig       *ui.Signal[string]
	dirSig         *ui.Signal[string]
	title, body    string
}

func (d *windowDialog) ensureSignals() {
	if d.openSig == nil {
		d.openSig = ui.NewSignal(d.open)
	}
	if d.valueSig == nil {
		d.valueSig = ui.NewSignal(d.value)
	}
	if d.dirSig == nil {
		d.dirSig = ui.NewSignal(d.dir)
	}
}

func isCloseDialog(d *windowDialog) bool {
	return d != nil && strings.HasPrefix(d.kind, "close")
}

func (w *Window) setDialog(d *windowDialog) {
	if d != nil {
		d.ensureSignals()
		d.openSig.Set(d.open)
		d.valueSig.Set(d.value)
		d.dirSig.Set(d.dir)
	}
	w.dialog = d
	if w.dialogSig != nil {
		w.dialogSig.Set(d)
	}
	if w.dialogTick != nil {
		w.dialogTick.Update(func(v uint64) uint64 { return v + 1 })
	}
}

func (w *Window) setClosing(ids []string, closing bool) {
	if w.closing == nil {
		w.closing = map[string]bool{}
	}
	for _, id := range ids {
		if closing {
			w.closing[id] = true
		} else {
			delete(w.closing, id)
		}
	}
}

func (w *Window) cancelDialog() {
	if w.dialog == nil {
		return
	}
	if isCloseDialog(w.dialog) {
		w.setClosing(closeDialogIDs(w.dialog), false)
	}
	w.setDialog(nil)
	w.showNextDialog()
}

func (w *Window) showDialog(d *windowDialog, keyboard bool) {
	d.pointer = !keyboard
	d.keys = portrait.KeyTrigger{}
	d.mountedIn = nil
	if keyboard {
		d.keys.Flip()
	}
	if w.dialog != nil && isCloseDialog(w.dialog) {
		if d.kind == "alert" {
			w.alerts = append(w.alerts, d)
		}
		return
	}
	w.setDialog(d)
}

func (w *Window) showNextDialog() {
	for w.dialog == nil && len(w.alerts) > 0 {
		d := w.alerts[0]
		w.alerts = w.alerts[1:]
		w.setDialog(d)
	}
}

func closeDialogIDs(d *windowDialog) []string {
	if d == nil {
		return nil
	}
	if len(d.ids) > 0 {
		return append([]string(nil), d.ids...)
	}
	if len(d.docs) > 0 {
		ids := make([]string, len(d.docs))
		for i, doc := range d.docs {
			ids[i] = doc.ID
		}
		return ids
	}
	if d.id != "" {
		return []string{d.id}
	}
	return nil
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (w *Window) requestClose(kind, root string, ids []string, keyboard bool) {
	if isCloseDialog(w.dialog) {
		return
	}
	targets := w.closeTargets(kind, root, ids)
	for _, id := range targets {
		if err := w.publish(id, 0); err != nil {
			w.setFailure(err.Error())
			return
		}
	}
	plan, err := w.host.ClosePreflight(w.ctx, targets)
	if err != nil {
		w.setFailure(err.Error())
		return
	}
	if plan.NeedsDecision() {
		w.setClosing(targets, true)
		d := w.closeDecision(kind, root, targets, plan)
		w.showDialog(d, keyboard)
		return
	}
	if len(plan.Silent) == 0 {
		w.performClose(&windowDialog{kind: kind, root: root, id: first(targets), ids: targets})
		return
	}
	w.setClosing(targets, true)
	d := &windowDialog{kind: kind, root: root, id: first(targets), ids: targets, plan: plan, open: true, busy: true, title: "Saving changes…"}
	w.showDialog(d, keyboard)
	go w.commitClose(d, workspace.CloseSelection{Silent: infoIDs(plan.Silent)}, keyboard)
}

func (w *Window) closeTargets(kind, root string, ids []string) []string {
	if kind == "closeDocument" {
		return ids
	}
	targets, err := w.host.CloseTargetIDs(w.ctx, kind, root)
	if err != nil || len(targets) == 0 {
		return ids
	}
	return targets
}

func (w *Window) closeDecision(kind, root string, ids []string, plan workspace.ClosePlan) *windowDialog {
	d := &windowDialog{kind: kind, root: root, id: first(ids), ids: ids, plan: plan, open: true, docs: plan.Prompt, selected: make([]bool, len(plan.Prompt))}
	for i := range d.selected {
		d.selected[i] = true
	}
	if len(plan.Prompt) == 1 {
		d.title = "Save changes to “" + plan.Prompt[0].Name + "”?"
	} else {
		d.title = fmt.Sprintf("Save changes to %d documents?", len(plan.Prompt))
	}
	d.body = "Your changes will be lost if you don't save them."
	return d
}

func (w *Window) performClose(d *windowDialog) {
	w.runDialogAction(d, func() error { _, err := w.closeDocumentTargets(d); return err }, portrait.ToastSpec{})
}

func (w *Window) resolveClose(d *windowDialog, save, keyboard bool) {
	d.busy, d.open = true, true
	w.setDialog(d)
	sel := workspace.SelectClose(d.plan, save, d.selected)
	go w.commitClose(d, sel, keyboard)
}

func (w *Window) commitClose(d *windowDialog, sel workspace.CloseSelection, keyboard bool) {
	unsaved, err := w.host.ResolveClose(w.ctx, sel)
	committed := false
	if err == nil && len(unsaved) == 0 {
		if cerr := w.host.CommitClose(w.ctx, sel); cerr != nil {
			err = cerr
		} else {
			committed = true
		}
	}
	var closeRes workspace.CloseResult
	var closeErr error
	if err == nil && len(unsaved) == 0 {
		closeRes, closeErr = w.closeDocumentTargets(d)
		if committed && (closeRes.Canceled || closeErr != nil) && len(sel.Discard) > 0 {
			w.host.RestoreDirty(w.ctx, sel.Discard)
		}
	}
	w.applyOnDraw(func() {
		w.setClosing(closeDialogIDs(d), false)
		if w.dialog == d {
			w.setDialog(nil)
		}
		d.busy = false
		w.setFailure("")
		if len(unsaved) > 0 {
			w.promoteClose(unsaved, keyboard)
			return
		}
		switch {
		case closeRes.Canceled, errors.Is(err, mygo.ErrCanceled), errors.Is(closeErr, mygo.ErrCanceled):
			w.showNextDialog()
		case err != nil:
			w.showAlert("Could not close", err.Error(), keyboard)
		case closeErr != nil:
			w.showAlert("Could not close", closeErr.Error(), keyboard)
		}
		w.showNextDialog()
	})
}

func (w *Window) promoteClose(unsaved []workspace.DocumentInfo, keyboard bool) {
	if len(unsaved) == 1 {
		doc := unsaved[0]
		switch {
		case doc.Conflict:
			w.openConflict(doc.ID, keyboard)
			return
		case doc.ReadOnly:
			w.openReadOnly(doc.ID, keyboard)
			return
		case doc.Deleted:
			w.openConflict(doc.ID, keyboard)
			return
		}
	}
	var names, reasons []string
	for _, doc := range unsaved {
		names = append(names, "“"+doc.Name+"”")
		if doc.ActionError != "" {
			reasons = append(reasons, doc.ActionError)
		}
	}
	body := "Your changes are still open. Save again from the document, or choose Don't Save to close without them."
	if len(reasons) > 0 {
		body = reasons[0] + ". " + body
	}
	w.showAlert("Could not save "+strings.Join(names, ", "), body, keyboard)
}

func (w *Window) closeDocumentTargets(d *windowDialog) (workspace.CloseResult, error) {
	switch d.kind {
	case "closeDocument":
		return w.host.CloseDocument(w.ctx, d.id)
	case "closeWorkspace":
		return w.host.CloseWorkspace(w.ctx)
	case "closeRoot":
		return w.host.CloseWorkspaceRootIDs(w.ctx, d.root, d.ids)
	}
	return workspace.CloseResult{}, nil
}

func (w *Window) runDialogAction(d *windowDialog, run func() error, success portrait.ToastSpec) {
	ids := closeDialogIDs(d)
	go func() {
		err := run()
		w.applyOnDraw(func() {
			w.setClosing(ids, false)
			if err != nil && !errors.Is(err, mygo.ErrCanceled) {
				w.setFailure(err.Error())
			} else {
				w.setFailure("")
			}
			if err == nil && success.Title != "" {
				w.Notify(success)
			}
			w.showNextDialog()
		})
	}()
}

func (w *Window) requestSave(id string, keyboard bool) {
	doc := w.documentInfo(id)
	if doc.Conflict {
		w.openConflict(id, keyboard)
		return
	}
	if doc.ReadOnly {
		w.openReadOnly(id, keyboard)
		return
	}
	go w.actionDialog("Could not save", keyboard, func() error { return w.host.Save(w.ctx, id) }, portrait.ToastSpec{ID: "save:" + id})
}

func (w *Window) applyOnDraw(fn func()) {
	if w == nil {
		return
	}
	if w.win != nil {
		w.win.Update(fn)
		return
	}
	if w.uiCtx != nil {
		w.uiCtx.Post(fn)
		return
	}
	w.drawMu.Lock()
	w.onDraw = append(w.onDraw, fn)
	w.drawMu.Unlock()
	if w.onDrawTick != nil {
		w.onDrawTick.Update(func(v uint64) uint64 { return v + 1 })
	}
}

func (w *Window) runOnDraw() {
	if w == nil {
		return
	}
	w.drawMu.Lock()
	fns := w.onDraw
	w.onDraw = nil
	w.drawMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

func (w *Window) actionDialog(title string, keyboard bool, run func() error, success portrait.ToastSpec) {
	err := run()
	w.applyOnDraw(func() {
		w.setFailure("")
		switch {
		case err == nil:
			if success.Title != "" {
				w.Notify(success)
			}
		case errors.Is(err, mygo.ErrCanceled):
		case errors.Is(err, workspace.ErrSaveConflict):
			if strings.HasPrefix(success.ID, "save:") {
				w.openConflict(strings.TrimPrefix(success.ID, "save:"), keyboard)
				return
			}
			w.showAlert(title, workspace.ErrSaveConflict.Error(), keyboard)
		case errors.Is(err, workspace.ErrSaveReadOnly):
			if strings.HasPrefix(success.ID, "save:") {
				w.openReadOnly(strings.TrimPrefix(success.ID, "save:"), keyboard)
				return
			}
			w.showAlert(title, workspace.ErrSaveReadOnly.Error(), keyboard)
		default:
			w.showAlert(title, err.Error(), keyboard)
		}
	})
}

func (w *Window) saveConflict(id string, keyboard bool) {
	go w.actionDialog("Could not save the document", keyboard, func() error { return w.host.SaveAnyway(w.ctx, id) }, portrait.ToastSpec{ID: "save:" + id, Tone: w.defaultTones().Success, Title: "Saved"})
}

func (w *Window) documentInfo(id string) workspace.DocumentInfo {
	for _, doc := range w.snapshot.Documents {
		if doc.ID == id {
			return doc
		}
	}
	return workspace.DocumentInfo{ID: id}
}

func (w *Window) openConflict(id string, keyboard bool) {
	doc := w.documentInfo(id)
	w.showDialog(&windowDialog{kind: "conflict", id: id, open: true, title: "“" + doc.Name + "” changed on disk", body: "Save your version over the disk file, or revert to the disk version. Your unsaved text remains open until you choose."}, keyboard)
}

func (w *Window) openReadOnly(id string, keyboard bool) {
	doc := w.documentInfo(id)
	w.showDialog(&windowDialog{kind: "readonly", id: id, open: true, title: "“" + doc.Name + "” is read only", body: "Choose Save As to save your changes to a new file."}, keyboard)
}

func (w *Window) openRename(id string, keyboard bool) {
	doc := w.documentInfo(id)
	name := doc.Name
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	w.showDialog(&windowDialog{kind: "rename", id: id, open: true, value: name, title: "Rename “" + name + "”", dir: fmt.Sprint(utf8.RuneCountInString(stem))}, keyboard)
}

func (w *Window) openRevert(id string, keyboard bool) {
	doc := w.documentInfo(id)
	w.showDialog(&windowDialog{kind: "revert", id: id, open: true, title: "Revert to saved?", body: "Revert “" + doc.Name + "” to the bytes on disk? Unsaved changes will be lost."}, keyboard)
}

func (w *Window) openMove(id string, keyboard bool) {
	doc := w.documentInfo(id)
	w.showDialog(&windowDialog{kind: "move", id: id, open: true, title: "Move “" + doc.Name + "”", body: "Choose a folder in this workspace, or choose another folder.", folders: w.moveFolders()}, keyboard)
}

func (w *Window) moveFolders() []workspace.NavEntry {
	if w.host == nil {
		return w.sceneFolders
	}
	folders, _ := w.host.Folders(w.ctx)
	return folders
}

func (w *Window) chooseMove(d *windowDialog, directory string, keyboard bool) {
	if directory == "" || isCloseDialog(w.dialog) {
		return
	}
	doc := w.documentInfo(d.id)
	target := workspace.MoveTarget(doc, directory)
	if target != "" && !moveSameFile(target, doc.Path) {
		if _, err := os.Lstat(target); err == nil {
			d.kind, d.dir, d.open = "moveReplace", directory, true
			d.title, d.body = "Replace “"+filepath.Base(target)+"”?", "A file with that name already exists in the destination. Replacing it cannot be undone."
			w.showDialog(d, keyboard)
			return
		} else if !errors.Is(err, os.ErrNotExist) {
			w.showAlert("Could not move the document", err.Error(), keyboard)
			return
		}
	}
	w.cancelDialog()
	go w.actionDialog("Could not move the document", keyboard, func() error { return w.host.MoveToFolder(w.ctx, d.id, directory, false) }, portrait.ToastSpec{})
}

func moveSameFile(target, path string) bool {
	if target == "" || path == "" {
		return false
	}
	return filepath.Clean(target) == filepath.Clean(path)
}

func (w *Window) ShowAlert(title, body string) {
	w.showAlert(title, body, false)
}

func (w *Window) showAlert(title, body string, keyboard bool) {
	if w == nil {
		return
	}
	w.showDialog(&windowDialog{kind: "alert", open: true, title: title, body: body}, keyboard)
}

func (w *Window) ShowAlertAsync(title, body string, keyboard bool) {
	if w == nil {
		return
	}
	w.applyOnDraw(func() { w.showAlert(title, body, keyboard) })
}

func (w *Window) OpenFiles(keyboard bool) {
	go func() {
		if err := w.host.OpenFiles(w.ctx); err != nil && !errors.Is(err, mygo.ErrCanceled) {
			w.ShowAlertAsync("Could not open document", err.Error(), keyboard)
		}
	}()
}

func (w *Window) OpenRecentDocument(path string, keyboard bool) {
	go func() {
		if _, err := w.host.Open(w.ctx, path); err != nil {
			w.ShowAlertAsync("Could not open recent document", err.Error(), keyboard)
		}
	}()
}

func (w *Window) mountActiveDialog(d *windowDialog) {
	if d == nil {
		return
	}
	c := ui.Current()
	d.ensureSignals()
	keyboard := d.keys.Live()
	if !keyboard && !d.pointer && d.mountedIn != c {
		c.DisableAnimations()
		keyboard = true
	}
	d.mountedIn = c

	ui.Watch(d.openSig.Get, func(open, prev bool) {
		d.open = open
		if !open && prev && w.dialog == d {
			w.cancelDialog()
		}
	})

	sheetStyle := s.Of(
		s.Padding(portrait.Form.DialogPad),
		s.Gap(portrait.Form.DialogGap),
		portrait.SurfaceStyle(func(tok *portrait.Tokens) portrait.Surface { return tok.Materials.Sheet }),
	)

	switch d.kind {
	case "closeDocument", "closeWorkspace", "closeRoot":
		if d.busy {
			busyOpen := ui.NewSignal(true)
			portrait.DialogShell("close progress", busyOpen, portrait.DialogSpec{
				Label: d.title, Width: portrait.Form.DialogWidth, Role: ui.RoleAlertDialog,
				Glass: true, Keyboard: keyboard, Pointer: d.pointer,
				OnPanel: func(panel ui.Element) { panel.Style(sheetStyle) },
			}, func() {
				ui.Text(d.title).Style(
					portrait.Type.Title.Attr(), s.FontWeight(600),
					portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink }),
					s.Wrap(true),
				)
				ui.Row().Style(s.Gap(portrait.Form.Gap), s.Align(s.Center)).Children(func() {
					portrait.Spinner("Saving changes")
					ui.Text("Saving your changes…").Style(
						portrait.Type.Small.Attr(),
						portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink2 }),
						s.Wrap(true),
					)
				})
			})
			return
		}
		docs := make([]portrait.DecisionDocument, len(d.docs))
		for i, doc := range d.docs {
			docs[i] = portrait.DecisionDocument{ID: doc.ID, Name: doc.Name, Untitled: doc.Path == ""}
		}
		save, discard := "Save", "Don't Save"
		if len(d.docs) > 1 {
			save, discard = "Save Selected", "Discard All"
		} else if len(d.docs) == 1 && d.docs[0].Path == "" {
			save = "Save…"
		}
		portrait.Decision(d.openSig, portrait.DecisionSpec{
			Title: d.title, Keyboard: keyboard, Pointer: d.pointer, Body: d.body,
			Documents: docs, Selected: &d.selected, SaveLabel: save, DiscardLabel: discard, Return: &w.focusReturn,
			OnSave:    func() { w.resolveClose(d, true, c.KeyboardInput()) },
			OnDiscard: func() { w.resolveClose(d, false, c.KeyboardInput()) },
			OnCancel:  w.cancelDialog,
		})
	case "conflict":
		portrait.Decision(d.openSig, portrait.DecisionSpec{
			Title: d.title, Keyboard: keyboard, Pointer: d.pointer, Body: d.body,
			SaveLabel: "Save Anyway", DiscardLabel: "Revert to Disk", Return: &w.focusReturn,
			OnSave: func() {
				w.setDialog(nil)
				go w.actionDialog("Could not save the document", c.KeyboardInput(), func() error { return w.host.SaveAnyway(w.ctx, d.id) }, portrait.ToastSpec{ID: "save:" + d.id, Tone: w.defaultTones().Success, Title: "Saved"})
			},
			OnDiscard: func() {
				w.setDialog(nil)
				w.showDialog(&windowDialog{kind: "revert", id: d.id, open: true, title: "Revert to disk?", body: "Replace your unsaved text with the version on disk? This cannot be undone."}, c.KeyboardInput())
			},
			OnCancel: w.cancelDialog,
		})
	case "readonly":
		portrait.Decision(d.openSig, portrait.DecisionSpec{
			Title: d.title, Keyboard: keyboard, Pointer: d.pointer, Body: d.body,
			SaveLabel: "Save As…", HideDiscard: true, Return: &w.focusReturn,
			OnSave: func() {
				w.setDialog(nil)
				go w.actionDialog("Could not save the document", c.KeyboardInput(), func() error { return w.host.SaveAs(w.ctx, d.id) }, portrait.ToastSpec{ID: "save:" + d.id, Tone: w.defaultTones().Success, Title: "Saved"})
			},
			OnCancel: w.cancelDialog,
		})
	case "rename":
		selectTo, _ := strconv.Atoi(d.dir)
		portrait.Prompt(d.openSig, portrait.PromptSpec{
			Title: d.title, Keyboard: keyboard, Pointer: d.pointer, Label: "File name",
			Value: d.valueSig, SelectTo: selectTo, SubmitLabel: "Rename", Return: &w.focusReturn,
			Validate: func(name string) string {
				if err := workspace.ValidateDocumentName(name); err != nil {
					return err.Error()
				}
				return ""
			},
			OnSubmit: func() {
				name := d.valueSig.Peek()
				d.value = name
				w.setDialog(nil)
				go w.actionDialog("Could not rename the document", c.KeyboardInput(), func() error { return w.host.RenameTo(w.ctx, d.id, name) }, portrait.ToastSpec{})
			},
		})
	case "revert":
		portrait.Confirm(d.openSig, portrait.ConfirmSpec{
			Title: d.title, Keyboard: keyboard, Pointer: d.pointer, Body: d.body,
			ConfirmLabel: "Revert", Return: &w.focusReturn,
			OnConfirm: func() {
				w.setDialog(nil)
				go w.actionDialog("Could not revert the document", c.KeyboardInput(), func() error { return w.host.Revert(w.ctx, d.id) }, portrait.ToastSpec{ID: "restore:" + d.id, Tone: w.defaultTones().Success, Title: "Restored"})
			},
		})
	case "moveReplace":
		portrait.Confirm(d.openSig, portrait.ConfirmSpec{
			Title: d.title, Keyboard: keyboard, Pointer: d.pointer, Body: d.body,
			ConfirmLabel: "Replace", Return: &w.focusReturn,
			OnConfirm: func() {
				w.setDialog(nil)
				go w.actionDialog("Could not move the document", c.KeyboardInput(), func() error { return w.host.MoveToFolder(w.ctx, d.id, d.dir, true) }, portrait.ToastSpec{})
			},
		})
	case "move":
		w.mountMoveDialog(d, keyboard, sheetStyle)
	case "pandoc":
		portrait.DialogShell("pandoc required", d.openSig, portrait.DialogSpec{
			Label: d.title, Width: portrait.Form.DialogWidth, Role: ui.RoleAlertDialog,
			Glass: true, Keyboard: keyboard, Pointer: d.pointer,
			OnPanel: func(panel ui.Element) { panel.Style(sheetStyle) },
		}, func() {
			ui.Text(d.title).Style(
				portrait.Type.Title.Attr(), s.FontWeight(600),
				portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink }),
				s.Wrap(true),
			)
			ui.Text(d.body).Style(
				portrait.Type.Small.Attr(),
				portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink2 }),
				s.Wrap(true), s.Pretty(true),
			)
			if pandoc.InstallCommand != "" {
				ui.Text(pandoc.InstallCommand).Style(
					portrait.Type.Code.Attr(),
					portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink }),
					s.Wrap(true),
				)
			}
			ui.Row().Style(s.Justify(s.End), s.Align(s.Center), s.Gap(portrait.Form.DialogGap), s.Wrap(true)).Children(func() {
				if pandoc.InstallCommand != "" {
					portrait.SecondaryButton("Copy command", "Copy Pandoc install command").OnClick(func() {
						c.WriteClipboard(pandoc.InstallCommand)
					})
				}
				portrait.SecondaryButton("Download page", "Open the Pandoc download page").OnClick(func() {
					c.OpenURL(pandoc.InstallGuideURL)
				})
				portrait.SecondaryButton("Open Settings", "Open Export settings").OnClick(func() {
					d.openSig.Set(false)
					w.OpenSettings("export", c.KeyboardInput())
				})
				portrait.PrimaryButton("Close", "Close Pandoc guidance").OnClick(func() {
					d.openSig.Set(false)
				})
			})
		})
	case "alert":
		portrait.DialogShell("portrait alert", d.openSig, portrait.DialogSpec{
			Label: d.title, Width: portrait.Form.DialogWidth, Role: ui.RoleAlertDialog,
			Glass: true, Keyboard: keyboard, Pointer: d.pointer,
			OnPanel: func(panel ui.Element) { panel.Style(sheetStyle) },
		}, func() {
			ui.Text(d.title).Style(
				portrait.Type.Title.Attr(), s.FontWeight(600),
				portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink }),
				s.Wrap(true),
			)
			ui.ScrollView().Style(s.MaxHeight(portrait.Form.ListMax), s.Width(s.Fill)).Children(func() {
				ui.Text(d.body).Style(
					portrait.Type.Small.Attr(),
					portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink2 }),
					s.Wrap(true),
				)
			})
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				portrait.PrimaryButton("OK", "Dismiss alert").AutoFocus().OnClick(func() {
					d.openSig.Set(false)
				})
			})
		})
	}
}

func (w *Window) mountMoveDialog(d *windowDialog, keyboard bool, sheetStyle s.Attr) {
	c := ui.Current()
	current := filepath.Dir(w.documentInfo(d.id).Path)
	portrait.DialogShell("move document", d.openSig, portrait.DialogSpec{
		Label: d.title, Width: portrait.Form.DialogWidth, Glass: true, Keyboard: keyboard, Pointer: d.pointer,
		OnPanel: func(panel ui.Element) { panel.Style(sheetStyle) },
	}, func() {
		ui.Text(d.title).Style(
			portrait.Type.Title.Attr(), s.FontWeight(600),
			portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink }),
			s.Wrap(true),
		)
		ui.Text(d.body).Style(
			portrait.Type.Small.Attr(),
			portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink2 }),
			s.Wrap(true), s.Pretty(true),
		)
		portrait.RaisedCard().Style(s.Width(s.Fill)).Children(func() {
			ui.ScrollView().Style(s.MaxHeight(portrait.Form.ListMax), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(portrait.Form.PopoverGap), s.Gap(portrait.Form.PopoverGap)).Children(func() {
					row := func(key, path, name string, depth int) {
						isCurrent := moveSameFile(path, current)
						ui.DynamicOn(func() bool { return d.dirSig.Get() == path }, func(selected bool) {
							spec := portrait.ListRowSpec{
								Icon: portrait.IconFolder, Title: name, Label: "Move to " + path,
								Selected: selected, Group: "move destination",
							}
							if isCurrent {
								spec.Trailing = func() {
									portrait.Glyph(portrait.IconCheck, portrait.IconSizes.S, s.Palette.Accent).Style(s.NoShrink(true)).AccessHidden(true)
								}
							}
							b := portrait.ListRow(spec).Key(key)
							if isCurrent {
								b.Description("Current folder")
							}
							if depth > 0 {
								b.Style(s.Margin(0, 0, 0, float32(depth)*portrait.Form.PadX))
							}
							b.OnClick(func() {
								d.dir = path
								d.dirSig.Set(path)
							})
						})
					}
					if w.snapshot.Root != "" {
						row("move-root", w.snapshot.Root, w.snapshot.Name, 0)
					}
					for _, entry := range d.folders {
						row(entry.Path, entry.Path, entry.Name, entry.Depth)
					}
				})
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(portrait.Form.DialogGap)).Children(func() {
			portrait.SecondaryButton("Choose another folder…", "Choose another folder").OnClick(func() {
				kb := c.KeyboardInput()
				go func() {
					directory, err := w.host.ChooseFolder(w.ctx)
					w.applyOnDraw(func() {
						if err == nil {
							w.chooseMove(d, directory, kb)
						} else if !errors.Is(err, mygo.ErrCanceled) {
							w.showAlert("Could not choose a folder", err.Error(), kb)
						}
					})
				}()
			})
			ui.Spacer()
			portrait.SecondaryButton("Cancel", "Cancel move").OnClick(func() {
				d.openSig.Set(false)
			})
			portrait.PrimaryButton("Move", "Move to the chosen folder").
				Disabled(func() bool {
					dir := d.dirSig.Get()
					return dir == "" || moveSameFile(dir, current)
				}).
				OnClick(func() {
					w.chooseMove(d, d.dirSig.Peek(), c.KeyboardInput())
				})
		})
	})
}

func infoIDs(docs []workspace.DocumentInfo) []string {
	ids := make([]string, 0, len(docs))
	for _, doc := range docs {
		ids = append(ids, doc.ID)
	}
	return ids
}
