package nativeui

import (
	"bytes"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/export"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func assertAlertMotion(t *testing.T, dialog *windowDialog, title string, instant bool) {
	t.Helper()
	if err := checkAlertMotion(t, dialog, title, instant); err != nil {
		t.Fatal(err)
	}
}

func checkAlertMotion(t *testing.T, dialog *windowDialog, title string, instant bool) error {
	t.Helper()
	w := newWindow(nil)
	w.setDialog(dialog)
	mounted := ui.NewSignal(false)
	app := ui.NewTester(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill),
			portrait.BackgroundStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Paper }),
		)
		ui.Show(mounted, func() {
			w.DrawDialog()
		})
	}, 640, 480)
	app.Frame()
	mounted.Set(true)
	app.Frame()
	if !app.HasText(title) {
		return fmt.Errorf("alert %q did not open: %v", title, app.Texts())
	}
	first := app.Image()
	app.Advance(32 * time.Millisecond)
	middle := app.Image()
	app.Advance(portrait.Overlays.Scrim.Duration)
	last := app.Image()
	uitest.AssertReactiveClean(t, app)
	if instant {
		if !bytes.Equal(first.Pix, last.Pix) || !bytes.Equal(middle.Pix, last.Pix) {
			return fmt.Errorf("instant alert changed across frames (scrim: %v → %v → %v)", first.RGBAAt(630, 470), middle.RGBAAt(630, 470), last.RGBAAt(630, 470))
		}
		return nil
	}
	a, b, c := first.RGBAAt(630, 470), middle.RGBAAt(630, 470), last.RGBAAt(630, 470)
	if a == b || b == c || a == c {
		return fmt.Errorf("pointer alert scrim skipped its transition: %v → %v → %v", a, b, c)
	}
	return nil
}

func TestExportWarningDetailsAlertFollowsActionInput(t *testing.T) {
	for name, keyboard := range map[string]bool{"keyboard": true, "pointer": false} {
		t.Run(name, func(t *testing.T) {
			w := newWindow(nil)
			w.exportDone(export.Result{Warnings: []string{"Remote image omitted"}}, filepath.Join(t.TempDir(), "Guide.docx"), nil, !keyboard)
			app := ui.NewTester(func() {
				var rev uint64
				ui.Watch(func() uint64 {
					_ = w.toastTick.Get()
					rev++
					return rev
				}, func(_, _ uint64) {
					w.drainToasts()
				})
				portrait.Toasts()
			}, 640, 480)
			app.Frame()
			app.Advance(portrait.Motion.Enter)
			if keyboard {
				app.Key(0, ui.KeyTab)
				app.Key(0, ui.KeyEnter)
			} else if err := app.Click("Details"); err != nil {
				t.Fatal(err)
			}
			uitest.AssertReactiveClean(t, app)
			assertAlertMotion(t, w.activeDialog(), "Export warnings", keyboard)
		})
	}
}
