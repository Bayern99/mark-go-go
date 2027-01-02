package genui

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/usererror"
)

const (
	statementFaultFloor     = 2
	statementFaultShare     = 10
	unknownPropFaultFloor   = 6
	unknownPropFaultShare   = 2
	maxExtraStateIssueIDs   = 3
	maxExtraStateIDRunes    = 24
	maxStateLintErrorRunes  = 440
	maxCalcIDRunes          = 36
	maxCalcPathRunes        = 36
	maxCalcDetailRunes      = 200
	maxExtraCalcFailures    = 3
	maxCalcErrorRunes       = 440
	maxSyntaxIssuesReported = 8
)

type viewMessage[Component any] struct {
	CreateSurface    *componentBatch[Component] `json:"createSurface"`
	UpdateComponents *componentBatch[Component] `json:"updateComponents"`
}

type componentBatch[Component any] struct {
	SurfaceID  string      `json:"surfaceId"`
	CatalogID  string      `json:"catalogId"`
	Components []Component `json:"components"`
}

func (m viewMessage[Component]) batch() *componentBatch[Component] {
	if m.CreateSurface != nil {
		return m.CreateSurface
	}
	return m.UpdateComponents
}

type statementMessage = viewMessage[string]

func WritesStatements(a2ui json.RawMessage) bool {
	var messages []statementMessage
	return json.Unmarshal(a2ui, &messages) == nil && len(messages) > 0 && messages[0].CreateSurface != nil && messages[0].CreateSurface.CatalogID == StatementCatalogID
}

type sourceVisitKey struct {
	el    *openuilang.Element
	owner string
}

type statementSourceKey struct {
	statement string
	sourceID  string
}

func eachSourceIDWithOwner(value any, owner string, seen map[sourceVisitKey]bool, visit func(owner, id string)) {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			eachSourceIDWithOwner(item, owner, seen, visit)
		}
	case *openuilang.Object:
		for _, key := range v.Keys {
			eachSourceIDWithOwner(v.Values[key], owner, seen, visit)
		}
	case *openuilang.Element:
		if v == nil {
			return
		}
		if v.StatementID != "" {
			owner = v.StatementID
		}
		if owner == "" {
			owner = "root"
		}
		key := sourceVisitKey{el: v, owner: owner}
		if seen[key] {
			return
		}
		seen[key] = true
		if v.Type == "Source" {
			ids, _ := v.Props.Values["sources"].([]any)
			for _, id := range ids {
				if text, ok := id.(string); ok {
					visit(owner, text)
				}
			}
		}
		eachSourceIDWithOwner(v.Props, owner, seen, visit)
	}
}

type DegradedProperty struct {
	Statement string `json:"statement"`
	Component string `json:"component"`
	Property  string `json:"property"`
	Message   string `json:"message"`
}

type CandidateMetrics struct {
	FormCount           int             `json:"formCount,omitempty"`
	InteractiveCount    int             `json:"interactiveCount,omitempty"`
	NoActionButtonCount int             `json:"noActionButtonCount,omitempty"`
	SyntaxIssueCount    int             `json:"syntaxIssueCount,omitempty"`
	ExecVerifyStats     ExecVerifyStats `json:"execVerifyStats,omitzero"`
}

type CandidateReport struct {
	Degraded []DegradedProperty
	CandidateMetrics
}

var statementCatalogComponents = sync.OnceValue(func() map[string]bool {
	names := genuikit.ComponentNames()
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[n] = true
	}
	return set
})

func isPureLayoutContainer(comp string) bool {
	switch comp {
	case "Col", "Row", "Box", "Grid", "Card", "Source", "Form", "Carousel":
		return true
	}
	return false
}

func isInteractiveControlType(comp string) bool {
	switch comp {
	case "Input", "TextArea", "Select", "Checkbox", "RadioGroup", "SegmentedControl", "Slider", "DatePicker", "Button", "IconButton", "Pressable", "Timer", "Flashcard":
		return true
	}
	return false
}

func formatSyntaxIssueLine(iss openuilang.SyntaxIssue) string {
	stmt := iss.StatementID
	if stmt == "" {
		stmt = "root"
	}
	stmt = clipCalcLabel(stmt, maxCalcIDRunes)
	msg := strings.TrimSpace(iss.Message)
	if iss.Opener != "" && !strings.Contains(msg, fmt.Sprintf("%q", iss.Opener)) {
		msg = fmt.Sprintf("%s (opener %q)", msg, iss.Opener)
	}
	return fmt.Sprintf("[%s] line %d col %d: %s", stmt, iss.Line, iss.Column, msg)
}

type syntaxIssueKey struct {
	kind        openuilang.SyntaxIssueKind
	statementID string
	opener      string
	token       string
}

func makeSyntaxIssueKey(iss openuilang.SyntaxIssue) syntaxIssueKey {
	return syntaxIssueKey{
		kind:        iss.Kind,
		statementID: iss.StatementID,
		opener:      iss.Opener,
		token:       iss.Token,
	}
}

