package genui

import (
	"fmt"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"strings"
)

func extractBoundVarFromArg(arg []canonicalToken) (string, bool) {
	arg = stripWrappingParensTokens(arg)
	if len(arg) == 1 && arg[0].kind == cTokStateVar {
		return arg[0].text, true
	}
	if len(arg) >= 2 && arg[0].kind == cTokStateVar && arg[1].kind == cTokEquals {
		return arg[0].text, true
	}
	return "", false
}

func isNonEmptyRulesTokens(val []canonicalToken, lookupStmt func(string) ([]canonicalToken, bool), depth int) bool {
	val = stripWrappingParensTokens(val)
	if len(val) == 0 {
		return false
	}
	if len(val) == 1 && val[0].kind == cTokKeyword && val[0].text == "null" {
		return false
	}
	if depth < 4 && len(val) == 1 && (val[0].kind == cTokIdent || val[0].kind == cTokType) {
		if target, ok := lookupStmt(val[0].text); ok {
			return isNonEmptyRulesTokens(target, lookupStmt, depth+1)
		}
		return false
	}
	if len(val) < 2 || val[0].kind != cTokLBrace || val[len(val)-1].kind != cTokRBrace {
		return false
	}
	inner := val[1 : len(val)-1]
	depthBrace := 0
	i := 0
	for i < len(inner) {
		if inner[i].kind == cTokComma {
			i++
			continue
		}
		if i+2 >= len(inner) {
			break
		}
		if inner[i+1].kind != cTokColon {
			i++
			continue
		}
		valStart := i + 2
		j := valStart
		depthBrace = 0
		for j < len(inner) {
			switch inner[j].kind {
			case cTokLParen, cTokLBrack, cTokLBrace:
				depthBrace++
			case cTokRParen, cTokRBrack, cTokRBrace:
				if depthBrace > 0 {
					depthBrace--
				}
			case cTokComma:
				if depthBrace == 0 {
					goto doneEntry
				}
			}
			j++
		}
	doneEntry:
		entryVal := stripWrappingParensTokens(inner[valStart:j])
		if len(entryVal) > 0 {
			isNullOrFalse := len(entryVal) == 1 && entryVal[0].kind == cTokKeyword && (entryVal[0].text == "null" || entryVal[0].text == "false")
			if !isNullOrFalse {
				return true
			}
		}
		i = j + 1
	}
	return false
}

func isBooleanOrNilStateVar(prog *openuilang.Program, varName string) bool {
	if prog == nil || prog.State == nil {
		return true
	}
	v, ok := prog.State.Get(varName)
	if !ok || v == nil {
		return true
	}
	_, isBool := v.(bool)
	return isBool
}

func tokensReadBoundFormVar(valToks []canonicalToken, targetVar string, formBoundVars map[string]bool, lookupStmt func(string) ([]canonicalToken, bool), depth int) bool {
	for i := 0; i < len(valToks); i++ {
		tok := valToks[i]
		if tok.kind == cTokStateVar && formBoundVars[tok.text] && tok.text != targetVar {
			return true
		}
		if depth < 2 && (tok.kind == cTokIdent || tok.kind == cTokType) {
			prevDot := i > 0 && valToks[i-1].kind == cTokDot
			nextLParen := i+1 < len(valToks) && valToks[i+1].kind == cTokLParen
			nextColon := i+1 < len(valToks) && valToks[i+1].kind == cTokColon && (i == 0 || valToks[i-1].kind == cTokLBrace || valToks[i-1].kind == cTokLParen || valToks[i-1].kind == cTokComma)
			if !prevDot && !nextLParen && !nextColon {
				if refToks, ok := lookupStmt(tok.text); ok {
					if tokensReadBoundFormVar(refToks, targetVar, formBoundVars, lookupStmt, depth+1) {
						return true
					}
				}
			}
		}
	}
	return false
}

var nonCommitButtonWords = map[string]bool{
	"cancel":    true,
	"cancelled": true,
	"canceled":  true,
	"close":     true,
	"dismiss":   true,
	"back":      true,
	"clear":     true,
	"reset":     true,
	"preview":   true,
	"advanced":  true,
	"toggle":    true,
	"show":      true,
	"hide":      true,
	"skip":      true,
	"copy":      true,
	"discard":   true,
	"undo":      true,
	"edit":      true,
	"remove":    true,
	"delete":    true,
}

