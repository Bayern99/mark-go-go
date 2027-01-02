package openuilang

import "testing"

func TestHasCallGeneralQueries(t *testing.T) {
	if HasCall(`root = Text(Sum(xs))`, "Sum") {
		t.Fatalf("bare builtin Sum should not count as call")
	}
	if !HasCall(`root = Text(@Sum(xs))`, "Sum") {
		t.Fatalf("@Sum call should match")
	}
	if !HasCall(`root = Button("Go", Action([@Set($x, 1)]))`, "Action") {
		t.Fatalf("bare Action call should match")
	}
	if HasCall(`root = Text("hi")`, "") {
		t.Fatalf("empty name should not match")
	}
}