func checkStatementSyntax(library *openuilang.Library, batches [][]string, program *openuilang.Program, base *BaseView) (int, error) {
	var issues []openuilang.SyntaxIssue
	incomplete := program != nil && program.Incomplete

	if delta := newStatementBaseDelta(base, batches, library); delta != nil {
		for _, batch := range batches[len(base.statementBatches):] {
			batchText := strings.Join(batch, "\n")
			issues = append(issues, openuilang.CheckSyntax(batchText)...)
		}
		baseProgram := delta.baseProgram()
		if baseProgram.Incomplete {
			incomplete = false
		}
		baseIssueSet := map[syntaxIssueKey]bool{}
		for _, iss := range baseProgram.SyntaxIssues() {
			baseIssueSet[makeSyntaxIssueKey(iss)] = true
		}
		seen := make(map[openuilang.SyntaxIssue]bool, len(issues))
		for _, iss := range issues {
			seen[iss] = true
		}
		if program != nil {
			for _, iss := range program.SyntaxIssues() {
				if seen[iss] {
					continue
				}
				if !delta.touched[iss.StatementID] && baseIssueSet[makeSyntaxIssueKey(iss)] {
					continue
				}
				seen[iss] = true
				issues = append(issues, iss)
			}
		}
	} else {
		if len(batches) == 1 {
			issues = openuilang.CheckSyntax(strings.Join(batches[0], "\n"))
			if len(issues) == 0 && program != nil {
				issues = program.SyntaxIssues()
			}
		} else {
			seen := map[openuilang.SyntaxIssue]bool{}
			for _, batch := range batches {
				for _, iss := range openuilang.CheckSyntax(strings.Join(batch, "\n")) {
					if !seen[iss] {
						seen[iss] = true
						issues = append(issues, iss)
					}
				}
			}
			if program != nil {
				for _, iss := range program.SyntaxIssues() {
					if !seen[iss] {
						seen[iss] = true
						issues = append(issues, iss)
					}
				}
			}
		}
	}

	if len(issues) == 0 && !incomplete {
		return 0, nil
	}
	count := len(issues)
	if count == 0 {
		count = 1
	}
	firstStmt := "root"
	if len(issues) > 0 && issues[0].StatementID != "" {
		firstStmt = clipCalcLabel(issues[0].StatementID, maxCalcIDRunes)
	}
	var b strings.Builder
	if len(issues) == 0 {
		b.WriteString("Syntax error: [root] line 1 col 1: incomplete statement or unclosed expression.")
	} else if len(issues) == 1 {
		b.WriteString("Syntax error: ")
		b.WriteString(formatSyntaxIssueLine(issues[0]))
	} else {
		fmt.Fprintf(&b, "Syntax error (%d issues):", len(issues))
		limit := min(len(issues), maxSyntaxIssuesReported)
		for i := 0; i < limit; i++ {
			b.WriteByte('\n')
			b.WriteString(formatSyntaxIssueLine(issues[i]))
		}
		if len(issues) > limit {
			fmt.Fprintf(&b, "\n(+%d more syntax issues)", len(issues)-limit)
		}
	}
	return count, newValidationError("INVALID_SYNTAX", b.String(), "/a2ui", firstStmt)
}

func hasRootStatement(text string, program *openuilang.Program) bool {
	if slices.Contains(openuilang.Names(text), "root") {
		return true
	}
	if program != nil {
		for _, e := range program.Errors {
			if e.Code == "no-root" && strings.Contains(e.Message, "root does not evaluate to a component") {
				return true
			}
		}
	}
	return false
}

func validateRenderableRoot(root *openuilang.Element) error {
	if root == nil {
		return newValidationError("EMPTY_VIEW", "The view evaluated to an empty or error-only root with no renderable catalog components.", "/a2ui", "root")
	}
	catalogSet := statementCatalogComponents()
	hasAnyCatalog := false
	hasNonContainerCatalog := false

	seen := map[*openuilang.Element]bool{}
	steps := 0
	var walk func(value any)
	walk = func(value any) {
		if steps >= maxExecSnapshotNodes {
			return
		}
		steps++
		switch v := value.(type) {
		case []any:
			for _, item := range v {
				if steps >= maxExecSnapshotNodes {
					return
				}
				switch item.(type) {
				case *openuilang.Element, []any:
					walk(item)
				}
			}
		case *openuilang.Element:
			if v == nil || seen[v] {
				return
			}
			seen[v] = true
			if catalogSet[v.Type] {
				hasAnyCatalog = true
				if !isPureLayoutContainer(v.Type) {
					hasNonContainerCatalog = true
				}
			}
			if v.Props == nil {
				return
			}
			switch v.Type {
			case "Popover":
				walk(propValue(v.Props, "trigger"))
				walk(propValue(v.Props, "content"))
			case "Flashcard":
				walk(propValue(v.Props, "front"))
				walk(propValue(v.Props, "back"))
			case "List":
				walk(propValue(v.Props, "items"))
			case "Table":
				walk(propValue(v.Props, "rows"))
			case "Text":
				textVal := propValue(v.Props, "text")
				switch textVal.(type) {
				case *openuilang.Element, []any:
					walk(textVal)
				}
			default:
				if children := propValue(v.Props, "children"); children != nil {
					walk(children)
				}
			}
		}
	}

	walk(root)
	if !hasAnyCatalog {
		return newValidationError("EMPTY_VIEW", "The view evaluated to an empty or error-only root with no renderable catalog components.", "/a2ui", "root")
	}
	if !hasNonContainerCatalog {
		return newValidationError("EMPTY_VIEW", "The view evaluated to an empty container with no renderable catalog components.", "/a2ui", "root")
	}
	return nil
}

type callArgTokens struct {
	index int
	name  string
	val   []canonicalToken
}

func nonNewlineCanonicalTokens(src string) []canonicalToken {
	all := lexCanonical(src)
	out := make([]canonicalToken, 0, len(all))
	for _, tok := range all {
		if tok.kind != cTokNewline && tok.kind != cTokEOF {
			out = append(out, tok)
		}
	}
	return out
}

func statementHeadAndExprTokens(raw string) (isTemplate bool, params []string, expr []canonicalToken) {
	toks := nonNewlineCanonicalTokens(raw)
	if len(toks) >= 2 && toks[1].kind == cTokEquals {
		return false, nil, toks[2:]
	}
	if len(toks) >= 4 && (toks[0].kind == cTokIdent || toks[0].kind == cTokType) && toks[1].kind == cTokLParen {
		for i := 2; i < len(toks); i++ {
			if toks[i].kind == cTokRParen {
				if i+1 < len(toks) && toks[i+1].kind == cTokEquals {
					for j := 2; j < i; j++ {
						if toks[j].kind == cTokIdent || toks[j].kind == cTokType {
							params = append(params, toks[j].text)
						}
					}
					return true, params, toks[i+2:]
				}
				break
			}
		}
	}
	return false, nil, toks
}

func statementExprTokens(raw string) []canonicalToken {
	_, _, expr := statementHeadAndExprTokens(raw)
	return expr
}

