package nativegenui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadmeKissatenViewOpensWithMatchingSources(t *testing.T) {
	root := filepath.Join("..", "testdata", "readme")
	view, err := os.ReadFile(filepath.Join(root, "kissaten.md.genui.json"))
	if err != nil {
		t.Fatal(err)
	}
	md, err := os.ReadFile(filepath.Join(root, "kissaten.md"))
	if err != nil {
		t.Fatal(err)
	}
	surface, err := Open(string(view))
	if err != nil {
		t.Fatal(err)
	}
	if surface.Sources["prefecture"].Heading != "Shops by prefecture" {
		t.Fatalf("prefecture heading = %q", surface.Sources["prefecture"].Heading)
	}
	if surface.Sources["prefecture"].Hash == "" {
		t.Fatal("prefecture source is missing its section hash")
	}
	draw, err := SceneReaderPanelNamed(string(view), string(md), "Kissaten.md", nil)
	if err != nil {
		t.Fatal(err)
	}
	if draw == nil {
		t.Fatal("reader panel is nil")
	}
}
