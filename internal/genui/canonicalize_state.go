package genui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"math"
	"slices"
	"strings"
	"sync"
)

var canonicalReservedNames = sync.OnceValue(func() map[string]bool {
	names := map[string]bool{
		"true": true, "false": true, "null": true,
		"Action": true, "Query": true, "Mutation": true,
		"Each": true, "Where": true, "Submit": true,
		"Count": true, "First": true, "Last": true,
		"Sum": true, "Avg": true, "Min": true, "Max": true,
		"Sort": true, "Filter": true,
		"Round": true, "Abs": true, "Floor": true, "Ceil": true,
		"Run": true, "ToAssistant": true, "OpenUrl": true,
		"Set": true, "Reset": true,
	}
	for _, comp := range genuikit.ComponentNames() {
		names[comp] = true
	}
	return names
})

type loopScopeFrame struct {
	opener     byte
	isLoopCall bool
	argIndex   int
	curArgName string
	atArgStart bool
	varName    string
}

func (f loopScopeFrame) shadowsLoopVar(name string) bool {
	if !f.isLoopCall || f.varName == "" || f.varName != name {
		return false
	}
	if f.curArgName != "" {
		return f.curArgName != "array" && f.curArgName != "list"
	}
	return f.argIndex >= 1
}

func unquoteCanonString(raw string) string {
	if len(raw) < 2 {
		return ""
	}
	if raw[0] == '"' {
		var s string
		if json.Unmarshal([]byte(raw), &s) == nil {
			return s
		}
		return raw[1 : len(raw)-1]
	}
	if raw[0] == '\'' {
		body := raw[1 : len(raw)-1]
		if !strings.ContainsRune(body, '\\') {
			return body
		}
		var b strings.Builder
		b.Grow(len(body))
		for i := 0; i < len(body); i++ {
			if body[i] == '\\' && i+1 < len(body) {
				i++
				switch body[i] {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				default:
					b.WriteByte(body[i])
				}
				continue
			}
			b.WriteByte(body[i])
		}
		return b.String()
	}
	return raw[1 : len(raw)-1]
}

func extractLoopCallVarName(nonNL []canonicalToken, lparenIdx int) string {
	depth := 0
	argIndex := 0
	atArgStart := true
	inVarArg := false
	posVarName := ""
	namedVarName := ""
	argIsNamed := false

	for j := lparenIdx + 1; j < len(nonNL); j++ {
		tok := nonNL[j]
		switch tok.kind {
		case cTokLParen, cTokLBrack, cTokLBrace:
			depth++
			atArgStart = false
		case cTokRParen, cTokRBrack, cTokRBrace:
			if depth == 0 {
				if namedVarName != "" {
					return namedVarName
				}
				return posVarName
			}
			depth--
		case cTokComma:
			if depth == 0 {
				argIndex++
				atArgStart = true
				inVarArg = false
				argIsNamed = false
			}
		default:
			if depth != 0 {
				continue
			}
			if atArgStart {
				atArgStart = false
				if tok.kind == cTokIdent && j+1 < len(nonNL) && nonNL[j+1].kind == cTokColon {
					argIsNamed = true
					if tok.text == "varName" {
						inVarArg = true
					}
					j++
					continue
				}
			}
			if inVarArg && namedVarName == "" {
				if tok.kind == cTokStr {
					namedVarName = unquoteCanonString(tok.text)
				} else if tok.kind == cTokIdent || tok.kind == cTokType {
					namedVarName = tok.text
				}
			} else if !argIsNamed && argIndex == 1 && posVarName == "" {
				if tok.kind == cTokStr {
					posVarName = unquoteCanonString(tok.text)
				} else if tok.kind == cTokIdent || tok.kind == cTokType {
					posVarName = tok.text
				}
			}
		}
	}
	if namedVarName != "" {
		return namedVarName
	}
	return posVarName
}

