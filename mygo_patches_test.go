package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

func TestMyGoExportedLocalPatchAPIs(t *testing.T) {
	var docOpts mygo.DocumentsOptions[string]
	docOpts.Command = func(mygo.MenuRole, *mygo.Document[string], *mygo.Window) bool { return false }
	docOpts.DocumentFocused = func(*mygo.Document[string]) {}
	docOpts.DocumentOpened = func(*mygo.Document[string]) {}
	docOpts.BeforeWindowClose = func(*mygo.Window) bool { return false }
	docOpts.PathChange = func(*mygo.Document[string]) error { return nil }
	docOpts.ReservePath = func(*mygo.Document[string], string) (func(), error) { return nil, nil }
	docOpts.AfterStart = func() {}
	_ = docOpts

	var _ func(*mygo.Documents[string], *mygo.Window) []*mygo.Document[string] = (*mygo.Documents[string]).ForWindowAll
	var _ func(*mygo.Documents[string], *mygo.Document[string]) = (*mygo.Documents[string]).SetActive
	var _ func(*mygo.Documents[string], *mygo.Window, string) = (*mygo.Documents[string]).ClearActive
	var _ func(*mygo.Documents[string], *mygo.Document[string], *mygo.Window) = (*mygo.Documents[string]).Attach
	var _ func(*mygo.Documents[string], *mygo.Document[string]) = (*mygo.Documents[string]).Detach
	var _ func(*mygo.Documents[string], *mygo.Window) error = (*mygo.Documents[string]).CloseDocumentGroup
	var _ func(*mygo.Documents[string], []*mygo.Document[string]) error = (*mygo.Documents[string]).CloseDocuments

	var _ func(*mygo.Document[string]) string = (*mygo.Document[string]).ID
	var _ func(*mygo.Document[string]) *mygo.Window = (*mygo.Document[string]).Window
	var _ func(*mygo.Document[string]) error = (*mygo.Document[string]).CloseDocument
	var _ func(*mygo.Document[string]) error = (*mygo.Document[string]).ConfirmClose
	var _ func(*mygo.Document[string], func()) func() = (*mygo.Document[string]).OnClosed

	var _ func() = mygo.RefreshDocumentMenus
	var _ func() bool = mygo.MenuActivationByKeyboard
	var quitEv mygo.QuitEvent
	_ = quitEv.Keyboard

	var _ func(*mygo.Window, string) bool = (*mygo.Window).CanEditContent
	var _ func(*mygo.Window, string) = (*mygo.Window).EditContent

	var _ func(*ui.Context) bool = (*ui.Context).KeyboardInput
	var _ func(*ui.Tester, string) (ui.Rect, bool) = (*ui.Tester).FindText

	var mdTheme markdown.Theme
	_ = mdTheme.CodeLabelSize
	_ = mdTheme.ListNumberSize
	_ = mdTheme.ImagePlaceholderSize

	var _ func(string) *editor.Buffer = editor.NewSourceBuffer
	var _ func(*editor.Buffer, uint64, int, int, string) bool = (*editor.Buffer).ReplaceAtVersion
	var _ func(*editor.Buffer, uint64, int, int, string, any) bool = (*editor.Buffer).ReplaceCompositionAtVersion
	var _ func(*editor.Buffer, any) = (*editor.Buffer).EndComposition
	var _ func(*editor.Buffer) = (*editor.Buffer).EndTyping
	var _ func(*editor.Buffer) uint64 = (*editor.Buffer).UndoStateID
	var _ func(editor.Snapshot, int, int) string = editor.Snapshot.RawSlice

	var proj editor.TextProjection
	proj.Text = func(int, int) string { return "" }
	proj.SourceOffset = func(int) int { return 0 }
	proj.Markdown = func(int, int) string { return "" }

	var col editor.ReadingColumn
	_ = col.Width
	_ = col.Left
	_ = col.Right

	var blk editor.Block
	_ = blk.Width

	var bg editor.LineBackground
	_ = bg.Radius
	_ = bg.Stroke
	_ = bg.StrokeColor
	_ = bg.ReadingColumn
	_ = bg.PaddingLeft
	_ = bg.PaddingRight
	_ = bg.PaddingTop
	_ = bg.PaddingBottom

	var ls editor.LineStyle
	_ = ls.Left
	_ = ls.Right

	var ts editor.TokenStyle
	_ = ts.Family

	var st editor.State
	st.Projection = &proj
	st.ReadingColumn = col
	var _ func(*editor.State, editor.TextAlign) = (*editor.State).SetTextAlign
	var _ func(*editor.State) editor.TextAlign = (*editor.State).TextAlign
	var _ func(*editor.State) bool = (*editor.State).Composing
	_ = []editor.TextAlign{editor.AlignLeft, editor.AlignCenter, editor.AlignRight}

	var g glass.Glass
	_ = g
}

