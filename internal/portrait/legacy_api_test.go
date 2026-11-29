package portrait_test

import (
	"os"
	"strings"
	"testing"
)

func TestLegacyButtonHelpersAreGone(t *testing.T) {
	src, err := os.ReadFile("button.go")
	if err != nil {
		t.Fatal(err)
	}
	code := string(src)
	for _, name := range []string{"func ButtonLeadingIcon", "func Button(", "func AccentButton", "func IconButton("} {
		if strings.Contains(code, name) {
			t.Errorf("legacy helper %s is still exported", name)
		}
	}
}

func TestFrameOuterRadiusTokenIsGone(t *testing.T) {
	src, err := os.ReadFile("frame.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "FrameOuterRadius") {
		t.Error("FrameOuterRadius is still declared")
	}
}
