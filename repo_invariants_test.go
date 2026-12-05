package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/agentguide"
)

var claudeCodePattern = regexp.MustCompile(`(?i)\bclaude[\s_-]?code\b|(?i)\bclaude\.md\b|(?i)(?:^|[\s/"'(])\.claude\b`)

func TestNoClaudeCodeIntegration(t *testing.T) {
	for _, harness := range agentguide.Harnesses {
		for _, field := range []string{harness.ID, harness.Name, harness.Summary, harness.PromptSummary, harness.Connect, harness.Prompt, agentguide.Prompt(harness.ID, "/tmp/ipc.sock")} {
			if claudeCodePattern.MatchString(field) {
				t.Errorf("agentguide harness %q references Claude Code", harness.ID)
			}
		}
	}
	if claudeCodePattern.MatchString(agentguide.Skill()) {
		t.Error("agentguide Skill() references Claude Code")
	}

	roots := []string{"internal/agentguide", "internal/nativeai", "cmd/markgogo", "scripts"}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if claudeCodePattern.Match(data) {
				t.Errorf("%s references Claude Code", path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	userDocs := []string{
		"README.md",
		"README.en.md",
		"DESIGN.md",
		"docs/external-agents.md",
		"docs/external-agents.en.md",
		"docs/feynman.md",
		"docs/feynman.en.md",
		"docs/genui/backends.md",
		"docs/genui/backends.en.md",
		"docs/genui/view-format.md",
	}
	for _, path := range userDocs {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if claudeCodePattern.Match(data) {
			t.Errorf("%s references Claude Code", path)
		}
	}
}

func TestPackageImportBoundaries(t *testing.T) {
	const mod = "github.com/Bayern99/mark-go-go/"
	rules := []struct {
		dir       string
		forbidden []string
	}{
		{
			dir:       "internal/markdown",
			forbidden: []string{"github.com/egoist/mygo", mod + "internal/portrait", mod + "internal/workspace", mod + "internal/native"},
		},
		{
			dir:       "internal/portrait",
			forbidden: []string{mod + "internal/workspace", mod + "internal/native", mod + "internal/agent", mod + "internal/mcp", mod + "internal/genui", mod + "internal/review", mod + "internal/diagnostics"},
		},
		{
			dir:       "cmd/markgogo",
			forbidden: []string{mod + "internal/workspace", mod + "internal/native"},
		},
		{
			dir:       "internal/agentguide",
			forbidden: []string{"github.com/egoist/mygo", mod + "internal/portrait", mod + "internal/workspace", mod + "internal/native"},
		},
		{
			dir:       "internal/ipc",
			forbidden: []string{"github.com/egoist/mygo", mod + "internal/portrait", mod + "internal/workspace", mod + "internal/native"},
		},
		{
			dir:       "internal/readiness",
			forbidden: []string{"github.com/egoist/mygo", mod + "internal/portrait", mod + "internal/workspace", mod + "internal/native"},
		},
		{
			dir:       "internal/appversion",
			forbidden: []string{"github.com/egoist/mygo", mod + "internal/"},
		},
		{
			dir:       "internal/genuikit",
			forbidden: []string{"github.com/egoist/mygo", mod + "internal/portrait", mod + "internal/workspace", mod + "internal/native"},
		},
		{
			dir:       "internal/openuilang",
			forbidden: []string{"github.com/egoist/mygo", mod + "internal/portrait", mod + "internal/workspace", mod + "internal/native"},
		},
	}

	fset := token.NewFileSet()
	for _, rule := range rules {
		t.Run(rule.dir, func(t *testing.T) {
			entries, err := os.ReadDir(rule.dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				name := entry.Name()
				if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
					continue
				}
				path := filepath.Join(rule.dir, name)
				file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
				if err != nil {
					t.Fatal(err)
				}
				for _, spec := range file.Imports {
					imp := strings.Trim(spec.Path.Value, `"`)
					for _, bad := range rule.forbidden {
						if imp == bad || strings.HasPrefix(imp, bad+"/") || (strings.HasSuffix(bad, "native") && strings.HasPrefix(imp, bad)) || (strings.HasSuffix(bad, "agent") && strings.HasPrefix(imp, bad)) || (strings.HasSuffix(bad, "/") && strings.HasPrefix(imp, bad)) {
							t.Errorf("%s imports forbidden package %q (boundary %q)", path, imp, bad)
						}
					}
				}
			}
		})
	}
}

func TestAgentSkillsLiveInDotAgents(t *testing.T) {
	for _, legacy := range []string{".devin", ".claude", ".cursor"} {
		if _, err := os.Stat(filepath.Join(legacy, "skills")); err == nil {
			t.Errorf("%s/skills exists; skills belong in .agents/skills so every agent can read them", legacy)
		}
	}
	entries, err := os.ReadDir(filepath.Join(".agents", "skills"))
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skill := filepath.Join(".agents", "skills", entry.Name(), "SKILL.md")
		if _, err := os.Stat(skill); err != nil {
			t.Errorf(".agents/skills/%s has no SKILL.md; remove the orphan directory", entry.Name())
		}
	}
}

func TestCommentBaselineIsZero(t *testing.T) {
	baseline, err := readCommentBaseline("testdata/comment-baseline.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(baseline) > 0 {
		keys := sortedCommentKeys(baseline)
		slices.Sort(keys)
		t.Fatalf("testdata/comment-baseline.txt is non-empty (%d files: %v); the comment baseline is locked at zero", len(baseline), keys)
	}
}
