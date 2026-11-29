package nativefeynman

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/egoist/mygo/ui"
)

func TestActionsOriginTransitions(t *testing.T) {
	tests := []struct {
		name       string
		open       actionsOrigin
		filterWant actionsOrigin
	}{
		{name: "button keeps its origin after filtering", open: actionsFromButton, filterWant: actionsFromButton},
		{name: "slash becomes filtered", open: actionsFromSlash, filterWant: actionsFiltered},
		{name: "filtered stays filtered", open: actionsFiltered, filterWant: actionsFiltered},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &panel{state: &paneState{}}
			p.openActions(tt.open)
			if !p.state.actionsOpen || p.state.actionsOrigin != tt.open {
				t.Fatalf("open origin = %v open %v, want %v", p.state.actionsOrigin, p.state.actionsOpen, tt.open)
			}
			p.openActions(actionsFromSlash)
			if p.state.actionsOrigin != actionsFromSlash {
				t.Fatalf("a second open did not move to slash: %v", p.state.actionsOrigin)
			}
			p.state.actionsOrigin = tt.open
			p.filterActions()
			if p.state.actionsOrigin != tt.filterWant {
				t.Fatalf("filter origin = %v, want %v", p.state.actionsOrigin, tt.filterWant)
			}
			p.closeActions()
			if p.state.actionsOpen || p.state.actionsOrigin != actionsIdle {
				t.Fatalf("close origin = %v open %v, want idle closed", p.state.actionsOrigin, p.state.actionsOpen)
			}
			p.closeActions()
			if p.state.actionsOpen || p.state.actionsOrigin != actionsIdle {
				t.Fatalf("stale close changed origin = %v open %v", p.state.actionsOrigin, p.state.actionsOpen)
			}
		})
	}

	p := &panel{state: &paneState{}}
	p.openActions(actionsFromSlash)
	p.suppressActions()
	p.suppressActions()
	if p.state.actionsOpen || p.state.actionsOrigin != actionsSuppressed {
		t.Fatalf("suppressed state = %v open %v", p.state.actionsOrigin, p.state.actionsOpen)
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
			app := ui.NewTester(func(c *ui.Context) { p.composer(c) }, 640, 600)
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
			if p.state.actionsOpen || (p.state.actionsOrigin != actionsIdle && p.state.actionsOrigin != actionsSuppressed) {
				t.Fatalf("closed origin invariant broken: open %v origin %v", p.state.actionsOpen, p.state.actionsOrigin)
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
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Justify(ui.End).Children(func() { p.composer(c) })
	}, 640, 600)
	app.Frame()
	if err := app.Click("Research prompt"); err != nil {
		t.Fatal(err)
	}
	app.Type("/rev")
	app.Frame()
	if !p.state.actionsOpen || p.state.actionsOrigin != actionsFromSlash {
		t.Fatalf("slash draft did not open actions: open %v origin %v", p.state.actionsOpen, p.state.actionsOrigin)
	}
	p.switchRoot("/workspace/other")
	p.state.commands = []feynman.ResearchCommand{{Name: "review"}, {Name: "summarize"}}
	p.state.status = statusReady
	app.Frame()
	if p.state.actionsOpen || p.state.actionsOrigin != actionsIdle {
		t.Fatalf("switchRoot left actions open=%v origin=%v", p.state.actionsOpen, p.state.actionsOrigin)
	}
	if err := app.Click("Research prompt"); err != nil {
		t.Fatal(err)
	}
	app.Type("/zzz")
	app.Frame()
	if p.state.actionsOpen || p.state.actionsOrigin != actionsIdle {
		t.Fatalf("non-matching slash draft in the new root: open=%v origin=%v, want closed idle", p.state.actionsOpen, p.state.actionsOrigin)
	}
}