var nonCommitButtonCJK = []string{
	"取消", "关闭", "返回", "重置", "清空", "跳过", "预览", "高级",
}

func isNonCommitButtonLabel(label string) bool {
	if strings.TrimSpace(label) == "" {
		return false
	}
	for _, kw := range nonCommitButtonCJK {
		if strings.Contains(label, kw) {
			return true
		}
	}
	words := openuilang.SplitIdentifierWords(label)
	for i, w := range words {
		if nonCommitButtonWords[w] {
			return true
		}
		if w == "add" && i+1 < len(words) && (words[i+1] == "tag" || words[i+1] == "tags") {
			return true
		}
	}
	return false
}

var nonCommitStateVarWords = map[string]bool{
	"cancel":    true,
	"cancelled": true,
	"canceled":  true,
	"close":     true,
	"closed":    true,
	"dismiss":   true,
	"dismissed": true,
	"back":      true,
	"clear":     true,
	"cleared":   true,
	"reset":     true,
	"preview":   true,
	"advanced":  true,
	"toggle":    true,
	"toggled":   true,
	"show":      true,
	"shown":     true,
	"hide":      true,
	"hidden":    true,
	"skip":      true,
	"skipped":   true,
	"copy":      true,
	"copied":    true,
	"discard":   true,
	"discarded": true,
	"undo":      true,
	"edit":      true,
	"editing":   true,
	"remove":    true,
	"removed":   true,
	"delete":    true,
	"deleted":   true,
}

func isNonCommitStateVar(varName string) bool {
	trimmed := strings.TrimPrefix(varName, "$")
	for _, w := range openuilang.SplitIdentifierWords(trimmed) {
		if nonCommitStateVarWords[w] {
			return true
		}
	}
	return false
}

var commitIndicatorWords = map[string]bool{
	"submit":     true,
	"save":       true,
	"send":       true,
	"create":     true,
	"register":   true,
	"book":       true,
	"pay":        true,
	"subscribe":  true,
	"apply":      true,
	"post":       true,
	"confirm":    true,
	"confirmed":  true,
	"order":      true,
	"checkout":   true,
	"login":      true,
	"sign":       true,
	"signed":     true,
	"signin":     true,
	"signup":     true,
	"log":        true,
	"done":       true,
	"complete":   true,
	"completed":  true,
	"sent":       true,
	"paid":       true,
	"booked":     true,
	"registered": true,
	"subscribed": true,
	"saved":      true,
	"submitted":  true,
	"applied":    true,
	"created":    true,
	"posted":     true,
	"logged":     true,
}

var commitIndicatorCJK = []string{
	"提交", "保存", "发送", "创建", "注册", "预订", "预定", "支付", "订阅", "申请", "发布", "确认", "下单", "结算", "登录", "完成",
}

func isCommitIndicatorText(s string) bool {
	trimmed := strings.TrimSpace(strings.TrimPrefix(s, "$"))
	if trimmed == "" {
		return false
	}
	for _, kw := range commitIndicatorCJK {
		if strings.Contains(trimmed, kw) {
			return true
		}
	}
	words := openuilang.SplitIdentifierWords(trimmed)
	for i, w := range words {
		if commitIndicatorWords[w] {
			return true
		}
		if w == "check" && i+1 < len(words) && words[i+1] == "out" {
			return true
		}
	}
	return false
}

func extractButtonLabelInfo(arg []canonicalToken, lookupStmt func(string) ([]canonicalToken, bool)) (resolved string, nonCommit bool) {
	if s, ok := resolveStringLiteralToken(arg, lookupStmt, 0); ok {
		return s, isNonCommitButtonLabel(s)
	}
	for _, tok := range arg {
		if tok.kind == cTokStr {
			if isNonCommitButtonLabel(unquoteCanonString(tok.text)) {
				nonCommit = true
				break
			}
		}
	}
	return "", nonCommit
}

type formCommitClassification struct {
	disallowed      bool
	strongCommit    bool
	bareBoolTargets []string
}

