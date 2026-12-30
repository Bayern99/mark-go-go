package genui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

const (
	maxWiringDiagnostics = 32
	maxWiringWalkWork    = 200_000
)

func isEditableFieldComponent(name string) bool {
	switch name {
	case "Input", "TextArea", "Select", "DatePicker", "RadioGroup", "SegmentedControl", "Checkbox":
		return true
	default:
		return false
	}
}

func firstWriteSiteOrVar(usage openuilang.StateVarUsage, varName string) string {
	for _, site := range usage.WriteSites {
		if site != "" {
			return site
		}
	}
	for _, site := range usage.BoundControls {
		if site.StatementID != "" {
			return site.StatementID
		}
	}
	return varName
}

func collectToAssistantDiagnostics(root *openuilang.Element) []DegradedProperty {
	if root == nil {
		return nil
	}
	type edgeKind uint8
	const (
		edgeNode        edgeKind = 0
		edgeToAssistant edgeKind = 1
	)
	type edge struct {
		kind   edgeKind
		target int
	}
	type graphNode struct {
		value    any
		ownStmt  string
		compType string
		edges    []edge
		parents  []int
	}

	rootStmt := normalizeActionStmt(root.StatementID)
	nodeIndex := map[any]int{}
	var nodes []graphNode
	var childStamp []int
	work := 0
	exceeded := false

	chargeWork := func() bool {
		work++
		if work > maxWiringWalkWork {
			exceeded = true
			return false
		}
		return true
	}

	internNode := func(value any) (int, bool, bool) {
		key, ok := submitContainerKey(value)
		if !ok {
			return -1, false, true
		}
		if id, exists := nodeIndex[key]; exists {
			return id, true, true
		}
		if !chargeWork() {
			return -1, false, false
		}
		id := len(nodes)
		nodeIndex[key] = id
		node := graphNode{value: value}
		if el, isEl := value.(*openuilang.Element); isEl {
			node.ownStmt = el.StatementID
			node.compType = el.Type
		}
		nodes = append(nodes, node)
		childStamp = append(childStamp, 0)
		return id, true, true
	}

	rootID, ok, withinBudget := internNode(root)
	if !withinBudget || !ok {
		return nil
	}

	var seeds []int
	for id := 0; id < len(nodes) && !exceeded; id++ {
		if el, isEl := nodes[id].value.(*openuilang.Element); isEl && isActionControlType(el.Type) && el.Props != nil {
			if val, present := el.Props.Get("action"); present {
				if plan, isPlan := val.(*openuilang.ActionPlan); isPlan && plan.HasToAssistant() {
					nodes[id].edges = append(nodes[id].edges, edge{kind: edgeToAssistant})
					seeds = append(seeds, id)
				}
			}
		}
		stamp := id + 1
		eachSubmitChild(nodes[id].value, func(child any) bool {
			if !chargeWork() {
				return false
			}
			if _, isPlan := child.(*openuilang.ActionPlan); isPlan {
				return true
			}
			childID, isContainer, ok := internNode(child)
			if !ok {
				return false
			}
			if !isContainer || childID == id {
				return true
			}
			if childStamp[childID] != stamp {
				childStamp[childID] = stamp
				nodes[id].edges = append(nodes[id].edges, edge{kind: edgeNode, target: childID})
				nodes[childID].parents = append(nodes[childID].parents, id)
			}
			return true
		})
	}
	if exceeded || len(seeds) == 0 {
		return nil
	}

	propagateReverse := func(propagateFrom func(int) bool) []bool {
		marked := make([]bool, len(nodes))
		queue := make([]int, 0, len(seeds))
		for _, id := range seeds {
			if !marked[id] {
				marked[id] = true
				queue = append(queue, id)
			}
		}
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			if !propagateFrom(cur) {
				continue
			}
			for _, parent := range nodes[cur].parents {
				if !marked[parent] {
					marked[parent] = true
					queue = append(queue, parent)
				}
			}
		}
		return marked
	}

	reaches := propagateReverse(func(int) bool { return true })
	usesOwner := propagateReverse(func(id int) bool { return nodes[id].ownStmt == "" })

	type walkState struct {
		node  int
		owner string
	}
	type walkFrame struct {
		state   walkState
		edgeIdx int
	}

	makeState := func(id int, owner string) (walkState, bool) {
		if !reaches[id] {
			return walkState{}, false
		}
		nextOwner := owner
		if nodes[id].ownStmt != "" {
			nextOwner = nodes[id].ownStmt
		}
		if !usesOwner[id] {
			nextOwner = ""
		}
		return walkState{node: id, owner: nextOwner}, true
	}

	startState, relevant := makeState(rootID, rootStmt)
	if !relevant {
		return nil
	}

	var out []DegradedProperty
	seenOut := map[DegradedProperty]struct{}{}
	seenState := map[walkState]bool{}
	filtered := make([]bool, len(nodes))
	var stack []walkFrame

	pushState := func(state walkState) bool {
		if seenState[state] {
			return true
		}
		if !chargeWork() {
			return false
		}
		seenState[state] = true
		if !filtered[state.node] {
			filtered[state.node] = true
			edges := nodes[state.node].edges
			kept := edges[:0]
			for _, e := range edges {
				if e.kind != edgeNode || reaches[e.target] {
					kept = append(kept, e)
				}
			}
			nodes[state.node].edges = kept
		}
		stack = append(stack, walkFrame{state: state})
		return true
	}

	if !pushState(startState) {
		return nil
	}

	for len(stack) > 0 && !exceeded {
		frame := &stack[len(stack)-1]
		node := &nodes[frame.state.node]
		if frame.edgeIdx >= len(node.edges) {
			stack = stack[:len(stack)-1]
			continue
		}
		e := node.edges[frame.edgeIdx]
		frame.edgeIdx++
		if !chargeWork() {
			break
		}
		switch e.kind {
		case edgeToAssistant:
			prop := DegradedProperty{
				Statement: normalizeActionStmt(frame.state.owner),
				Component: node.compType,
				Property:  "action",
				Message:   "@ToAssistant is not available in a saved view; use local @Set or @Reset actions instead.",
			}
			if _, dup := seenOut[prop]; !dup {
				seenOut[prop] = struct{}{}
				out = append(out, prop)
			}
		case edgeNode:
			nextState, ok := makeState(e.target, frame.state.owner)
			if !ok {
				continue
			}
			if !pushState(nextState) {
				break
			}
		}
	}
	return out
}

