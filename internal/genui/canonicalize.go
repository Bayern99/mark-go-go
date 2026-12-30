package genui

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

const (
	maxCanonicalPasses            = 8
	maxCanonicalEOLDepth          = 4
	maxCanonicalCandidatesPerPass = 24
	maxCanonicalBytes             = MaxViewBytes
)

type CanonicalChange struct {
	Kind        string `json:"kind"`
	StatementID string `json:"statementId,omitempty"`
	Line        int    `json:"line,omitempty"`
	Description string `json:"description"`
}

type canonicalTokKind uint8

const (
	cTokEOF canonicalTokKind = iota
	cTokNewline
	cTokLParen
	cTokRParen
	cTokLBrack
	cTokRBrack
	cTokLBrace
	cTokRBrace
	cTokComma
	cTokColon
	cTokDot
	cTokQuestion
	cTokEquals
	cTokOp
	cTokMinus
	cTokBang
	cTokStr
	cTokNum
	cTokKeyword
	cTokIdent
	cTokType
	cTokStateVar
	cTokBuiltinCall
	cTokOther
)

type canonicalToken struct {
	kind         canonicalTokKind
	text         string
	start        int
	end          int
	line         int
	unterminated bool
}

func isCanonDigit(c byte) bool { return c >= '0' && c <= '9' }
func isCanonAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' }
func isCanonWord(c byte) bool  { return isCanonAlpha(c) || isCanonDigit(c) }

