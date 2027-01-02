package genui

import (
	"fmt"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"strings"
)

func proposeEOLCloseDelimiters(src string, score canonicalScore) []canonicalCandidate {
	unclosedStmt := map[string]bool{}
	unclosedStrStmt := map[string]bool{}
	mismatchedStmt := map[string]bool{}
	for _, iss := range score.syntaxIssues {
		switch iss.Kind {
		case openuilang.SyntaxUnclosedDelimiter:
			unclosedStmt[iss.StatementID] = true
		case openuilang.SyntaxUnclosedString:
			unclosedStrStmt[iss.StatementID] = true
		case openuilang.SyntaxMismatchedDelimiter:
			mismatchedStmt[iss.StatementID] = true
		}
	}
	if len(unclosedStmt) == 0 && !score.incomplete {
		return nil
	}
	spans := isolateCanonicalStatements(src)
	var out []canonicalCandidate
	for _, sp := range spans {
		if sp.inStr || sp.hadMismatch || unclosedStrStmt[sp.id] || mismatchedStmt[sp.id] {
			continue
		}
		if len(sp.unclosed) < 1 || len(sp.unclosed) > maxCanonicalEOLDepth {
			continue
		}
		if len(unclosedStmt) > 0 && !unclosedStmt[sp.id] {
			continue
		}
		if sp.lastCodeAt <= sp.exprStart || sp.lastCodeAt > len(src) {
			continue
		}
		var closers strings.Builder
		for k := len(sp.unclosed) - 1; k >= 0; k-- {
			if cl := matchingCloser(sp.unclosed[k]); cl != 0 {
				closers.WriteByte(cl)
			}
		}
		if closers.Len() == 0 {
			continue
		}
		closeStr := closers.String()
		nextText := src[:sp.lastCodeAt] + closeStr + src[sp.lastCodeAt:]
		out = append(out, canonicalCandidate{
			text: nextText,
			change: CanonicalChange{
				Kind:        "eol-close-delimiter",
				StatementID: sp.id,
				Line:        sp.lastCodeLn,
				Description: fmt.Sprintf("Appended missing closing %q at end of statement %q.", closeStr, sp.id),
			},
		})
	}
	return out
}

type arityFrameKind uint8

const (
	aFrameOther arityFrameKind = iota
	aFrameComponentCall
	aFrameActionCall
	aFrameActionList
	aFrameSetCall
	aFrameSubmitCall
)

type arityFrame struct {
	opener       byte
	kind         arityFrameKind
	argCount     int
	hasExprInArg bool
	firstArgOk   bool
	ternaryDepth int
	callLine     int
}

func isDanglingExprEnd(k canonicalTokKind) bool {
	switch k {
	case cTokOp, cTokMinus, cTokBang, cTokQuestion, cTokColon, cTokDot, cTokComma, cTokEquals, cTokLParen, cTokLBrack, cTokLBrace:
		return true
	}
	return false
}

func isArityEligibleIssue(k openuilang.SyntaxIssueKind) bool {
	return k == openuilang.SyntaxUnclosedDelimiter ||
		k == openuilang.SyntaxMismatchedDelimiter ||
		k == openuilang.SyntaxUnexpectedToken
}

type exactAritySite struct {
	offset int
	line   int
	fnName string
}

