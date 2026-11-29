package nativeui

import (
	"bytes"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestWindowDecisionMotionFollowsCommandInput(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		keyboard, reduceMotion bool
	}{
		{name: "shortcut", keyboard: true},
		{name: "pointer"},
		{name: "reduced motion", reduceMotion: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := workspace.DocumentInfo{ID: "a", Name: "Draft.md", Conflict: true}
			w := SceneWindow(workspace.WorkspaceSnapshot{Documents: []workspace.DocumentInfo{doc}}, workspace.NavSnapshot{}, nil, "", portrait.DefaultSpace, false)
			tt := ui.NewTesterWith(func(c *ui.Context) {
				ui.Column(c).Fill().Background(portrait.Colors.Paper)
				w.DrawDialog(c)
			}, 640, 500, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: tc.reduceMotion}})
			tt.ClickAt(630, 490)
			w.command(workspace.NativeCommand{ID: doc.ID, Command: "save", Keyboard: tc.keyboard})
			tt.Frame()
			if _, ok := tt.AccessByRole(ui.RoleAlertDialog, "“Draft.md” changed on disk"); !ok {
				t.Fatal("saving the conflicted draft did not open a decision")
			}
			first := tt.Image()
			tt.Advance(16 * time.Millisecond)
			next := tt.Image()
			tt.Advance(48 * time.Millisecond)
			middle := tt.Image()
			tt.Advance(200 * time.Millisecond)
			last := tt.Image()
			if tc.keyboard || tc.reduceMotion {
				if !bytes.Equal(first.Pix, last.Pix) || !bytes.Equal(next.Pix, last.Pix) {
					t.Fatal("the window decision played an opening transition")
				}
			} else {
				a, b, c := first.RGBAAt(630, 490), middle.RGBAAt(630, 490), last.RGBAAt(630, 490)
				if a == b || b == c || a == c {
					t.Fatalf("pointer scrim at start, mid, end = %v, %v, %v; want an intermediate shade", a, b, c)
				}
			}
		})
	}
}