func lexCanonical(src string) []canonicalToken {
	tokens := make([]canonicalToken, 0, len(src)/4+4)
	i, n, line := 0, len(src), 1
	at := func(j int) byte {
		if j < n {
			return src[j]
		}
		return 0
	}
	for i < n {
		for i < n && (src[i] == ' ' || src[i] == '\t' || src[i] == '\r') {
			i++
		}
		if i >= n {
			break
		}
		c := src[i]
		start := i
		switch c {
		case '\n':
			tokens = append(tokens, canonicalToken{kind: cTokNewline, text: "\n", start: start, end: start + 1, line: line})
			line++
			i++
			continue
		case '(':
			tokens = append(tokens, canonicalToken{kind: cTokLParen, text: "(", start: start, end: start + 1, line: line})
			i++
			continue
		case ')':
			tokens = append(tokens, canonicalToken{kind: cTokRParen, text: ")", start: start, end: start + 1, line: line})
			i++
			continue
		case '[':
			tokens = append(tokens, canonicalToken{kind: cTokLBrack, text: "[", start: start, end: start + 1, line: line})
			i++
			continue
		case ']':
			tokens = append(tokens, canonicalToken{kind: cTokRBrack, text: "]", start: start, end: start + 1, line: line})
			i++
			continue
		case '{':
			tokens = append(tokens, canonicalToken{kind: cTokLBrace, text: "{", start: start, end: start + 1, line: line})
			i++
			continue
		case '}':
			tokens = append(tokens, canonicalToken{kind: cTokRBrace, text: "}", start: start, end: start + 1, line: line})
			i++
			continue
		case ',':
			tokens = append(tokens, canonicalToken{kind: cTokComma, text: ",", start: start, end: start + 1, line: line})
			i++
			continue
		case ':':
			tokens = append(tokens, canonicalToken{kind: cTokColon, text: ":", start: start, end: start + 1, line: line})
			i++
			continue
		case '.':
			tokens = append(tokens, canonicalToken{kind: cTokDot, text: ".", start: start, end: start + 1, line: line})
			i++
			continue
		case '?':
			tokens = append(tokens, canonicalToken{kind: cTokQuestion, text: "?", start: start, end: start + 1, line: line})
			i++
			continue
		case '+', '*', '%':
			tokens = append(tokens, canonicalToken{kind: cTokOp, text: string(c), start: start, end: start + 1, line: line})
			i++
			continue
		case '-':
			tokens = append(tokens, canonicalToken{kind: cTokMinus, text: "-", start: start, end: start + 1, line: line})
			i++
			continue
		case '=':
			if at(i+1) == '=' {
				tokens = append(tokens, canonicalToken{kind: cTokOp, text: "==", start: start, end: start + 2, line: line})
				i += 2
			} else {
				tokens = append(tokens, canonicalToken{kind: cTokEquals, text: "=", start: start, end: start + 1, line: line})
				i++
			}
			continue
		case '!':
			if at(i+1) == '=' {
				tokens = append(tokens, canonicalToken{kind: cTokOp, text: "!=", start: start, end: start + 2, line: line})
				i += 2
			} else {
				tokens = append(tokens, canonicalToken{kind: cTokBang, text: "!", start: start, end: start + 1, line: line})
				i++
			}
			continue
		case '>', '<':
			if at(i+1) == '=' {
				tokens = append(tokens, canonicalToken{kind: cTokOp, text: src[start : start+2], start: start, end: start + 2, line: line})
				i += 2
			} else {
				tokens = append(tokens, canonicalToken{kind: cTokOp, text: string(c), start: start, end: start + 1, line: line})
				i++
			}
			continue
		case '&', '|':
			end := start + 1
			if at(i+1) == c {
				end = start + 2
			}
			tokens = append(tokens, canonicalToken{kind: cTokOp, text: src[start:end], start: start, end: end, line: line})
			i = end
			continue
		case '#':
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		case '/':
			if at(i+1) == '/' {
				for i < n && src[i] != '\n' {
					i++
				}
				continue
			}
			tokens = append(tokens, canonicalToken{kind: cTokOp, text: "/", start: start, end: start + 1, line: line})
			i++
			continue
		case '"', '\'':
			quote := c
			startLine := line
			i++
			closed := false
			for i < n {
				if src[i] == '\\' {
					if i+1 < n && src[i+1] == '\n' {
						line++
					}
					i += 2
					continue
				}
				if src[i] == '\n' {
					line++
				}
				if src[i] == quote {
					i++
					closed = true
					break
				}
				i++
			}
			end := min(i, n)
			i = end
			tokens = append(tokens, canonicalToken{
				kind:         cTokStr,
				text:         src[start:end],
				start:        start,
				end:          end,
				line:         startLine,
				unterminated: !closed,
			})
			continue
		}
		if isCanonDigit(c) {
			for i < n && isCanonDigit(src[i]) {
				i++
			}
			if at(i) == '.' && isCanonDigit(at(i+1)) {
				i++
				for i < n && isCanonDigit(src[i]) {
					i++
				}
			}
			if at(i) == 'e' || at(i) == 'E' {
				j := i + 1
				if at(j) == '+' || at(j) == '-' {
					j++
				}
				if isCanonDigit(at(j)) {
					i = j
					for i < n && isCanonDigit(src[i]) {
						i++
					}
				}
			}
			tokens = append(tokens, canonicalToken{kind: cTokNum, text: src[start:i], start: start, end: i, line: line})
			continue
		}
		if (c == '$' || c == '@') && isCanonAlpha(at(i+1)) {
			i++
			for i < n && isCanonWord(src[i]) {
				i++
			}
			if c == '$' {
				tokens = append(tokens, canonicalToken{kind: cTokStateVar, text: src[start:i], start: start, end: i, line: line})
			} else {
				tokens = append(tokens, canonicalToken{kind: cTokBuiltinCall, text: src[start+1 : i], start: start, end: i, line: line})
			}
			continue
		}
		if isCanonAlpha(c) {
			for i < n && isCanonWord(src[i]) {
				i++
			}
			word := src[start:i]
			kind := cTokIdent
			switch word {
			case "true", "false", "null":
				kind = cTokKeyword
			default:
				if c >= 'A' && c <= 'Z' {
					kind = cTokType
				}
			}
			tokens = append(tokens, canonicalToken{kind: kind, text: word, start: start, end: i, line: line})
			continue
		}
		tokens = append(tokens, canonicalToken{kind: cTokOther, text: src[start : start+1], start: start, end: start + 1, line: line})
		i++
	}
	tokens = append(tokens, canonicalToken{kind: cTokEOF, start: n, end: n, line: line})
	return tokens
}

type canonicalLine struct {
	num   int
	start int
	end   int
	text  string
}