func splitCallArgsTokens(tokens []canonicalToken, lparenIdx int) []callArgTokens {
	var args []callArgTokens
	depth := 0
	argIdx := 0
	start := lparenIdx + 1
	finish := func(end int) {
		slice := tokens[start:end]
		if len(slice) == 0 && len(args) == 0 && argIdx == 0 {
			return
		}
		arg := callArgTokens{index: argIdx, val: slice}
		if len(slice) >= 2 && slice[0].kind == cTokIdent && slice[1].kind == cTokColon {
			arg.name = slice[0].text
			arg.val = slice[2:]
		}
		args = append(args, arg)
	}
	for i := lparenIdx + 1; i < len(tokens); i++ {
		switch tokens[i].kind {
		case cTokLParen, cTokLBrack, cTokLBrace:
			depth++
		case cTokRParen, cTokRBrack, cTokRBrace:
			if depth == 0 {
				if tokens[i].kind == cTokRParen {
					finish(i)
					return args
				}
				return args
			}
			depth--
		case cTokComma:
			if depth == 0 {
				finish(i)
				argIdx++
				start = i + 1
			}
		}
	}
	if start < len(tokens) {
		finish(len(tokens))
	}
	return args
}

func stripWrappingParensTokens(tokens []canonicalToken) []canonicalToken {
	for len(tokens) >= 2 && tokens[0].kind == cTokLParen && tokens[len(tokens)-1].kind == cTokRParen {
		depth := 0
		wrapped := true
		for i := 0; i < len(tokens)-1; i++ {
			switch tokens[i].kind {
			case cTokLParen, cTokLBrack, cTokLBrace:
				depth++
			case cTokRParen, cTokRBrack, cTokRBrace:
				depth--
				if depth == 0 {
					wrapped = false
				}
			}
			if !wrapped {
				break
			}
		}
		if !wrapped {
			break
		}
		tokens = tokens[1 : len(tokens)-1]
	}
	return tokens
}

func isEmptyOrNullActionTokens(val []canonicalToken, rawStmts map[string]string, depth int) bool {
	val = stripWrappingParensTokens(val)
	if len(val) == 0 {
		return true
	}
	if len(val) == 1 && val[0].kind == cTokKeyword && val[0].text == "null" {
		return true
	}
	if len(val) >= 3 && val[0].kind == cTokType && val[0].text == "Action" && val[1].kind == cTokLParen {
		actionArgs := splitCallArgsTokens(val, 1)
		if len(actionArgs) == 0 {
			return true
		}
		var stepsVal []canonicalToken
		foundSteps := false
		for _, a := range actionArgs {
			if a.name == "steps" || (a.name == "" && a.index == 0) {
				stepsVal = stripWrappingParensTokens(a.val)
				foundSteps = true
				break
			}
		}
		if !foundSteps || len(stepsVal) == 0 {
			return true
		}
		if len(stepsVal) == 2 && stepsVal[0].kind == cTokLBrack && stepsVal[1].kind == cTokRBrack {
			return true
		}
		return false
	}
	if depth < 4 && len(val) == 1 && (val[0].kind == cTokIdent || val[0].kind == cTokType) {
		if raw, ok := rawStmts[val[0].text]; ok {
			return isEmptyOrNullActionTokens(statementExprTokens(raw), rawStmts, depth+1)
		}
	}
	return false
}

func callHasNoAction(tokens []canonicalToken, lparenIdx int, rawStmts map[string]string) bool {
	args := splitCallArgsTokens(tokens, lparenIdx)
	var actionVal []canonicalToken
	hasAction := false
	for _, a := range args {
		if a.name == "action" {
			actionVal = a.val
			hasAction = true
			break
		}
	}
	if !hasAction {
		for _, a := range args {
			if a.name == "" && a.index == 1 {
				actionVal = a.val
				hasAction = true
				break
			}
		}
	}
	if !hasAction {
		return true
	}
	return isEmptyOrNullActionTokens(actionVal, rawStmts, 0)
}

type metricRefEdge struct {
	id        string
	inTrigger bool
}

type stmtMetricInfo struct {
	forms                  int
	interactives           int
	noActionOutsidePopover int
	refs                   []metricRefEdge
}

type metricDelimFrame struct {
	opener     byte
	isPopover  bool
	argIndex   int
	curArgName string
	atArgStart bool
}

func scanStatementMetrics(tokens []canonicalToken, rawStmts map[string]string, params map[string]bool) stmtMetricInfo {
	var info stmtMetricInfo
	var stack []metricDelimFrame
	seenRef := map[metricRefEdge]bool{}

	inPopoverTrigger := func() bool {
		for _, f := range stack {
			if !f.isPopover {
				continue
			}
			if f.curArgName == "trigger" || (f.curArgName == "" && f.argIndex == 0) {
				return true
			}
		}
		return false
	}

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		var prev, prevPrev, next canonicalToken
		if i > 0 {
			prev = tokens[i-1]
		}
		if i > 1 {
			prevPrev = tokens[i-2]
		}
		if i+1 < len(tokens) {
			next = tokens[i+1]
		}

		switch tok.kind {
		case cTokLParen:
			if len(stack) > 0 {
				stack[len(stack)-1].atArgStart = false
			}
			isDirectTypeCall := prev.kind == cTokType && prevPrev.kind != cTokDot && !params[prev.text]
			isPopover := isDirectTypeCall && prev.text == "Popover"
			if isDirectTypeCall {
				if prev.text == "Form" {
					info.forms++
				}
				if isInteractiveControlType(prev.text) {
					info.interactives++
				}
				if isActionControlType(prev.text) && !inPopoverTrigger() && callHasNoAction(tokens, i, rawStmts) {
					info.noActionOutsidePopover++
				}
			}
			stack = append(stack, metricDelimFrame{opener: '(', isPopover: isPopover, atArgStart: true})
		case cTokLBrack:
			if len(stack) > 0 {
				stack[len(stack)-1].atArgStart = false
			}
			stack = append(stack, metricDelimFrame{opener: '['})
		case cTokLBrace:
			if len(stack) > 0 {
				stack[len(stack)-1].atArgStart = false
			}
			stack = append(stack, metricDelimFrame{opener: '{'})
		case cTokRParen, cTokRBrack, cTokRBrace:
			want := matchingOpener(tok.text[0])
			for k := len(stack) - 1; k >= 0; k-- {
				if stack[k].opener == want {
					stack = stack[:k]
					break
				}
			}
		case cTokComma:
			if len(stack) > 0 {
				top := &stack[len(stack)-1]
				top.argIndex++
				top.curArgName = ""
				top.atArgStart = true
			}
		default:
			if len(stack) > 0 {
				top := &stack[len(stack)-1]
				if top.isPopover && top.atArgStart {
					top.atArgStart = false
					if tok.kind == cTokIdent && next.kind == cTokColon {
						top.curArgName = tok.text
						i++
						continue
					}
				} else {
					top.atArgStart = false
				}
			}
			if (tok.kind == cTokIdent || tok.kind == cTokType) && rawStmts != nil {
				if prev.kind == cTokDot {
					continue
				}
				if next.kind == cTokColon && (prev.kind == cTokLBrace || prev.kind == cTokLParen || prev.kind == cTokComma) {
					continue
				}
				if params[tok.text] {
					continue
				}
				if _, exists := rawStmts[tok.text]; exists {
					edge := metricRefEdge{id: tok.text, inTrigger: inPopoverTrigger()}
					if !seenRef[edge] {
						seenRef[edge] = true
						info.refs = append(info.refs, edge)
					}
				}
			}
		}
	}
	return info
}