var searchOrFilterCJK = []string{
	"搜索", "查找", "筛选", "过滤", "检索",
}

func looksLikeSearchOrFilter(s string) bool {
	if strings.TrimSpace(s) == "" {
		return false
	}
	for _, kw := range searchOrFilterCJK {
		if strings.Contains(s, kw) {
			return true
		}
	}
	words := splitIdentifierWords(s)
	for i, w := range words {
		switch {
		case strings.HasPrefix(w, "search"),
			strings.HasSuffix(w, "search") && w != "research",
			strings.HasPrefix(w, "filter"),
			strings.HasPrefix(w, "find") && w != "finding" && w != "findings",
			strings.HasPrefix(w, "query") || w == "queries",
			strings.HasPrefix(w, "lookup"),
			strings.HasPrefix(w, "keyword"),
			strings.HasPrefix(w, "match"):
			return true
		case w == "look" && i+1 < len(words) && words[i+1] == "up":
			return true
		}
	}
	return false
}

func looksLikeSearchOrFilterVar(varName string) bool {
	trimmed := strings.TrimPrefix(varName, "$")
	if looksLikeSearchOrFilter(trimmed) {
		return true
	}
	for _, w := range splitIdentifierWords(trimmed) {
		if w == "q" {
			return true
		}
	}
	return false
}

var noteOrDraftCJK = []string{
	"笔记", "备注", "评论", "留言", "草稿", "备忘",
}

var noteOrDraftWords = map[string]bool{
	"note":     true,
	"notes":    true,
	"comment":  true,
	"comments": true,
	"draft":    true,
	"drafts":   true,
	"memo":     true,
	"memos":    true,
	"message":  true,
	"messages": true,
}

func looksLikeNoteOrDraft(s string) bool {
	trimmed := strings.TrimSpace(strings.TrimPrefix(s, "$"))
	if trimmed == "" {
		return false
	}
	for _, kw := range noteOrDraftCJK {
		if strings.Contains(trimmed, kw) {
			return true
		}
	}
	for _, w := range splitIdentifierWords(trimmed) {
		if noteOrDraftWords[w] {
			return true
		}
	}
	return false
}

func hasActiveRuleObject(rules *openuilang.Object) bool {
	if rules == nil {
		return false
	}
	for _, k := range rules.Keys {
		val := rules.Values[k]
		if val == nil {
			continue
		}
		if b, isBool := val.(bool); isBool && !b {
			continue
		}
		return true
	}
	return false
}