func splitCanonicalLines(src string) []canonicalLine {
	var lines []canonicalLine
	lineNum := 1
	start := 0
	for i := 0; i <= len(src); i++ {
		if i == len(src) || src[i] == '\n' {
			end := i
			if end > start && src[end-1] == '\r' {
				end--
			}
			lines = append(lines, canonicalLine{
				num:   lineNum,
				start: start,
				end:   end,
				text:  src[start:end],
			})
			lineNum++
			start = i + 1
		}
	}
	return lines
}

func firstNonSpaceInLine(s string) (int, byte) {
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' && s[i] != '\r' {
			return i, s[i]
		}
	}
	return len(s), 0
}

func isCanonBlankOrComment(s string) bool {
	i, c := firstNonSpaceInLine(s)
	if i >= len(s) {
		return true
	}
	return c == '#' || (c == '/' && i+1 < len(s) && s[i+1] == '/')
}

func parseCanonAssignHead(line string) (id string, isState bool, idStart, eqIdx int, ok bool) {
	i, c := firstNonSpaceInLine(line)
	if i >= len(line) {
		return "", false, 0, 0, false
	}
	idStart = i
	if c == '$' {
		isState = true
		i++
		if i >= len(line) || !isCanonAlpha(line[i]) {
			return "", false, 0, 0, false
		}
	} else if !isCanonAlpha(c) {
		return "", false, 0, 0, false
	}
	i++
	for i < len(line) && isCanonWord(line[i]) {
		i++
	}
	id = line[idStart:i]
	if !isState && (id == "true" || id == "false" || id == "null") {
		return "", false, 0, 0, false
	}
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) || line[i] != '=' {
		return "", false, 0, 0, false
	}
	if i+1 < len(line) && line[i+1] == '=' {
		return "", false, 0, 0, false
	}
	return id, isState, idStart, i, true
}

func canonNextStartsWithQuestion(lines []canonicalLine, fromIdx int) bool {
	for j := fromIdx; j < len(lines); j++ {
		if isCanonBlankOrComment(lines[j].text) {
			continue
		}
		_, c := firstNonSpaceInLine(lines[j].text)
		return c == '?'
	}
	return false
}

type canonicalStmtSpan struct {
	id          string
	isState     bool
	startLine   int
	endLine     int
	lastCodeLn  int
	lastCodeAt  int
	exprStart   int
	exprEnd     int
	unclosed    []byte
	inStr       bool
	hadMismatch bool
}

func matchingOpener(c byte) byte {
	switch c {
	case ')':
		return '('
	case ']':
		return '['
	case '}':
		return '{'
	}
	return 0
}

func matchingCloser(c byte) byte {
	switch c {
	case '(':
		return ')'
	case '[':
		return ']'
	case '{':
		return '}'
	}
	return 0
}

func canonStateAssignClosesStack(lines []canonicalLine, fromIdx int, initStack []byte, srcLen int) bool {
	simStack := append([]byte(nil), initStack...)
	var simInStr byte
	simEsc := false
	for j := fromIdx; j < len(lines); j++ {
		ln := lines[j]
		if j > fromIdx && simInStr == 0 && len(simStack) > 0 && !isCanonBlankOrComment(ln.text) {
			if _, nextIsState, _, _, isAssign := parseCanonAssignHead(ln.text); isAssign && !nextIsState {
				return false
			}
		}
		s := ln.text
		for i := 0; i < len(s); i++ {
			c := s[i]
			if simEsc {
				simEsc = false
				continue
			}
			if simInStr != 0 {
				if c == '\\' {
					simEsc = true
				} else if c == simInStr {
					simInStr = 0
				}
				continue
			}
			if c == '#' || (c == '/' && i+1 < len(s) && s[i+1] == '/') {
				break
			}
			switch c {
			case '"', '\'':
				simInStr = c
			case '(', '[', '{':
				simStack = append(simStack, c)
			case ')', ']', '}':
				want := matchingOpener(c)
				if len(simStack) == 0 || simStack[len(simStack)-1] != want {
					return false
				}
				simStack = simStack[:len(simStack)-1]
			}
		}
		if simEsc && ln.end < srcLen {
			simEsc = false
		}
		if simInStr == 0 && len(simStack) == 0 {
			return true
		}
	}
	return false
}

