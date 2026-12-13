package uitest

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const (
	tolerance float32 = 1
	shared    float32 = 0.6
)

var TitleBarInsets = []float32{0, 78}

var actionRoles = []ui.AccessRole{
	ui.RoleButton, ui.RoleLink, ui.RoleTab, ui.RoleMenuButton, ui.RolePopUpButton,
	ui.RoleDisclosure, ui.RoleCheckBox, ui.RoleSwitch, ui.RoleToggleButton, ui.RoleStepper,
}

func Access(t *testing.T, app *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := app.AccessByRole(role, name)
	if !ok {
		t.Fatalf("role %d %q is missing; the tree names %v", role, name, Names(app))
	}
	if info.Offscreen || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatalf("role %d %q is clipped: %+v", role, name, info)
	}
	return info
}

func AccessNamed(t testing.TB, app *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	info, ok := app.AccessNamed(name)
	if !ok {
		t.Fatalf("%q is missing; the tree names %v", name, Names(app))
	}
	if info.Offscreen || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatalf("%q is clipped: %+v", name, info)
	}
	return info
}

func AssertReactiveClean(t testing.TB, app *ui.Tester) {
	t.Helper()
	if app == nil {
		t.Fatal("AssertReactiveClean requires a non-nil *ui.Tester")
		return
	}
	if untracked := app.Untracked(); len(untracked) > 0 {
		t.Errorf("untracked signal reads (%d):\n%s", len(untracked), strings.Join(untracked, "\n"))
	}
	if static := app.StaticEffects(); len(static) > 0 {
		t.Errorf("static effects (%d):\n%s", len(static), strings.Join(static, "\n"))
	}
	if owned := app.OwnedWrites(); len(owned) > 0 {
		t.Errorf("owned signal writes (%d):\n%s", len(owned), strings.Join(owned, "\n"))
	}
}

func Names(app *ui.Tester) []string {
	all := app.AccessAll()
	out := make([]string, 0, len(all))
	for _, info := range all {
		out = append(out, info.Name)
	}
	return out
}

func SameRow(t *testing.T, infos ...ui.AccessInfo) ui.Rect {
	t.Helper()
	if len(infos) < 2 {
		t.Fatalf("SameRow needs two elements, got %d", len(infos))
	}
	row, previous := infos[0].Bounds, infos[0]
	for _, info := range infos[1:] {
		box := info.Bounds
		if verticalOverlap(previous.Bounds, box) < shared*shortest(previous.Bounds, box) {
			t.Fatalf("%q at %+v is not on the row of %q at %+v", info.Name, box, previous.Name, previous.Bounds)
		}
		if box.X < previous.Bounds.X+previous.Bounds.W-tolerance {
			t.Fatalf("%q at %+v overlaps or precedes %q at %+v instead of following it", info.Name, box, previous.Name, previous.Bounds)
		}
		row, previous = union(row, box), info
	}
	return row
}

func LeftAligns(t *testing.T, infos ...ui.AccessInfo) float32 {
	t.Helper()
	if len(infos) == 0 {
		t.Fatal("LeftAligns needs an element")
	}
	left := infos[0].Bounds.X
	for _, info := range infos[1:] {
		if offset := info.Bounds.X - left; offset > tolerance || offset < -tolerance {
			t.Fatalf("%q starts at %v, not at the shared left edge %v", info.Name, info.Bounds.X, left)
		}
	}
	return left
}

func UniqueActions(t *testing.T, app *ui.Tester, within ui.Rect) {
	t.Helper()
	seen := map[string]ui.AccessInfo{}
	for _, info := range app.AccessAll() {
		if info.Name == "" || !isAction(info.Role) || !withinRect(info.Bounds, within) {
			continue
		}
		if first, ok := seen[info.Name]; ok {
			t.Fatalf("%q is an action at %+v and again at %+v; one operation shows once", info.Name, first.Bounds, info.Bounds)
		}
		seen[info.Name] = info
	}
}

func StableLeftEdge(t *testing.T, render func(left float32) *ui.Tester, find func(*ui.Tester) ui.AccessInfo) float32 {
	t.Helper()
	var left float32
	for i, inset := range TitleBarInsets {
		edge := find(render(inset)).Bounds.X
		if i == 0 {
			left = edge
			continue
		}
		if offset := edge - left; offset > tolerance || offset < -tolerance {
			t.Fatalf("the element starts at %v with a %v title bar inset and at %v without one; window controls move their own row only", edge, inset, left)
		}
	}
	return left
}

func verticalOverlap(a, b ui.Rect) float32 {
	top := max(a.Y, b.Y)
	bottom := min(a.Y+a.H, b.Y+b.H)
	if bottom <= top {
		return 0
	}
	return bottom - top
}

func shortest(a, b ui.Rect) float32 {
	return min(a.H, b.H)
}

func union(a, b ui.Rect) ui.Rect {
	left, top := min(a.X, b.X), min(a.Y, b.Y)
	return ui.Rect{X: left, Y: top, W: max(a.X+a.W, b.X+b.W) - left, H: max(a.Y+a.H, b.Y+b.H) - top}
}

func withinRect(inner, outer ui.Rect) bool {
	if outer.W <= 0 || outer.H <= 0 {
		return true
	}
	return inner.X >= outer.X-tolerance && inner.Y >= outer.Y-tolerance &&
		inner.X+inner.W <= outer.X+outer.W+tolerance && inner.Y+inner.H <= outer.Y+outer.H+tolerance
}

func isAction(role ui.AccessRole) bool {
	for _, candidate := range actionRoles {
		if role == candidate {
			return true
		}
	}
	return false
}

func Text(t *testing.T, app *ui.Tester, value string) ui.AccessInfo {
	t.Helper()
	box, ok := app.FindText(value)
	if !ok {
		t.Fatalf("no text %q is shown; the frame shows %v", value, app.Texts())
	}
	return ui.AccessInfo{Name: value, Bounds: box}
}

func Inside(content, container ui.Rect) bool {
	return withinRect(content, container)
}
