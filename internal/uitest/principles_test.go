package uitest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type spyTB struct {
	testing.TB
	errors []string
}

func (s *spyTB) Helper() {}

func (s *spyTB) Errorf(format string, args ...any) {
	s.errors = append(s.errors, fmt.Sprintf(format, args...))
}

func (s *spyTB) Fatalf(format string, args ...any) {
	s.errors = append(s.errors, fmt.Sprintf(format, args...))
}

func (s *spyTB) Fatal(args ...any) {
	s.errors = append(s.errors, fmt.Sprint(args...))
}

func TestNoSearchDirsWhenReadyCatchesVisibleAndDisclosedLeaks(t *testing.T) {
	open := false
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
			ui.Text(c, "Ready")
			trigger := ui.ButtonBase(c.Key("disc")).Role(ui.RoleDisclosure).Expanded(open).Label("Details").Height(28)
			if trigger.Clicked() {
				open = !open
				trigger.Expanded(open)
			}
			trigger.Children(func() { ui.Text(c, "Details") })
			if open {
				ui.Text(c, "Searched: /fixture/search-dir-a")
			}
		})
	}, 600, 400)
	app.Frame()

	spy := &spyTB{TB: t}
	NoSearchDirsWhenReady(spy, app, ui.Rect{}, 0, "/fixture/search-dir-a")
	if len(spy.errors) == 0 {
		t.Fatal("expected NoSearchDirsWhenReady to catch search dirs revealed inside a disclosure when ready")
	}
}

func TestHiddenBehindDisclosureVerifiesCollapsedThenExpanded(t *testing.T) {
	open := false
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
			ui.Text(c, "Dependency missing")
			trigger := ui.ButtonBase(c.Key("disc")).Role(ui.RoleDisclosure).Expanded(open).Label("Searched folders").Height(28)
			if trigger.Clicked() {
				open = !open
				trigger.Expanded(open)
			}
			trigger.Children(func() { ui.Text(c, "Searched folders") })
			if open {
				ui.Text(c, "Searched: /fixture/search-dir-a")
				ui.Text(c, "tool --version")
			}
		})
	}, 600, 400)
	app.Frame()

	HiddenBehindDisclosure(t, app, ui.Rect{}, "Searched folders", 0, "/fixture/search-dir-a", "tool --version")

	spy := &spyTB{TB: t}
	HiddenBehindDisclosure(spy, app, ui.Rect{}, "Searched folders", time.Millisecond, "/fixture/search-dir-a")
	if len(spy.errors) == 0 || !strings.Contains(spy.errors[0], "starts expanded") {
		t.Fatalf("expected failure when disclosure starts expanded, got %v", spy.errors)
	}
}

