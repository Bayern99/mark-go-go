package uitest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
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
	open := ui.NewSignal(false)
	app := ui.NewTester(func() {
		ui.Column().Style(s.Size(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
			ui.Text("Ready")
			ui.ButtonBase().Key("disc").Role(ui.RoleDisclosure).Expanded(open).Label("Details").Style(s.Height(28)).OnClick(func() {
				open.Set(!open.Get())
			}).Children(func() { ui.Text("Details") })
			ui.Show(open, func() {
				ui.Text("Searched: /fixture/search-dir-a")
			})
		})
	}, 600, 400)
	defer app.Close()
	app.Frame()

	spy := &spyTB{TB: t}
	NoSearchDirsWhenReady(spy, app, ui.Rect{}, 0, "/fixture/search-dir-a")
	if len(spy.errors) == 0 {
		t.Fatal("expected NoSearchDirsWhenReady to catch search dirs revealed inside a disclosure when ready")
	}
	AssertReactiveClean(t, app)
}

func TestHiddenBehindDisclosureVerifiesCollapsedThenExpanded(t *testing.T) {
	open := ui.NewSignal(false)
	app := ui.NewTester(func() {
		ui.Column().Style(s.Size(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
			ui.Text("Dependency missing")
			ui.ButtonBase().Key("disc").Role(ui.RoleDisclosure).Expanded(open).Label("Searched folders").Style(s.Height(28)).OnClick(func() {
				open.Set(!open.Get())
			}).Children(func() { ui.Text("Searched folders") })
			ui.Show(open, func() {
				ui.Text("Searched: /fixture/search-dir-a")
				ui.Text("tool --version")
			})
		})
	}, 600, 400)
	defer app.Close()
	app.Frame()

	HiddenBehindDisclosure(t, app, ui.Rect{}, "Searched folders", 0, "/fixture/search-dir-a", "tool --version")

	spy := &spyTB{TB: t}
	HiddenBehindDisclosure(spy, app, ui.Rect{}, "Searched folders", time.Millisecond, "/fixture/search-dir-a")
	if len(spy.errors) == 0 || !strings.Contains(spy.errors[0], "starts expanded") {
		t.Fatalf("expected failure when disclosure starts expanded, got %v", spy.errors)
	}
	AssertReactiveClean(t, app)
}

func TestNoRepeatedActionsRequiresContainerScopedAllowlist(t *testing.T) {
	app := ui.NewTester(func() {
		ui.Column().Style(s.Size(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
			for _, name := range []string{"alpha", "beta"} {
				ui.Row().Role(ui.RoleGroup).Label(name).Style(s.Height(32), s.Gap(8)).Children(func() {
					ui.Text(name)
					ui.ButtonBase().Key("rm-"+name).Label("Remove "+name).Style(s.Height(28), s.Padding(0, 8)).Children(func() {
						ui.Text("Remove")
					})
				})
			}
		})
	}, 600, 400)
	defer app.Close()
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

	missingRoleSpy := &spyTB{TB: t}
	NoRepeatedActions(missingRoleSpy, app, ui.Rect{}, RepeatAllow{
		Label:         "Remove",
		ContainerRole: ui.RoleGroup,
		Containers:    []string{"alpha", "beta"},
	})
	if len(missingRoleSpy.errors) == 0 {
		t.Fatal("expected RepeatAllow without explicit control Role to be rejected")
	}

	NoRepeatedActions(t, app, ui.Rect{}, RepeatAllow{
		Role:          ui.RoleButton,
		Label:         "Remove",
		ContainerRole: ui.RoleGroup,
		Containers:    []string{"alpha", "beta"},
	})
	AssertReactiveClean(t, app)

	dupInSameRow := ui.NewTester(func() {
		ui.Row().Role(ui.RoleGroup).Label("alpha").Style(s.Height(32), s.Gap(8)).Children(func() {
			ui.ButtonBase().Key("rm-1").Label("Remove first").Style(s.Height(28), s.Padding(0, 8)).Children(func() {
				ui.Text("Remove")
			})
			ui.ButtonBase().Key("rm-2").Label("Remove second").Style(s.Height(28), s.Padding(0, 8)).Children(func() {
				ui.Text("Remove")
			})
		})
	}, 600, 400)
	defer dupInSameRow.Close()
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
	AssertReactiveClean(t, dupInSameRow)
}