func findBareStateTypoOffsets(stmtTokens []canonicalToken, target string, params []string) []canonicalToken {
	if slices.Contains(params, target) {
		return nil
	}
	var hits []canonicalToken
	var stack []loopScopeFrame

	isShadowed := func(name string) bool {
		for _, f := range stack {
			if f.shadowsLoopVar(name) {
				return true
			}
		}
		return false
	}

	nonNL := make([]canonicalToken, 0, len(stmtTokens))
	for _, tok := range stmtTokens {
		if tok.kind != cTokNewline && tok.kind != cTokEOF {
			nonNL = append(nonNL, tok)
		}
	}

	for i := 0; i < len(nonNL); i++ {
		tok := nonNL[i]
		var prev, next canonicalToken
		if i > 0 {
			prev = nonNL[i-1]
		}
		if i+1 < len(nonNL) {
			next = nonNL[i+1]
		}

		switch tok.kind {
		case cTokLParen:
			if len(stack) > 0 {
				stack[len(stack)-1].atArgStart = false
			}
			isLoop := prev.kind == cTokBuiltinCall && (prev.text == "Each" || prev.text == "Where")
			varName := ""
			if isLoop {
				varName = extractLoopCallVarName(nonNL, i)
			}
			stack = append(stack, loopScopeFrame{opener: '(', isLoopCall: isLoop, atArgStart: true, varName: varName})
		case cTokLBrack:
			if len(stack) > 0 {
				stack[len(stack)-1].atArgStart = false
			}
			stack = append(stack, loopScopeFrame{opener: '['})
		case cTokLBrace:
			if len(stack) > 0 {
				stack[len(stack)-1].atArgStart = false
			}
			stack = append(stack, loopScopeFrame{opener: '{'})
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
				if top.isLoopCall && top.atArgStart {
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
			if (tok.kind == cTokIdent || tok.kind == cTokType) && tok.text == target {
				if isShadowed(target) {
					continue
				}
				if prev.kind == cTokDot {
					continue
				}
				if next.kind == cTokLParen {
					continue
				}
				if next.kind == cTokColon && (prev.kind == cTokLBrace || prev.kind == cTokLParen || prev.kind == cTokComma) {
					continue
				}
				hits = append(hits, tok)
			}
		}
	}
	return hits
}

func proposeDeclaredStateDollarTypos(src string, score canonicalScore, ctx canonicalContext) []canonicalCandidate {
	if len(score.wiring.UnresolvedRefs) == 0 || len(score.wiring.DeclaredState) == 0 {
		return nil
	}
	declared := make(map[string]bool, len(score.wiring.DeclaredState))
	for _, name := range score.wiring.DeclaredState {
		declared[name] = true
	}
	definedStmts := make(map[string]bool, len(ctx.baseDefined)+8)
	for name := range ctx.baseDefined {
		definedStmts[name] = true
	}
	for _, name := range openuilang.Names(src) {
		definedStmts[name] = true
	}
	reserved := canonicalReservedNames()
	spans := isolateCanonicalStatements(src)
	spanByID := make(map[string]canonicalStmtSpan, len(spans))
	for _, sp := range spans {
		spanByID[sp.id] = sp
	}
	allTokens := lexCanonical(src)

	var out []canonicalCandidate
	seenRef := map[openuilang.UnresolvedRef]bool{}
	for _, ref := range score.wiring.UnresolvedRefs {
		if seenRef[ref] {
			continue
		}
		seenRef[ref] = true
		name := ref.Name
		if name == "" || strings.HasPrefix(name, "$") {
			continue
		}
		if !declared["$"+name] || definedStmts[name] || reserved[name] {
			continue
		}
		sp, ok := spanByID[ref.StatementID]
		if !ok || sp.isState || sp.inStr {
			continue
		}
		var stmtTokens []canonicalToken
		for _, tok := range allTokens {
			if tok.kind == cTokEOF {
				break
			}
			if tok.start >= sp.exprStart && tok.end <= sp.exprEnd {
				stmtTokens = append(stmtTokens, tok)
			}
		}
		hits := findBareStateTypoOffsets(stmtTokens, name, sp.params)
		if len(hits) == 0 {
			continue
		}
		nextText := src
		for k := len(hits) - 1; k >= 0; k-- {
			off := hits[k].start
			if off >= sp.exprStart && off <= len(nextText) {
				nextText = nextText[:off] + "$" + nextText[off:]
			}
		}
		out = append(out, canonicalCandidate{
			text: nextText,
			change: CanonicalChange{
				Kind:        "declared-state-dollar-typo",
				StatementID: sp.id,
				Line:        hits[0].line,
				Description: fmt.Sprintf("Replaced bare identifier %q with declared state %q in statement %q.", name, "$"+name, sp.id),
			},
		})
	}
	return out
}

func isDisallowedFoldBuiltin(name string) bool {
	switch name {
	case "Random", "Pick", "Shuffle", "Now", "Today", "Set", "Reset", "OpenUrl", "ToAssistant", "Run", "Submit":
		return true
	}
	return false
}

func isPureConstantFoldTokens(tokens []canonicalToken) bool {
	hasCode := false
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if tok.kind == cTokNewline || tok.kind == cTokEOF {
			continue
		}
		hasCode = true
		if tok.kind == cTokStr && tok.unterminated {
			return false
		}
		if tok.kind == cTokStateVar {
			return false
		}
		if tok.kind == cTokBuiltinCall && isDisallowedFoldBuiltin(tok.text) {
			return false
		}
		if tok.kind == cTokType && (tok.text == "Query" || tok.text == "Mutation" || tok.text == "Action") {
			for j := i + 1; j < len(tokens); j++ {
				if tokens[j].kind == cTokNewline {
					continue
				}
				if tokens[j].kind == cTokLParen {
					return false
				}
				break
			}
		}
	}
	return hasCode
}

