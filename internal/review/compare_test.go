package review

import "testing"

func TestCompareMarksIdenticalTextAsTheSame(t *testing.T) {
	const text = "# Field notes\n\nGood tools recede.\n"
	comparison := Compare(text, text)
	if !comparison.Identical {
		t.Fatal("identical text was not marked as the same")
	}
	if len(comparison.Hunks) != 0 {
		t.Fatalf("identical text produced %d hunks", len(comparison.Hunks))
	}
}

func TestCompareKeepsWhitespaceOnlyChangesVisible(t *testing.T) {
	tests := []struct{ name, before, after, inserted string }{
		{name: "trailing space", before: "Good tools recede.\n", after: "Good tools recede. \n", inserted: "Good tools recede. "},
		{name: "CRLF line ending", before: "Good tools recede.\r\n", after: "Good tools recede.\n", inserted: "Good tools recede."},
		{name: "tab indentation", before: "\t- one\n", after: "    - one\n", inserted: "    - one"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			comparison := Compare(test.before, test.after)
			if comparison.Identical {
				t.Fatal("a whitespace-only change was marked as the same")
			}
			if len(comparison.Hunks) != 1 {
				t.Fatalf("want one hunk, got %d: %+v", len(comparison.Hunks), comparison.Hunks)
			}
			lines := comparison.Hunks[0].Lines
			inserted := lines[len(lines)-1]
			if inserted.Kind != DiffLineInsert || inserted.Text != test.inserted {
				t.Fatalf("last line = %+v, want inserted %q", inserted, test.inserted)
			}
		})
	}
}

func TestCompareReportsInsertedAndDeletedLines(t *testing.T) {
	inserted := Compare("One\nThree\n", "One\nTwo\nThree\n")
	if inserted.Identical || len(inserted.Hunks) != 1 {
		t.Fatalf("insertion comparison = %+v, want one hunk and no same mark", inserted)
	}
	want := []DiffLine{
		{Kind: DiffLineContext, Text: "One", OldLine: 1, NewLine: 1},
		{Kind: DiffLineInsert, Text: "Two", NewLine: 2},
		{Kind: DiffLineContext, Text: "Three", OldLine: 2, NewLine: 3},
	}
	assertLines(t, inserted.Hunks[0].Lines, want)

	deleted := Compare("One\nTwo\nThree\n", "One\nThree\n")
	if deleted.Identical || len(deleted.Hunks) != 1 {
		t.Fatalf("deletion comparison = %+v, want one hunk and no same mark", deleted)
	}
	want = []DiffLine{
		{Kind: DiffLineContext, Text: "One", OldLine: 1, NewLine: 1},
		{Kind: DiffLineDelete, Text: "Two", OldLine: 2},
		{Kind: DiffLineContext, Text: "Three", OldLine: 3, NewLine: 2},
	}
	assertLines(t, deleted.Hunks[0].Lines, want)
}

func TestCompareCountsInsertedAndDeletedLines(t *testing.T) {
	stat := Compare("One\nTwo\nThree\n", "One\nFour\nThree\nFive\n").Stat()
	if stat.Added != 2 || stat.Removed != 1 {
		t.Fatalf("stat = %+v, want 2 added and 1 removed", stat)
	}
	if identical := Compare("Same\n", "Same\n").Stat(); identical.Added != 0 || identical.Removed != 0 {
		t.Fatalf("identical stat = %+v, want zeros", identical)
	}
}

func assertLines(t *testing.T, got, want []DiffLine) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d diff lines, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
