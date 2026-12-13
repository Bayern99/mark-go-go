package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var updateCommentBaseline = flag.Bool("update", false, "lower the comment baseline")

type commentCount struct {
	count int
	lines []int
}

func TestCommentRatchet(t *testing.T) {
	current, err := scanCommentCounts(".")
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := readCommentBaseline("testdata/comment-baseline.txt")
	if err != nil {
		t.Fatal(err)
	}
	if testing.Verbose() {
		keys := sortedCommentKeys(baseline)
		for _, file := range keys {
			t.Logf("%s: %d", file, baseline[file])
		}
	}
	var excess, missing []string
	for file, got := range current {
		allowed := baseline[file]
		if got.count > allowed {
			excess = append(excess, fmt.Sprintf("%s has %d comment lines, baseline %d, comment lines %v", file, got.count, allowed, got.lines))
		}
	}
	for file, want := range baseline {
		got := current[file].count
		if got < want {
			missing = append(missing, fmt.Sprintf("%s has %d comment lines, baseline %d", file, got, want))
		}
	}
	if len(excess) > 0 {
		sort.Strings(excess)
		t.Fatalf("Comments are not allowed (keep only tool directives and license headers). Delete the comment, express intent through names or tests, or file an issue for workarounds.\n%s", strings.Join(excess, "\n"))
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		if !*updateCommentBaseline {
			t.Fatalf("comment baseline is stale; run `go test . -run TestCommentRatchet -args -update`\n%s", strings.Join(missing, "\n"))
		}
		if err := writeCommentBaseline("testdata/comment-baseline.txt", current); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCountGoComments(t *testing.T) {
	source := []byte(`package sample

//go:build ignore

// Copyright example

// Sample documents sample.
func Sample() {
	value := 1 // trailing value
	_ = value
}

/* block
   middle
   end */
`)
	got, err := countGoComments(source)
	if err != nil {
		t.Fatal(err)
	}
	if got.count != 5 {
		t.Fatalf("count = %d, want 5; lines %v", got.count, got.lines)
	}
	for _, line := range []int{7, 9, 13, 14, 15} {
		if !slicesContains(got.lines, line) {
			t.Errorf("lines %v missing %d", got.lines, line)
		}
	}
}

func TestCountScriptComments(t *testing.T) {
	shell := countLineComments("x.sh", []byte("#!/bin/sh\n# shellcheck disable=SC2086\n# counted\n  # indented\n"))
	if shell.count != 2 {
		t.Errorf("shell count = %d, want 2", shell.count)
	}
	yml := countLineComments("x.yml", []byte("steps:\n  # counted\n  - run: echo ok # not a line comment\n"))
	if yml.count != 1 {
		t.Errorf("yml count = %d, want 1", yml.count)
	}
}

func repositoryDir(path string, entry fs.DirEntry) error {
	switch entry.Name() {
	case ".git", ".mygo", "build", "third_party", "testdata", "node_modules":
		return filepath.SkipDir
	}
	switch filepath.ToSlash(path) {
	case "docs/research", "web/dist", "web/.vitest":
		return filepath.SkipDir
	}
	return nil
}

func scanCommentCounts(root string) (map[string]commentCount, error) {
	counts := map[string]commentCount{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return repositoryDir(path, entry)
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, ".sh") && !strings.HasSuffix(name, ".py") && !strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".js") && !strings.HasSuffix(name, ".mjs") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var got commentCount
		if strings.HasSuffix(name, ".go") {
			got, err = countGoComments(data)
		} else {
			got = countLineComments(path, data)
		}
		if err != nil {
			return err
		}
		if got.count > 0 {
			counts[filepath.ToSlash(path)] = got
		}
		return nil
	})
	return counts, err
}

func countGoComments(source []byte) (commentCount, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample.go", source, parser.ParseComments)
	if err != nil {
		return commentCount{}, err
	}
	var result commentCount
	if len(file.Comments) > 0 && len(file.Comments[0].List) > 0 {
		first := file.Comments[0].List[0].Text
		if strings.HasPrefix(first, "// Code generated") && strings.Contains(first, "DO NOT EDIT.") {
			return commentCount{}, nil
		}
	}
	for _, group := range file.Comments {
		text := group.Text()
		if strings.Contains(text, "Copyright") || strings.Contains(text, "SPDX-License-Identifier") {
			continue
		}
		for _, comment := range group.List {
			if skipGoDirective(comment.Text) {
				continue
			}
			start := fset.Position(comment.Pos()).Line
			end := fset.Position(comment.End()).Line
			lines := end - start + 1
			result.count += lines
			for line := start; line <= end; line++ {
				result.lines = append(result.lines, line)
			}
		}
	}
	return result, nil
}

func skipGoDirective(text string) bool {
	for _, prefix := range []string{"//go:", "//line ", "//nolint", "//lint:", "// +build", "//export "} {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

var heredocStart = regexp.MustCompile(`<<-?["']?([A-Za-z_][A-Za-z0-9_]*)["']?`)

func countLineComments(path string, data []byte) commentCount {
	var result commentCount
	scanner := bufio.NewScanner(bytes.NewReader(data))
	lineNumber := 0
	heredoc := ""
	shell := strings.HasSuffix(path, ".sh")
	for scanner.Scan() {
		lineNumber++
		line := scanner.Text()
		trimmed := strings.TrimLeft(line, " \t")
		if heredoc != "" {
			if strings.TrimSpace(line) == heredoc {
				heredoc = ""
			}
			continue
		}
		if strings.Contains(trimmed, "Copyright") || strings.Contains(trimmed, "SPDX-License-Identifier") {
			continue
		}
		comment := false
		switch {
		case shell, strings.HasSuffix(path, ".py"), strings.HasSuffix(path, ".yml"), strings.HasSuffix(path, ".yaml"):
			comment = strings.HasPrefix(trimmed, "#") && !(lineNumber == 1 && strings.HasPrefix(trimmed, "#!")) && !strings.HasPrefix(trimmed, "# shellcheck")
		case strings.HasSuffix(path, ".js"), strings.HasSuffix(path, ".mjs"):
			comment = strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "*")
		}
		if comment {
			result.count++
			result.lines = append(result.lines, lineNumber)
		}
		if shell {
			if match := heredocStart.FindStringSubmatch(line); match != nil {
				heredoc = match[1]
			}
		}
	}
	return result
}

func readCommentBaseline(path string) (map[string]int, error) {
	baseline := map[string]int{}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return baseline, nil
	}
	if err != nil {
		return nil, err
	}
	for number, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 2 {
			return nil, fmt.Errorf("%s:%d is not path<TAB>count", path, number+1)
		}
		var count int
		if _, err := fmt.Sscanf(parts[1], "%d", &count); err != nil {
			return nil, fmt.Errorf("%s:%d count: %w", path, number+1, err)
		}
		baseline[parts[0]] = count
	}
	return baseline, nil
}

func writeCommentBaseline(path string, counts map[string]commentCount) error {
	keys := sortedCommentCountKeys(counts)
	var lines []string
	for _, file := range keys {
		if counts[file].count > 0 {
			lines = append(lines, fmt.Sprintf("%s\t%d", file, counts[file].count))
		}
	}
	text := strings.Join(lines, "\n")
	if text != "" {
		text += "\n"
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

func sortedCommentKeys(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedCommentCountKeys(counts map[string]commentCount) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func slicesContains(values []int, needle int) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}