func TestNoRepeatedActionsRequiresContainerScopedAllowlist(t *testing.T) {
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
			for _, name := range []string{"alpha", "beta"} {
				row := ui.Row(c).Role(ui.RoleGroup).Label(name).Height(32).Gap(8)
				row.Children(func() {
					ui.Text(c, name)
					b := ui.ButtonBase(c.Key("rm-"+name)).Label("Remove "+name).Height(28).Padding(0, 8)
					b.Children(func() { ui.Text(c, "Remove") })
				})
			}
		})
	}, 600, 400)
	app.Frame()

	spy := &spyTB{TB: t}
	NoRepeatedActions(spy, app, ui.Rect{})
	if len(spy.errors) == 0 || !strings.Contains(spy.errors[0], `"Remove"`) {
		t.Fatalf("expected repeated button caption Remove to fail without allowlist, got %v", spy.errors)
	}

	globalSpy := &spyTB{TB: t}
	NoRepeatedActions(globalSpy, app, ui.Rect{}, RepeatAllow{Role: ui.RoleButton, Label: "Remove"})
	if len(globalSpy.errors) == 0 {
		t.Fatal("expected containerless global RepeatAllow to be rejected")
	}

	NoRepeatedActions(t, app, ui.Rect{}, RepeatAllow{
		Role:          ui.RoleButton,
		Label:         "Remove",
		ContainerRole: ui.RoleGroup,
		Containers:    []string{"alpha", "beta"},
	})

	dupInSameRow := ui.NewTester(func(c *ui.Context) {
		row := ui.Row(c).Role(ui.RoleGroup).Label("alpha").Height(32).Gap(8)
		row.Children(func() {
			b1 := ui.ButtonBase(c.Key("rm-1")).Label("Remove first").Height(28).Padding(0, 8)
			b1.Children(func() { ui.Text(c, "Remove") })
			b2 := ui.ButtonBase(c.Key("rm-2")).Label("Remove second").Height(28).Padding(0, 8)
			b2.Children(func() { ui.Text(c, "Remove") })
		})
	}, 600, 400)
	dupInSameRow.Frame()

	sameRowSpy := &spyTB{TB: t}
	NoRepeatedActions(sameRowSpy, dupInSameRow, ui.Rect{}, RepeatAllow{
		Role:          ui.RoleButton,
		Label:         "Remove",
		ContainerRole: ui.RoleGroup,
		Containers:    []string{"alpha", "beta"},
	})
	if len(sameRowSpy.errors) == 0 || !strings.Contains(sameRowSpy.errors[0], `within container "alpha"`) {
		t.Fatalf("expected duplicate within same container to fail, got %v", sameRowSpy.errors)
	}
}

func TestNoRepeatedReasonGroupsCatchesEmbeddedAndSynonymReasons(t *testing.T) {
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
			ui.Text(c, "Feynman CLI is not installed").Role(ui.RoleHeading)
			ui.Text(c, "Diagnostics run once resolved: Feynman CLI is not installed.")
		})
	}, 600, 400)
	app.Frame()

	spy := &spyTB{TB: t}
	NoRepeatedReasonGroups(spy, app, ui.Rect{}, []string{"Feynman CLI is not installed"})
	if len(spy.errors) == 0 {
		t.Fatal("expected embedded repeated missing reason to fail")
	}

	synonymApp := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
			ui.Text(c, "No models available").Role(ui.RoleHeading)
			ui.Text(c, "No models yet")
		})
	}, 600, 400)
	synonymApp.Frame()

	synSpy := &spyTB{TB: t}
	NoRepeatedReasonGroups(synSpy, synonymApp, ui.Rect{}, []string{"No models available", "No models yet"})
	if len(synSpy.errors) == 0 {
		t.Fatal("expected synonym empty state + missing reason pair to fail")
	}
}

func TestNoRepeatedActionsIgnoresPrivateUseGlyphsAndChecksIconTextButtons(t *testing.T) {
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
			for _, name := range []string{"Row A", "Row B"} {
				row := ui.Row(c).Role(ui.RoleGroup).Label(name).Height(32).Gap(8)
				row.Children(func() {
					iconOnly := ui.ButtonBase(c.Key("icon-"+name)).Label("Pin "+name).Size(28, 28)
					iconOnly.Children(func() { ui.Text(c, "\ue3d4") })
					withText := ui.ButtonBase(c.Key("copy-"+name)).Label("Copy "+name).Height(28).Padding(0, 8)
					withText.Children(func() {
						ui.Text(c, "\ue1aa")
						ui.Text(c, "Copy")
					})
				})
			}
		})
	}, 600, 400)
	app.Frame()

	spy := &spyTB{TB: t}
	NoRepeatedActions(spy, app, ui.Rect{})
	if len(spy.errors) != 1 || !strings.Contains(spy.errors[0], `"Copy"`) {
		t.Fatalf("expected only repeated Copy text caption to fail (ignoring PUA glyph), got %v", spy.errors)
	}

	NoRepeatedActions(t, app, ui.Rect{}, RepeatAllow{
		Role:          ui.RoleButton,
		Label:         "Copy",
		ContainerRole: ui.RoleGroup,
		Containers:    []string{"Row A", "Row B"},
	})
}