func classifyUnguardedFormCommitAction(actionToks []canonicalToken, formBoundVars, formCheckboxVars map[string]bool, prog *openuilang.Program, lookupStmt func(string) ([]canonicalToken, bool)) formCommitClassification {
	act := stripWrappingParensTokens(actionToks)
	for depth := 0; depth < 4 && len(act) == 1 && (act[0].kind == cTokIdent || act[0].kind == cTokType); depth++ {
		next, ok := lookupStmt(act[0].text)
		if !ok {
			return formCommitClassification{disallowed: true}
		}
		act = stripWrappingParensTokens(next)
	}
	if len(act) < 3 {
		return formCommitClassification{disallowed: true}
	}
	isSetTop := act[0].kind == cTokBuiltinCall && act[0].text == "Set" && act[1].kind == cTokLParen
	isActionTop := act[0].kind == cTokType && act[0].text == "Action" && act[1].kind == cTokLParen
	if !isSetTop && !isActionTop {
		return formCommitClassification{disallowed: true}
	}
	if matchingRParenIndex(act, 1) != len(act)-1 {
		return formCommitClassification{disallowed: true}
	}

	var res formCommitClassification
	seenStmt := map[string]bool{}
	var scan func(toks []canonicalToken, depth int)
	scan = func(toks []canonicalToken, depth int) {
		if res.disallowed || depth > 4 {
			return
		}
		for i := 0; i < len(toks) && !res.disallowed; i++ {
			tok := toks[i]
			if tok.kind == cTokBuiltinCall {
				switch tok.text {
				case "Submit", "Reset", "OpenUrl", "ToAssistant":
					res.disallowed = true
					return
				case "Set":
					if i+1 < len(toks) && toks[i+1].kind == cTokLParen {
						targetToks, hasTarget := extractCallArgTokens(toks, i+1, "variable", 0)
						valToks, hasVal := extractCallArgTokens(toks, i+1, "value", 1)
						if hasTarget && hasVal {
							targetToks = stripWrappingParensTokens(targetToks)
							valToks = stripWrappingParensTokens(valToks)
							if len(targetToks) == 1 && targetToks[0].kind == cTokStateVar {
								targetVar := targetToks[0].text
								if tokensReadBoundFormVar(valToks, targetVar, formBoundVars, lookupStmt, 0) {
									res.strongCommit = true
								}
								for _, vt := range valToks {
									if vt.kind == cTokBuiltinCall && (vt.text == "Append" || vt.text == "Prepend" || vt.text == "Update") {
										res.strongCommit = true
									}
								}
								if len(valToks) == 1 && valToks[0].kind == cTokKeyword && valToks[0].text == "true" &&
									!formCheckboxVars[targetVar] && isBooleanOrNilStateVar(prog, targetVar) {
									res.bareBoolTargets = append(res.bareBoolTargets, targetVar)
								}
							}
						}
					}
				}
			}
			if (tok.kind == cTokIdent || tok.kind == cTokType) && i+1 < len(toks) {
				prevDot := i > 0 && toks[i-1].kind == cTokDot
				nextLParen := toks[i+1].kind == cTokLParen
				nextColon := toks[i+1].kind == cTokColon && (i == 0 || toks[i-1].kind == cTokLBrace || toks[i-1].kind == cTokLParen || toks[i-1].kind == cTokComma)
				if !prevDot && !nextLParen && !nextColon && !seenStmt[tok.text] {
					if refToks, ok := lookupStmt(tok.text); ok {
						seenStmt[tok.text] = true
						scan(refToks, depth+1)
					}
				}
			}
		}
	}
	scan(act, 0)
	return res
}

type formStmtTokens struct {
	id         string
	tokens     []canonicalToken
	fromBase   bool
	isTemplate bool
	params     map[string]bool
}

type formButtonSite struct {
	stmtID             string
	stmtHasParams      bool
	fromBase           bool
	line               int
	actionStart        int
	actionEnd          int
	actionTokens       []canonicalToken
	hasAction          bool
	label              string
	hasNonCommitLabel  bool
	isSecondaryVariant bool
}

type formActionEffects struct {
	ok          bool
	writes      map[string]bool
	readsFields bool
}