func TestMyGoVendoredLocalPatchFilesPresent(t *testing.T) {
	required := []string{
		"third_party/mygo/SOURCE.txt",
		"third_party/mygo/cmd/mygo/LICENSE-Unicode.txt",
		"third_party/mygo/document_group.go",
		"third_party/mygo/document_group_test.go",
		"third_party/mygo/local_patches_test.go",
		"third_party/mygo/menu_quit_test.go",
		"third_party/mygo/internal/windows/menuinput.go",
		"third_party/mygo/internal/windows/menuinput_test.go",
		"third_party/mygo/ui/input_mode_test.go",
		"third_party/mygo/ui/local_patches_test.go",
		"third_party/mygo/ui/path_test.go",
		"third_party/mygo/ui/markdown/theme_test.go",
		"third_party/mygo/ui/editor/align.go",
		"third_party/mygo/ui/editor/align_test.go",
		"third_party/mygo/ui/editor/line_decorations_test.go",
		"third_party/mygo/ui/editor/local_patches_test.go",
	}
	for _, path := range required {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("missing vendored local patch file %s: %v", path, err)
		}
	}
	if _, err := os.Stat("third_party/mygo/plugins/glass/group.go"); !os.IsNotExist(err) {
		t.Errorf("third_party/mygo/plugins/glass/group.go must stay omitted (ui/shader is not vendored)")
	}
}

func parseMyGoSource(t *testing.T, relPath string) (*token.FileSet, *ast.File, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash(relPath))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, relPath, raw, 0)
	if err != nil {
		t.Fatal(err)
	}
	return fset, file, string(raw)
}

func findFuncDecl(t *testing.T, file *ast.File, name string) *ast.FuncDecl {
	t.Helper()
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Name.Name == name {
			return fn
		}
	}
	t.Fatalf("function %s not found", name)
	return nil
}

func findVarValue(t *testing.T, file *ast.File, name string) ast.Expr {
	t.Helper()
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, ident := range vs.Names {
				if ident.Name == name && i < len(vs.Values) {
					return vs.Values[i]
				}
			}
		}
	}
	t.Fatalf("var %s not found", name)
	return nil
}

func findStructType(t *testing.T, file *ast.File, name string) *ast.StructType {
	t.Helper()
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || ts.Name.Name != name {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if ok {
				return st
			}
		}
	}
	t.Fatalf("struct %s not found", name)
	return nil
}

func renderASTNode(t *testing.T, fset *token.FileSet, node any) string {
	t.Helper()
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, node); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func assertContainsAll(t *testing.T, label, text string, want ...string) {
	t.Helper()
	for _, needle := range want {
		if !strings.Contains(text, needle) {
			t.Errorf("%s missing %q", label, needle)
		}
	}
}

func assertContainsNone(t *testing.T, label, text string, forbidden ...string) {
	t.Helper()
	for _, needle := range forbidden {
		if strings.Contains(text, needle) {
			t.Errorf("%s unexpectedly contains %q", label, needle)
		}
	}
}