func isolateCanonicalStatements(src string) []canonicalStmtSpan {
	spans, _, _, _ := isolateCanonicalStatementsWithFlags(src)
	return spans
}

func isolateCanonicalStatementsWithFlags(src string) ([]canonicalStmtSpan, bool, bool, bool) {
	lines := splitCanonicalLines(src)
	var out []canonicalStmtSpan

	var stack []byte
	var inStr byte
	esc := false
	ternary := 0
	anyUnclosed := false
	anyMismatch := false
	anyInStr := false

	inStmt := false
	var cur canonicalStmtSpan
	curLead := 0

	closeStmt := func(endByte int, endLine int, keepStack bool) {
		if !inStmt {
			return
		}
		if endByte < cur.exprStart {
			endByte = cur.exprStart
		}
		cur.exprEnd = endByte
		cur.endLine = endLine
		cur.inStr = inStr != 0
		if cur.inStr {
			anyInStr = true
		}
		if cur.hadMismatch {
			anyMismatch = true
		}
		if keepStack && len(stack) > 0 {
			cur.unclosed = append([]byte(nil), stack...)
			anyUnclosed = true
		}
		out = append(out, cur)
		inStmt = false
	}

	scanLine := func(ln canonicalLine, fromIdx int) {
		s := ln.text
		lastCode := -1
		for i := fromIdx; i < len(s); i++ {
			c := s[i]
			if esc {
				esc = false
				lastCode = i + 1
				continue
			}
			if inStr != 0 {
				lastCode = i + 1
				if c == '\\' {
					esc = true
				} else if c == inStr {
					inStr = 0
				}
				continue
			}
			if c == '#' || (c == '/' && i+1 < len(s) && s[i+1] == '/') {
				break
			}
			if c != ' ' && c != '\t' && c != '\r' {
				lastCode = i + 1
			}
			switch c {
			case '"', '\'':
				inStr = c
			case '(', '[', '{':
				stack = append(stack, c)
			case ')', ']', '}':
				want := matchingOpener(c)
				if len(stack) == 0 {
					anyMismatch = true
					cur.hadMismatch = true
					continue
				}
				if stack[len(stack)-1] == want {
					stack = stack[:len(stack)-1]
					continue
				}
				anyMismatch = true
				cur.hadMismatch = true
				matchIdx := -1
				for k := len(stack) - 2; k >= 0; k-- {
					if stack[k] == want {
						matchIdx = k
						break
					}
				}
				if matchIdx >= 0 {
					stack = stack[:matchIdx]
				}
			case '?':
				if len(stack) == 0 {
					ternary++
				}
			case ':':
				if len(stack) == 0 && ternary > 0 {
					ternary--
				}
			}
		}
		if esc && ln.end < len(src) {
			esc = false
		}
		if lastCode > fromIdx {
			cur.lastCodeLn = ln.num
			cur.lastCodeAt = ln.start + lastCode
		}
	}

	for idx, ln := range lines {
		if inStr != 0 {
			scanLine(ln, 0)
			if inStmt && inStr == 0 && len(stack) == 0 && ternary == 0 && !canonNextStartsWithQuestion(lines, idx+1) {
				closeStmt(ln.end, ln.num, false)
			}
			continue
		}
		if isCanonBlankOrComment(ln.text) {
			continue
		}
		if len(stack) > 0 {
			nextID, nextIsState, idStart, eqIdx, isAssign := parseCanonAssignHead(ln.text)
			swallowed := false
			if isAssign {
				if !nextIsState {
					swallowed = true
				} else if idStart <= curLead && !canonStateAssignClosesStack(lines, idx, stack, len(src)) {
					swallowed = true
				}
			}
			if swallowed {
				prevEnd := ln.start
				if prevEnd > 0 && src[prevEnd-1] == '\n' {
					prevEnd--
					if prevEnd > 0 && src[prevEnd-1] == '\r' {
						prevEnd--
					}
				}
				closeStmt(prevEnd, cur.lastCodeLn, true)
				stack = nil
				ternary = 0

				inStmt = true
				curLead = idStart
				cur = canonicalStmtSpan{
					id:         nextID,
					isState:    nextIsState,
					startLine:  ln.num,
					lastCodeLn: ln.num,
					lastCodeAt: ln.start + eqIdx + 1,
					exprStart:  ln.start + eqIdx + 1,
				}
				scanLine(ln, eqIdx+1)
				if inStr == 0 && len(stack) == 0 && ternary == 0 && !canonNextStartsWithQuestion(lines, idx+1) {
					closeStmt(ln.end, ln.num, false)
				}
				continue
			}
			scanLine(ln, 0)
			if inStmt && inStr == 0 && len(stack) == 0 && ternary == 0 && !canonNextStartsWithQuestion(lines, idx+1) {
				closeStmt(ln.end, ln.num, false)
			}
			continue
		}

		if inStmt {
			if ternary > 0 {
				scanLine(ln, 0)
				if inStr == 0 && len(stack) == 0 && ternary == 0 && !canonNextStartsWithQuestion(lines, idx+1) {
					closeStmt(ln.end, ln.num, false)
				}
				continue
			}
			_, first := firstNonSpaceInLine(ln.text)
			if first == '?' {
				scanLine(ln, 0)
				if inStr == 0 && len(stack) == 0 && ternary == 0 && !canonNextStartsWithQuestion(lines, idx+1) {
					closeStmt(ln.end, ln.num, false)
				}
				continue
			}
			prevEnd := ln.start
			if prevEnd > 0 && src[prevEnd-1] == '\n' {
				prevEnd--
			}
			closeStmt(prevEnd, cur.lastCodeLn, false)
		}

		id, isState, idStart, eqIdx, isAssign := parseCanonAssignHead(ln.text)
		if isAssign {
			inStmt = true
			curLead = idStart
			cur = canonicalStmtSpan{
				id:         id,
				isState:    isState,
				startLine:  ln.num,
				lastCodeLn: ln.num,
				lastCodeAt: ln.start + eqIdx + 1,
				exprStart:  ln.start + eqIdx + 1,
			}
			scanLine(ln, eqIdx+1)
			if inStr == 0 && len(stack) == 0 && ternary == 0 && !canonNextStartsWithQuestion(lines, idx+1) {
				closeStmt(ln.end, ln.num, false)
			}
			continue
		}
		scanLine(ln, 0)
	}
	if inStmt {
		endLine := cur.lastCodeLn
		if endLine == 0 && len(lines) > 0 {
			endLine = lines[len(lines)-1].num
		}
		closeStmt(len(src), endLine, true)
	}
	if len(stack) > 0 {
		anyUnclosed = true
	}
	if inStr != 0 {
		anyInStr = true
	}
	return out, anyUnclosed, anyMismatch, anyInStr
}

