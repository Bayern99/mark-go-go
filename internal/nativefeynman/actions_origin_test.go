package nativefeynman

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestActionsCannotOpenInAClosedOrFilteredState(t *testing.T) {
	p := &panel{state: &paneState{}, pickerKey: "model"}
	for _, origin := range []actionsOrigin{actionsIdle, actionsFiltered, actionsSuppressed} {
		p.openActions(origin, "review")
		if p.state.actionsOpen() || p.commandQuery != "" || p.pickerKey != "model" {
			t.Fatalf("invalid origin %v changed the open chooser", origin)
		}
	}
}

func TestActionsOriginStrings(t *testing.T) {
	words := map[actionsOrigin]string{
		actionsIdle:       "idle",
		actionsFromButton: "button",
		actionsFromSlash:  "slash",
		actionsFiltered:   "filtered",
		actionsSuppressed: "suppressed",
	}
	for origin, want := range words {
		if got := origin.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", origin, got, want)
		}
	}
}

func TestActionsClosedOriginInvariantAfterEscape(t *testing.T) {
	for _, tc := range []struct {
		name   string
		slash  bool
		filter bool
		want   actionsOrigin
	}{
		{name: "button", want: actionsIdle},
		{name: "slash", slash: true, want: actionsSuppressed},
		{name: "filtered slash", slash: true, filter: true, want: actionsSuppressed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := fixtureReadyPanel()
			p.state.draft = ""
			p.state.commands = []feynman.ResearchCommand{{Name: "review"}, {Name: "summarize"}}
			app := ui.NewTester(func() { p.composer() }, 640, 600)
			app.Frame()
			openResearchActions(t, app, tc.slash)
			if tc.filter {
				if err := app.Click("Filter research actions"); err != nil {
					t.Fatal(err)
				}
				app.Type("rev")
				app.Frame()
				if p.state.actionsOrigin != actionsFiltered {
					t.Fatalf("filter origin = %v, want filtered", p.state.actionsOrigin)
				}
			}
			app.Key(0, ui.KeyEscape)
			app.Frame()
			if p.state.actionsOpen() || (p.state.actionsOrigin != actionsIdle && p.state.actionsOrigin != actionsSuppressed) {
				t.Fatalf("closed origin invariant broken: open %v origin %v", p.state.actionsOpen(), p.state.actionsOrigin)
			}
			if p.state.actionsOrigin != tc.want {
				t.Fatalf("closed origin = %v, want %v", p.state.actionsOrigin, tc.want)
			}
		})
	}
}

func TestSwitchRootResetsSlashActionsOrigin(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.draft = ""
	p.state.commands = []feynman.ResearchCommand{{Name: "review"}, {Name: "summarize"}}
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End)).Children(func() { p.composer() })
	}, 640, 600)
	app.Frame()
	if err := app.Click("Research prompt"); err != nil {
		t.Fatal(err)
	}
	app.Type("/rev")
	app.Frame()
	if !p.state.actionsOpen() || p.state.actionsOrigin != actionsFromSlash {
		t.Fatalf("slash draft did not open actions: open %v origin %v", p.state.actionsOpen(), p.state.actionsOrigin)
	}
	p.switchRoot("/workspace/other")
	p.state.commands = []feynman.ResearchCommand{{Name: "review"}, {Name: "summarize"}}
	p.state.status = statusReady
	app.Frame()
	if p.state.actionsOpen() || p.state.actionsOrigin != actionsIdle {
		t.Fatalf("switchRoot left actions open=%v origin=%v", p.state.actionsOpen(), p.state.actionsOrigin)
	}
	if err := app.Click("Research prompt"); err != nil {
		t.Fatal(err)
	}
	app.Type("/zzz")
	app.Frame()
	if p.state.actionsOpen() || p.state.actionsOrigin != actionsIdle {
		t.Fatalf("non-matching slash draft in the new root: open=%v origin=%v, want closed idle", p.state.actionsOpen(), p.state.actionsOrigin)
	}
}
