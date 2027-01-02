package genuikit

import "testing"

func TestTextLengthAndReadOnlyFieldWrites(t *testing.T) {
	rows := []any{
		object("id", 1.0, "text", "a", "done", false),
		object("id", 2.0, "text", "😀", "done", false),
		object("id", 3.0, "text", "你好😀", "done", false),
	}

	found, err := listFunctions["Find"](arguments{object("list", rows, "field", "text.length", "value", 2.0)})
	if err != nil || !same(found, rows[1]) {
		t.Fatalf("Find(text.length == 2) = (%#v, %v), want rows[1]", found, err)
	}

	joined, err := textFunctions["Join"](arguments{object("list", []any{"", "a", "你好", "😀"}, "sep", ",", "field", "length")})
	if err != nil || joined != "0,1,2,2" {
		t.Fatalf("Join(length) = (%#v, %v), want \"0,1,2,2\"", joined, err)
	}

	updated, err := listFunctions["Update"](arguments{object(
		"list", rows,
		"field", "text.length",
		"value", 4.0,
		"setField", "done",
		"setValue", true,
	)})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	gotDone, ok, reason := compilePath("[2].done").read(updated)
	if !ok || reason != "" || gotDone != true {
		t.Fatalf("updated[2].done = (%#v, %v, %q), want true", gotDone, ok, reason)
	}

	if _, reason := compilePath("text.length").set(rows[0], 5.0, true); reason == "" {
		t.Fatalf("expected writing text.length to fail")
	}
	if _, reason := compilePath("length").set([]any{"a"}, 5.0, true); reason == "" {
		t.Fatalf("expected writing array.length to fail")
	}
	if _, reason := compilePath("[5]").set([]any{"a"}, "x", true); reason == "" {
		t.Fatalf("expected out-of-bounds array write to fail without auto-expanding")
	}
}
