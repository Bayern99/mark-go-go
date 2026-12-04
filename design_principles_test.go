package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

const (
	designPrinciplesHeading = "## 信息呈现原则\n"
	designPrinciplesSHA256  = "c3346d8949a06e8551af843d8ea1fe244cd353fe70126efe3d63af33286e5f51"
)

func TestDesignPrinciplesLocked(t *testing.T) {
	content, err := os.ReadFile("DESIGN.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	start := strings.Index(text, designPrinciplesHeading)
	if start < 0 {
		t.Fatalf("DESIGN.md has no %q section", strings.TrimSpace(designPrinciplesHeading))
	}
	section := text[start:]
	if end := strings.Index(section[len(designPrinciplesHeading):], "\n## "); end >= 0 {
		section = section[:len(designPrinciplesHeading)+end]
	}
	sum := sha256.Sum256([]byte(section))
	if got := hex.EncodeToString(sum[:]); got != designPrinciplesSHA256 {
		t.Fatalf("DESIGN.md information principles changed (sha256 %s). Change them only when the maintainer asks (AGENTS.md), then update designPrinciplesSHA256.", got)
	}
}