func isTextEntryComponent(name string) bool {
	switch name {
	case "Input", "TextArea", "DatePicker":
		return true
	default:
		return false
	}
}

type writeOnlyVarFacts struct {
	rootCheckboxes       int
	rootLineThroughCB    int
	sourceCheckboxes     int
	sourceLineThroughCB  int
	rootTextInputs       int
	sourceTextInputs     int
	anySearchOrFilter    bool
	anyNoteOrDraft       bool
	anyRuled             bool
	rootTextInForm       int
	sourceTextInForm     int
	writtenByNonResetAct bool
	clearedByAction      bool
}

func resolveParamTokens(toks []canonicalToken, env map[string][]canonicalToken) []canonicalToken {
	if len(env) == 0 {
		return toks
	}
	stripped := stripWrappingParensTokens(toks)
	if len(stripped) == 1 && (stripped[0].kind == cTokIdent || stripped[0].kind == cTokType) {
		if bound, ok := env[stripped[0].text]; ok {
			return bound
		}
	}
	return toks
}

func isTrueLiteralToken(toks []canonicalToken, lookupStmt func(string) ([]canonicalToken, bool), env map[string][]canonicalToken, depth int) bool {
	toks = stripWrappingParensTokens(resolveParamTokens(toks, env))
	if len(toks) == 1 && toks[0].kind == cTokKeyword && toks[0].text == "true" {
		return true
	}
	if depth < 3 && len(toks) == 1 && (toks[0].kind == cTokIdent || toks[0].kind == cTokType) {
		if target, ok := lookupStmt(toks[0].text); ok {
			return isTrueLiteralToken(target, lookupStmt, nil, depth+1)
		}
	}
	return false
}

func resolveStringLiteralToken(toks []canonicalToken, lookupStmt func(string) ([]canonicalToken, bool), depth int) (string, bool) {
	return resolveStringLiteralTokenWithEnv(toks, lookupStmt, nil, depth)
}

func resolveStringLiteralTokenWithEnv(toks []canonicalToken, lookupStmt func(string) ([]canonicalToken, bool), env map[string][]canonicalToken, depth int) (string, bool) {
	toks = stripWrappingParensTokens(resolveParamTokens(toks, env))
	if len(toks) == 1 && toks[0].kind == cTokStr {
		return unquoteCanonString(toks[0].text), true
	}
	if depth < 3 && len(toks) == 1 && (toks[0].kind == cTokIdent || toks[0].kind == cTokType) {
		if target, ok := lookupStmt(toks[0].text); ok {
			return resolveStringLiteralTokenWithEnv(target, lookupStmt, nil, depth+1)
		}
	}
	return "", false
}

func isEmptyStringLiteralToken(toks []canonicalToken, env map[string][]canonicalToken) bool {
	toks = stripWrappingParensTokens(resolveParamTokens(toks, env))
	return len(toks) == 1 && toks[0].kind == cTokStr && unquoteCanonString(toks[0].text) == ""
}

func buildTemplateCallSignature(name string, inForm bool, params []string, env map[string][]canonicalToken) string {
	var b strings.Builder
	b.WriteString(name)
	if inForm {
		b.WriteString("|1")
	} else {
		b.WriteString("|0")
	}
	for _, p := range params {
		b.WriteByte('|')
		toks := env[p]
		limit := min(len(toks), 8)
		for i := 0; i < limit; i++ {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(toks[i].text)
		}
		if len(toks) > limit {
			b.WriteString("...")
		}
	}
	return b.String()
}