type canonicalContext struct {
	baseText    string
	baseDefined map[string]bool
	isUpdate    bool
}

type canonicalScore struct {
	syntaxIssues      []openuilang.SyntaxIssue
	syntaxByKind      map[openuilang.SyntaxIssueKind]int
	incomplete        bool
	hardParseErrors   int
	hardErrorsByStmt  map[string]int
	hasParseException bool
	hasNoRoot         bool
	unresolvedCount   int
	nonActionProps    int
	nonActionByStmt   map[string]int
	program           *openuilang.Program
	wiring            openuilang.WiringReport
}

func hasRealSyntaxIssues(src string, issues []openuilang.SyntaxIssue) bool {
	if len(issues) == 0 {
		return false
	}
	for _, iss := range issues {
		switch iss.Kind {
		case openuilang.SyntaxUnclosedDelimiter, openuilang.SyntaxMismatchedDelimiter:
		case openuilang.SyntaxSwallowedStatement:
			if !strings.HasPrefix(iss.Token, "$") {
				return true
			}
		default:
			return true
		}
	}
	spans, anyUnclosed, anyMismatch, anyInStr := isolateCanonicalStatementsWithFlags(src)
	if anyUnclosed || anyMismatch || anyInStr {
		return true
	}
	for _, sp := range spans {
		if len(sp.unclosed) > 0 || sp.hadMismatch || sp.inStr {
			return true
		}
	}
	return false
}