func findExactArityInsertions(stmtTokens []canonicalToken) []exactAritySite {
	var sites []exactAritySite
	var stack []arityFrame
	prevKind := cTokEOF
	prevEnd := -1

	push := func(f arityFrame) {
		stack = append(stack, f)
	}
	top := func() *arityFrame {
		if len(stack) == 0 {
			return nil
		}
		return &stack[len(stack)-1]
	}
	parentOfTop := func() *arityFrame {
		if len(stack) < 2 {
			return nil
		}
		return &stack[len(stack)-2]
	}
	popToOpener := func(want byte) {
		for k := len(stack) - 1; k >= 0; k-- {
			if stack[k].opener == want {
				stack = stack[:k]
				return
			}
		}
	}

	markArgToken := func(f *arityFrame, tok canonicalToken) {
		if f == nil {
			return
		}
		if f.kind == aFrameSetCall && f.argCount == 0 {
			if !f.hasExprInArg && tok.kind == cTokStateVar {
				f.firstArgOk = true
			} else if tok.kind != cTokStateVar {
				f.firstArgOk = false
			}
		}
		f.hasExprInArg = true
	}

	for i := 0; i < len(stmtTokens); i++ {
		tok := stmtTokens[i]
		if tok.kind == cTokNewline || tok.kind == cTokEOF {
			continue
		}
		if tok.kind == cTokStr && tok.unterminated {
			return sites
		}

		nextKind := cTokEOF
		for j := i + 1; j < len(stmtTokens); j++ {
			if stmtTokens[j].kind != cTokNewline {
				nextKind = stmtTokens[j].kind
				break
			}
		}

		switch tok.kind {
		case cTokBuiltinCall:
			markArgToken(top(), tok)
			if nextKind == cTokLParen {
				prevKind = tok.kind
				prevEnd = tok.end
				continue
			}
		case cTokType:
			markArgToken(top(), tok)
			if nextKind == cTokLParen {
				prevKind = tok.kind
				prevEnd = tok.end
				continue
			}
		case cTokLParen:
			frameKind := aFrameOther
			if prevKind == cTokBuiltinCall {
				prevIdx := i - 1
				for prevIdx >= 0 && stmtTokens[prevIdx].kind == cTokNewline {
					prevIdx--
				}
				if prevIdx >= 0 {
					switch stmtTokens[prevIdx].text {
					case "Set":
						frameKind = aFrameSetCall
					case "Submit":
						frameKind = aFrameSubmitCall
					}
				}
			} else if prevKind == cTokType {
				prevIdx := i - 1
				for prevIdx >= 0 && stmtTokens[prevIdx].kind == cTokNewline {
					prevIdx--
				}
				if prevIdx >= 0 && stmtTokens[prevIdx].text == "Action" {
					frameKind = aFrameActionCall
				} else {
					frameKind = aFrameComponentCall
				}
			}
			markArgToken(top(), tok)
			push(arityFrame{opener: '(', kind: frameKind, callLine: tok.line})
		case cTokLBrack:
			frameKind := aFrameOther
			if t := top(); t != nil && t.kind == aFrameActionCall && t.argCount == 0 && !t.hasExprInArg {
				frameKind = aFrameActionList
			}
			markArgToken(top(), tok)
			push(arityFrame{opener: '[', kind: frameKind, callLine: tok.line})
		case cTokLBrace:
			markArgToken(top(), tok)
			push(arityFrame{opener: '{', kind: aFrameOther, callLine: tok.line})
		case cTokComma:
			t := top()
			if t != nil && t.ternaryDepth == 0 && t.hasExprInArg && !isDanglingExprEnd(prevKind) && prevEnd >= 0 {
				parent := parentOfTop()
				inAllowedParent := parent != nil && (parent.kind == aFrameActionList || parent.kind == aFrameComponentCall)
				if inAllowedParent && t.kind == aFrameSetCall && t.argCount == 1 && t.firstArgOk {
					sites = append(sites, exactAritySite{offset: prevEnd, line: tok.line, fnName: "@Set"})
					stack = stack[:len(stack)-1]
					if p := top(); p != nil {
						p.argCount++
						p.hasExprInArg = false
					}
					prevKind = tok.kind
					prevEnd = tok.end
					continue
				}
				if inAllowedParent && t.kind == aFrameSubmitCall && t.argCount == 0 {
					sites = append(sites, exactAritySite{offset: prevEnd, line: tok.line, fnName: "@Submit"})
					stack = stack[:len(stack)-1]
					if p := top(); p != nil {
						p.argCount++
						p.hasExprInArg = false
					}
					prevKind = tok.kind
					prevEnd = tok.end
					continue
				}
			}
			if t != nil {
				t.argCount++
				t.hasExprInArg = false
			}
		case cTokRBrack:
			t := top()
			if t != nil && t.ternaryDepth == 0 && t.hasExprInArg && !isDanglingExprEnd(prevKind) && prevEnd >= 0 {
				parent := parentOfTop()
				if parent != nil && parent.kind == aFrameActionList {
					if t.kind == aFrameSetCall && t.argCount == 1 && t.firstArgOk {
						sites = append(sites, exactAritySite{offset: prevEnd, line: tok.line, fnName: "@Set"})
						stack = stack[:len(stack)-1]
					} else if t.kind == aFrameSubmitCall && t.argCount == 0 {
						sites = append(sites, exactAritySite{offset: prevEnd, line: tok.line, fnName: "@Submit"})
						stack = stack[:len(stack)-1]
					}
				}
			}
			popToOpener('[')
		case cTokRParen:
			popToOpener('(')
		case cTokRBrace:
			popToOpener('{')
		case cTokQuestion:
			if t := top(); t != nil {
				t.ternaryDepth++
				t.hasExprInArg = true
			}
		case cTokColon:
			if t := top(); t != nil && t.ternaryDepth > 0 {
				t.ternaryDepth--
			}
		default:
			markArgToken(top(), tok)
		}
		prevKind = tok.kind
		prevEnd = tok.end
	}
	return sites
}