func collectFormActionSetTargets(toks []canonicalToken, lookupStmt func(string) ([]canonicalToken, bool)) map[string]bool {
	writes := map[string]bool{}
	visited := map[string]bool{}
	var scan func([]canonicalToken, int)
	scan = func(list []canonicalToken, depth int) {
		if depth > 6 {
			return
		}
		for i := 0; i < len(list); i++ {
			tok := list[i]
			if tok.kind == cTokBuiltinCall && tok.text == "Set" && i+1 < len(list) && list[i+1].kind == cTokLParen {
				if targetToks, ok := extractCallArgTokens(list, i+1, "variable", 0); ok {
					targetToks = stripWrappingParensTokens(targetToks)
					if len(targetToks) == 1 && targetToks[0].kind == cTokStateVar {
						writes[targetToks[0].text] = true
					}
				}
			}
			if tok.kind == cTokIdent || tok.kind == cTokType {
				prevDot := i > 0 && list[i-1].kind == cTokDot
				nextLParen := i+1 < len(list) && list[i+1].kind == cTokLParen
				nextColon := i+1 < len(list) && list[i+1].kind == cTokColon && (i == 0 || list[i-1].kind == cTokLBrace || list[i-1].kind == cTokLParen || list[i-1].kind == cTokComma)
				if !prevDot && !nextLParen && !nextColon && !visited[tok.text] {
					if refToks, ok := lookupStmt(tok.text); ok {
						visited[tok.text] = true
						scan(refToks, depth+1)
					}
				}
			}
		}
	}
	scan(toks, 0)
	return writes
}

func analyzeBareFormActionEffects(actionToks []canonicalToken, formBoundVars map[string]bool, lookupStmt func(string) ([]canonicalToken, bool)) formActionEffects {
	top := stripWrappingParensTokens(actionToks)
	for depth := 0; depth < 4 && len(top) == 1 && (top[0].kind == cTokIdent || top[0].kind == cTokType); depth++ {
		next, ok := lookupStmt(top[0].text)
		if !ok {
			return formActionEffects{}
		}
		top = stripWrappingParensTokens(next)
	}
	if len(top) < 3 {
		return formActionEffects{}
	}
	isSetTop := top[0].kind == cTokBuiltinCall && top[0].text == "Set" && top[1].kind == cTokLParen
	isActionTop := top[0].kind == cTokType && top[0].text == "Action" && top[1].kind == cTokLParen
	if (!isSetTop && !isActionTop) || matchingRParenIndex(top, 1) != len(top)-1 {
		return formActionEffects{}
	}

	res := formActionEffects{ok: true, writes: map[string]bool{}}
	visited := map[string]bool{}
	var scan func([]canonicalToken, int) bool
	scan = func(list []canonicalToken, depth int) bool {
		if depth > 6 {
			return false
		}
		for i := 0; i < len(list); i++ {
			tok := list[i]
			if tok.kind == cTokBuiltinCall {
				switch tok.text {
				case "Submit", "Reset", "OpenUrl", "ToAssistant":
					return false
				case "Set":
					if i+1 < len(list) && list[i+1].kind == cTokLParen {
						targetToks, hasTarget := extractCallArgTokens(list, i+1, "variable", 0)
						valToks, hasVal := extractCallArgTokens(list, i+1, "value", 1)
						if !hasTarget || !hasVal {
							return false
						}
						targetToks = stripWrappingParensTokens(targetToks)
						if len(targetToks) != 1 || targetToks[0].kind != cTokStateVar {
							return false
						}
						targetVar := targetToks[0].text
						res.writes[targetVar] = true
						if tokensReadBoundFormVar(valToks, targetVar, formBoundVars, lookupStmt, 0) {
							res.readsFields = true
						}
					}
				}
			}
			if tok.kind == cTokIdent || tok.kind == cTokType {
				prevDot := i > 0 && list[i-1].kind == cTokDot
				nextLParen := i+1 < len(list) && list[i+1].kind == cTokLParen
				nextColon := i+1 < len(list) && list[i+1].kind == cTokColon && (i == 0 || list[i-1].kind == cTokLBrace || list[i-1].kind == cTokLParen || list[i-1].kind == cTokComma)
				if !prevDot && !nextLParen && !nextColon && !visited[tok.text] {
					if refToks, ok := lookupStmt(tok.text); ok {
						visited[tok.text] = true
						if !scan(refToks, depth+1) {
							return false
						}
					}
				}
			}
		}
		return true
	}
	if !scan(top, 0) || len(res.writes) == 0 {
		return formActionEffects{}
	}
	return res
}

func fieldRulesPosIndex(comp string) (int, bool) {
	switch comp {
	case "Input", "TextArea", "Select", "RadioGroup", "DatePicker":
		return 4, true
	case "Checkbox":
		return 3, true
	}
	return -1, false
}