func TestNoRepeatedReasonGroupsCatchesEmbeddedAndSynonymReasons(t *testing.T) {
	app := ui.NewTester(func() {
		ui.Column().Style(s.Size(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
			ui.Text("Feynman CLI is not installed").Role(ui.RoleHeading)
			ui.Text("Diagnostics run once resolved: Feynman CLI is not installed.")
		})
	}, 600, 400)
	defer app.Close()
	app.Frame()

	spy := &spyTB{TB: t}
	NoRepeatedReasonGroups(spy, app, ui.Rect{}, []string{"Feynman CLI is not installed"})
	if len(spy.errors) == 0 {
		t.Fatal("expected embedded repeated missing reason to fail")
	}
	AssertReactiveClean(t, app)

	synonymApp := ui.NewTester(func() {
		ui.Column().Style(s.Size(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
			ui.Text("No models available").Role(ui.RoleHeading)
			ui.Text("No models yet")
		})
	}, 600, 400)
	defer synonymApp.Close()
	synonymApp.Frame()

	synSpy := &spyTB{TB: t}
	NoRepeatedReasonGroups(synSpy, synonymApp, ui.Rect{}, []string{"No models available", "No models yet"})
	if len(synSpy.errors) == 0 {
		t.Fatal("expected synonym empty state + missing reason pair to fail")
	}
	AssertReactiveClean(t, synonymApp)
}

func TestNoRepeatedActionsIgnoresPrivateUseGlyphsAndChecksIconTextButtons(t *testing.T) {
	app := ui.NewTester(func() {
		ui.Column().Style(s.Size(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
			for _, name := range []string{"Row A", "Row B"} {
				ui.Row().Role(ui.RoleGroup).Label(name).Style(s.Height(32), s.Gap(8)).Children(func() {
					ui.ButtonBase().Key("icon-" + name).Label("Pin " + name).Style(s.Size(28, 28)).Children(func() {
						ui.Text("\ue3d4")
					})
					ui.ButtonBase().Key("copy-"+name).Label("Copy "+name).Style(s.Height(28), s.Padding(0, 8)).Children(func() {
						ui.Text("\ue1aa")
						ui.Text("Copy")
					})
				})
			}
		})
	}, 600, 400)
	defer app.Close()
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
	AssertReactiveClean(t, app)
}

func TestAccessNamedAndAssertReactiveClean(t *testing.T) {
	label := ui.NewSignal("Save")
	clean := ui.NewTester(func() {
		ui.Button(label).Style(s.Height(28))
	}, 400, 200)
	defer clean.Close()
	clean.Frame()

	info := AccessNamed(t, clean, "Save")
	if info.Role != ui.RoleButton {
		t.Fatalf("AccessNamed role = %d, want RoleButton", info.Role)
	}
	AssertReactiveClean(t, clean)

	untrackedSig := ui.NewSignal("Initial")
	untrackedApp := ui.NewTester(func() {
		ui.Text(untrackedSig.Get())
	}, 400, 200)
	defer untrackedApp.Close()
	untrackedApp.Frame()

	untrackedSpy := &spyTB{TB: t}
	AssertReactiveClean(untrackedSpy, untrackedApp)
	if len(untrackedSpy.errors) == 0 || !strings.Contains(untrackedSpy.errors[0], "untracked signal reads") {
		t.Fatalf("expected untracked read error, got %v", untrackedSpy.errors)
	}

	staticApp := ui.NewTester(func() {
		ui.Effect(func() {})
		ui.Text("Static")
	}, 400, 200)
	defer staticApp.Close()
	staticApp.Frame()

	staticSpy := &spyTB{TB: t}
	AssertReactiveClean(staticSpy, staticApp)
	if len(staticSpy.errors) == 0 || !strings.Contains(staticSpy.errors[0], "static effects") {
		t.Fatalf("expected static effect error, got %v", staticSpy.errors)
	}

	ownedSig := ui.NewSignal(0)
	ownedApp := ui.NewTester(func() {
		ownedSig.Set(1)
		ui.Text("Owned")
	}, 400, 200)
	defer ownedApp.Close()
	ownedApp.Frame()

	ownedSpy := &spyTB{TB: t}
	AssertReactiveClean(ownedSpy, ownedApp)
	if len(ownedSpy.errors) == 0 || !strings.Contains(ownedSpy.errors[0], "owned signal writes") {
		t.Fatalf("expected owned write error, got %v", ownedSpy.errors)
	}
}
