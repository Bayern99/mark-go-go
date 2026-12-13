package nativeui

import (
	"context"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/workspace"
)

func TestNavigationAndSearchFollowUnsavedEdits(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, w := feedbackWorkspace(t, 0600)
	doc := mainActive(w)
	waitForFeedback(t, func() bool {
		nav, err := host.NavSnapshot(w.ctx)
		return err == nil && nav.Status == workspace.IndexReady
	})
	for _, step := range []struct {
		name        string
		apply       func(context.Context, string, string) error
		text, title string
	}{
		{"edit", host.Update, "# Field notes\n\n## Chapter\n", "Field notes"},
		{"insert before heading", host.Update, "# Field notes\n\nA new paragraph.\n\n## Chapter\n", "Field notes"},
		{"flush", host.Flush, "# Renamed\n\n## Chapter\n", "Renamed"},
	} {
		if err := step.apply(w.ctx, doc.ID, step.text); err != nil {
			t.Fatal(err)
		}
		nav, err := host.NavSnapshot(w.ctx)
		if err != nil || len(nav.Entries) != 1 || !nav.Entries[0].Edited || nav.Entries[0].Title != step.title {
			t.Fatalf("%s navigation = %+v, %v", step.name, nav, err)
		}
		result, err := host.SetFilter(w.ctx, "Chapter")
		if err != nil || len(result.Hits) != 1 || len(result.Hits[0].Headings) != 1 || result.Hits[0].Headings[0].Offset != strings.Index(step.text, "## Chapter") {
			t.Fatalf("%s search = %+v, %v", step.name, result, err)
		}
	}
	assertFileText(t, doc.Path, "original")
}