func collectWriteOnlyFacts(program *openuilang.Program, root *openuilang.Element) map[string]*writeOnlyVarFacts {
	facts := map[string]*writeOnlyVarFacts{}
	get := func(name string) *writeOnlyVarFacts {
		f, ok := facts[name]
		if !ok {
			f = &writeOnlyVarFacts{}
			facts[name] = f
		}
		return f
	}

	if root != nil {
		type visitKey struct {
			el     *openuilang.Element
			inForm bool
		}
		seen := map[visitKey]bool{}
		steps := 0
		var walk func(value any, inForm bool)
		walk = func(value any, inForm bool) {
			if steps >= maxWiringWalkWork {
				return
			}
			steps++
			switch v := value.(type) {
			case []any:
				for _, item := range v {
					if steps >= maxWiringWalkWork {
						return
					}
					switch item.(type) {
					case *openuilang.Element, []any:
						walk(item, inForm)
					}
				}
			case *openuilang.Element:
				if v == nil {
					return
				}
				vk := visitKey{el: v, inForm: inForm}
				if seen[vk] {
					return
				}
				seen[vk] = true
				if v.Props == nil {
					return
				}
				switch v.Type {
				case "Chart", "Svg", "G":
					return
				case "Form":
					walk(propValue(v.Props, "children"), true)
					return
				case "Popover":
					walk(propValue(v.Props, "trigger"), inForm)
					walk(propValue(v.Props, "content"), inForm)
					return
				case "Flashcard":
					walk(propValue(v.Props, "front"), inForm)
					walk(propValue(v.Props, "back"), inForm)
					return
				case "List":
					walk(propValue(v.Props, "items"), inForm)
					return
				case "Table":
					walk(propValue(v.Props, "rows"), inForm)
					return
				case "Checkbox":
					if bind, ok := propValue(v.Props, "checked").(*openuilang.Binding); ok && bind != nil && bind.Target != "" {
						f := get(bind.Target)
						f.rootCheckboxes++
						if lt, _ := propValue(v.Props, "lineThrough").(bool); lt {
							f.rootLineThroughCB++
						}
					}
					return
				case "Input", "TextArea", "DatePicker":
					if bind, ok := propValue(v.Props, "value").(*openuilang.Binding); ok && bind != nil && bind.Target != "" {
						f := get(bind.Target)
						f.rootTextInputs++
						if inForm {
							f.rootTextInForm++
						}
						if rules, ok := propValue(v.Props, "rules").(*openuilang.Object); ok && hasActiveRuleObject(rules) {
							f.anyRuled = true
						}
						label, _ := propValue(v.Props, "label").(string)
						placeholder, _ := propValue(v.Props, "placeholder").(string)
						if looksLikeSearchOrFilter(label) || looksLikeSearchOrFilter(placeholder) {
							f.anySearchOrFilter = true
						}
						if looksLikeNoteOrDraft(label) || looksLikeNoteOrDraft(placeholder) {
							f.anyNoteOrDraft = true
						}
					}
					return
				case "Button", "IconButton", "Pressable":
					if plan, ok := propValue(v.Props, "action").(*openuilang.ActionPlan); ok && plan != nil {
						for _, st := range plan.Steps {
							switch st.Type {
							case "reset":
								for _, target := range st.Targets {
									if target != "" {
										get(target).clearedByAction = true
									}
								}
							case "set":
								if st.Target != "" {
									get(st.Target).writtenByNonResetAct = true
								}
							}
						}
					}
					if v.Type == "Pressable" {
						walk(propValue(v.Props, "children"), inForm)
					}
					return
				case "Text":
					textVal := propValue(v.Props, "text")
					switch textVal.(type) {
					case *openuilang.Element, []any:
						walk(textVal, inForm)
					}
					return
				default:
					if children := propValue(v.Props, "children"); children != nil {
						walk(children, inForm)
					}
				}
			}
		}
		walk(root, false)
	}

	src := programSourceText(program)
	if strings.TrimSpace(src) == "" {
		return facts
	}
	rawStmts := openuilang.RawStatements(src)
	if len(rawStmts) == 0 {
		return facts
	}
	type parsedRawStmt struct {
		isTemplate bool
		params     []string
		tokens     []canonicalToken
	}
	parsedCache := make(map[string]parsedRawStmt, len(rawStmts))
	getParsed := func(id string) (parsedRawStmt, bool) {
		if cached, ok := parsedCache[id]; ok {
			return cached, true
		}
		raw, ok := rawStmts[id]
		if !ok {
			return parsedRawStmt{}, false
		}
		isTpl, params, toks := statementHeadAndExprTokens(raw)
		entry := parsedRawStmt{isTemplate: isTpl, params: params, tokens: toks}
		parsedCache[id] = entry
		return entry, true
	}
	getToks := func(id string) ([]canonicalToken, bool) {
		entry, ok := getParsed(id)
		if !ok {
			return nil, false
		}
		return entry.tokens, true
	}

	entry := "root"
	if _, hasRoot := rawStmts[entry]; !hasRoot {
		if root != nil && root.StatementID != "" {
			entry = root.StatementID
		} else {
			for _, id := range openuilang.Names(src) {
				if !strings.HasPrefix(id, "$") {
					entry = id
					break
				}
			}
		}
	}
	if _, ok := rawStmts[entry]; !ok {
		return facts
	}

	type srcVisitKey struct {
		stmtID string
		inForm bool
	}
	visited := map[srcVisitKey]bool{}
	visitedTplCalls := map[string]bool{}
	activeTpl := map[string]bool{}
	steps := 0

	var scanToks func(toks []canonicalToken, inForm bool, callerInForm bool, env map[string][]canonicalToken, depth int)
	followTemplateCall := func(name string, toks []canonicalToken, lparen int, inForm bool, env map[string][]canonicalToken, depth int) {
		parsed, exists := getParsed(name)
		if !exists || !parsed.isTemplate || depth >= 16 || activeTpl[name] {
			return
		}
		callEnv := make(map[string][]canonicalToken, len(parsed.params))
		if len(parsed.params) > 0 {
			args := splitCallArgsTokens(toks, lparen)
			for idx, p := range parsed.params {
				for _, a := range args {
					if a.name == p || (a.name == "" && a.index == idx) {
						callEnv[p] = resolveParamTokens(a.val, env)
						break
					}
				}
			}
		}
		sig := buildTemplateCallSignature(name, inForm, parsed.params, callEnv)
		if visitedTplCalls[sig] {
			return
		}
		visitedTplCalls[sig] = true
		activeTpl[name] = true
		scanToks(parsed.tokens, inForm, inForm, callEnv, depth+1)
		delete(activeTpl, name)
	}
	scanToks = func(toks []canonicalToken, inForm bool, callerInForm bool, env map[string][]canonicalToken, depth int) {
		for i := 0; i < len(toks) && steps < maxWiringWalkWork; i++ {
			steps++
			tok := toks[i]
			var prev, next canonicalToken
			if i > 0 {
				prev = toks[i-1]
			}
			if i+1 < len(toks) {
				next = toks[i+1]
			}
			if tok.kind == cTokType && prev.kind != cTokDot && next.kind == cTokLParen {
				lparen := i + 1
				rparen := matchingRParenIndex(toks, lparen)
				if tok.text == "Form" && rparen > lparen {
					if childrenToks, ok := extractCallArgTokens(toks, lparen, "children", 0); ok {
						scanToks(childrenToks, true, callerInForm, env, depth)
					}
					i = rparen
					continue
				}
				switch tok.text {
				case "Checkbox":
					if bindArg, ok := extractCallArgTokens(toks, lparen, "checked", 0); ok {
						bindArg = resolveParamTokens(bindArg, env)
						if varName, hasVar := extractBoundVarFromArg(bindArg); hasVar {
							f := get(varName)
							f.sourceCheckboxes++
							if ltArg, ok := extractCallArgTokens(toks, lparen, "lineThrough", 2); ok && isTrueLiteralToken(ltArg, getToks, env, 0) {
								f.sourceLineThroughCB++
							}
						}
					}
				case "Input", "TextArea", "DatePicker":
					if bindArg, ok := extractCallArgTokens(toks, lparen, "value", 0); ok {
						bindArg = resolveParamTokens(bindArg, env)
						if varName, hasVar := extractBoundVarFromArg(bindArg); hasVar {
							f := get(varName)
							f.sourceTextInputs++
							if inForm {
								f.sourceTextInForm++
							}
							if rulesPos, hasRulesProp := fieldRulesPosIndex(tok.text); hasRulesProp {
								if rulesArg, ok := extractCallArgTokens(toks, lparen, "rules", rulesPos); ok {
									if isNonEmptyRulesTokens(resolveParamTokens(rulesArg, env), getToks, 0) {
										f.anyRuled = true
									}
								}
							}
							if labelArg, ok := extractCallArgTokens(toks, lparen, "label", 1); ok {
								if s, isStr := resolveStringLiteralTokenWithEnv(labelArg, getToks, env, 0); isStr {
									if looksLikeSearchOrFilter(s) {
										f.anySearchOrFilter = true
									}
									if looksLikeNoteOrDraft(s) {
										f.anyNoteOrDraft = true
									}
								}
							}
							placeholderPos := -1
							if tok.text == "Input" {
								placeholderPos = 3
							} else if tok.text == "TextArea" {
								placeholderPos = 2
							}
							if placeholderPos >= 0 {
								if phArg, ok := extractCallArgTokens(toks, lparen, "placeholder", placeholderPos); ok {
									if s, isStr := resolveStringLiteralTokenWithEnv(phArg, getToks, env, 0); isStr {
										if looksLikeSearchOrFilter(s) {
											f.anySearchOrFilter = true
										}
										if looksLikeNoteOrDraft(s) {
											f.anyNoteOrDraft = true
										}
									}
								}
							}
						}
					}
				}
				followTemplateCall(tok.text, toks, lparen, inForm, env, depth)
				continue
			}
			if tok.kind == cTokBuiltinCall && next.kind == cTokLParen {
				lparen := i + 1
				switch tok.text {
				case "Reset":
					for _, arg := range splitCallArgsTokens(toks, lparen) {
						v := stripWrappingParensTokens(resolveParamTokens(arg.val, env))
						if len(v) == 1 && v[0].kind == cTokStateVar {
							get(v[0].text).clearedByAction = true
						}
					}
				case "Set":
					targetArg, hasTarget := extractCallArgTokens(toks, lparen, "variable", 0)
					valArg, hasVal := extractCallArgTokens(toks, lparen, "value", 1)
					if hasTarget {
						targetArg = stripWrappingParensTokens(resolveParamTokens(targetArg, env))
						if len(targetArg) == 1 && targetArg[0].kind == cTokStateVar {
							f := get(targetArg[0].text)
							f.writtenByNonResetAct = true
							if hasVal && isEmptyStringLiteralToken(valArg, env) {
								f.clearedByAction = true
							}
						}
					}
				}
				continue
			}
			if tok.kind == cTokIdent || tok.kind == cTokType {
				if prev.kind == cTokDot {
					continue
				}
				if next.kind == cTokColon && (prev.kind == cTokLBrace || prev.kind == cTokLParen || prev.kind == cTokComma) {
					continue
				}
				if boundArg, isParam := env[tok.text]; isParam {
					if inForm && !callerInForm && len(boundArg) > 0 && depth < 16 {
						scanToks(boundArg, true, true, nil, depth+1)
					}
					continue
				}
				if next.kind == cTokLParen {
					followTemplateCall(tok.text, toks, i+1, inForm, env, depth)
					continue
				}
				if parsed, exists := getParsed(tok.text); exists && !parsed.isTemplate {
					vk := srcVisitKey{stmtID: tok.text, inForm: inForm}
					if !visited[vk] {
						visited[vk] = true
						scanToks(parsed.tokens, inForm, inForm, nil, depth)
					}
				}
			}
		}
	}

	visited[srcVisitKey{stmtID: entry, inForm: false}] = true
	if entryParsed, ok := getParsed(entry); ok {
		scanToks(entryParsed.tokens, false, false, nil, 0)
	}
	return facts
}

