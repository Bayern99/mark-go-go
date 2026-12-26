package genui

import (
	"encoding/json"
	"testing"
)

func TestSourceAnchorRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  SourceAnchor
	}{
		{`" Fees rose 5% "`, SourceAnchor{Quote: " Fees rose 5% "}},
		{`{"table":1,"row":2,"col":3}`, SourceAnchor{Table: 1, Row: 2, Col: 3}},
		{`null`, SourceAnchor{invalid: true}},
		{`" "`, SourceAnchor{invalid: true}},
		{`[]`, SourceAnchor{invalid: true}},
		{`{"table":1,"row":0,"col":2}`, SourceAnchor{invalid: true}},
		{`{"table":1,"row":1.5,"col":2}`, SourceAnchor{invalid: true}},
		{`{"table":1,"row":1.00000000000000001,"col":2}`, SourceAnchor{invalid: true}},
		{`{"table":1,"row":1e999,"col":2}`, SourceAnchor{invalid: true}},
		{`{"table":1,"row":"1","col":2}`, SourceAnchor{invalid: true}},
		{`{"table":1,"row":1,"col":2,"quote":"x"}`, SourceAnchor{invalid: true}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			sources := `{"s":{"heading":"Costs","anchor":` + tc.input + `}}`
			raw := statementCandidate(t, sources, []string{`root = Col([Source(["s"], [Text("Costs")])])`})
			if _, err := CheckCandidate(t.Context(), raw); err != nil {
				t.Fatal(err)
			}
			parsed, err := ParseSources([]byte(sources))
			if err != nil {
				t.Fatal(err)
			}
			var candidate struct{ A2UI json.RawMessage }
			if err := json.Unmarshal(raw, &candidate); err != nil {
				t.Fatal(err)
			}
			data, _, err := AssembleView(ViewOptions{Sources: parsed, A2UI: candidate.A2UI})
			if err != nil {
				t.Fatal(err)
			}
			for _, input := range [][]byte{raw, data} {
				view, err := ReadStatementView(input)
				if err != nil {
					t.Fatal(err)
				}
				if got := view.Sources["s"].Anchor; got != tc.want {
					t.Fatalf("stored anchor %+v, want %+v", got, tc.want)
				}
				if got := ReadStatementPreview(input).Sources["s"].Anchor; got != tc.want {
					t.Fatalf("preview anchor %+v, want %+v", got, tc.want)
				}
			}
		})
	}
}

func TestSourceAnchorStatementUpdate(t *testing.T) {
	saved := statementCandidate(t, `{"old":{"heading":"Data","anchor":"original"}}`, []string{`root = Col([a,b])`, `a = Source(["old"], [Text("First")])`, `b = Source(["old"], [Text("Second")])`})
	base, err := baseViewFromText(string(saved), []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	update := json.RawMessage(`[{"version":"1.0","updateComponents":{"surfaceId":"view","components":["a = Source([\"new\"], [Text(\"Replaced\")])"]}}]`)
	changed := AgentSource{Heading: "Data", Occurrence: 1, Anchor: SourceAnchor{Quote: "replacement"}}
	if _, _, err := base.Merge(update, map[string]AgentSource{"old": changed}); err == nil {
		t.Fatal("update retargeted an existing source")
	}
	merged, _, err := base.Merge(update, map[string]AgentSource{"new": changed})
	if err != nil || merged["old"].Anchor.Quote != "original" || merged["new"] != changed {
		t.Fatalf("merged sources %v: %v", merged, err)
	}
}
