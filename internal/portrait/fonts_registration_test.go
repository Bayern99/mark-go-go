package portrait

import (
	"slices"
	"testing"
	"testing/fstest"
)

func TestVariableInterKeepsDisplayUnlessBundledSeparately(t *testing.T) {
	files := fstest.MapFS{
		"fonts/InterVariable.ttf":        {Data: []byte("roman")},
		"fonts/InterVariable-Italic.ttf": {Data: []byte("italic")},
	}
	for _, dedicated := range []bool{false, true} {
		want := []string{"italic", "roman"}
		if dedicated {
			files["fonts/inter-display-600-normal.ttf"] = &fstest.MapFile{Data: []byte("display")}
			want = []string{"display"}
		}
		faces := map[string][]string{}
		if err := registerTypefaces(files, func(data []byte, name string) error { faces[name] = append(faces[name], string(data)); return nil }); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(faces["Inter"], []string{"italic", "roman"}) || !slices.Equal(faces["Inter Display"], want) {
			t.Fatalf("dedicated=%t: registered %v", dedicated, faces)
		}
	}
}