func isExemptWriteOnlyState(varName string, u openuilang.StateVarUsage, facts map[string]*writeOnlyVarFacts) bool {
	if len(u.BoundControls) == 0 {
		return false
	}
	f := facts[varName]
	if f == nil {
		return false
	}

	allCheckbox := true
	allTextEntry := true
	allTextArea := true
	allInputOrTextArea := true
	hasSearchLabel := false
	hasNoteLabel := false
	for _, site := range u.BoundControls {
		if site.Component != "Checkbox" {
			allCheckbox = false
		}
		if !isTextEntryComponent(site.Component) {
			allTextEntry = false
		}
		if site.Component != "TextArea" {
			allTextArea = false
		}
		if site.Component != "Input" && site.Component != "TextArea" {
			allInputOrTextArea = false
		}
		if looksLikeSearchOrFilter(site.Label) {
			hasSearchLabel = true
		}
		if looksLikeNoteOrDraft(site.Label) {
			hasNoteLabel = true
		}
	}

	if allCheckbox {
		if f.writtenByNonResetAct {
			return false
		}
		if f.rootCheckboxes > 0 {
			if f.rootLineThroughCB != f.rootCheckboxes {
				return false
			}
			if f.sourceCheckboxes > f.rootCheckboxes && f.sourceLineThroughCB != f.sourceCheckboxes {
				return false
			}
			return true
		}
		return f.sourceCheckboxes > 0 && f.sourceLineThroughCB == f.sourceCheckboxes
	}

	if allTextEntry {
		if hasSearchLabel || f.anySearchOrFilter || looksLikeSearchOrFilterVar(varName) {
			return false
		}
		if f.anyRuled || f.rootTextInForm > 0 || f.sourceTextInForm > 0 {
			return false
		}
		if !f.clearedByAction {
			return false
		}
		if allTextArea {
			return true
		}
		if allInputOrTextArea && (hasNoteLabel || f.anyNoteOrDraft || looksLikeNoteOrDraft(varName)) {
			return true
		}
		return false
	}

	return false
}

