package genui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

const (
	maxCanonicalPasses            = 12
	maxCanonicalEOLDepth          = 4
	maxCanonicalCandidatesPerPass = 24
	maxCanonicalBytes             = MaxViewBytes
	maxConstantFoldBytes          = 32 * 1024
	maxConstantFoldDepth          = 64
	maxFormScanSteps              = 40_000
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

type canonAssignHead struct {
	id         string
	isState    bool
	isTemplate bool
	headRaw    string
	params     []string
	idStart    int
	eqIdx      int
}

func parseCanonAssignHead(line string) (canonAssignHead, bool) {
	i, c := firstNonSpaceInLine(line)
	if i >= len(line) {
		return canonAssignHead{}, false
	}
	idStart := i
	isState := false
	if c == '$' {
		isState = true
		i++
		if i >= len(line) || !isCanonAlpha(line[i]) {
			return canonAssignHead{}, false
		}
	} else if !isCanonAlpha(c) {
		return canonAssignHead{}, false
	}
	i++
	for i < len(line) && isCanonWord(line[i]) {
		i++
	}
	id := line[idStart:i]
	if !isState && (id == "true" || id == "false" || id == "null") {
		return canonAssignHead{}, false
	}
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	isTemplate := false
	var params []string
	if !isState && i < len(line) && line[i] == '(' {
		j := i + 1
		for j < len(line) && line[j] != ')' {
			j++
		}
		if j >= len(line) {
			return canonAssignHead{}, false
		}
		isTemplate = true
		paramsText := strings.TrimSpace(line[i+1 : j])
		if paramsText != "" {
			for _, part := range strings.Split(paramsText, ",") {
				p := strings.TrimSpace(part)
				if p == "" || !isCanonAlpha(p[0]) || p == "true" || p == "false" || p == "null" {
					return canonAssignHead{}, false
				}
				for k := 1; k < len(p); k++ {
					if !isCanonWord(p[k]) {
						return canonAssignHead{}, false
					}
				}
				params = append(params, p)
			}
		}
		i = j + 1
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
	}
	if i >= len(line) || line[i] != '=' {
		return canonAssignHead{}, false
	}
	if i+1 < len(line) && line[i+1] == '=' {
		return canonAssignHead{}, false
	}
	return canonAssignHead{
		id:         id,
		isState:    isState,
		isTemplate: isTemplate,
		headRaw:    strings.TrimSpace(line[idStart:i]),
		params:     params,
		idStart:    idStart,
		eqIdx:      i,
	}, true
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
	isTemplate  bool
	headRaw     string
	params      []string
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
			if head, isAssign := parseCanonAssignHead(ln.text); isAssign && !head.isState {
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
			head, isAssign := parseCanonAssignHead(ln.text)
			swallowed := false
			if isAssign {
				if !head.isState {
					swallowed = true
				} else if head.idStart <= curLead && !canonStateAssignClosesStack(lines, idx, stack, len(src)) {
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
				curLead = head.idStart
				cur = canonicalStmtSpan{
					id:         head.id,
					isState:    head.isState,
					isTemplate: head.isTemplate,
					headRaw:    head.headRaw,
					params:     head.params,
					startLine:  ln.num,
					lastCodeLn: ln.num,
					lastCodeAt: ln.start + head.eqIdx + 1,
					exprStart:  ln.start + head.eqIdx + 1,
				}
				scanLine(ln, head.eqIdx+1)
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

		head, isAssign := parseCanonAssignHead(ln.text)
		if isAssign {
			inStmt = true
			curLead = head.idStart
			cur = canonicalStmtSpan{
				id:         head.id,
				isState:    head.isState,
				isTemplate: head.isTemplate,
				headRaw:    head.headRaw,
				params:     head.params,
				startLine:  ln.num,
				lastCodeLn: ln.num,
				lastCodeAt: ln.start + head.eqIdx + 1,
				exprStart:  ln.start + head.eqIdx + 1,
			}
			scanLine(ln, head.eqIdx+1)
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
	degradedErrors    int
	hardErrorsByStmt  map[string]int
	hasParseException bool
	hasNoRoot         bool
	unresolvedCount   int
	nonActionProps    int
	nonActionByStmt   map[string]int
	stateLintCount    int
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
	degradedErrors := 0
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
		if e.Degraded {
			degradedErrors++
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
	stateLintCount := len(openuilang.LintStateDeclarations([]string{src}))
	return canonicalScore{
		syntaxIssues:      issues,
		syntaxByKind:      byKind,
		incomplete:        prog.Incomplete,
		hardParseErrors:   hardErrors,
		degradedErrors:    degradedErrors,
		hardErrorsByStmt:  hardByStmt,
		hasParseException: hasParseEx,
		hasNoRoot:         hasNoRoot,
		unresolvedCount:   unresolved,
		nonActionProps:    len(wiring.NonActionProps),
		nonActionByStmt:   nonActByStmt,
		stateLintCount:    stateLintCount,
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
	if after.stateLintCount > before.stateLintCount {
		return false
	}
	if change.Kind == "declared-state-dollar-typo" {
		if len(after.syntaxIssues) != len(before.syntaxIssues) {
			return false
		}
		return after.unresolvedCount < before.unresolvedCount
	}
	if change.Kind == "constant-state-fold" {
		if len(after.syntaxIssues) != len(before.syntaxIssues) {
			return false
		}
		if after.unresolvedCount > before.unresolvedCount {
			return false
		}
		return after.stateLintCount < before.stateLintCount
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
	if after.stateLintCount < before.stateLintCount {
		return true
	}
	return before.incomplete && !after.incomplete
}

type canonicalCandidate struct {
	text   string
	change CanonicalChange
}

func isBetterCanonicalScore(a, b canonicalScore) bool {
	if a.hardParseErrors != b.hardParseErrors {
		return a.hardParseErrors < b.hardParseErrors
	}
	if a.nonActionProps != b.nonActionProps {
		return a.nonActionProps < b.nonActionProps
	}
	if a.degradedErrors != b.degradedErrors {
		return a.degradedErrors < b.degradedErrors
	}
	return len(a.syntaxIssues) < len(b.syntaxIssues)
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
	maybeHasForm := strings.Contains(cur, "Form") || strings.Contains(ctx.baseText, "Form")
	if !hasRealSyntaxIssues(cur, score.syntaxIssues) && !score.incomplete && score.unresolvedCount == 0 && score.hardParseErrors == 0 && score.stateLintCount == 0 && !maybeHasForm {
		return raw, nil
	}

	var changes []CanonicalChange
	for pass := 0; pass < maxCanonicalPasses; pass++ {
		realSyntax := hasRealSyntaxIssues(cur, score.syntaxIssues)
		maybeHasForm = strings.Contains(cur, "Form") || strings.Contains(ctx.baseText, "Form")
		if !realSyntax && !score.incomplete && score.unresolvedCount == 0 && score.stateLintCount == 0 && !maybeHasForm {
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

		tryCandidateGroups := func(groups [][]canonicalCandidate) bool {
			for _, group := range groups {
				bestIdx := -1
				var bestScore canonicalScore
				for i, cand := range group {
					if evaluated >= maxCanonicalCandidatesPerPass {
						break
					}
					evaluated++
					nextScore := scoreCanonicalWithContext(cand.text, lib, ctx)
					if !isCanonicalImprovement(score, nextScore, cand.change, ctx.isUpdate) {
						continue
					}
					if bestIdx < 0 || isBetterCanonicalScore(nextScore, bestScore) {
						bestIdx = i
						bestScore = nextScore
					}
				}
				if bestIdx >= 0 {
					cur = group[bestIdx].text
					score = bestScore
					changes = append(changes, group[bestIdx].change)
					return true
				}
				if evaluated >= maxCanonicalCandidatesPerPass {
					return false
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

		if realSyntax && evaluated < maxCanonicalCandidatesPerPass {
			applied = tryCandidates(proposeMismatchedDelimFixes(cur, score))
		}
		if applied {
			continue
		}

		if realSyntax && evaluated < maxCanonicalCandidatesPerPass {
			applied = tryCandidates(proposeExcessClosingDelims(cur, score))
		}
		if applied {
			continue
		}

		if realSyntax && evaluated < maxCanonicalCandidatesPerPass {
			applied = tryCandidateGroups(proposeEmptyArgCommas(cur, score))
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

		if !realSyntax && !score.incomplete && score.unresolvedCount > 0 && evaluated < maxCanonicalCandidatesPerPass {
			applied = tryCandidates(proposeDeclaredStateDollarTypos(cur, score, ctx))
		}
		if applied {
			continue
		}

		if !realSyntax && !score.incomplete && score.stateLintCount > 0 && evaluated < maxCanonicalCandidatesPerPass {
			applied = tryCandidates(proposeConstantStateFolds(cur, score, lib, ctx))
		}
		if applied {
			continue
		}

		if !realSyntax && !score.incomplete && score.hardParseErrors == 0 && score.stateLintCount == 0 && score.nonActionProps == 0 && maybeHasForm && evaluated < maxCanonicalCandidatesPerPass {
			cands := proposeUnguardedFormSubmitWraps(cur, score, ctx)
			if len(cands) > 0 {
				beforeDegraded := canonicalProgramDegradedCount(score.program)
				for _, cand := range cands {
					if evaluated >= maxCanonicalCandidatesPerPass {
						break
					}
					evaluated++
					nextScore := scoreCanonicalWithContext(cand.text, lib, ctx)
					if isValidFormSubmitWrap(cand.text, score, nextScore, beforeDegraded) {
						cur = cand.text
						score = nextScore
						changes = append(changes, cand.change)
						applied = true
						break
					}
				}
			}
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

func extractCallArgTokens(tokens []canonicalToken, lparenIdx int, named string, posIdx int) ([]canonicalToken, bool) {
	args := splitCallArgsTokens(tokens, lparenIdx)
	for _, a := range args {
		if a.name == named {
			return a.val, true
		}
	}
	for _, a := range args {
		if a.name == "" && a.index == posIdx {
			return a.val, true
		}
	}
	return nil, false
}

func matchingRParenIndex(tokens []canonicalToken, lparenIdx int) int {
	depth := 0
	for i := lparenIdx; i < len(tokens); i++ {
		switch tokens[i].kind {
		case cTokLParen, cTokLBrack, cTokLBrace:
			depth++
		case cTokRParen, cTokRBrack, cTokRBrace:
			depth--
			if depth == 0 && tokens[i].kind == cTokRParen {
				return i
			}
			if depth < 0 {
				return -1
			}
		}
	}
	return -1
}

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

func splitIdentifierWords(s string) []string {
	var words []string
	var cur []byte
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	isUpper := func(c byte) bool { return c >= 'A' && c <= 'Z' }
	isLower := func(c byte) bool { return c >= 'a' && c <= 'z' }
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isUpper(c) || isLower(c) {
			if len(cur) > 0 {
				prev := cur[len(cur)-1]
				if isCanonDigit(prev) {
					flush()
				} else if isUpper(c) && isLower(prev) {
					flush()
				} else if isUpper(c) && isUpper(prev) && i+1 < len(s) && isLower(s[i+1]) {
					flush()
				}
			}
			cur = append(cur, c)
			continue
		}
		if isCanonDigit(c) {
			if len(cur) > 0 && !isCanonDigit(cur[len(cur)-1]) {
				flush()
			}
			cur = append(cur, c)
			continue
		}
		flush()
	}
	flush()
	return words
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
	words := splitIdentifierWords(label)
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
	for _, w := range splitIdentifierWords(trimmed) {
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
	words := splitIdentifierWords(trimmed)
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