func isSafeCanonicalObjectKey(k string) bool {
	if k == "" || k == "true" || k == "false" || k == "null" {
		return false
	}
	if !isCanonAlpha(k[0]) {
		return false
	}
	for i := 1; i < len(k); i++ {
		if !isCanonWord(k[i]) {
			return false
		}
	}
	return true
}

func encodeCanonicalString(s string) (string, bool) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return "", false
	}
	return strings.TrimSuffix(buf.String(), "\n"), true
}

func serializeCanonicalLiteral(val any, maxBytes int) (string, bool) {
	var b strings.Builder
	activeObj := map[*openuilang.Object]bool{}
	activeSlice := map[submitSliceKey]bool{}
	write := func(s string) bool {
		if b.Len()+len(s) > maxBytes {
			return false
		}
		b.WriteString(s)
		return true
	}
	var walk func(any, int) bool
	walk = func(v any, depth int) bool {
		if depth > maxConstantFoldDepth {
			return false
		}
		switch x := v.(type) {
		case nil:
			return write("null")
		case bool:
			if x {
				return write("true")
			}
			return write("false")
		case float64:
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return false
			}
			if x == 0 {
				x = 0
			}
			enc, err := json.Marshal(x)
			if err != nil {
				return false
			}
			return write(string(enc))
		case string:
			enc, ok := encodeCanonicalString(x)
			if !ok {
				return false
			}
			return write(enc)
		case []any:
			if len(x) == 0 {
				return write("[]")
			}
			key, hasKey := submitContainerKey(x)
			var sk submitSliceKey
			if hasKey {
				sk = key.(submitSliceKey)
				if activeSlice[sk] {
					return false
				}
				activeSlice[sk] = true
				defer delete(activeSlice, sk)
			}
			if !write("[") {
				return false
			}
			for i, item := range x {
				if i > 0 && !write(", ") {
					return false
				}
				if !walk(item, depth+1) {
					return false
				}
			}
			return write("]")
		case *openuilang.Object:
			if x == nil {
				return write("null")
			}
			if activeObj[x] {
				return false
			}
			activeObj[x] = true
			defer delete(activeObj, x)
			if !write("{") {
				return false
			}
			for i, k := range x.Keys {
				if i > 0 && !write(", ") {
					return false
				}
				if isSafeCanonicalObjectKey(k) {
					if !write(k) {
						return false
					}
				} else {
					encKey, ok := encodeCanonicalString(k)
					if !ok || !write(encKey) {
						return false
					}
				}
				if !write(": ") {
					return false
				}
				if !walk(x.Values[k], depth+1) {
					return false
				}
			}
			return write("}")
		default:
			return false
		}
	}
	if !walk(val, 0) {
		return "", false
	}
	return b.String(), true
}

func collectPureHelperStatements(src string, ctx canonicalContext) []string {
	type rawHelper struct {
		sp      canonicalStmtSpan
		exprRaw string
		stmtRaw string
	}
	var all []rawHelper
	templateIDs := map[string]bool{}
	gather := func(text string) {
		if strings.TrimSpace(text) == "" {
			return
		}
		for _, sp := range isolateCanonicalStatements(text) {
			if sp.isState || sp.id == "" || sp.id == "root" || sp.inStr || sp.hadMismatch || len(sp.unclosed) > 0 {
				continue
			}
			if sp.exprStart < 0 || sp.lastCodeAt <= sp.exprStart || sp.lastCodeAt > len(text) {
				continue
			}
			exprRaw := strings.TrimSpace(text[sp.exprStart:sp.lastCodeAt])
			if exprRaw == "" {
				continue
			}
			head := sp.headRaw
			if head == "" {
				head = sp.id
			}
			stmtRaw := head + " = " + exprRaw
			if sp.isTemplate {
				templateIDs[sp.id] = true
			} else {
				delete(templateIDs, sp.id)
			}
			all = append(all, rawHelper{sp: sp, exprRaw: exprRaw, stmtRaw: stmtRaw})
		}
	}
	gather(ctx.baseText)
	gather(src)

	hasDisallowedSyntaxIssue := func(stmtRaw string) bool {
		for _, iss := range openuilang.CheckSyntax(stmtRaw) {
			if iss.Kind == openuilang.SyntaxLowercaseCall && templateIDs[iss.Token] {
				continue
			}
			return true
		}
		return false
	}

	order := []string{}
	byID := map[string]string{}
	for _, h := range all {
		if !isPureConstantFoldTokens(lexCanonical(h.exprRaw)) {
			delete(byID, h.sp.id)
			continue
		}
		if hasDisallowedSyntaxIssue(h.stmtRaw) {
			delete(byID, h.sp.id)
			continue
		}
		if _, exists := byID[h.sp.id]; !exists {
			order = append(order, h.sp.id)
		}
		byID[h.sp.id] = h.stmtRaw
	}
	out := make([]string, 0, len(order))
	seen := map[string]bool{}
	for _, id := range order {
		if seen[id] {
			continue
		}
		if raw, ok := byID[id]; ok {
			seen[id] = true
			out = append(out, raw)
		}
	}
	return out
}