func collectCandidateMetricsFromSource(src string) CandidateMetrics {
	var m CandidateMetrics
	if strings.TrimSpace(src) == "" {
		return m
	}
	rawStmts := openuilang.RawStatements(src)
	if len(rawStmts) == 0 {
		info := scanStatementMetrics(nonNewlineCanonicalTokens(src), nil, nil)
		return CandidateMetrics{
			FormCount:           info.forms,
			InteractiveCount:    info.interactives,
			NoActionButtonCount: info.noActionOutsidePopover,
		}
	}

	infoCache := make(map[string]stmtMetricInfo, len(rawStmts))
	getInfo := func(id string) stmtMetricInfo {
		if cached, ok := infoCache[id]; ok {
			return cached
		}
		_, paramNames, exprToks := statementHeadAndExprTokens(rawStmts[id])
		var paramSet map[string]bool
		if len(paramNames) > 0 {
			paramSet = make(map[string]bool, len(paramNames))
			for _, p := range paramNames {
				paramSet[p] = true
			}
		}
		info := scanStatementMetrics(exprToks, rawStmts, paramSet)
		infoCache[id] = info
		return info
	}

	reachedNormal := map[string]bool{}
	reachedTrigger := map[string]bool{}
	var queue []metricRefEdge
	enqueue := func(edge metricRefEdge) {
		if edge.inTrigger {
			if reachedTrigger[edge.id] {
				return
			}
			reachedTrigger[edge.id] = true
		} else {
			if reachedNormal[edge.id] {
				return
			}
			reachedNormal[edge.id] = true
		}
		queue = append(queue, edge)
	}

	if _, hasRoot := rawStmts["root"]; hasRoot {
		enqueue(metricRefEdge{id: "root", inTrigger: false})
	} else {
		for _, id := range openuilang.Names(src) {
			if _, ok := rawStmts[id]; ok {
				enqueue(metricRefEdge{id: id, inTrigger: false})
			}
		}
	}

	steps := 0
	for head := 0; head < len(queue) && steps < maxExecSnapshotNodes; head++ {
		steps++
		cur := queue[head]
		info := getInfo(cur.id)
		for _, edge := range info.refs {
			enqueue(metricRefEdge{id: edge.id, inTrigger: cur.inTrigger || edge.inTrigger})
		}
	}

	visited := map[string]bool{}
	for id := range reachedNormal {
		visited[id] = true
	}
	for id := range reachedTrigger {
		visited[id] = true
	}
	for id := range visited {
		info := getInfo(id)
		m.FormCount += info.forms
		m.InteractiveCount += info.interactives
		if reachedNormal[id] {
			m.NoActionButtonCount += info.noActionOutsidePopover
		}
	}
	return m
}

func appendExecVerifyDiagnostics(ctx context.Context, degraded []DegradedProperty, library *openuilang.Library, batches [][]string, program *openuilang.Program, base *BaseView) ([]DegradedProperty, ExecVerifyStats) {
	candidates, stats := VerifyProgramExecutionContext(ctx, program)
	if len(candidates) == 0 || (ctx != nil && ctx.Err() != nil) {
		return degraded, stats
	}
	if delta := newStatementBaseDelta(base, batches, library); delta != nil {
		baseDiags, _ := VerifyProgramExecutionContext(ctx, delta.baseProgram())
		if ctx != nil && ctx.Err() != nil {
			return degraded, stats
		}
		baseSet := map[DegradedProperty]struct{}{}
		for _, d := range baseDiags {
			baseSet[d] = struct{}{}
		}
		filtered := make([]DegradedProperty, 0, len(candidates))
		for _, d := range candidates {
			if _, existed := baseSet[d]; existed && !delta.touched[d.Statement] {
				continue
			}
			filtered = append(filtered, d)
		}
		candidates = filtered
	}
	if len(candidates) == 0 {
		return degraded, stats
	}
	seenDiag := make(map[DegradedProperty]struct{}, len(degraded))
	for _, item := range degraded {
		seenDiag[item] = struct{}{}
	}
	for _, d := range candidates {
		if _, dup := seenDiag[d]; dup {
			continue
		}
		seenDiag[d] = struct{}{}
		degraded = append(degraded, d)
	}
	return degraded, stats
}

func statementViewCandidateMetrics(view *StatementView) CandidateMetrics {
	if view == nil {
		return CandidateMetrics{}
	}
	text := ""
	for _, batch := range view.Statements {
		text = openuilang.Overlay(text, strings.Join(batch, "\n"))
	}
	metricsSrc := text
	if len(view.Statements) == 1 {
		metricsSrc = strings.Join(view.Statements[0], "\n")
	}
	return collectCandidateMetricsFromSource(metricsSrc)
}

func filterUntouchedBaseErrors(errs []openuilang.Error, baseSet map[openuilang.Error]bool, touched map[string]bool) []openuilang.Error {
	filtered := make([]openuilang.Error, 0, len(errs))
	for _, e := range errs {
		stmt := e.StatementID
		if stmt == "" {
			stmt = "root"
		}
		if !touched[stmt] && baseSet[e] {
			continue
		}
		filtered = append(filtered, e)
	}
	return filtered
}

func filterUntouchedBaseUnresolved(names []string, refs map[string][]openuilang.UnresolvedRef, baseSet map[openuilang.UnresolvedRef]bool, touched map[string]bool) []string {
	kept := make([]string, 0, len(names))
	for _, name := range names {
		locs := refs[name]
		drop := len(locs) > 0
		for _, ref := range locs {
			if touched[ref.StatementID] || !baseSet[openuilang.UnresolvedRef{StatementID: ref.StatementID, Name: ref.Name}] {
				drop = false
				break
			}
		}
		if !drop {
			kept = append(kept, name)
		}
	}
	return kept
}