func proposeExactArityCallCloses(src string, score canonicalScore) []canonicalCandidate {
	eligibleStmts := map[string]bool{}
	eligibleLines := map[int]bool{}
	for _, iss := range score.syntaxIssues {
		if isArityEligibleIssue(iss.Kind) {
			if iss.StatementID != "" {
				eligibleStmts[iss.StatementID] = true
			}
			if iss.Line > 0 {
				eligibleLines[iss.Line] = true
			}
		}
	}
	if len(eligibleStmts) == 0 && len(eligibleLines) == 0 {
		return nil
	}
	spans := isolateCanonicalStatements(src)
	allTokens := lexCanonical(src)

	var out []canonicalCandidate
	for _, sp := range spans {
		if sp.inStr {
			continue
		}
		matched := eligibleStmts[sp.id]
		if !matched {
			for ln := sp.startLine; ln <= sp.endLine; ln++ {
				if eligibleLines[ln] {
					matched = true
					break
				}
			}
		}
		if !matched {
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
		sites := findExactArityInsertions(stmtTokens)
		if len(sites) == 0 {
			continue
		}
		for _, site := range sites {
			if site.offset < sp.exprStart || site.offset > len(src) {
				continue
			}
			nextText := src[:site.offset] + ")" + src[site.offset:]
			out = append(out, canonicalCandidate{
				text: nextText,
				change: CanonicalChange{
					Kind:        "exact-arity-call-close",
					StatementID: sp.id,
					Line:        site.line,
					Description: fmt.Sprintf("Inserted missing ')' for %s in statement %q.", site.fnName, sp.id),
				},
			})
		}
		if len(sites) > 1 {
			nextText := src
			for k := len(sites) - 1; k >= 0; k-- {
				off := sites[k].offset
				if off >= sp.exprStart && off <= len(nextText) {
					nextText = nextText[:off] + ")" + nextText[off:]
				}
			}
			out = append(out, canonicalCandidate{
				text: nextText,
				change: CanonicalChange{
					Kind:        "exact-arity-call-close",
					StatementID: sp.id,
					Line:        sites[0].line,
					Description: fmt.Sprintf("Inserted %d missing ')' for exact-arity calls in statement %q.", len(sites), sp.id),
				},
			})
		}
	}
	return out
}

func isCanonCloserKind(k canonicalTokKind) bool {
	return k == cTokRParen || k == cTokRBrack || k == cTokRBrace
}

func isCanonCloserTokenText(s string) bool {
	return s == ")" || s == "]" || s == "}"
}

func onlyHorizontalSpaces(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' {
			return false
		}
	}
	return true
}