func TestQuitCanceledReadsGroupClosingBeforeLock(t *testing.T) {
	_, docFile, _ := parseMyGoSource(t, "third_party/mygo/document.go")
	docBase := findStructType(t, docFile, "docBase")
	var closingIdx, closedIdx, ioIdx = -1, -1, -1
	idx := 0
	for _, field := range docBase.Fields.List {
		for _, name := range field.Names {
			switch name.Name {
			case "closing":
				closingIdx = idx
			case "closed":
				closedIdx = idx
			case "io":
				ioIdx = idx
			}
			idx++
		}
	}
	if closingIdx < 0 || closedIdx < 0 || ioIdx < 0 || closingIdx >= ioIdx || closingIdx > closedIdx {
		t.Fatalf("docBase.closing must sit in the b.mu-protected section beside closed before io: closing=%d closed=%d io=%d", closingIdx, closedIdx, ioIdx)
	}

	groupFset, groupFile, _ := parseMyGoSource(t, "third_party/mygo/document_group.go")
	closeDocText := renderASTNode(t, groupFset, findFuncDecl(t, groupFile, "closeDocument"))
	assertContainsAll(t, "closeDocument", closeDocText,
		"b.mu.Lock()",
		"b.closing = true",
		"b.confirmClose()",
		"b.closing = false",
	)

	flowFset, flowFile, _ := parseMyGoSource(t, "third_party/mygo/document_flow.go")
	quitCanceledText := renderASTNode(t, flowFset, findFuncDecl(t, flowFile, "documentsQuitCanceled"))
	groupClosingAt := strings.Index(quitCanceledText, "b.isGroupClosing()")
	lockAt := strings.Index(quitCanceledText, "b.mu.Lock()")
	if groupClosingAt < 0 || lockAt < 0 || groupClosingAt > lockAt {
		t.Fatalf("documentsQuitCanceled must read b.isGroupClosing() before b.mu.Lock(); groupClosingAt=%d lockAt=%d\n%s", groupClosingAt, lockAt, quitCanceledText)
	}
	assertContainsAll(t, "documentsQuitCanceled", quitCanceledText,
		"b.discarded && !b.closing && !b.closed && !groupClosing",
	)
}

func TestMyGoDarwinLazyWebKitInit(t *testing.T) {
	objcFset, objcFile, _ := parseMyGoSource(t, "third_party/mygo/internal/darwin/objc.go")
	loadText := renderASTNode(t, objcFset, findFuncDecl(t, objcFile, "load"))
	assertContainsNone(t, "darwin objc load()", loadText, "WebKit.framework")
	loadWebKitText := renderASTNode(t, objcFset, findVarValue(t, objcFile, "loadWebKit"))
	assertContainsAll(t, "darwin loadWebKit", loadWebKitText,
		"sync.OnceFunc",
		"/System/Library/Frameworks/WebKit.framework/WebKit",
	)

	appFset, appFile, _ := parseMyGoSource(t, "third_party/mygo/internal/darwin/app.go")
	regClassesText := renderASTNode(t, appFset, findFuncDecl(t, appFile, "registerClasses"))
	assertContainsNone(t, "darwin registerClasses()", regClassesText, "registerSchemeHandler")
	webViewAvailText := renderASTNode(t, appFset, findFuncDecl(t, appFile, "WebViewAvailable"))
	assertContainsAll(t, "darwin WebViewAvailable()", webViewAvailText, "loadWebKit()", `hasClass("WKWebView")`)

	winFset, winFile, _ := parseMyGoSource(t, "third_party/mygo/internal/darwin/window.go")
	createWebViewText := renderASTNode(t, winFset, findFuncDecl(t, winFile, "createWebView"))
	assertContainsAll(t, "darwin createWebView()", createWebViewText, "registerWebClasses()")
	regDelegateText := renderASTNode(t, winFset, findFuncDecl(t, winFile, "registerWindowDelegate"))
	assertContainsNone(t, "darwin registerWindowDelegate()", regDelegateText,
		"WKNavigationDelegate",
		"WKUIDelegate",
		"WKScriptMessageHandler",
		"WKDownloadDelegate",
	)
	regWebClassesText := renderASTNode(t, winFset, findVarValue(t, winFile, "registerWebClasses"))
	assertContainsAll(t, "darwin registerWebClasses", regWebClassesText,
		"sync.OnceFunc",
		"loadWebKit()",
		"registerSchemeHandler()",
		"WKNavigationDelegate",
		"WKUIDelegate",
		"WKScriptMessageHandler",
		"WKDownloadDelegate",
		"AddProtocol",
		`"MyGoWebView"`,
	)

	rulesFset, rulesFile, _ := parseMyGoSource(t, "third_party/mygo/internal/darwin/content_rules.go")
	compileRulesText := renderASTNode(t, rulesFset, findFuncDecl(t, rulesFile, "compileContentRules"))
	assertContainsAll(t, "darwin compileContentRules()", compileRulesText,
		"loadWebKit()",
		`hasClass("WKContentRuleListStore")`,
	)

	sessFset, sessFile, _ := parseMyGoSource(t, "third_party/mygo/internal/darwin/session.go")
	newDataStoreText := renderASTNode(t, sessFset, findFuncDecl(t, sessFile, "NewDataStore"))
	assertContainsAll(t, "darwin NewDataStore()", newDataStoreText, "loadWebKit()")
	websiteDataStoreText := renderASTNode(t, sessFset, findFuncDecl(t, sessFile, "websiteDataStore"))
	assertContainsAll(t, "darwin websiteDataStore()", websiteDataStoreText, "loadWebKit()")
}