func appendUniqueDegraded(degraded []DegradedProperty, items []DegradedProperty) []DegradedProperty {
	seen := make(map[DegradedProperty]struct{}, len(degraded)+len(items))
	for _, d := range degraded {
		seen[d] = struct{}{}
	}
	for _, d := range items {
		if _, dup := seen[d]; dup {
			continue
		}
		seen[d] = struct{}{}
		degraded = append(degraded, d)
	}
	return degraded
}

func validateStatementCandidateContext(ctx context.Context, raw []byte, base *BaseView) (CandidateReport, error) {
	var report CandidateReport
	if ctx != nil && ctx.Err() != nil {
		return report, ErrCancelled
	}
	view, err := ReadStatementView(raw)
	if err != nil {
		return report, err
	}
	text := ""
	for _, batch := range view.Statements {
		text = openuilang.Overlay(text, strings.Join(batch, "\n"))
	}
	report.CandidateMetrics = statementViewCandidateMetrics(view)
	if err := lintStatementView(view.Statements, base); err != nil {
		return report, err
	}
	library, err := genuikit.Library()
	if err != nil {
		return report, err
	}
	count := len(openuilang.Names(text))
	program := library.Parse(text)
	if syntaxCount, syntaxErr := checkStatementSyntax(library, view.Statements, program, base); syntaxErr != nil {
		report.SyntaxIssueCount = syntaxCount
		return report, syntaxErr
	}
	session := openuilang.NewSession()
	session.Load(program)
	root, problems, callFailures := session.RenderWithDiagnostics()
	if root == nil {
		if hasRootStatement(text, program) {
			return report, newValidationError("EMPTY_VIEW", "The view evaluated to an empty or error-only root with no renderable catalog components.", "/a2ui", "root")
		}
		return report, newValidationError("NO_ROOT", "The view has no root statement, such as root = Col([...]).", "/a2ui/0/createSurface/components", "")
	}
	if err := checkCalculationFailures(library, view.Statements, callFailures, base); err != nil {
		return report, err
	}
	if err := checkSubmitActions(library, view.Statements, program, root, base); err != nil {
		return report, err
	}
	if err := checkControlActions(library, view.Statements, program, root, base); err != nil {
		return report, err
	}
	delta := newStatementBaseDelta(base, view.Statements, library)
	parserErrors, runtimeProblems := program.Errors, problems
	if delta != nil {
		baseParserErrs := map[openuilang.Error]bool{}
		for _, e := range delta.baseProgram().Errors {
			baseParserErrs[e] = true
		}
		baseRuntimeErrs := map[openuilang.Error]bool{}
		for _, e := range delta.runtimeProblems() {
			baseRuntimeErrs[e] = true
		}
		parserErrors = filterUntouchedBaseErrors(program.Errors, baseParserErrs, delta.touched)
		runtimeProblems = filterUntouchedBaseErrors(problems, baseRuntimeErrs, delta.touched)
	}
	degraded, faults, unknownPropFaults := collectStatementProblemsDetailed(parserErrors, runtimeProblems)
	unresolvedNames := program.Unresolved
	if delta != nil && len(unresolvedNames) > 0 {
		refsByName := map[string][]openuilang.UnresolvedRef{}
		for _, ref := range program.AnalyzeWiring().UnresolvedRefs {
			refsByName[ref.Name] = append(refsByName[ref.Name], ref)
		}
		baseUnresSet := map[openuilang.UnresolvedRef]bool{}
		for _, ref := range delta.baseProgram().AnalyzeWiring().UnresolvedRefs {
			baseUnresSet[ref] = true
		}
		unresolvedNames = filterUntouchedBaseUnresolved(unresolvedNames, refsByName, baseUnresSet, delta.touched)
	}
	for _, name := range unresolvedNames {
		faults = append(faults, fmt.Sprintf("%q is used but never defined", name))
	}
	if allowed := max(statementFaultFloor, count/statementFaultShare); len(faults) > allowed {
		return report, newValidationError("TOO_MANY_FAULTS", fmt.Sprintf("The view has %d faulty statements, more than the %d it may have. The first are: %s.", len(faults), allowed, strings.Join(faults[:min(3, len(faults))], "; ")), "/a2ui", "")
	}
	if allowedUnknown := max(unknownPropFaultFloor, count/unknownPropFaultShare); len(unknownPropFaults) > allowedUnknown {
		return report, newValidationError("TOO_MANY_FAULTS", fmt.Sprintf("The view has %d unknown-prop errors, more than the %d it may have. The first are: %s.", len(unknownPropFaults), allowedUnknown, strings.Join(unknownPropFaults[:min(3, len(unknownPropFaults))], "; ")), "/a2ui", "")
	}
	if err := validateRenderableRoot(root); err != nil {
		return report, err
	}
	var baseMissingSources map[statementSourceKey]bool
	if delta != nil {
		baseMissingSources = map[statementSourceKey]bool{}
		eachSourceIDWithOwner(delta.baseRoot(), "", map[sourceVisitKey]bool{}, func(owner, id string) {
			if _, ok := delta.base.sources[id]; !ok {
				baseMissingSources[statementSourceKey{statement: owner, sourceID: id}] = true
			}
		})
	}
	var missing error
	eachSourceIDWithOwner(root, "", map[sourceVisitKey]bool{}, func(owner, id string) {
		if _, ok := view.Sources[id]; !ok && missing == nil {
			if delta != nil && !delta.touched[owner] && baseMissingSources[statementSourceKey{statement: owner, sourceID: id}] {
				return
			}
			missing = newValidationError("MISSING_SOURCE", fmt.Sprintf("A Source names %q, which is not in the view's sources.", id), "/sources", "")
		}
	})
	if missing != nil {
		return report, missing
	}
	report.Degraded = append(report.Degraded, degraded...)
	for _, statement := range tableCellSource(root) {
		property := DegradedProperty{
			Statement: statement,
			Component: "Source",
			Property:  "sources",
			Message:   "A Source in a Table cell is drawn without its source footer, so this cell's provenance is not displayed.",
		}
		if !slices.Contains(report.Degraded, property) {
			report.Degraded = append(report.Degraded, property)
		}
	}
	controlDiags := appendControlValueDiagnostics(nil, root, session)
	if delta != nil {
		baseControlSet := map[DegradedProperty]bool{}
		for _, d := range appendControlValueDiagnostics(nil, delta.baseRoot(), delta.baseSession()) {
			baseControlSet[d] = true
		}
		keptControl := make([]DegradedProperty, 0, len(controlDiags))
		for _, d := range controlDiags {
			if !delta.touched[d.Statement] && baseControlSet[d] {
				continue
			}
			keptControl = append(keptControl, d)
		}
		controlDiags = keptControl
	}
	report.Degraded = appendUniqueDegraded(report.Degraded, controlDiags)
	report.Degraded = appendWiringDiagnosticsWithBatches(report.Degraded, library, view.Statements, program, root, base)
	report.Degraded, report.ExecVerifyStats = appendExecVerifyDiagnostics(ctx, report.Degraded, library, view.Statements, program, base)
	if ctx != nil && ctx.Err() != nil {
		return CandidateReport{}, ErrCancelled
	}
	return report, nil
}