func findCanonicalTokenAtIssue(src string, lines []canonicalLine, nonNL []canonicalToken, iss openuilang.SyntaxIssue) (int, bool) {
	if strings.Contains(src, "```") {
		return -1, false
	}
	if iss.Line < 1 || iss.Line > len(lines) || iss.Column < 1 {
		return -1, false
	}
	targetOff := lines[iss.Line-1].start + (iss.Column - 1)
	if targetOff < 0 || targetOff >= len(src) {
		return -1, false
	}
	lo, hi := 0, len(nonNL)
	for lo < hi {
		mid := (lo + hi) / 2
		if nonNL[mid].start < targetOff {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(nonNL) && nonNL[lo].start == targetOff && nonNL[lo].text == iss.Token {
		return lo, true
	}
	return -1, false
}

func proposeMismatchedDelimFixes(src string, score canonicalScore) []canonicalCandidate {
	var matching []openuilang.SyntaxIssue
	for _, iss := range score.syntaxIssues {
		if iss.Kind == openuilang.SyntaxMismatchedDelimiter && iss.Opener != "" && isCanonCloserTokenText(iss.Token) {
			matching = append(matching, iss)
		}
	}
	if len(matching) == 0 {
		return nil
	}
	lines := splitCanonicalLines(src)
	nonNL := nonNewlineCanonicalTokens(src)
	seen := map[string]bool{}
	var out []canonicalCandidate
	add := func(nextText string, ch CanonicalChange) {
		if nextText == src || seen[nextText] {
			return
		}
		seen[nextText] = true
		out = append(out, canonicalCandidate{text: nextText, change: ch})
	}
	for _, iss := range matching {
		idx, ok := findCanonicalTokenAtIssue(src, lines, nonNL, iss)
		if !ok {
			continue
		}
		tok := nonNL[idx]
		if idx+1 < len(nonNL) && isCanonCloserKind(nonNL[idx+1].kind) && nonNL[idx+1].text != tok.text {
			other := nonNL[idx+1]
			nextText := src[:tok.start] + other.text + src[tok.end:other.start] + tok.text + src[other.end:]
			add(nextText, CanonicalChange{
				Kind:        "mismatched-delim-fix",
				StatementID: iss.StatementID,
				Line:        iss.Line,
				Description: fmt.Sprintf("Transposed mismatched closing delimiters %q to %q.", tok.text+other.text, other.text+tok.text),
			})
		}
		if idx-1 >= 0 && isCanonCloserKind(nonNL[idx-1].kind) && nonNL[idx-1].text != tok.text {
			other := nonNL[idx-1]
			nextText := src[:other.start] + tok.text + src[other.end:tok.start] + other.text + src[tok.end:]
			add(nextText, CanonicalChange{
				Kind:        "mismatched-delim-fix",
				StatementID: iss.StatementID,
				Line:        iss.Line,
				Description: fmt.Sprintf("Transposed mismatched closing delimiters %q to %q.", other.text+tok.text, tok.text+other.text),
			})
		}
		if want := matchingCloser(iss.Opener[0]); want != 0 && string(want) != tok.text {
			nextText := src[:tok.start] + string(want) + src[tok.end:]
			add(nextText, CanonicalChange{
				Kind:        "mismatched-delim-fix",
				StatementID: iss.StatementID,
				Line:        iss.Line,
				Description: fmt.Sprintf("Replaced mismatched %q with %q matching %q.", tok.text, string(want), iss.Opener),
			})
		}
	}
	return out
}

func proposeExcessClosingDelims(src string, score canonicalScore) []canonicalCandidate {
	var matching []openuilang.SyntaxIssue
	for _, iss := range score.syntaxIssues {
		if iss.Kind == openuilang.SyntaxMismatchedDelimiter && iss.Opener == "" && isCanonCloserTokenText(iss.Token) {
			matching = append(matching, iss)
		}
	}
	if len(matching) == 0 {
		return nil
	}
	lines := splitCanonicalLines(src)
	nonNL := nonNewlineCanonicalTokens(src)
	seen := map[string]bool{}
	var out []canonicalCandidate
	for _, iss := range matching {
		idx, ok := findCanonicalTokenAtIssue(src, lines, nonNL, iss)
		if !ok {
			continue
		}
		tok := nonNL[idx]
		nextText := src[:tok.start] + src[tok.end:]
		if nextText == src || seen[nextText] {
			continue
		}
		seen[nextText] = true
		out = append(out, canonicalCandidate{
			text: nextText,
			change: CanonicalChange{
				Kind:        "excess-closing-delim",
				StatementID: iss.StatementID,
				Line:        iss.Line,
				Description: fmt.Sprintf("Removed unexpected closing %q.", tok.text),
			},
		})
	}
	return out
}

type commaEnclosingInfo struct {
	opener      byte
	isCall      bool
	sawNamedArg bool
}

func enclosingDelimiterAtToken(nonNL []canonicalToken, targetIdx int) commaEnclosingInfo {
	type frame struct {
		opener      byte
		isCall      bool
		sawNamedArg bool
		atArgStart  bool
	}
	var stack []frame
	for i := 0; i < targetIdx; i++ {
		tok := nonNL[i]
		switch tok.kind {
		case cTokLParen:
			if len(stack) > 0 {
				stack[len(stack)-1].atArgStart = false
			}
			isCall := i > 0 && (nonNL[i-1].kind == cTokType || nonNL[i-1].kind == cTokBuiltinCall || nonNL[i-1].kind == cTokIdent)
			stack = append(stack, frame{opener: '(', isCall: isCall, atArgStart: true})
		case cTokLBrack:
			if len(stack) > 0 {
				stack[len(stack)-1].atArgStart = false
			}
			stack = append(stack, frame{opener: '[', atArgStart: true})
		case cTokLBrace:
			if len(stack) > 0 {
				stack[len(stack)-1].atArgStart = false
			}
			stack = append(stack, frame{opener: '{', atArgStart: true})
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
				stack[len(stack)-1].atArgStart = true
			}
		default:
			if len(stack) > 0 && stack[len(stack)-1].atArgStart {
				top := &stack[len(stack)-1]
				top.atArgStart = false
				if top.isCall && tok.kind == cTokIdent && i+1 < targetIdx && nonNL[i+1].kind == cTokColon {
					top.sawNamedArg = true
				}
			}
		}
	}
	if len(stack) == 0 {
		return commaEnclosingInfo{}
	}
	top := stack[len(stack)-1]
	return commaEnclosingInfo{
		opener:      top.opener,
		isCall:      top.isCall,
		sawNamedArg: top.sawNamedArg,
	}
}

func proposeEmptyArgCommas(src string, score canonicalScore) [][]canonicalCandidate {
	var matching []openuilang.SyntaxIssue
	for _, iss := range score.syntaxIssues {
		if iss.Kind == openuilang.SyntaxUnexpectedToken && iss.Token == "," {
			matching = append(matching, iss)
		}
	}
	if len(matching) == 0 {
		return nil
	}
	lines := splitCanonicalLines(src)
	nonNL := nonNewlineCanonicalTokens(src)
	seen := map[string]bool{}
	var groups [][]canonicalCandidate
	for _, iss := range matching {
		idx, ok := findCanonicalTokenAtIssue(src, lines, nonNL, iss)
		if !ok {
			continue
		}
		tok := nonNL[idx]
		enc := enclosingDelimiterAtToken(nonNL, idx)
		var group []canonicalCandidate

		delStart, delEnd := tok.start, tok.end
		if idx > 0 && nonNL[idx-1].kind == cTokComma && nonNL[idx-1].line == tok.line && onlyHorizontalSpaces(src[nonNL[idx-1].end:tok.start]) {
			delStart = nonNL[idx-1].end
		} else if idx > 0 && (nonNL[idx-1].kind == cTokLParen || nonNL[idx-1].kind == cTokLBrack || nonNL[idx-1].kind == cTokLBrace) &&
			idx+1 < len(nonNL) && nonNL[idx+1].line == tok.line && onlyHorizontalSpaces(src[tok.end:nonNL[idx+1].start]) {
			delEnd = nonNL[idx+1].start
		}
		delText := src[:delStart] + src[delEnd:]
		if delText != src && !seen[delText] {
			seen[delText] = true
			group = append(group, canonicalCandidate{
				text: delText,
				change: CanonicalChange{
					Kind:        "empty-arg-comma",
					StatementID: iss.StatementID,
					Line:        iss.Line,
					Description: "Removed redundant comma.",
				},
			})
		}

		nextIsNamed := idx+2 < len(nonNL) && nonNL[idx+1].kind == cTokIdent && nonNL[idx+2].kind == cTokColon
		if enc.isCall && !enc.sawNamedArg &&
			idx > 0 && nonNL[idx-1].kind == cTokComma &&
			idx+1 < len(nonNL) && !isCanonCloserKind(nonNL[idx+1].kind) && !nextIsNamed {
			ins := "null"
			if nonNL[idx-1].end == tok.start {
				ins = " null"
			}
			nullText := src[:tok.start] + ins + src[tok.start:]
			if nullText != src && !seen[nullText] {
				seen[nullText] = true
				group = append(group, canonicalCandidate{
					text: nullText,
					change: CanonicalChange{
						Kind:        "empty-arg-comma",
						StatementID: iss.StatementID,
						Line:        iss.Line,
						Description: "Inserted null for empty positional argument.",
					},
				})
			}
		}

		if len(group) > 0 {
			groups = append(groups, group)
		}
	}
	return groups
}
