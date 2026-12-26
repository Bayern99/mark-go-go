package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowScopeInBindings(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return repositoryDir(path, entry)
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, pos := range unsafeWindowCalls(file) {
			t.Errorf("%s: capture the window context before binding", fset.Position(pos))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func unsafeWindowCalls(file *ast.File) []token.Pos {
	imports := map[string]string{}
	for _, spec := range file.Imports {
		path := strings.Trim(spec.Path.Value, "\"")
		switch path {
		case "github.com/egoist/mygo/style", "github.com/egoist/mygo/ui", "github.com/Bayern99/mark-go-go/internal/portrait":
			name := filepath.Base(path)
			alias := name
			if spec.Name != nil {
				alias = spec.Name.Name
			}
			imports[alias] = name
		}
	}
	if len(imports) == 0 {
		return nil
	}
	nameOf := func(fn ast.Expr) string {
		switch x := fn.(type) {
		case *ast.IndexExpr:
			fn = x.X
		case *ast.IndexListExpr:
			fn = x.X
		}
		if s, ok := fn.(*ast.SelectorExpr); ok {
			id, ok := s.X.(*ast.Ident)
			if ok && imports[id.Name] != "" {
				return imports[id.Name] + "." + s.Sel.Name
			}
			return "." + s.Sel.Name
		}
		if id, ok := fn.(*ast.Ident); ok && file.Name.Name == "portrait" {
			return "portrait." + id.Name
		}
		return ""
	}
	isPortraitBinding := func(name string) bool {
		switch name {
		case "portrait.DynamicStyle", "portrait.SurfaceStyle", "portrait.BackgroundStyle", "portrait.ColorStyle", "portrait.BorderColorStyle":
			return true
		}
		return false
	}
	var bad []token.Pos
	inspect := func(arg ast.Expr) {
		fn, ok := arg.(*ast.FuncLit)
		if !ok {
			return
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.CallExpr:
				name := nameOf(x.Fun)
				switch name {
				case "ui.Current", "portrait.CurrentTokens", "portrait.Loops", "portrait.Animates", "portrait.Transition", "portrait.Opaque":
				default:
					if !isPortraitBinding(name) {
						return true
					}
				}
				bad = append(bad, x.Pos())
			}
			return true
		})
	}
	for n := range ast.Preorder(file) {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			continue
		}
		name := nameOf(call.Fun)
		switch name {
		case "ui.Show", "ui.DynamicOn", "ui.Text", "ui.NewMemo", "ui.OnCleanup", ".Label", ".Disabled", ".Checked":
			inspect(call.Args[0])
		case "ui.For", "ui.NewMemoFunc":
			for _, arg := range call.Args[:min(2, len(call.Args))] {
				inspect(arg)
			}
		case "ui.NewSignalFunc", "ui.WatchFunc":
			inspect(call.Args[len(call.Args)-1])
		default:
			if strings.HasPrefix(name, "style.") || isPortraitBinding(name) {
				inspect(call.Args[0])
			}
		}
	}
	return bad
}

func TestWindowScopeBoundaries(t *testing.T) {
	const src = `package fixture
 import (
  w "github.com/egoist/mygo/ui"
  s "github.com/egoist/mygo/style"
  p "github.com/Bayern99/mark-go-go/internal/portrait"
 )
 func view(){
  c:=w.Current()
  s.Dynamic(func(){p.TokensOf(c); w.Current()})
  w.NewMemo[int](func(){p.Loops()})
  p.DynamicStyle(func(){p.SurfaceStyle(nil)})
  w.Show(func(){p.CurrentTokens()}, func(){w.Current()})
  w.Watch(func(){w.Current()},func(){w.Current()})
  w.Dynamic(func(){w.Current()})
  w.Text(func(){c.Post(func(){w.Current()})})
 }`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "fixture.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	got := unsafeWindowCalls(file)
	want := []string{"w.Current()", "p.Loops()", "p.SurfaceStyle(nil)", "p.CurrentTokens()"}
	if len(got) != len(want) {
		t.Fatalf("unsafe calls = %v, want %v", got, want)
	}
	for i, pos := range got {
		at := fset.Position(pos)
		if !strings.HasPrefix(src[at.Offset:], want[i]) {
			t.Errorf("%s: expected %s", at, want[i])
		}
	}
}