func TestMyGoDarwinWindowForwardsCtrlTab(t *testing.T) {
	winFset, winFile, _ := parseMyGoSource(t, "third_party/mygo/internal/darwin/window.go")
	regWinText := renderASTNode(t, winFset, findFuncDecl(t, winFile, "registerWindowClasses"))
	assertContainsAll(t, "darwin MyGoWindow sendEvent:", regWinText,
		`"MyGoWindow"`,
		`"sendEvent:"`,
		"0x30",
		"platform.ModCtrl",
		"platform.ModShift",
		`"isKeyWindow"`,
		`"attachedSheet"`,
		`"firstResponder"`,
		"theBackend.surfaceOf(responder)",
		"!s.w.sheet",
		`send(responder, "keyDown:", uintptr(ev))`,
	)
}

func TestMyGoDarwinMenuKeyboardSourceAndQuit(t *testing.T) {
	menuFset, menuFile, _ := parseMyGoSource(t, "third_party/mygo/internal/darwin/menu.go")
	roleSelText := renderASTNode(t, menuFset, findVarValue(t, menuFile, "nativeRoleSel"))
	assertContainsNone(t, "darwin nativeRoleSel", roleSelText, `"quit"`, `"terminate:"`)

	menuTargetText := renderASTNode(t, menuFset, findFuncDecl(t, menuFile, "registerMenuTarget"))
	assertContainsAll(t, "darwin registerMenuTarget()", menuTargetText,
		`"mygoMenuItemClicked:"`,
		`"currentEvent"`,
		`"type"`,
		"keyDown",
		"keyUp",
		"platform.DispatchMenuActivation",
	)
}

func TestMyGoDarwinWebViewEditMenuAndValidation(t *testing.T) {
	wvFset, wvFile, _ := parseMyGoSource(t, "third_party/mygo/internal/darwin/webview.go")
	editCmdText := renderASTNode(t, wvFset, findFuncDecl(t, wvFile, "handleWebViewEditCommand"))
	assertContainsAll(t, "darwin handleWebViewEditCommand()", editCmdText,
		`"firstResponder"`,
		`"isDescendantOf:"`,
		`"undo"`,
		`"redo"`,
		"w.h.MenuItemClicked",
	)

	winFset, winFile, _ := parseMyGoSource(t, "third_party/mygo/internal/darwin/window.go")
	regWebText := renderASTNode(t, winFset, findVarValue(t, winFile, "registerWebClasses"))
	assertContainsAll(t, "darwin MyGoWebView edit methods", regWebText,
		`"undo:"`,
		`handleWebViewEditCommand(self, sender, "undo")`,
		`"redo:"`,
		`handleWebViewEditCommand(self, sender, "redo")`,
		`"validateMenuItem:"`,
		`sel("undo:")`,
		`sel("redo:")`,
		`"instancesRespondToSelector:"`,
		`"validateUserInterfaceItem:"`,
	)
}

func TestMyGoLinuxMenuKeyboardSourceAndDocumentHistory(t *testing.T) {
	ffiFset, ffiFile, _ := parseMyGoSource(t, "third_party/mygo/internal/linux/ffi.go")
	ffiLoadText := renderASTNode(t, ffiFset, findFuncDecl(t, ffiFile, "load"))
	assertContainsAll(t, "linux ffi load()", ffiLoadText,
		"&gtkGetCurrentEvent",
		`"gtk_get_current_event"`,
	)

	menuFset, menuFile, _ := parseMyGoSource(t, "third_party/mygo/internal/linux/menu.go")
	initMenuText := renderASTNode(t, menuFset, findFuncDecl(t, menuFile, "initMenuCallbacks"))
	assertContainsAll(t, "linux initMenuCallbacks()", initMenuText,
		"HandlesDocumentHistory() bool",
		`role == "undo" || role == "redo"`,
		"gtkGetCurrentEvent()",
		"keyPress",
		"keyRelease",
		"gdkEventFree(event)",
		"platform.DispatchMenuActivation(w.h, id, keyboard)",
		"platform.DispatchMenuActivation(b.h, id, keyboard)",
	)
}