func scoreCanonical(src string, lib *openuilang.Library) canonicalScore {
	return scoreCanonicalWithContext(src, lib, canonicalContext{})
}

func scoreCanonicalWithContext(src string, lib *openuilang.Library, ctx canonicalContext) canonicalScore {
	issues := openuilang.CheckSyntax(src)
	byKind := make(map[openuilang.SyntaxIssueKind]int, len(issues))
	for _, iss := range issues {
		byKind[iss.Kind]++
	}
	parseSrc := src
	if ctx.baseText != "" {
		parseSrc = ctx.baseText + "\n" + src
	}
	prog := lib.Parse(parseSrc)
	wiring := prog.AnalyzeWiring()
	hardErrors := 0
	hardByStmt := map[string]int{}
	hasParseEx := false
	hasNoRoot := false
	for _, e := range prog.Errors {
		if e.Code == "parse-exception" {
			hasParseEx = true
		}
		if e.Code == "no-root" && e.Severity != "warning" {
			hasNoRoot = true
		}
		if !e.Degraded && e.Severity != "warning" {
			hardErrors++
			stmtID := e.StatementID
			if stmtID == "" {
				stmtID = "root"
			}
			hardByStmt[stmtID]++
		}
	}
	nonActByStmt := map[string]int{}
	for _, p := range wiring.NonActionProps {
		stmtID := p.StatementID
		if stmtID == "" {
			stmtID = "root"
		}
		nonActByStmt[stmtID]++
	}
	unresolved := len(wiring.UnresolvedRefs)
	if len(prog.Unresolved) > unresolved {
		unresolved = len(prog.Unresolved)
	}
	return canonicalScore{
		syntaxIssues:      issues,
		syntaxByKind:      byKind,
		incomplete:        prog.Incomplete,
		hardParseErrors:   hardErrors,
		hardErrorsByStmt:  hardByStmt,
		hasParseException: hasParseEx,
		hasNoRoot:         hasNoRoot,
		unresolvedCount:   unresolved,
		nonActionProps:    len(wiring.NonActionProps),
		nonActionByStmt:   nonActByStmt,
		program:           prog,
		wiring:            wiring,
	}
}

func isCanonicalImprovement(before, after canonicalScore, change CanonicalChange, isUpdate bool) bool {
	if len(after.syntaxIssues) > len(before.syntaxIssues) {
		return false
	}
	for k, afterCnt := range after.syntaxByKind {
		if afterCnt > before.syntaxByKind[k] {
			return false
		}
	}
	if !before.incomplete && after.incomplete {
		return false
	}
	if !before.hasParseException && after.hasParseException {
		return false
	}
	unswallowed := change.Kind == "eol-close-delimiter" &&
		after.syntaxByKind[openuilang.SyntaxSwallowedStatement] < before.syntaxByKind[openuilang.SyntaxSwallowedStatement] &&
		len(after.syntaxIssues) < len(before.syntaxIssues)
	if unswallowed {
		stmt := change.StatementID
		if stmt == "" {
			stmt = "root"
		}
		if after.nonActionByStmt[stmt] > before.nonActionByStmt[stmt] {
			return false
		}
		restoredRoot := !isUpdate && before.hasNoRoot && !after.hasNoRoot
		if !restoredRoot && after.hardErrorsByStmt[stmt] > before.hardErrorsByStmt[stmt] {
			return false
		}
		return true
	}
	if after.hardParseErrors > before.hardParseErrors {
		return false
	}
	if after.nonActionProps > before.nonActionProps {
		return false
	}
	if change.Kind == "declared-state-dollar-typo" {
		if len(after.syntaxIssues) != len(before.syntaxIssues) {
			return false
		}
		return after.unresolvedCount < before.unresolvedCount
	}
	if len(after.syntaxIssues) < len(before.syntaxIssues) {
		return true
	}
	if after.hardParseErrors < before.hardParseErrors {
		return true
	}
	if after.unresolvedCount < before.unresolvedCount {
		return true
	}
	return before.incomplete && !after.incomplete
}

type canonicalCandidate struct {
	text   string
	change CanonicalChange
}