func clipCalcLabel(s string, maxRunes int) string {
	return CutRunes(strings.ToValidUTF8(s, "\uFFFD"), maxRunes)
}

func formatCallFailure(f openuilang.CallFailure) string {
	stmt := clipCalcLabel(f.StatementID, maxCalcIDRunes)
	if stmt == "" {
		stmt = "root"
	}
	fn := clipCalcLabel(f.Function, maxCalcIDRunes)
	path := clipCalcLabel(f.Path, maxCalcPathRunes)
	detail := clipCalcLabel(strings.TrimSpace(f.Detail), maxCalcDetailRunes)
	switch f.Kind {
	case openuilang.CallFailureMissingRequired:
		if detail != "" && path != "" {
			return fmt.Sprintf("Call to @%s in %s failed at %s: %s.", fn, strconv.Quote(stmt), path, detail)
		}
		if detail != "" {
			return fmt.Sprintf("Call to @%s in %s failed: %s.", fn, strconv.Quote(stmt), detail)
		}
		if path != "" {
			return fmt.Sprintf("Call to @%s in %s is missing required parameter %s.", fn, strconv.Quote(stmt), path)
		}
		return fmt.Sprintf("Call to @%s in %s is missing a required parameter.", fn, strconv.Quote(stmt))
	case openuilang.CallFailureTypeMismatch:
		if detail != "" {
			return fmt.Sprintf("Call to @%s in %s failed: %s.", fn, strconv.Quote(stmt), detail)
		}
		if path != "" {
			return fmt.Sprintf("Call to @%s in %s failed due to a type mismatch at %s.", fn, strconv.Quote(stmt), path)
		}
		return fmt.Sprintf("Call to @%s in %s failed due to a type mismatch.", fn, strconv.Quote(stmt))
	default:
		if detail != "" {
			return fmt.Sprintf("Call to @%s in %s failed: %s.", fn, strconv.Quote(stmt), detail)
		}
		if path != "" {
			return fmt.Sprintf("Call to @%s in %s failed during evaluation at %s.", fn, strconv.Quote(stmt), path)
		}
		return fmt.Sprintf("Call to @%s in %s failed during evaluation.", fn, strconv.Quote(stmt))
	}
}

func checkCalculationFailures(library *openuilang.Library, batches [][]string, callFailures []openuilang.CallFailure, base *BaseView) error {
	if len(callFailures) == 0 {
		return nil
	}
	if delta := newStatementBaseDelta(base, batches, library); delta != nil {
		baseSet := map[openuilang.CallFailure]bool{}
		for _, f := range delta.renderCallFailures() {
			baseSet[f] = true
		}
		var active []openuilang.CallFailure
		for _, f := range callFailures {
			if !delta.touched[f.StatementID] && baseSet[f] {
				continue
			}
			active = append(active, f)
		}
		callFailures = active
	}
	if len(callFailures) == 0 {
		return nil
	}
	first := callFailures[0]
	stmt := clipCalcLabel(first.StatementID, maxCalcIDRunes)
	if stmt == "" {
		stmt = "root"
	}
	message := formatCallFailure(first)
	if len(callFailures) > 1 {
		message = summarizeExtraIssues(message, len(callFailures), maxExtraCalcFailures, func(idx int) string {
			item := callFailures[idx]
			itemStmt := clipCalcLabel(item.StatementID, maxExtraStateIDRunes)
			if itemStmt == "" {
				itemStmt = "root"
			}
			itemFn := clipCalcLabel(item.Function, maxExtraStateIDRunes)
			return fmt.Sprintf("@%s in %s", itemFn, strconv.Quote(itemStmt))
		})
	}
	message = CutRunes(strings.ToValidUTF8(message, "\uFFFD"), maxCalcErrorRunes)
	return newValidationError("FAILED_CALCULATION", message, "/a2ui", stmt)
}

func isSurfacedParserDegradedCode(code string) bool {
	switch code {
	case "unknown-prop", "duplicate-prop", "positional-after-named", "missing-required":
		return true
	}
	return false
}

func collectStatementProblems(parserErrors, runtimeProblems []openuilang.Error) ([]DegradedProperty, []string) {
	degraded, faults, _ := collectStatementProblemsDetailed(parserErrors, runtimeProblems)
	return degraded, faults
}