func collectWiringDiagnostics(program *openuilang.Program, root *openuilang.Element) []DegradedProperty {
	var found []DegradedProperty
	seen := map[DegradedProperty]struct{}{}
	emit := func(prop DegradedProperty) {
		if prop.Statement == "" {
			prop.Statement = "root"
		}
		if _, dup := seen[prop]; dup {
			return
		}
		seen[prop] = struct{}{}
		found = append(found, prop)
	}

	for _, prop := range collectToAssistantDiagnostics(root) {
		emit(prop)
	}

	if program == nil {
		return found
	}

	wiring := program.AnalyzeWiring()
	declaredSet := make(map[string]bool, len(wiring.DeclaredState))
	for _, varName := range wiring.DeclaredState {
		declaredSet[varName] = true
	}
	if !wiring.BudgetExceeded {
		var writeOnlyFacts map[string]*writeOnlyVarFacts
		for _, varName := range wiring.DeclaredState {
			u := wiring.StateVars[varName]
			written := len(u.BoundControls) > 0 || u.WrittenByAction
			if !written {
				continue
			}
			if !u.ReadInContent && !u.ReadInSelfStyleOnly {
				if u.BoundInSubmittedForm {
					continue
				}
				if writeOnlyFacts == nil {
					writeOnlyFacts = collectWriteOnlyFacts(program, root)
				}
				if isExemptWriteOnlyState(varName, u, writeOnlyFacts) {
					continue
				}
				emit(DegradedProperty{
					Statement: firstWriteSiteOrVar(u, varName),
					Component: "State",
					Property:  varName,
					Message:   fmt.Sprintf("State %s is written by controls or actions but never read anywhere in the view; connect it to displayed content, filtered data, or a Form @Submit action.", varName),
				})
			} else if u.ReadInSelfStyleOnly {
				emit(DegradedProperty{
					Statement: firstWriteSiteOrVar(u, varName),
					Component: "State",
					Property:  varName,
					Message:   fmt.Sprintf("State %s only styles the controls that write it and never affects displayed content; connect it to displayed content, filtered data, or a Form @Submit action.", varName),
				})
			}
		}
	}

	stateOrder := make([]string, 0, len(wiring.StateVars))
	stateOrder = append(stateOrder, wiring.DeclaredState...)
	var extraVars []string
	for varName := range wiring.StateVars {
		if !declaredSet[varName] {
			extraVars = append(extraVars, varName)
		}
	}
	sort.Strings(extraVars)
	stateOrder = append(stateOrder, extraVars...)

	for _, varName := range stateOrder {
		u := wiring.StateVars[varName]
		if len(u.BoundControls) < 2 {
			continue
		}
		firstLabel := ""
		firstNorm := ""
		for _, site := range u.BoundControls {
			if !isEditableFieldComponent(site.Component) {
				continue
			}
			trimmed := strings.TrimSpace(site.Label)
			if trimmed == "" {
				continue
			}
			norm := strings.ToLower(trimmed)
			if firstNorm == "" {
				firstLabel = trimmed
				firstNorm = norm
				continue
			}
			if norm != firstNorm {
				stmt := site.StatementID
				if stmt == "" {
					stmt = varName
				}
				emit(DegradedProperty{
					Statement: stmt,
					Component: "State",
					Property:  varName,
					Message:   fmt.Sprintf("State %s is bound to multiple differently labeled controls (%q and %q); give distinct fields their own $state variables.", varName, firstLabel, trimmed),
				})
				break
			}
		}
	}

	if !wiring.BudgetExceeded {
		for _, oc := range wiring.OrphanComponents {
			emit(DegradedProperty{
				Statement: normalizeActionStmt(oc.StatementID),
				Component: oc.Component,
				Property:  "orphan",
				Message:   fmt.Sprintf("Statement %q defines a %s component that is never referenced from root; attach it to the view or remove it.", oc.StatementID, oc.Component),
			})
		}
	}

	for _, ref := range wiring.UnresolvedRefs {
		msg := fmt.Sprintf("Identifier %q is used but never defined.", ref.Name)
		if declaredSet["$"+ref.Name] {
			msg = fmt.Sprintf("Identifier %q is used but never defined; did you mean %q?", ref.Name, "$"+ref.Name)
		}
		emit(DegradedProperty{
			Statement: normalizeActionStmt(ref.StatementID),
			Component: "Reference",
			Property:  ref.Name,
			Message:   msg,
		})
	}

	for _, h := range wiring.ActionHazards {
		var msg string
		switch h.Kind {
		case openuilang.ActionHazardToggleNoticeInversion:
			msg = fmt.Sprintf("Action step hazard (%s): %s. Swap the ternary branches or compute the notice before toggling %s.", h.Kind, h.Message, h.StateVar)
		case openuilang.ActionHazardPostMutateCountPlusOne:
			msg = fmt.Sprintf("Action step hazard (%s): %s. Use @Count(%s) instead of @Count(%s) + 1 after appending or prepending.", h.Kind, h.Message, h.StateVar, h.StateVar)
		default:
			msg = fmt.Sprintf("Action step hazard (%s): %s.", h.Kind, h.Message)
		}
		emit(DegradedProperty{
			Statement: normalizeActionStmt(h.StatementID),
			Component: "Action",
			Property:  string(h.Kind),
			Message:   msg,
		})
	}

	if !wiring.BudgetExceeded {
		for _, f := range wiring.UnruledSubmitForms {
			emit(DegradedProperty{
				Statement: normalizeActionStmt(f.StatementID),
				Component: "Form",
				Property:  "rules",
				Message:   fmt.Sprintf("Form has %d text input(s) with @Submit but no validation rules; add rules (for example {required: true}) to required inputs so @Submit validates before committing.", f.InputCount),
			})
		}
	}

	for _, b := range wiring.ConditionalNullActionButtons {
		comp := b.Component
		if comp == "" {
			comp = "Button"
		}
		emit(DegradedProperty{
			Statement: normalizeActionStmt(b.StatementID),
			Component: comp,
			Property:  "action",
			Message:   fmt.Sprintf("%s uses a conditional null action (cond ? act : null); keep action non-null and pass disabled: true when inactive.", comp),
		})
	}

	for _, uc := range wiring.UnknownComponents {
		emit(DegradedProperty{
			Statement: normalizeActionStmt(uc.StatementID),
			Component: uc.Name,
			Property:  "component",
			Message:   fmt.Sprintf("Unknown component %q; use a catalog component or define a non-recursive template %s(...) = ... before calling it.", uc.Name, uc.Name),
		})
	}

	return found
}

