package nativeui

import (
	"maps"
	"slices"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

type PandocState struct {
	Status string
	Detail string
}

type ShellState struct {
	Page              *ui.Signal[workspace.WindowPage]
	Workspace         *ui.Signal[workspace.WorkspaceSnapshot]
	Navigation        *ui.Signal[workspace.NavSnapshot]
	Recents           *ui.Signal[[]workspace.RecentWorkspace]
	Search            *ui.Signal[workspace.NavSearchResult]
	Sections          *ui.Signal[[]workspace.Section]
	Crumbs            *ui.Signal[[]workspace.Crumb]
	DocumentScrollY   *ui.Signal[float32]
	DocumentOffset    *ui.Signal[int]
	HasDocumentOffset *ui.Signal[bool]
	ReturnToGenUI     *ui.Signal[bool]
	Feynman           *ui.Signal[bool]
	Git               *ui.Signal[bool]
	GenUI             *ui.Signal[bool]
	Message           *ui.Signal[string]
	Spaces            *ui.Signal[map[string]string]
	Appearance        *ui.Signal[portrait.Appearance]
	Preferences       *ui.Signal[map[string]string]
	PreferenceFile    *ui.Signal[string]
	Pandoc            *ui.Signal[PandocState]
}

func NewShellState(m Model) *ShellState {
	return &ShellState{
		Page:              ui.NewSignal(m.Workspace.Page),
		Workspace:         ui.NewSignalFunc(cloneWorkspaceSnapshot(m.Workspace), equalWorkspaceSnapshot),
		Navigation:        ui.NewSignalFunc(cloneNavSnapshot(m.Navigation), equalNavSnapshot),
		Recents:           ui.NewSignalFunc(slices.Clone(m.Recents), slices.Equal),
		Search:            ui.NewSignalFunc(cloneSearchResult(m.Search), equalSearchResult),
		Sections:          ui.NewSignalFunc(slices.Clone(m.Sections), slices.Equal),
		Crumbs:            ui.NewSignalFunc(slices.Clone(m.Crumbs), slices.Equal),
		DocumentScrollY:   ui.NewSignal(m.DocumentScrollY),
		DocumentOffset:    ui.NewSignal(m.DocumentOffset),
		HasDocumentOffset: ui.NewSignal(m.HasDocumentOffset),
		ReturnToGenUI:     ui.NewSignal(m.ReturnToGenUI),
		Feynman:           ui.NewSignal(m.Feynman),
		Git:               ui.NewSignal(m.Git),
		GenUI:             ui.NewSignal(m.GenUI),
		Message:           ui.NewSignal(m.Message),
		Spaces:            ui.NewSignalFunc(cloneStringMap(m.Spaces), maps.Equal),
		Appearance:        ui.NewSignal(m.Appearance),
		Preferences:       ui.NewSignalFunc(cloneStringMap(m.Preferences), maps.Equal),
		PreferenceFile:    ui.NewSignal(m.PreferenceFile),
		Pandoc:            ui.NewSignal(PandocState{Status: m.PandocStatus, Detail: m.PandocDetail}),
	}
}

func (st *ShellState) Apply(m Model) {
	st.Appearance.Set(m.Appearance)
	st.Preferences.Set(cloneStringMap(m.Preferences))
	st.PreferenceFile.Set(m.PreferenceFile)
	st.Pandoc.Set(PandocState{Status: m.PandocStatus, Detail: m.PandocDetail})
	st.Feynman.Set(m.Feynman)
	st.Git.Set(m.Git)
	st.GenUI.Set(m.GenUI)
	st.Message.Set(m.Message)
	st.Navigation.Set(cloneNavSnapshot(m.Navigation))
	st.Recents.Set(slices.Clone(m.Recents))
	st.Search.Set(cloneSearchResult(m.Search))
	st.Sections.Set(slices.Clone(m.Sections))
	st.Crumbs.Set(slices.Clone(m.Crumbs))
	st.DocumentScrollY.Set(m.DocumentScrollY)
	st.DocumentOffset.Set(m.DocumentOffset)
	st.HasDocumentOffset.Set(m.HasDocumentOffset)
	st.ReturnToGenUI.Set(m.ReturnToGenUI)
	st.Workspace.Set(cloneWorkspaceSnapshot(m.Workspace))
	st.Page.Set(m.Workspace.Page)
	st.Spaces.Set(cloneStringMap(m.Spaces))
}

func (st *ShellState) Model() Model {
	pandoc := st.Pandoc.Get()
	w := st.Workspace.Get()
	w.Page = st.Page.Get()
	return Model{
		ReturnToGenUI:     st.ReturnToGenUI.Get(),
		DocumentScrollY:   st.DocumentScrollY.Get(),
		DocumentOffset:    st.DocumentOffset.Get(),
		HasDocumentOffset: st.HasDocumentOffset.Get(),
		Crumbs:            st.Crumbs.Get(),
		Workspace:         w,
		Navigation:        st.Navigation.Get(),
		Sections:          st.Sections.Get(),
		Recents:           st.Recents.Get(),
		Search:            st.Search.Get(),
		Feynman:           st.Feynman.Get(),
		Git:               st.Git.Get(),
		GenUI:             st.GenUI.Get(),
		Message:           st.Message.Get(),
		Spaces:            st.Spaces.Get(),
		Appearance:        st.Appearance.Get(),
		Preferences:       st.Preferences.Get(),
		PreferenceFile:    st.PreferenceFile.Get(),
		PandocStatus:      pandoc.Status,
		PandocDetail:      pandoc.Detail,
	}
}

func (st *ShellState) PeekModel() Model {
	pandoc := st.Pandoc.Peek()
	w := st.Workspace.Peek()
	w.Page = st.Page.Peek()
	return Model{
		ReturnToGenUI:     st.ReturnToGenUI.Peek(),
		DocumentScrollY:   st.DocumentScrollY.Peek(),
		DocumentOffset:    st.DocumentOffset.Peek(),
		HasDocumentOffset: st.HasDocumentOffset.Peek(),
		Crumbs:            st.Crumbs.Peek(),
		Workspace:         w,
		Navigation:        st.Navigation.Peek(),
		Sections:          st.Sections.Peek(),
		Recents:           st.Recents.Peek(),
		Search:            st.Search.Peek(),
		Feynman:           st.Feynman.Peek(),
		Git:               st.Git.Peek(),
		GenUI:             st.GenUI.Peek(),
		Message:           st.Message.Peek(),
		Spaces:            st.Spaces.Peek(),
		Appearance:        st.Appearance.Peek(),
		Preferences:       st.Preferences.Peek(),
		PreferenceFile:    st.PreferenceFile.Peek(),
		PandocStatus:      pandoc.Status,
		PandocDetail:      pandoc.Detail,
	}
}

func cloneStringMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	return maps.Clone(src)
}

