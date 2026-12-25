package nativegenui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/egoist/mygo/ui"
)

func openTableCellPopover(t *testing.T, statements ...string) (*ui.Tester, string) {
	t.Helper()
	components, err := json.Marshal(statements)
	if err != nil {
		t.Fatal(err)
	}
	view, err := Open(`{"version":3,"language":"openui-lang/1.0","sources":{"s":{"heading":"Report"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"markgogo.dev:genui/v3","components":` + string(components) + `}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	reader.Sources = func(n Node) { ui.Text("From Report") }
	tt := ui.NewTester(reader.View, 640, 600)
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Frame()
	st := reader.state("root/0/0/1")
	st.open = true
	if st.openSig != nil {
		st.openSig.Set(true)
	}
	tt.Frame()
	tt.Frame()
	return tt, strings.Join(tt.Texts(), "\n")
}

func TestATableCellPopoverShowsSourceContentAndFooter(t *testing.T) {
	_, text := openTableCellPopover(t, `root = Col([Table(["Item", "Saved"], [["Cable", Popover(Text("1.89"), [Source(["s"], [Text("19.67 minus 17.78")])])]])])`)
	if strings.Contains(text, "“Source” is not a component this app can show.") {
		t.Fatalf("a Source inside a cell Popover was not drawn:\n%s", text)
	}
	if !strings.Contains(text, "19.67 minus 17.78") {
		t.Fatalf("the Popover omitted the Source text:\n%s", text)
	}
	if !strings.Contains(text, "From Report") {
		t.Fatalf("the Popover omitted the Source footer:\n%s", text)
	}
}

func TestATableCellPopoverSourceCanOpenItsMarkdownJump(t *testing.T) {
	raw := "# Report\n\n19.67 minus 17.78 is the saving.\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{
		"s": {Heading: "Report"},
	}, []string{
		`root = Col([Table(["Item", "Saved"], [["Cable", pop]])])`,
		`pop = Popover(Text("1.89"), [src])`,
		`src = Source(["s"], [Text("19.67 minus 17.78")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	v := p.views["doc"]
	opened := false
	for path, st := range v.reading.states {
		if strings.Contains(path, "/") && st != nil {
			if _, ok := app.AccessByRole(ui.RoleButton, "1.89"); ok && strings.HasSuffix(path, "/1") {
				st.open = true
				if st.openSig != nil {
					st.openSig.Set(true)
				}
				opened = true
			}
		}
	}
	if !opened {
		for _, st := range v.reading.states {
			st.open = true
			if st.openSig != nil {
				st.openSig.Set(true)
			}
		}
	}
	app.Frame()
	app.Frame()
	if !app.HasText("19.67 minus 17.78") {
		t.Fatalf("opening the cell Popover did not show the Source text: %v", app.Texts())
	}
	openSourceHeading(t, app, "Report")
	if err := app.Click("Open in Markdown"); err != nil {
		t.Fatal(err)
	}
	if p.win.Active().ViewMode != "markdown" || !p.win.GenUIOpen("doc") {
		t.Fatalf("Open in Markdown did not jump from the Popover Source: mode=%s open=%v", p.win.Active().ViewMode, p.win.GenUIOpen("doc"))
	}
}
