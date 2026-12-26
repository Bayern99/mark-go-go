package nativeeditor

import (
	"errors"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCopyCodeButtonSkipsEmptyAndFailedWrites(t *testing.T) {
	body := ui.NewSignal("")
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Dynamic(func() {
				copyButton(body.Get(), ui.Element{}, nil)
			})
		})
		portrait.Toasts()
	}, 400, 200)

	app.Frame()
	app.SetClipboard("keep me")
	if err := app.Click("Copy code"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if got := app.Clipboard(); got != "keep me" {
		t.Fatalf("empty code block overwrote clipboard with %q", got)
	}
	if app.HasText("Copied") {
		t.Fatal("empty code block showed Copied toast")
	}

	body.Set("fmt.Println(1)")
	app.SetClipboard(body.Peek())
	app.FailClipboard(errors.New("denied"))
	app.Frame()
	if err := app.Click("Copy code"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	if app.HasText("Copied") {
		t.Fatal("failed clipboard write with identical preexisting text showed Copied toast")
	}

	app.FailClipboard(nil)
	app.SetClipboard("old")
	app.Frame()
	if err := app.Click("Copy code"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	if got := app.Clipboard(); got != body.Peek() {
		t.Fatalf("clipboard = %q, want %q", got, body.Peek())
	}
	if !app.HasText("Copied") {
		t.Fatal("successful code block copy did not show Copied toast")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestExternalCopyMotion(t *testing.T) {
	reduce := ui.NewSignal(false)
	var app *ui.Tester
	app = ui.NewTester(func() {
		ui.Watch(reduce.Get, func(next, _ bool) {
			if next {
				app.SetPreferences(ui.Preferences{ReduceMotion: true})
			}
		})
		copyButton("body", ui.Element{}, nil)
		portrait.Toasts()
	}, 400, 200)
	defer app.Close()
	app.Frame()
	if err := app.Click("Copy code"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	reduce.Set(true)
	app.Frame()
	if app.Clipboard() != "body" {
		t.Fatal("copy failed")
	}
}