func appendWiringDiagnostics(degraded []DegradedProperty, program *openuilang.Program, root *openuilang.Element, base *BaseView) []DegradedProperty {
	library, _ := genuikit.Library()
	return appendWiringDiagnosticsWithBatches(degraded, library, nil, program, root, base)
}

func appendWiringDiagnosticsWithBatches(degraded []DegradedProperty, library *openuilang.Library, batches [][]string, program *openuilang.Program, root *openuilang.Element, base *BaseView) []DegradedProperty {
	candidates := collectWiringDiagnostics(program, root)
	if len(candidates) == 0 {
		return degraded
	}
	if base != nil && base.statements && len(base.statementBatches) > 0 && library != nil {
		applyBaseFilter := batches == nil || hasStatementPrefix(batches, base.statementBatches)
		if applyBaseFilter {
			touched := map[string]bool{}
			if batches != nil {
				for _, batch := range batches[len(base.statementBatches):] {
					for _, stmt := range batch {
						for _, name := range openuilang.Names(stmt) {
							touched[name] = true
						}
					}
				}
			} else {
				for id := range base.replace {
					touched[id] = true
				}
			}
			baseText := ""
			for _, batch := range base.statementBatches {
				baseText = openuilang.Overlay(baseText, strings.Join(batch, "\n"))
			}
			baseProgram := library.Parse(baseText)
			baseSession := openuilang.NewSession()
			baseSession.Load(baseProgram)
			baseRoot, _, _ := baseSession.RenderWithDiagnostics()
			baseSet := map[DegradedProperty]struct{}{}
			for _, prop := range collectWiringDiagnostics(baseProgram, baseRoot) {
				baseSet[prop] = struct{}{}
			}
			filtered := make([]DegradedProperty, 0, len(candidates))
			for _, prop := range candidates {
				if _, existed := baseSet[prop]; existed && !touched[prop.Statement] && !touched[prop.Property] {
					continue
				}
				filtered = append(filtered, prop)
			}
			candidates = filtered
		}
	}
	if len(candidates) == 0 {
		return degraded
	}
	seenDiag := make(map[DegradedProperty]struct{}, len(degraded))
	for _, item := range degraded {
		seenDiag[item] = struct{}{}
	}
	added := 0
	for _, prop := range candidates {
		if added >= maxWiringDiagnostics {
			break
		}
		if _, dup := seenDiag[prop]; dup {
			continue
		}
		seenDiag[prop] = struct{}{}
		degraded = append(degraded, prop)
		added++
	}
	return degraded
}