func collectStatementProblemsDetailed(parserErrors, runtimeProblems []openuilang.Error) ([]DegradedProperty, []string, []string) {
	if len(parserErrors) == 0 && len(runtimeProblems) == 0 {
		return nil, nil, nil
	}
	var seenDegraded map[DegradedProperty]struct{}
	var seenFaults map[string]struct{}
	var degraded []DegradedProperty
	var faults []string
	var unknownPropFaults []string
	recordDegraded := func(problem openuilang.Error) {
		stmt := problem.StatementID
		if stmt == "" {
			stmt = "root"
		}
		property := DegradedProperty{
			Statement: stmt,
			Component: problem.Component,
			Property:  strings.TrimPrefix(problem.Path, "/"),
			Message:   problem.Message,
		}
		if seenDegraded == nil {
			seenDegraded = map[DegradedProperty]struct{}{}
		}
		if _, exists := seenDegraded[property]; !exists {
			seenDegraded[property] = struct{}{}
			degraded = append(degraded, property)
		}
	}
	record := func(problem openuilang.Error, runtime bool) {
		if !runtime && problem.Code == "unknown-prop" {
			recordDegraded(problem)
			fault := problem.Message
			if problem.StatementID != "" {
				fault = problem.StatementID + ": " + problem.Message
			}
			unknownPropFaults = append(unknownPropFaults, fault)
			return
		}
		if problem.Degraded || (runtime && problem.Source == "runtime" && problem.Severity == "warning") {
			recordDegraded(problem)
			return
		}
		if !runtime && isSurfacedParserDegradedCode(problem.Code) {
			recordDegraded(problem)
		}
		key, fault := problem.StatementID, problem.StatementID+": "+problem.Message
		if key == "" {
			key, fault = problem.Message, problem.Message
		}
		if seenFaults == nil {
			seenFaults = map[string]struct{}{}
		}
		if _, exists := seenFaults[key]; !exists {
			seenFaults[key] = struct{}{}
			faults = append(faults, fault)
		}
	}
	for _, problem := range parserErrors {
		record(problem, false)
	}
	for _, problem := range runtimeProblems {
		record(problem, true)
	}
	return degraded, faults, unknownPropFaults
}

func checkStatementStateCandidate(raw []byte, base *BaseView) error {
	if !IsStatementView(raw) {
		return nil
	}
	view, err := ReadStatementView(raw)
	if err != nil {
		return nil
	}
	if err := lintStatementView(view.Statements, base); err != nil {
		return NewFailure(FailInvalidOutput, "The generated view is not valid: "+err.Error(), HintInvalidOutput)
	}
	return nil
}

func lintStatementView(batches [][]string, base *BaseView) error {
	if hasBaseStatementPrefix(base, batches) {
		return lintStatementBatches(batches[len(base.statementBatches):], len(base.statementBatches))
	}
	return lintStatementBatches(batches, 0)
}

func lintStatementBatches(batches [][]string, batchOffset int) error {
	issues := openuilang.LintStateDeclarations(batches...)
	if len(issues) == 0 {
		return nil
	}
	first := issues[0]
	msgIdx := batchOffset + first.Batch
	op := "updateComponents"
	if msgIdx == 0 {
		op = "createSurface"
	}
	path := fmt.Sprintf("/a2ui/%d/%s/components", msgIdx, op)
	if first.Component >= 0 {
		path = fmt.Sprintf("%s/%d", path, first.Component)
	}
	message := fmt.Sprintf("%s: %s", path, first.Message)
	if len(issues) > 1 {
		message = summarizeExtraIssues(message, len(issues), maxExtraStateIssueIDs, func(idx int) string {
			return quoteExtraStatement(issues[idx].StatementID)
		})
	}
	message = CutRunes(strings.ToValidUTF8(message, "\uFFFD"), maxStateLintErrorRunes)
	return newValidationError("INVALID_STATE_DEFAULT", message, path, first.StatementID)
}

type cellSourceVisit struct {
	el        *openuilang.Element
	inCell    bool
	inPopover bool
	owner     string
}

func tableCellSource(root *openuilang.Element) []string {
	var found []string
	listed := map[string]bool{}
	seen := map[cellSourceVisit]bool{}
	var walk func(any, bool, bool, string)
	walk = func(value any, inCell, inPopover bool, owner string) {
		switch v := value.(type) {
		case []any:
			for _, item := range v {
				walk(item, inCell, inPopover, owner)
			}
		case *openuilang.Object:
			for _, key := range v.Keys {
				walk(v.Values[key], inCell, inPopover, owner)
			}
		case *openuilang.Element:
			if v == nil {
				return
			}
			if v.StatementID != "" {
				owner = v.StatementID
			}
			key := cellSourceVisit{v, inCell, inPopover, owner}
			if seen[key] {
				return
			}
			seen[key] = true
			if v.Props == nil {
				return
			}
			if v.Type == "Table" {
				rows, _ := v.Props.Values["rows"].([]any)
				for _, row := range rows {
					walk(row, true, false, owner)
				}
				return
			}
			if v.Type == "Source" && inCell && !inPopover {
				name := owner
				if name == "" {
					name = "Table"
				}
				if !listed[name] {
					listed[name] = true
					found = append(found, name)
				}
			}
			if v.Type == "Popover" {
				walk(v.Props.Values["trigger"], inCell, inPopover, owner)
				walk(v.Props.Values["content"], inCell, true, owner)
				return
			}
			walk(v.Props, inCell, inPopover, owner)
		}
	}
	walk(root, false, false, "")
	return found
}

func readStatementBase(text string, ids []string) (*BaseView, error) {
	var file struct {
		Request string            `json:"request"`
		Sources json.RawMessage   `json:"sources"`
		A2UI    []json.RawMessage `json:"a2ui"`
	}
	view, err := ReadStatementView([]byte(text))
	if err != nil {
		return nil, notUpdatable("it is not a valid version 3 view file.")
	}
	_ = json.Unmarshal([]byte(text), &file)
	sources, err := ParseSources(file.Sources)
	if err != nil {
		return nil, notUpdatable("its sources are not valid.")
	}
	base := &BaseView{raw: []byte(text), request: file.Request, sources: sources, messages: file.A2UI, existing: map[string]bool{}, replace: map[string]bool{}, bodies: map[string]string{}, statements: true, statementBatches: view.Statements}
	for _, raw := range file.A2UI {
		var message statementMessage
		_ = json.Unmarshal(raw, &message)
		if message.CreateSurface != nil {
			base.surfaceID = message.CreateSurface.SurfaceID
		}
	}
	for name, raw := range openuilang.RawStatements(base.statementText()) {
		base.existing[name] = true
		base.bodies[name] = raw
	}
	for _, id := range ids {
		if !base.existing[id] {
			return nil, notUpdatable(fmt.Sprintf("it has no statement %q.", id))
		}
		base.replace[id] = true
	}
	return base, nil
}

