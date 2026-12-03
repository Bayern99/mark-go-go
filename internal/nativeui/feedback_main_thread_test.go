package nativeui

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var offMainSafeWindowMembers = map[string]bool{
	"host": true, "win": true, "ctx": true, "cancel": true, "noticeMu": true, "drawMu": true,
	"Context": true, "Native": true, "OpenFiles": true, "OpenRecentDocument": true,
}

var mainThreadCallbacks = map[string]bool{"RunOnMain": true, "waitForFeedback": true}

func TestFeedbackTestsTouchWindowStateOnMain(t *testing.T) {
	reads, err := offMainWindowReads(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(reads) > 0 {
		t.Fatalf("feedback tests touch Window state off the main thread; move each access into mygo.RunOnMain or a waitForFeedback condition:\n%s", strings.Join(reads, "\n"))
	}
}

func TestOffMainWindowReadsFindsTestGoroutineAccess(t *testing.T) {
	dir := t.TempDir()
	writeScanFixture(t, dir, "window.go", `package fixture

type Window struct {
	ctx      int
	snapshot int
}

func (w *Window) Active() int { return w.snapshot }
func (w *Window) Context() int { return w.ctx }
`)
	writeScanFixture(t, dir, "window_test.go", `package fixture

import "testing"

func feedbackApp(*testing.T) bool { return true }
func waitForFeedback(*testing.T, func() bool) {}
func later(func()) {}

type mainLoop struct{}

func (mainLoop) RunOnMain(func()) {}

var mygo mainLoop

func openFixture(*testing.T) (int, *Window) { return 0, &Window{} }

func readSnapshot(w *Window) int { return w.snapshot }

func readCopy(w *Window) int { return w.snapshot }

func TestFeedback(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	_, w := openFixture(t)
	_ = w.Context()
	mygo.RunOnMain(func() { _ = w.snapshot })
	waitForFeedback(t, func() bool { return w.Active() == 0 })
	_ = readCopy(&Window{})
	_ = w.snapshot
	t.Run("sub", func(t *testing.T) { _ = w.Active() })
	later(func() { _ = readSnapshot(w) })
}

func TestTester(t *testing.T) {
	w := &Window{}
	_ = w.snapshot
}
`)
	reads, err := offMainWindowReads(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"window_test.go:17:43 readSnapshot reads w.snapshot",
		"window_test.go:30:6 TestFeedback reads w.snapshot",
		"window_test.go:31:40 TestFeedback reads w.Active",
	}
	if !slices.Equal(reads, want) {
		t.Fatalf("off-main reads = %q, want %q", reads, want)
	}
}

func writeScanFixture(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

type windowScan struct {
	fset          *token.FileSet
	funcs         map[string]*ast.FuncDecl
	inTestFile    map[string]bool
	mainOwned     map[string]bool
	windowResults map[string][]int
	tracked       map[string]map[string]bool
	queue         []string
	reads         map[string]bool
}

func offMainWindowReads(dir string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	s := &windowScan{
		fset:          token.NewFileSet(),
		funcs:         map[string]*ast.FuncDecl{},
		inTestFile:    map[string]bool{},
		mainOwned:     map[string]bool{},
		windowResults: map[string][]int{},
		tracked:       map[string]map[string]bool{},
		reads:         map[string]bool{},
	}
	for _, path := range paths {
		file, err := parser.ParseFile(s.fset, path, nil, 0)
		if err != nil {
			return nil, err
		}
		s.index(file, strings.HasSuffix(path, "_test.go"))
	}
	for name := range offMainSafeWindowMembers {
		delete(s.mainOwned, name)
	}
	for name, fn := range s.funcs {
		if s.inTestFile[name] && callsFunc(fn.Body, "feedbackApp") {
			s.track(name)
		}
	}
	for len(s.queue) > 0 {
		name := s.queue[0]
		s.queue = s.queue[1:]
		s.walk(name)
	}
	reads := make([]string, 0, len(s.reads))
	for read := range s.reads {
		reads = append(reads, read)
	}
	slices.SortFunc(reads, compareScanPositions)
	return reads, nil
}

func (s *windowScan) index(file *ast.File, test bool) {
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || ts.Name.Name != "Window" {
					continue
				}
				if st, ok := ts.Type.(*ast.StructType); ok {
					for _, field := range st.Fields.List {
						for _, name := range field.Names {
							s.mainOwned[name.Name] = true
						}
					}
				}
			}
		case *ast.FuncDecl:
			if d.Recv != nil {
				if isWindowPointer(d.Recv.List[0].Type) {
					s.mainOwned[d.Name.Name] = true
				}
				continue
			}
			s.funcs[d.Name.Name] = d
			s.inTestFile[d.Name.Name] = test
			s.windowResults[d.Name.Name] = windowResultIndexes(d.Type.Results)
		}
	}
}