func CanonicalizeStatementProgram(raw string) (string, []CanonicalChange) {
	return canonicalizeStatementProgramWithContext(raw, canonicalContext{})
}

func canonicalizeStatementProgramWithContext(raw string, ctx canonicalContext) (string, []CanonicalChange) {
	if strings.TrimSpace(raw) == "" || len(raw) > maxCanonicalBytes {
		return raw, nil
	}
	lib, err := genuikit.Library()
	if err != nil {
		return raw, nil
	}
	cur := raw
	score := scoreCanonicalWithContext(cur, lib, ctx)
	if !hasRealSyntaxIssues(cur, score.syntaxIssues) && !score.incomplete && score.unresolvedCount == 0 && score.hardParseErrors == 0 {
		return raw, nil
	}

	var changes []CanonicalChange
	for pass := 0; pass < maxCanonicalPasses; pass++ {
		realSyntax := hasRealSyntaxIssues(cur, score.syntaxIssues)
		if !realSyntax && !score.incomplete && score.unresolvedCount == 0 {
			break
		}
		applied := false
		evaluated := 0

		tryCandidates := func(cands []canonicalCandidate) bool {
			for _, cand := range cands {
				if evaluated >= maxCanonicalCandidatesPerPass {
					return false
				}
				evaluated++
				nextScore := scoreCanonicalWithContext(cand.text, lib, ctx)
				if isCanonicalImprovement(score, nextScore, cand.change, ctx.isUpdate) {
					cur = cand.text
					score = nextScore
					changes = append(changes, cand.change)
					return true
				}
			}
			return false
		}

		if realSyntax {
			applied = tryCandidates(proposeExactArityCallCloses(cur, score))
		}
		if applied {
			continue
		}

		if (realSyntax || score.incomplete) && evaluated < maxCanonicalCandidatesPerPass {
			applied = tryCandidates(proposeEOLCloseDelimiters(cur, score))
		}
		if applied {
			continue
		}

		if !realSyntax && score.unresolvedCount > 0 && evaluated < maxCanonicalCandidatesPerPass {
			applied = tryCandidates(proposeDeclaredStateDollarTypos(cur, score, ctx))
		}
		if !applied {
			break
		}
	}

	if len(changes) == 0 {
		return raw, nil
	}
	return cur, changes
}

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
	_ = openuilang.SplitTopLevelLines(src)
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