func (b *BaseView) checkStatements(update json.RawMessage) error {
	var batch struct {
		SurfaceID  string `json:"surfaceId"`
		Components []any  `json:"components"`
	}
	if err := json.Unmarshal(update, &batch); err != nil || len(batch.Components) == 0 {
		return usererror.New(`The agent's message is not an updateComponents with components.`)
	}
	if batch.SurfaceID != b.surfaceID {
		return usererror.Errorf("The agent's update is for the surface %q; the view's surface is %q.", batch.SurfaceID, b.surfaceID)
	}
	seen := map[string]bool{}
	for _, component := range batch.Components {
		statement, ok := component.(string)
		names := openuilang.Names(statement)
		if !ok || len(names) != 1 {
			return usererror.New("The agent's update has a component that is not one statement, such as name = Text(\"...\").")
		}
		name := names[0]
		switch {
		case seen[name]:
			return usererror.Errorf("The agent's update names the statement %q twice.", name)
		case b.existing[name] && !b.replace[name]:
			return usererror.Errorf("The agent's update changes the statement %q, which it was not asked to replace.", name)
		}
		seen[name] = true
	}
	if b.reason == UpdateRefine {
		for _, id := range b.ReplaceIDs() {
			if !seen[id] {
				return usererror.New("The update did not change the selected block.")
			}
			if body := b.bodies[id]; body != "" {
				for _, component := range batch.Components {
					statement, _ := component.(string)
					if names := openuilang.Names(statement); len(names) == 1 && names[0] == id && strings.TrimSpace(statement) == strings.TrimSpace(body) {
						return usererror.New("The update did not change the selected block.")
					}
				}
			}
		}
	}
	var written []string
	for _, component := range batch.Components {
		statement, _ := component.(string)
		written = append(written, statement)
	}
	if err := lintStatementBatches([][]string{written}, len(b.statementBatches)); err != nil {
		return usererror.New(err.Error())
	}
	library, err := genuikit.Library()
	if err != nil {
		return err
	}
	program := library.Parse(openuilang.Overlay(b.statementText(), strings.Join(written, "\n")))
	for _, name := range program.Orphans {
		if !b.existing[name] {
			return usererror.New("The update added a block the view does not use.")
		}
	}
	return nil
}

func (b *BaseView) statementText() string {
	text := ""
	for _, raw := range b.messages {
		var message statementMessage
		_ = json.Unmarshal(raw, &message)
		if batch := message.batch(); batch != nil {
			text = openuilang.Overlay(text, strings.Join(batch.Components, "\n"))
		}
	}
	return text
}

type statementUpdate struct {
	SurfaceID  string   `json:"surfaceId"`
	Components []string `json:"components"`
}

func (b *BaseView) deletingUnreferenced(message json.RawMessage, envelope map[string]json.RawMessage) json.RawMessage {
	var update statementUpdate
	_ = json.Unmarshal(envelope["updateComponents"], &update)
	earlier, written := b.statementText(), strings.Join(update.Components, "\n")
	referenced := map[string]bool{}
	for _, name := range openuilang.Names(openuilang.Merge(earlier, written)) {
		referenced[name] = true
	}
	var deletions []string
	for _, name := range openuilang.Names(openuilang.Overlay(earlier, written)) {
		if !referenced[name] {
			deletions = append(deletions, name+" = null")
		}
	}
	if len(deletions) == 0 {
		return message
	}
	update.Components = append(update.Components, deletions...)
	deleting, _ := json.Marshal(struct {
		Version          json.RawMessage `json:"version,omitempty"`
		UpdateComponents statementUpdate `json:"updateComponents"`
	}{envelope["version"], update})
	return deleting
}

func statementPrompt(b *strings.Builder, base *BaseView, req GenerateRequest) {
	b.WriteString(`Write one strict JSON object, without Markdown fences. A component is a JSON string, so the quotes inside the OpenUI statement must be escaped in the file. Use the JSON escape \u0022 for embedded quotation marks, for example "root = Col([Text(\u0022Title\u0022)])". Raw quotes inside a component string make the file invalid JSON.` + "\n\n")
	if base == nil {
		b.WriteString("Make a complete view for the reader's request, using all relevant sections; when no request is supplied, represent the document's substance. out.json is a JSON object with \"sources\", the source references by id, and \"a2ui\", a list holding exactly one A2UI 1.0 createSurface message for the surface \"view\" with the catalog \"" + StatementCatalogID + "\". Its \"components\" is a list of strings, each one openui-lang statement, and the tree starts at the statement \"root\". Use only the components and functions in the format definition. Leave out the top-level version, language, generatedAt, model and the sources' hash: the app writes them. Every message in a2ui must include \"version\": \"1.0\" beside its operation.\n")
		fmt.Fprintf(b, "New view example: %s\n\n", `{"sources":{},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"`+StatementCatalogID+`","components":["root = Col([Text(\"Title\")])"]}}]}`)
		return
	}
	if req.Reason == UpdateRefine {
		fmt.Fprintf(b, "The reader asked to adjust part of this view. Make an update for the current view below. out.json is a JSON object with \"a2ui\", a list holding exactly one A2UI 1.0 updateComponents message for the surface %q with only the keys \"version\" and \"updateComponents\", and \"sources\", the source references it uses. Its \"components\" is a list of strings, each one openui-lang statement. Replace only these statements, which the reader selected: %s. Keep the names of the statements you replace. ", base.surfaceID, strings.Join(QuoteAll(base.ReplaceIDs()), ", "))
	} else {
		fmt.Fprintf(b, "The document changed since its view was made. Make an update for the current view below. out.json is a JSON object with \"a2ui\", a list holding exactly one A2UI 1.0 updateComponents message for the surface %q with only the keys \"version\" and \"updateComponents\", and \"sources\", the source references it uses. Its \"components\" is a list of strings, each one openui-lang statement. Replace only these statements, whose sources changed: %s. Keep the names of the statements you replace. ", base.surfaceID, strings.Join(QuoteAll(base.ReplaceIDs()), ", "))
	}
	b.WriteString("The message may hold only those statements and new statements they refer to, with names the current view does not use yet; every other statement of the view stays exactly as it is, and the replaced statements may still refer to it. ")
	b.WriteString("Sources may reuse the current view's sources with exactly their existing heading, occurrence and anchor, or add new ids. Leave out the top-level version, language, generatedAt, model and the sources' hash: the app writes them. Every message in a2ui must include \"version\": \"1.0\" beside its operation.\n")
	fmt.Fprintf(b, "Update message shape: %s\n\n", `{"version":"1.0","updateComponents":{"surfaceId":`+strconv.Quote(base.surfaceID)+`,"components":[...]}}`)
}