func fieldBindPropInfo(comp string) (string, int, bool) {
	switch comp {
	case "Input", "TextArea", "Select", "DatePicker", "RadioGroup", "SegmentedControl", "Slider":
		return "value", 0, true
	case "Checkbox":
		return "checked", 0, true
	}
	return "", -1, false
}

func isStatementReferencedOutsideForm(targetID string, stmtsByID map[string]formStmtTokens) bool {
	if targetID == "" || targetID == "root" {
		return false
	}
	entry := "root"
	if _, ok := stmtsByID[entry]; !ok {
		return true
	}
	type visitKey struct {
		stmtID string
		inForm bool
	}
	visited := map[visitKey]bool{}
	foundOutside := false
	steps := 0
	var walk func(toks []canonicalToken, inForm bool, params map[string]bool)
	walk = func(toks []canonicalToken, inForm bool, params map[string]bool) {
		for i := 0; i < len(toks) && !foundOutside && steps < maxFormScanSteps; i++ {
			steps++
			tok := toks[i]
			var prev, next canonicalToken
			if i > 0 {
				prev = toks[i-1]
			}
			if i+1 < len(toks) {
				next = toks[i+1]
			}
			if tok.kind == cTokType && tok.text == "Form" && prev.kind != cTokDot && next.kind == cTokLParen {
				rparen := matchingRParenIndex(toks, i+1)
				if rparen > i+1 {
					if childrenToks, ok := extractCallArgTokens(toks, i+1, "children", 0); ok {
						walk(childrenToks, true, params)
					}
					i = rparen
					continue
				}
			}
			if tok.kind == cTokIdent || tok.kind == cTokType {
				if prev.kind == cTokDot {
					continue
				}
				if next.kind == cTokColon && (prev.kind == cTokLBrace || prev.kind == cTokLParen || prev.kind == cTokComma) {
					continue
				}
				if params[tok.text] {
					continue
				}
				if next.kind == cTokLParen {
					if refEntry, exists := stmtsByID[tok.text]; exists {
						if tok.text == targetID && !inForm {
							foundOutside = true
							return
						}
						vk := visitKey{stmtID: tok.text, inForm: inForm}
						if !visited[vk] {
							visited[vk] = true
							walk(refEntry.tokens, inForm, refEntry.params)
						}
					}
					continue
				}
				if tok.text == targetID && !inForm {
					foundOutside = true
					return
				}
				if refEntry, exists := stmtsByID[tok.text]; exists {
					vk := visitKey{stmtID: tok.text, inForm: inForm}
					if !visited[vk] {
						visited[vk] = true
						walk(refEntry.tokens, inForm, refEntry.params)
					}
				}
			}
		}
	}
	visited[visitKey{stmtID: entry, inForm: false}] = true
	walk(stmtsByID[entry].tokens, false, stmtsByID[entry].params)
	return foundOutside || steps >= maxFormScanSteps
}