func findBareStateTypoOffsets(stmtTokens []canonicalToken, target string) []canonicalToken {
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
		hits := findBareStateTypoOffsets(stmtTokens, name)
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

func splitCanonicalComponents(canonical string) []string {
	stmts := openuilang.SplitTopLevelLines(canonical)
	if len(stmts) == 0 {
		return nil
	}
	aligned := true
	for _, st := range stmts {
		if st.StartByte < 0 || st.EndByte > len(canonical) || st.StartByte > st.EndByte || canonical[st.StartByte:st.EndByte] != st.Raw {
			aligned = false
			break
		}
	}
	if !aligned {
		out := make([]string, 0, len(stmts))
		for _, st := range stmts {
			if strings.TrimSpace(st.Raw) != "" {
				out = append(out, st.Raw)
			}
		}
		return out
	}
	var out []string
	cursor := 0
	emitGap := func(gap string) {
		for _, line := range strings.Split(gap, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
	}
	for _, st := range stmts {
		if st.StartByte > cursor {
			emitGap(canonical[cursor:st.StartByte])
		}
		if strings.TrimSpace(st.Raw) != "" {
			out = append(out, st.Raw)
		}
		if st.EndByte > cursor {
			cursor = st.EndByte
		}
	}
	if cursor < len(canonical) {
		emitGap(canonical[cursor:])
	}
	return out
}

func CanonicalizeA2UICandidate(rawJSON []byte) ([]byte, []CanonicalChange, bool) {
	return CanonicalizeA2UICandidateWithBase(rawJSON, nil)
}

func CanonicalizeA2UICandidateWithBase(rawJSON []byte, base *BaseView) ([]byte, []CanonicalChange, bool) {
	if len(rawJSON) == 0 || len(rawJSON) > maxCanonicalBytes {
		return rawJSON, nil, false
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(rawJSON, &top); err != nil || top == nil {
		return rawJSON, nil, false
	}
	rawA2UI, ok := top["a2ui"]
	if !ok {
		return rawJSON, nil, false
	}
	var messages []json.RawMessage
	if err := json.Unmarshal(rawA2UI, &messages); err != nil || len(messages) == 0 {
		return rawJSON, nil, false
	}

	priorText := ""
	priorDefined := map[string]bool{}
	if base != nil && base.statements {
		priorText = base.statementText()
		for name := range base.existing {
			priorDefined[name] = true
		}
		for _, name := range openuilang.Names(priorText) {
			priorDefined[name] = true
		}
	}

	var allChanges []CanonicalChange
	modified := false
	for idx, rawMsg := range messages {
		var msg map[string]json.RawMessage
		if err := json.Unmarshal(rawMsg, &msg); err != nil || msg == nil {
			continue
		}
		opKey := ""
		if _, hasCreate := msg["createSurface"]; hasCreate {
			opKey = "createSurface"
		} else if _, hasUpdate := msg["updateComponents"]; hasUpdate {
			opKey = "updateComponents"
		} else {
			continue
		}
		var op map[string]json.RawMessage
		if err := json.Unmarshal(msg[opKey], &op); err != nil || op == nil {
			continue
		}
		if opKey == "createSurface" {
			if rawCatalog, hasCat := op["catalogId"]; hasCat {
				var cat string
				if err := json.Unmarshal(rawCatalog, &cat); err != nil || (cat != "" && cat != StatementCatalogID) {
					continue
				}
			}
		}
		rawComps, hasComps := op["components"]
		if !hasComps {
			continue
		}
		var comps []string
		if err := json.Unmarshal(rawComps, &comps); err != nil || len(comps) == 0 {
			continue
		}
		joined := strings.Join(comps, "\n")
		var ctx canonicalContext
		if opKey == "updateComponents" {
			ctx.isUpdate = true
			if len(priorDefined) > 0 {
				ctx.baseDefined = make(map[string]bool, len(priorDefined))
				for name := range priorDefined {
					ctx.baseDefined[name] = true
				}
			}
			if priorText != "" && !hasRealSyntaxIssues(priorText, openuilang.CheckSyntax(priorText)) {
				ctx.baseText = priorText
			}
		}
		canonical, changes := canonicalizeStatementProgramWithContext(joined, ctx)
		effectiveText := joined
		if len(changes) > 0 && canonical != joined {
			nextComps := splitCanonicalComponents(canonical)
			if len(nextComps) > 0 {
				if encodedComps, err := json.Marshal(nextComps); err == nil {
					op["components"] = encodedComps
					if encodedOp, err := json.Marshal(op); err == nil {
						msg[opKey] = encodedOp
						if encodedMsg, err := json.Marshal(msg); err == nil {
							messages[idx] = encodedMsg
							allChanges = append(allChanges, changes...)
							modified = true
							effectiveText = canonical
						}
					}
				}
			}
		}
		if opKey == "createSurface" {
			priorText = effectiveText
			priorDefined = map[string]bool{}
			for _, name := range openuilang.Names(effectiveText) {
				priorDefined[name] = true
			}
		} else {
			if priorText != "" {
				priorText = openuilang.Overlay(priorText, effectiveText)
			} else {
				priorText = effectiveText
			}
			for _, name := range openuilang.Names(effectiveText) {
				priorDefined[name] = true
			}
		}
	}

	if !modified {
		return rawJSON, nil, false
	}
	encodedA2UI, err := json.Marshal(messages)
	if err != nil {
		return rawJSON, nil, false
	}
	top["a2ui"] = encodedA2UI
	encodedTop, err := json.Marshal(top)
	if err != nil {
		return rawJSON, nil, false
	}
	return encodedTop, allChanges, true
}

func canonicalChangeKinds(changes []CanonicalChange) []string {
	if len(changes) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(changes))
	out := make([]string, 0, len(changes))
	for _, ch := range changes {
		if ch.Kind != "" && !seen[ch.Kind] {
			seen[ch.Kind] = true
			out = append(out, ch.Kind)
		}
	}
	return out
}