func TestMyGoWindowsMenuSessionInputAndDocumentHistory(t *testing.T) {
	_, _, win32Src := parseMyGoSource(t, "third_party/mygo/internal/windows/win32.go")
	assertContainsAll(t, "windows win32.go", win32Src, "wmMenuSelect")

	miFset, miFile, _ := parseMyGoSource(t, "third_party/mygo/internal/windows/menuinput.go")
	_ = findStructType(t, miFile, "menuInput")
	menuSelectText := renderASTNode(t, miFset, findFuncDecl(t, miFile, "menuSelect"))
	assertContainsAll(t, "windows menuInput.menuSelect()", menuSelectText,
		"hiword(wp) == 0xFFFF && lp == 0",
		"mfMouseSelect",
		"menuSourcePointer",
		"menuSourceKeyboard",
	)
	_ = findFuncDecl(t, miFile, "enter")
	_ = findFuncDecl(t, miFile, "leave")
	_ = findFuncDecl(t, miFile, "keyMenu")
	_ = findFuncDecl(t, miFile, "byKeyboard")

	menuFset, menuFile, _ := parseMyGoSource(t, "third_party/mygo/internal/windows/menu.go")
	popupText := renderASTNode(t, menuFset, findFuncDecl(t, menuFile, "popupMenuBar"))
	assertContainsAll(t, "windows popupMenuBar()", popupText, "w.b.menuCommandWithInput(cmd, w, w.menuInput.byKeyboard())")
	menuCmdText := renderASTNode(t, menuFset, findFuncDecl(t, menuFile, "menuCommandWithInput"))
	assertContainsAll(t, "windows menuCommandWithInput()", menuCmdText,
		`e.role != "undo" && e.role != "redo"`,
		"platform.DispatchMenuActivation(w.h, e.uid, keyboard)",
		"platform.DispatchMenuActivation(b.h, e.uid, keyboard)",
	)

	winFset, winFile, _ := parseMyGoSource(t, "third_party/mygo/internal/windows/window.go")
	winStructText := renderASTNode(t, winFset, findStructType(t, winFile, "window"))
	assertContainsAll(t, "windows window struct", winStructText, "menuInput")
	msgText := renderASTNode(t, winFset, findFuncDecl(t, winFile, "message"))
	assertContainsAll(t, "windows window.message()", msgText,
		"w.b.menuCommandWithInput(loword(wp), w, hiword(wp) == 1 || w.menuInput.byKeyboard())",
		"case wmMenuSelect:",
		"w.menuInput.menuSelect(wp, lp)",
		"w.menuInput.enter()",
		"w.menuInput.leave()",
		"w.menuInput.keyMenu()",
	)

	surfFset, surfFile, _ := parseMyGoSource(t, "third_party/mygo/internal/windows/surface.go")
	surfShortcutText := renderASTNode(t, surfFset, findFuncDecl(t, surfFile, "menuShortcut"))
	assertContainsAll(t, "windows surface.menuShortcut()", surfShortcutText, "w.b.menuCommandWithInput(cmd, w, true)")

	wvFset, wvFile, _ := parseMyGoSource(t, "third_party/mygo/internal/windows/webview.go")
	accelText := renderASTNode(t, wvFset, findFuncDecl(t, wvFile, "acceleratorKeyPressed"))
	assertContainsAll(t, "windows webview.acceleratorKeyPressed()", accelText, "w.b.menuCommandWithInput(cmd, w, true)")
}

func TestMyGoModuleLocalPatchTestSuites(t *testing.T) {
	cmd := exec.Command("go", "test", "-count=1",
		"github.com/egoist/mygo",
		"github.com/egoist/mygo/ui",
		"github.com/egoist/mygo/ui/editor",
		"github.com/egoist/mygo/ui/markdown",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("vendored MyGo patch tests failed: %v\n%s", err, out)
	}
}