func cloneWorkspaceSnapshot(w workspace.WorkspaceSnapshot) workspace.WorkspaceSnapshot {
	w.Workspaces = slices.Clone(w.Workspaces)
	w.Documents = slices.Clone(w.Documents)
	return w
}

func equalWorkspaceSnapshot(a, b workspace.WorkspaceSnapshot) bool {
	return a.ID == b.ID &&
		a.Page == b.Page &&
		a.Root == b.Root &&
		a.Name == b.Name &&
		a.Kind == b.Kind &&
		a.ActiveID == b.ActiveID &&
		a.RestoreError == b.RestoreError &&
		a.HomePresentationPending == b.HomePresentationPending &&
		slices.Equal(a.Workspaces, b.Workspaces) &&
		slices.Equal(a.Documents, b.Documents)
}

func cloneNavSnapshot(n workspace.NavSnapshot) workspace.NavSnapshot {
	n.Entries = slices.Clone(n.Entries)
	return n
}

func equalNavSnapshot(a, b workspace.NavSnapshot) bool {
	return a.Root == b.Root &&
		a.Status == b.Status &&
		a.Indexed == b.Indexed &&
		a.Total == b.Total &&
		a.Error == b.Error &&
		a.CollapsedCount == b.CollapsedCount &&
		slices.Equal(a.Entries, b.Entries)
}

func cloneSearchResult(r workspace.NavSearchResult) workspace.NavSearchResult {
	if len(r.Hits) == 0 {
		r.Hits = nil
		return r
	}
	hits := make([]workspace.NavSearchHit, len(r.Hits))
	for i, hit := range r.Hits {
		hit.Headings = slices.Clone(hit.Headings)
		hits[i] = hit
	}
	r.Hits = hits
	return r
}

func equalSearchResult(a, b workspace.NavSearchResult) bool {
	if a.Root != b.Root || a.Query != b.Query || a.Status != b.Status ||
		a.Matched != b.Matched || a.Indexed != b.Indexed || a.Total != b.Total ||
		a.Incomplete != b.Incomplete || len(a.Hits) != len(b.Hits) {
		return false
	}
	for i := range a.Hits {
		ha, hb := a.Hits[i], b.Hits[i]
		if ha.Path != hb.Path || ha.Name != hb.Name || ha.Title != hb.Title ||
			ha.Excerpt != hb.Excerpt || ha.DocumentID != hb.DocumentID ||
			!slices.Equal(ha.Headings, hb.Headings) {
			return false
		}
	}
	return true
}