func (s *windowScan) track(fn string, names ...string) {
	set, seen := s.tracked[fn]
	if !seen {
		set = map[string]bool{}
		s.tracked[fn] = set
	}
	added := !seen
	for _, name := range names {
		if name != "" && name != "_" && !set[name] {
			set[name] = true
			added = true
		}
	}
	if added {
		s.queue = append(s.queue, fn)
	}
}

func (s *windowScan) walk(fn string) {
	decl := s.funcs[fn]
	windows := s.tracked[fn]
	s.collectWindows(decl.Body, windows)
	offMain(decl.Body, func(n ast.Node) {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && windows[id.Name] && s.mainOwned[x.Sel.Name] {
				pos := s.fset.Position(x.Pos())
				s.reads[fmt.Sprintf("%s:%d:%d %s reads %s.%s", filepath.Base(pos.Filename), pos.Line, pos.Column, fn, id.Name, x.Sel.Name)] = true
			}
		case *ast.CallExpr:
			id, ok := x.Fun.(*ast.Ident)
			if !ok || !s.inTestFile[id.Name] {
				return
			}
			params := paramNames(s.funcs[id.Name].Type.Params)
			var passed []string
			for i, arg := range x.Args {
				if a, ok := arg.(*ast.Ident); ok && windows[a.Name] && i < len(params) {
					passed = append(passed, params[i])
				}
			}
			s.track(id.Name, passed...)
		}
	})
}

func (s *windowScan) collectWindows(body *ast.BlockStmt, windows map[string]bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if len(x.Rhs) != 1 {
				return true
			}
			call, ok := x.Rhs[0].(*ast.CallExpr)
			if !ok {
				return true
			}
			id, ok := call.Fun.(*ast.Ident)
			if !ok {
				return true
			}
			for _, i := range s.windowResults[id.Name] {
				if i < len(x.Lhs) {
					if name, ok := x.Lhs[i].(*ast.Ident); ok && name.Name != "_" {
						windows[name.Name] = true
					}
				}
			}
		case *ast.ValueSpec:
			if x.Type != nil && isWindowPointer(x.Type) {
				for _, name := range x.Names {
					windows[name.Name] = true
				}
			}
		}
		return true
	})
}

func offMain(body ast.Node, visit func(ast.Node)) {
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			return true
		}
		if call, ok := n.(*ast.CallExpr); ok && mainThreadCallbacks[calledName(call)] {
			for _, arg := range call.Args {
				if _, ok := arg.(*ast.FuncLit); !ok {
					offMain(arg, visit)
				}
			}
			return false
		}
		visit(n)
		return true
	})
}

func callsFunc(body *ast.BlockStmt, name string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == name {
				found = true
			}
		}
		return !found
	})
	return found
}

func calledName(call *ast.CallExpr) string {
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

func isWindowPointer(expr ast.Expr) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	id, ok := star.X.(*ast.Ident)
	return ok && id.Name == "Window"
}

func windowResultIndexes(results *ast.FieldList) []int {
	if results == nil {
		return nil
	}
	var out []int
	i := 0
	for _, field := range results.List {
		n := max(1, len(field.Names))
		for range n {
			if isWindowPointer(field.Type) {
				out = append(out, i)
			}
			i++
		}
	}
	return out
}

func paramNames(params *ast.FieldList) []string {
	var out []string
	for _, field := range params.List {
		if len(field.Names) == 0 {
			out = append(out, "")
			continue
		}
		for _, name := range field.Names {
			out = append(out, name.Name)
		}
	}
	return out
}

func compareScanPositions(a, b string) int {
	return strings.Compare(scanSortKey(a), scanSortKey(b))
}

func scanSortKey(read string) string {
	location, _, _ := strings.Cut(read, " ")
	parts := strings.Split(location, ":")
	if len(parts) != 3 {
		return read
	}
	return fmt.Sprintf("%s:%08s:%08s", parts[0], parts[1], parts[2])
}