func proposeUnguardedFormSubmitWraps(src string, score canonicalScore, ctx canonicalContext) []canonicalCandidate {
	stmtsByID := map[string]formStmtTokens{}
	var orderedStmts []formStmtTokens
	addSourceStmts := func(text string, fromBase bool) {
		if strings.TrimSpace(text) == "" {
			return
		}
		allToks := lexCanonical(text)
		for _, sp := range isolateCanonicalStatements(text) {
			if sp.isState || sp.id == "" || sp.inStr || sp.hadMismatch || len(sp.unclosed) > 0 {
				continue
			}
			var stmtToks []canonicalToken
			for _, tok := range allToks {
				if tok.kind == cTokEOF {
					break
				}
				if tok.kind == cTokNewline {
					continue
				}
				if tok.start >= sp.exprStart && tok.end <= sp.exprEnd {
					stmtToks = append(stmtToks, tok)
				}
			}
			var paramSet map[string]bool
			if len(sp.params) > 0 {
				paramSet = make(map[string]bool, len(sp.params))
				for _, p := range sp.params {
					paramSet[p] = true
				}
			}
			entry := formStmtTokens{
				id:         sp.id,
				tokens:     stmtToks,
				fromBase:   fromBase,
				isTemplate: sp.isTemplate,
				params:     paramSet,
			}
			stmtsByID[sp.id] = entry
			orderedStmts = append(orderedStmts, entry)
		}
	}
	addSourceStmts(ctx.baseText, true)
	addSourceStmts(src, false)

	lookupStmt := func(id string) ([]canonicalToken, bool) {
		entry, ok := stmtsByID[id]
		if !ok {
			return nil, false
		}
		return entry.tokens, true
	}

	rawStmtsMap := openuilang.RawStatements(src)
	if ctx.baseText != "" {
		baseRaw := openuilang.RawStatements(ctx.baseText)
		if rawStmtsMap == nil {
			rawStmtsMap = map[string]string{}
		}
		for k, v := range baseRaw {
			if _, exists := rawStmtsMap[k]; !exists {
				rawStmtsMap[k] = v
			}
		}
	}

	type btnKey struct {
		start int
		end   int
	}
	seenBtn := map[btnKey]bool{}
	var out []canonicalCandidate

	inspectForm := func(childrenToks []canonicalToken, ownerStmt string, ownerFromBase bool) {
		formBoundVars := map[string]bool{}
		formCheckboxVars := map[string]bool{}
		formHasRules := false
		formHasSubmit := false
		var submitWriteSets []map[string]bool
		var buttons []formButtonSite
		visitedStmts := map[string]bool{}
		steps := 0

		var walk func(toks []canonicalToken, stmtID string, stmtHasParams bool, fromBase bool, inPopoverTrigger bool, curParams map[string]bool)
		walk = func(toks []canonicalToken, stmtID string, stmtHasParams bool, fromBase bool, inPopoverTrigger bool, curParams map[string]bool) {
			for i := 0; i < len(toks) && steps < maxFormScanSteps; i++ {
				steps++
				tok := toks[i]
				var prev, next canonicalToken
				if i > 0 {
					prev = toks[i-1]
				}
				if i+1 < len(toks) {
					next = toks[i+1]
				}
				if tok.kind == cTokBuiltinCall && tok.text == "Submit" {
					formHasSubmit = true
					if i+1 < len(toks) && toks[i+1].kind == cTokLParen {
						if actToks, ok := extractCallArgTokens(toks, i+1, "action", 0); ok && len(actToks) > 0 {
							if subSet := collectFormActionSetTargets(actToks, lookupStmt); len(subSet) > 0 {
								submitWriteSets = append(submitWriteSets, subSet)
							}
						}
						if rparen := matchingRParenIndex(toks, i+1); rparen > i+1 {
							i = rparen
							continue
						}
					}
					continue
				}
				if tok.kind == cTokType && prev.kind != cTokDot && next.kind == cTokLParen {
					lparen := i + 1
					rparen := matchingRParenIndex(toks, lparen)
					if rparen < 0 {
						continue
					}
					if tok.text == "Form" {
						i = rparen
						continue
					}
					if tok.text == "Popover" {
						if trig, ok := extractCallArgTokens(toks, lparen, "trigger", 0); ok {
							walk(trig, stmtID, stmtHasParams, fromBase, true, curParams)
						}
						if cont, ok := extractCallArgTokens(toks, lparen, "content", 1); ok {
							walk(cont, stmtID, stmtHasParams, fromBase, false, curParams)
						}
						i = rparen
						continue
					}
					if propName, posIdx, isField := fieldBindPropInfo(tok.text); isField {
						if bindArg, ok := extractCallArgTokens(toks, lparen, propName, posIdx); ok {
							if v, hasVar := extractBoundVarFromArg(bindArg); hasVar {
								formBoundVars[v] = true
								if tok.text == "Checkbox" {
									formCheckboxVars[v] = true
								}
							}
						}
						if tok.text == "DatePicker" {
							formHasRules = true
						}
						if rulesPos, hasRulesProp := fieldRulesPosIndex(tok.text); hasRulesProp {
							if rulesArg, ok := extractCallArgTokens(toks, lparen, "rules", rulesPos); ok {
								if isNonEmptyRulesTokens(rulesArg, lookupStmt, 0) {
									formHasRules = true
								}
							}
						}
					}
					if tok.text == "Button" && !inPopoverTrigger {
						var label string
						var nonCommitLabel bool
						if labelArg, ok := extractCallArgTokens(toks, lparen, "label", 0); ok {
							label, nonCommitLabel = extractButtonLabelInfo(labelArg, lookupStmt)
						}
						isSecondary := false
						if varArg, ok := extractCallArgTokens(toks, lparen, "variant", 2); ok {
							if s, isStr := resolveStringLiteralToken(varArg, lookupStmt, 0); isStr {
								v := strings.ToLower(strings.TrimSpace(s))
								if v == "ghost" || v == "outline" {
									isSecondary = true
								}
							}
						}
						site := formButtonSite{
							stmtID:             stmtID,
							stmtHasParams:      stmtHasParams,
							fromBase:           fromBase,
							label:              label,
							hasNonCommitLabel:  nonCommitLabel,
							isSecondaryVariant: isSecondary,
						}
						if actionArg, ok := extractCallArgTokens(toks, lparen, "action", 1); ok && len(actionArg) > 0 {
							if !isEmptyOrNullActionTokens(actionArg, rawStmtsMap, 0) {
								site.hasAction = true
								site.line = actionArg[0].line
								site.actionStart = actionArg[0].start
								site.actionEnd = actionArg[len(actionArg)-1].end
								site.actionTokens = actionArg
							}
						}
						buttons = append(buttons, site)
					}
					if refEntry, exists := stmtsByID[tok.text]; exists && refEntry.isTemplate && !visitedStmts[tok.text] {
						visitedStmts[tok.text] = true
						walk(refEntry.tokens, refEntry.id, len(refEntry.params) > 0, refEntry.fromBase, inPopoverTrigger, refEntry.params)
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
					if curParams[tok.text] {
						continue
					}
					if next.kind == cTokLParen {
						if refEntry, exists := stmtsByID[tok.text]; exists && refEntry.isTemplate && !visitedStmts[tok.text] {
							visitedStmts[tok.text] = true
							walk(refEntry.tokens, refEntry.id, len(refEntry.params) > 0, refEntry.fromBase, inPopoverTrigger, refEntry.params)
						}
						continue
					}
					if refEntry, exists := stmtsByID[tok.text]; exists && !visitedStmts[tok.text] {
						visitedStmts[tok.text] = true
						walk(refEntry.tokens, refEntry.id, len(refEntry.params) > 0, refEntry.fromBase, inPopoverTrigger, refEntry.params)
					}
				}
			}
		}

		ownerEntry := stmtsByID[ownerStmt]
		walk(childrenToks, ownerStmt, len(ownerEntry.params) > 0, ownerFromBase, false, ownerEntry.params)
		if !formHasRules || len(buttons) == 0 {
			return
		}

		hasNonSecondaryButton := false
		for _, btn := range buttons {
			if !btn.isSecondaryVariant {
				hasNonSecondaryButton = true
				break
			}
		}

		emitBtn := func(btn formButtonSite) {
			key := btnKey{start: btn.actionStart, end: btn.actionEnd}
			if seenBtn[key] {
				return
			}
			seenBtn[key] = true
			nextText := src[:btn.actionStart] + "@Submit(" + src[btn.actionStart:btn.actionEnd] + ")" + src[btn.actionEnd:]
			if len(nextText) > maxCanonicalBytes || nextText == src {
				return
			}
			out = append(out, canonicalCandidate{
				text: nextText,
				change: CanonicalChange{
					Kind:        "unguarded-form-submit-wrap",
					StatementID: btn.stmtID,
					Line:        btn.line,
					Description: fmt.Sprintf("Wrapped form-committing action in @Submit(...) in statement %q.", btn.stmtID),
				},
			})
		}

		if formHasSubmit {
			if len(submitWriteSets) == 0 {
				return
			}
			for _, btn := range buttons {
				if btn.fromBase || btn.stmtHasParams || !btn.hasAction {
					continue
				}
				if btn.actionStart < 0 || btn.actionEnd <= btn.actionStart || btn.actionEnd > len(src) {
					continue
				}
				if btn.isSecondaryVariant && hasNonSecondaryButton {
					continue
				}
				if btn.hasNonCommitLabel {
					continue
				}
				if btn.stmtID != ownerStmt && isStatementReferencedOutsideForm(btn.stmtID, stmtsByID) {
					continue
				}
				effects := analyzeBareFormActionEffects(btn.actionTokens, formBoundVars, lookupStmt)
				if !effects.ok || !effects.readsFields {
					continue
				}
				matchesSubmit := false
				for _, subSet := range submitWriteSets {
					subset := true
					for v := range subSet {
						if !effects.writes[v] {
							subset = false
							break
						}
					}
					if subset {
						matchesSubmit = true
						break
					}
				}
				if matchesSubmit {
					emitBtn(btn)
				}
			}
			return
		}

		type classifiedBtn struct {
			site formButtonSite
			cls  formCommitClassification
		}
		var strongCommits []classifiedBtn
		var bareBoolCommits []classifiedBtn

		for _, btn := range buttons {
			if btn.fromBase || btn.stmtHasParams || !btn.hasAction {
				continue
			}
			if btn.actionStart < 0 || btn.actionEnd <= btn.actionStart || btn.actionEnd > len(src) {
				continue
			}
			if btn.isSecondaryVariant && hasNonSecondaryButton {
				continue
			}
			if btn.hasNonCommitLabel {
				continue
			}
			if btn.stmtID != ownerStmt && isStatementReferencedOutsideForm(btn.stmtID, stmtsByID) {
				continue
			}
			cls := classifyUnguardedFormCommitAction(btn.actionTokens, formBoundVars, formCheckboxVars, score.program, lookupStmt)
			if cls.disallowed {
				continue
			}
			if cls.strongCommit {
				strongCommits = append(strongCommits, classifiedBtn{site: btn, cls: cls})
			} else if len(cls.bareBoolTargets) > 0 {
				bareBoolCommits = append(bareBoolCommits, classifiedBtn{site: btn, cls: cls})
			}
		}

		if len(strongCommits) > 0 {
			for _, item := range strongCommits {
				emitBtn(item.site)
			}
			return
		}

		if len(bareBoolCommits) == 1 {
			item := bareBoolCommits[0]
			hasCommitVar := false
			for _, v := range item.cls.bareBoolTargets {
				if isNonCommitStateVar(v) {
					return
				}
				if isCommitIndicatorText(v) {
					hasCommitVar = true
				}
			}
			if isCommitIndicatorText(item.site.label) || hasCommitVar {
				emitBtn(item.site)
			}
		}
	}

	var latestOrder []string
	seenStmtID := map[string]bool{}
	for _, entry := range orderedStmts {
		if !seenStmtID[entry.id] {
			seenStmtID[entry.id] = true
			latestOrder = append(latestOrder, entry.id)
		}
	}
	for _, id := range latestOrder {
		entry := stmtsByID[id]
		toks := entry.tokens
		for i := 0; i+1 < len(toks); i++ {
			if toks[i].kind == cTokType && toks[i].text == "Form" && toks[i+1].kind == cTokLParen {
				if i > 0 && toks[i-1].kind == cTokDot {
					continue
				}
				if childrenToks, ok := extractCallArgTokens(toks, i+1, "children", 0); ok {
					inspectForm(childrenToks, entry.id, entry.fromBase)
				}
			}
		}
	}
	return out
}

func canonicalProgramDegradedCount(prog *openuilang.Program) int {
	if prog == nil {
		return 0
	}
	sess := openuilang.NewSession()
	sess.Load(prog)
	root, problems, _ := sess.RenderWithDiagnostics()
	degraded, _ := collectStatementProblems(prog.Errors, problems)
	degraded = appendControlValueDiagnostics(degraded, root, sess)
	degraded = appendWiringDiagnostics(degraded, prog, root, nil)
	return len(degraded)
}

func isValidFormSubmitWrap(candText string, before, after canonicalScore, beforeDegraded int) bool {
	if len(after.syntaxIssues) != 0 || hasRealSyntaxIssues(candText, after.syntaxIssues) {
		return false
	}
	if after.incomplete || after.hasParseException {
		return false
	}
	if after.hardParseErrors != 0 || after.stateLintCount != 0 || after.nonActionProps != 0 {
		return false
	}
	if after.unresolvedCount > before.unresolvedCount {
		return false
	}
	if after.program == nil {
		return false
	}
	sess := openuilang.NewSession()
	sess.Load(after.program)
	afterRoot, problems, _ := sess.RenderWithDiagnostics()
	if afterRoot == nil {
		return false
	}
	if len(collectSubmitIssues(after.program, afterRoot)) != 0 {
		return false
	}
	if len(collectActionIssues(after.program, afterRoot)) != 0 {
		return false
	}
	degraded, _ := collectStatementProblems(after.program.Errors, problems)
	degraded = appendControlValueDiagnostics(degraded, afterRoot, sess)
	degraded = appendWiringDiagnostics(degraded, after.program, afterRoot, nil)
	return len(degraded) <= beforeDegraded
}