func pickFreshCanonicalID(src, baseText string) string {
	for i := 0; ; i++ {
		name := "__mgg_fold_val"
		if i > 0 {
			name = fmt.Sprintf("__mgg_fold_val_%d", i)
		}
		if !strings.Contains(src, name) && !strings.Contains(baseText, name) {
			return name
		}
	}
}

func proposeConstantStateFolds(src string, score canonicalScore, lib *openuilang.Library, ctx canonicalContext) []canonicalCandidate {
	issues := openuilang.LintStateDeclarations([]string{src})
	if len(issues) == 0 {
		return nil
	}
	spans := isolateCanonicalStatements(src)
	lastStateSpan := map[string]canonicalStmtSpan{}
	for _, sp := range spans {
		if sp.isState {
			lastStateSpan[sp.id] = sp
		}
	}
	helpers := collectPureHelperStatements(src, ctx)
	helperBlock := strings.Join(helpers, "\n")
	foldID := pickFreshCanonicalID(src, ctx.baseText)

	var out []canonicalCandidate
	seenVar := map[string]bool{}
	for _, iss := range issues {
		if seenVar[iss.StatementID] {
			continue
		}
		seenVar[iss.StatementID] = true
		sp, ok := lastStateSpan[iss.StatementID]
		if !ok || sp.inStr || sp.hadMismatch || len(sp.unclosed) > 0 {
			continue
		}
		if sp.exprStart < 0 || sp.lastCodeAt <= sp.exprStart || sp.lastCodeAt > len(src) {
			continue
		}
		exprRaw := strings.TrimSpace(src[sp.exprStart:sp.lastCodeAt])
		if exprRaw == "" {
			continue
		}
		if !isPureConstantFoldTokens(lexCanonical(exprRaw)) {
			continue
		}
		targetStmt := foldID + " = " + exprRaw
		if len(openuilang.Names(targetStmt)) != 1 {
			continue
		}
		var evalParts []string
		if helperBlock != "" {
			evalParts = append(evalParts, helperBlock)
		}
		evalParts = append(evalParts, targetStmt, "root = Box(width: "+foldID+")")
		evalSrc := strings.Join(evalParts, "\n")
		if len(evalSrc) > maxCanonicalBytes {
			continue
		}
		if len(openuilang.CheckSyntax(evalSrc)) > 0 {
			continue
		}
		evalProg := lib.Parse(evalSrc)
		if evalProg == nil || evalProg.Incomplete || len(evalProg.Unresolved) > 0 || len(evalProg.Errors) > 0 {
			continue
		}
		sess := openuilang.NewSession()
		sess.Load(evalProg)
		evalRoot, problems, callFailures := sess.RenderWithDiagnostics()
		if evalRoot == nil || len(problems) > 0 || len(callFailures) > 0 {
			continue
		}
		val, present := evalRoot.Props.Get("width")
		if !present {
			continue
		}
		literal, ok := serializeCanonicalLiteral(val, maxConstantFoldBytes)
		if !ok {
			continue
		}
		if len(openuilang.LintStateDeclarations([]string{sp.id + " = " + literal})) > 0 {
			continue
		}
		nextText := src[:sp.exprStart] + " " + literal + src[sp.lastCodeAt:]
		if len(nextText) > maxCanonicalBytes || nextText == src {
			continue
		}
		out = append(out, canonicalCandidate{
			text: nextText,
			change: CanonicalChange{
				Kind:        "constant-state-fold",
				StatementID: sp.id,
				Line:        sp.startLine,
				Description: fmt.Sprintf("Folded pure constant default for %s into a literal.", sp.id),
			},
		})
	}
	return out
}
