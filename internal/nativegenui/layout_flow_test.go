package nativegenui

import (
	"encoding/json"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestUnframedSourceHoverKeepsActionsOffTheFirstLine(t *testing.T) {
	p, v, d := polishPanel()
	polishStatements(t, p, v,
		`root = Col([lead])`,
		`lead = Source(["overview"], [Text("Figures stay in the reading flow")])`,
	)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, polishSize, 480)
	app.Frame()
	body, ok := app.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatalf("unframed source text missing: %v", app.Texts())
	}
	app.MoveTo(ui.Point{X: body.X + body.W/2, Y: body.Y + body.H/2})
	app.Frame()
	add := firstAccess(t, app, "Add note")
	adjust := firstAccess(t, app, "Adjust…")
	if add.Bounds.Y+add.Bounds.H > body.Y+1 {
		t.Fatalf("Add note %+v overlaps first line %+v", add.Bounds, body)
	}
	if adjust.Bounds.Y+adjust.Bounds.H > body.Y+1 {
		t.Fatalf("Adjust %+v overlaps first line %+v", adjust.Bounds, body)
	}
	if add.Bounds.H <= 0 || adjust.Bounds.H <= 0 {
		t.Fatalf("hover actions missing size: add=%+v adjust=%+v", add.Bounds, adjust.Bounds)
	}
}

func TestUnframedStaleDotStaysBesideTheParagraph(t *testing.T) {
	p, v, d := polishPanel()
	components, err := json.Marshal([]string{
		`root = Col([lead])`,
		`lead = Source(["overview"], [Text("Figures stay in the reading flow")])`,
	})
	if err != nil {
		t.Fatal(err)
	}
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: `{"version":3,"language":"openui-lang/1.0","sources":{"overview":{"heading":"Overview","hash":"fnv1a32:57945685"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"markgogo.dev:genui/v3","components":` + string(components) + `}}]}`})
	v.index("# Overview\n\nChanged overview.\n")
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, polishSize, 480)
	app.Frame()
	body, ok := app.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatalf("unframed source text missing: %v", app.Texts())
	}
	dot, ok := app.AccessByRole(ui.RoleStatus, "Source changed")
	if !ok {
		t.Fatal("stale source is not marked")
	}
	if dot.Bounds.Y+dot.Bounds.H < body.Y-2 || dot.Bounds.Y > body.Y+body.H+2 {
		t.Fatalf("stale dot %+v is not anchored to the paragraph %+v", dot.Bounds, body)
	}
	if dot.Bounds.X >= body.X {
		t.Fatalf("stale dot %+v is not anchored in the margin beside the paragraph %+v", dot.Bounds, body)
	}
}

func TestUnframedAddNoteDoesNotRestyleTheParagraphAsACard(t *testing.T) {
	p, v, d := polishPanel()
	polishStatements(t, p, v,
		`root = Col([lead])`,
		`lead = Source(["overview"], [Text("Figures stay in the reading flow")])`,
	)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, polishSize, 480)
	app.Frame()
	before, ok := app.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatalf("unframed source text missing: %v", app.Texts())
	}
	app.MoveTo(ui.Point{X: before.X + before.W/2, Y: before.Y + before.H/2})
	app.Frame()
	if err := app.Click("Add note"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	after, ok := app.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("unframed source text disappeared after Add note")
	}
	if after.Y != before.Y {
		t.Fatalf("Add note moved the unframed paragraph from y %v to %v", before.Y, after.Y)
	}
	if after.X < before.X {
		t.Fatalf("Add note pulled the paragraph left from %v to %v", before.X, after.X)
	}
	if after.X > before.X+portrait.Form.PadX+1 {
		t.Fatalf("Add note inset the paragraph from %v to %v, want a light left pad", before.X, after.X)
	}
}

func TestUnframedAdjustKeepsTheSourceActionsAvailable(t *testing.T) {
	p, v, d := polishPanel()
	polishStatements(t, p, v,
		`root = Col([lead])`,
		`lead = Source(["overview"], [Text("Figures stay in the reading flow")])`,
	)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, polishSize, 480)
	app.Frame()
	body, ok := app.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatalf("unframed source text missing: %v", app.Texts())
	}
	app.MoveTo(ui.Point{X: body.X + body.W/2, Y: body.Y + body.H/2})
	app.Frame()
	if err := app.Click("Adjust…"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if v.refineTarget == "" || !app.HasText("Adjust this block") {
		t.Fatalf("Adjust did not select the unframed source: target=%q texts=%v", v.refineTarget, app.Texts())
	}
}
