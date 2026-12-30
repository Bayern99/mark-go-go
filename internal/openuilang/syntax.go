package openuilang

import (
	"fmt"
	"sort"
	"strings"
)

type SyntaxIssueKind string

const (
	SyntaxUnclosedDelimiter   SyntaxIssueKind = "unclosed-delimiter"
	SyntaxMismatchedDelimiter SyntaxIssueKind = "mismatched-delimiter"
	SyntaxUnclosedString      SyntaxIssueKind = "unclosed-string"
	SyntaxLowercaseCall       SyntaxIssueKind = "lowercase-call"
	SyntaxUnexpectedToken     SyntaxIssueKind = "unexpected-token"
	SyntaxMissingComma        SyntaxIssueKind = "missing-comma"
	SyntaxSwallowedStatement  SyntaxIssueKind = "swallowed-statement"
)

type SyntaxIssue struct {
	Kind        SyntaxIssueKind
	StatementID string
	Line        int
	Column      int
	Opener      string
	Token       string
	Message     string
}

type TopLevelStatement struct {
	ID        string
	IsState   bool
	Raw       string
	StartLine int
	EndLine   int
	StartByte int
	EndByte   int
}

const maxSyntaxIssues = 128

func (p *Program) SyntaxIssues() []SyntaxIssue {
	if p == nil || p.source == "" {
		return nil
	}
	return checkSyntaxWith(p.source, p.lib == nil || p.lib.templates)
}

type lineIndex struct {
	starts []int
}

func buildLineIndex(src string) lineIndex {
	starts := []int{0}
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return lineIndex{starts: starts}
}

func (li lineIndex) lineCol(offset int) (int, int) {
	if offset < 0 {
		offset = 0
	}
	idx := sort.Search(len(li.starts), func(i int) bool {
		return li.starts[i] > offset
	}) - 1
	if idx < 0 {
		idx = 0
	}
	return idx + 1, offset - li.starts[idx] + 1
}

type lineSpan struct {
	num   int
	start int
	end   int
	text  string
}

func splitSourceLines(src string) []lineSpan {
	var lines []lineSpan
	lineNum := 1
	start := 0
	for i := 0; i <= len(src); i++ {
		if i == len(src) || src[i] == '\n' {
			end := i
			if end > start && src[end-1] == '\r' {
				end--
			}
			lines = append(lines, lineSpan{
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

func firstNonSpaceByte(s string) (int, byte) {
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' && s[i] != '\r' {
			return i, s[i]
		}
	}
	return len(s), 0
}

func isBlankOrCommentLine(s string) bool {
	i, c := firstNonSpaceByte(s)
	if i >= len(s) {
		return true
	}
	return c == '#' || (c == '/' && i+1 < len(s) && s[i+1] == '/')
}

type lineHead struct {
	id         string
	isState    bool
	isTemplate bool
	idStart    int
	lparenIdx  int
	rparenIdx  int
	eqIdx      int
	ok         bool
}

func parseStatementLineHead(line string) lineHead {
	return parseStatementLineHeadWith(line, true)
}

func parseStatementLineHeadWith(line string, allowTemplates bool) lineHead {
	i, c := firstNonSpaceByte(line)
	if i >= len(line) {
		return lineHead{}
	}
	idStart := i
	isState := false
	if c == '$' {
		isState = true
		i++
		if i >= len(line) || !isAlpha(line[i]) {
			return lineHead{}
		}
	} else if !isAlpha(c) {
		return lineHead{}
	}
	i++
	for i < len(line) && isWord(line[i]) {
		i++
	}
	id := line[idStart:i]
	if !isState && (id == "true" || id == "false" || id == "null") {
		return lineHead{}
	}
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i < len(line) && line[i] == '=' {
		if i+1 < len(line) && line[i+1] == '=' {
			return lineHead{}
		}
		return lineHead{id: id, isState: isState, idStart: idStart, eqIdx: i, ok: true}
	}
	if !allowTemplates || isState || i >= len(line) || line[i] != '(' {
		return lineHead{}
	}
	lparenIdx := i
	j := lparenIdx + 1
	for j < len(line) {
		ch := line[j]
		if ch == ')' {
			break
		}
		if ch == '(' || ch == '"' || ch == '\'' || ch == '#' || (ch == '/' && j+1 < len(line) && line[j+1] == '/') {
			return lineHead{}
		}
		j++
	}
	if j >= len(line) || line[j] != ')' {
		return lineHead{}
	}
	rparenIdx := j
	k := rparenIdx + 1
	for k < len(line) && (line[k] == ' ' || line[k] == '\t') {
		k++
	}
	if k >= len(line) || line[k] != '=' || (k+1 < len(line) && line[k+1] == '=') {
		return lineHead{}
	}
	return lineHead{
		id:         id,
		isTemplate: true,
		idStart:    idStart,
		lparenIdx:  lparenIdx,
		rparenIdx:  rparenIdx,
		eqIdx:      k,
		ok:         true,
	}
}

func validateTemplateHeaderParams(stmtID string, line lineSpan, lparenIdx, rparenIdx int, addIssue func(SyntaxIssue)) bool {
	raw := tokenize(line.text[lparenIdx+1 : rparenIdx])
	paramToks := make([]token, 0, len(raw))
	for _, tok := range raw {
		if tok.t == tEOF || tok.t == tNewline {
			continue
		}
		tok.start += lparenIdx + 1
		paramToks = append(paramToks, tok)
	}
	if len(paramToks) == 0 {
		return true
	}
	valid := true
	seen := map[string]bool{}
	expectParam := true
	for i, tok := range paramToks {
		col := tok.start + 1
		if expectParam {
			if tok.t == tIdent || tok.t == tType {
				if seen[tok.s] {
					valid = false
					addIssue(SyntaxIssue{
						Kind:        SyntaxUnexpectedToken,
						StatementID: stmtID,
						Line:        line.num,
						Column:      col,
						Token:       tok.s,
						Message:     fmt.Sprintf("duplicate parameter %q in template %q", tok.s, stmtID),
					})
				} else {
					seen[tok.s] = true
				}
				expectParam = false
				continue
			}
			valid = false
			disp := tokenDisplay(tok)
			addIssue(SyntaxIssue{
				Kind:        SyntaxUnexpectedToken,
				StatementID: stmtID,
				Line:        line.num,
				Column:      col,
				Token:       disp,
				Message:     fmt.Sprintf("expected parameter identifier in template %q, got %s", stmtID, disp),
			})
			if tok.t != tComma {
				expectParam = false
			}
			continue
		}
		if tok.t == tComma {
			if i == len(paramToks)-1 {
				valid = false
				addIssue(SyntaxIssue{
					Kind:        SyntaxUnexpectedToken,
					StatementID: stmtID,
					Line:        line.num,
					Column:      col,
					Token:       ",",
					Message:     fmt.Sprintf("expected parameter name after ',' in template %q", stmtID),
				})
			}
			expectParam = true
			continue
		}
		if tok.t == tIdent || tok.t == tType {
			valid = false
			addIssue(SyntaxIssue{
				Kind:        SyntaxMissingComma,
				StatementID: stmtID,
				Line:        line.num,
				Column:      col,
				Token:       tok.s,
				Message:     fmt.Sprintf("missing ',' before %s in template %q", tok.s, stmtID),
			})
			if seen[tok.s] {
				addIssue(SyntaxIssue{
					Kind:        SyntaxUnexpectedToken,
					StatementID: stmtID,
					Line:        line.num,
					Column:      col,
					Token:       tok.s,
					Message:     fmt.Sprintf("duplicate parameter %q in template %q", tok.s, stmtID),
				})
			} else {
				seen[tok.s] = true
			}
			continue
		}
		valid = false
		disp := tokenDisplay(tok)
		addIssue(SyntaxIssue{
			Kind:        SyntaxUnexpectedToken,
			StatementID: stmtID,
			Line:        line.num,
			Column:      col,
			Token:       disp,
			Message:     fmt.Sprintf("unexpected token %s in template %q parameter list", disp, stmtID),
		})
	}
	return valid
}

func nextNonBlankStartsWithQuestion(lines []lineSpan, fromIdx int) bool {
	for j := fromIdx; j < len(lines); j++ {
		if isBlankOrCommentLine(lines[j].text) {
			continue
		}
		_, c := firstNonSpaceByte(lines[j].text)
		return c == '?'
	}
	return false
}

func nextNonBlankStartsWithCloser(lines []lineSpan, fromIdx int) bool {
	for j := fromIdx; j < len(lines); j++ {
		if isBlankOrCommentLine(lines[j].text) {
			continue
		}
		_, c := firstNonSpaceByte(lines[j].text)
		return c == ')' || c == ']' || c == '}'
	}
	return false
}

func assignLineEndsWithComma(s string, fromIdx int) bool {
	var str byte
	escaped := false
	lastCode := byte(0)
	for i := fromIdx; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if str != 0 {
			if c == '\\' {
				escaped = true
			} else if c == str {
				str = 0
				lastCode = c
			}
			continue
		}
		if c == '#' || (c == '/' && i+1 < len(s) && s[i+1] == '/') {
			break
		}
		if c == ' ' || c == '\t' || c == '\r' {
			continue
		}
		if c == '"' || c == '\'' {
			str = c
			lastCode = c
			continue
		}
		lastCode = c
	}
	return str == 0 && lastCode == ','
}

func SplitTopLevelLines(text string) []TopLevelStatement {
	src := stripFences(text)
	if strings.TrimSpace(src) == "" {
		return nil
	}
	lines := splitSourceLines(src)
	var out []TopLevelStatement

	var inStr byte
	esc := false
	depth, ternary := 0, 0
	inStmt := false
	var cur TopLevelStatement

	finishStmt := func(endLine, endByte int) {
		if !inStmt {
			return
		}
		trimmed := strings.TrimRight(src[cur.StartByte:endByte], " \t\r\n\v\f")
		cur.EndLine = endLine
		cur.EndByte = cur.StartByte + len(trimmed)
		cur.Raw = trimmed
		out = append(out, cur)
		inStmt = false
	}

	for li, ln := range lines {
		if !inStmt && inStr == 0 && depth == 0 && ternary == 0 {
			if isBlankOrCommentLine(ln.text) {
				continue
			}
			head := parseStatementLineHead(ln.text)
			if !head.ok {
				continue
			}
			inStmt = true
			cur = TopLevelStatement{
				ID:        head.id,
				IsState:   head.isState,
				StartLine: ln.num,
				StartByte: ln.start + head.idStart,
			}
			scanLineDelims(ln.text[head.eqIdx+1:], &inStr, &esc, &depth, &ternary)
		} else {
			if inStr == 0 && depth == 0 && ternary == 0 && isBlankOrCommentLine(ln.text) {
				continue
			}
			scanLineDelims(ln.text, &inStr, &esc, &depth, &ternary)
		}

		if inStmt && inStr == 0 && depth == 0 && ternary == 0 {
			if !nextNonBlankStartsWithQuestion(lines, li+1) {
				finishStmt(ln.num, ln.end)
			}
		}
	}
	if inStmt {
		last := lines[len(lines)-1]
		finishStmt(last.num, last.end)
	}
	return out
}

func scanLineDelims(s string, inStr *byte, esc *bool, depth, ternary *int) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if *esc {
			*esc = false
			continue
		}
		if *inStr != 0 {
			if c == '\\' {
				*esc = true
			} else if c == *inStr {
				*inStr = 0
			}
			continue
		}
		if c == '#' || (c == '/' && i+1 < len(s) && s[i+1] == '/') {
			return
		}
		switch c {
		case '"', '\'':
			*inStr = c
		case '(', '[', '{':
			*depth++
		case ')', ']', '}':
			if *depth > 0 {
				*depth--
			}
		case '?':
			if *depth == 0 {
				*ternary++
			}
		case ':':
			if *depth == 0 && *ternary > 0 {
				*ternary--
			}
		}
	}
	*esc = false
}

type delimFrame struct {
	opener byte
	line   int
	col    int
	stmtID string
}

type isolatedStmt struct {
	id        string
	eqOffset  int
	exprStart int
	exprEnd   int
}

func CheckSyntax(text string) []SyntaxIssue {
	return checkSyntaxWith(text, true)
}

func checkSyntaxWith(text string, allowTemplates bool) []SyntaxIssue {
	src := stripFencesWith(text, allowTemplates)
	if strings.TrimSpace(src) == "" {
		return nil
	}
	li := buildLineIndex(src)
	lines := splitSourceLines(src)

	var issues []SyntaxIssue
	addIssue := func(issue SyntaxIssue) {
		if len(issues) < maxSyntaxIssues {
			issues = append(issues, issue)
		}
	}
	phase1DelimErrs := map[int]bool{}

	var stack []delimFrame
	var inStr byte
	var strLine, strCol int
	var strStmtID string
	esc := false
	ternary := 0
	prevLineEndsCont := false

	var stmts []isolatedStmt
	definedTemplates := map[string]bool{}
	inStmt := false
	curStmtID := ""
	curStmtLead := 0
	curEqOffset := 0
	curExprStart := 0

	recordHead := func(head lineHead, line lineSpan) {
		if head.isTemplate {
			if validateTemplateHeaderParams(head.id, line, head.lparenIdx, head.rparenIdx, addIssue) {
				definedTemplates[head.id] = true
			} else {
				delete(definedTemplates, head.id)
			}
			return
		}
		delete(definedTemplates, head.id)
	}

	closeStmt := func(endByte int) {
		if !inStmt {
			return
		}
		if endByte < curExprStart {
			endByte = curExprStart
		}
		stmts = append(stmts, isolatedStmt{
			id:        curStmtID,
			eqOffset:  curEqOffset,
			exprStart: curExprStart,
			exprEnd:   endByte,
		})
		inStmt = false
	}

	openersString := func(frames []delimFrame) string {
		b := make([]byte, len(frames))
		for i, f := range frames {
			b[i] = f.opener
		}
		return string(b)
	}

	scanBody := func(line lineSpan, fromIdx int) {
		s := line.text
		for i := fromIdx; i < len(s); i++ {
			c := s[i]
			if esc {
				esc = false
				continue
			}
			if inStr != 0 {
				if c == '\\' {
					esc = true
				} else if c == inStr {
					inStr = 0
					prevLineEndsCont = false
				}
				continue
			}
			if c == '#' || (c == '/' && i+1 < len(s) && s[i+1] == '/') {
				return
			}
			if c != ' ' && c != '\t' && c != '\r' {
				switch c {
				case '(', '[', '{', ',', '?', ':', '&', '|', '+', '-', '*', '/', '%', '<', '>', '!':
					prevLineEndsCont = true
				case '=':
					prevLineEndsCont = i > fromIdx && (s[i-1] == '=' || s[i-1] == '!' || s[i-1] == '<' || s[i-1] == '>')
				default:
					prevLineEndsCont = false
				}
			}
			absOffset := line.start + i
			col := i + 1
			switch c {
			case '"', '\'':
				inStr = c
				strLine = line.num
				strCol = col
				strStmtID = curStmtID
			case '(', '[', '{':
				stack = append(stack, delimFrame{
					opener: c,
					line:   line.num,
					col:    col,
					stmtID: curStmtID,
				})
			case ')', ']', '}':
				want := opener[c]
				if len(stack) == 0 {
					phase1DelimErrs[absOffset] = true
					addIssue(SyntaxIssue{
						Kind:        SyntaxMismatchedDelimiter,
						StatementID: curStmtID,
						Line:        line.num,
						Column:      col,
						Token:       string(c),
						Message:     fmt.Sprintf("unexpected closing %q with no matching %q", string(c), string(want)),
					})
					continue
				}
				top := stack[len(stack)-1]
				if top.opener == want {
					stack = stack[:len(stack)-1]
					continue
				}
				phase1DelimErrs[absOffset] = true
				addIssue(SyntaxIssue{
					Kind:        SyntaxMismatchedDelimiter,
					StatementID: curStmtID,
					Line:        line.num,
					Column:      col,
					Opener:      string(top.opener),
					Token:       string(c),
					Message:     fmt.Sprintf("mismatched closing %q for %q opened at line %d, column %d", string(c), string(top.opener), top.line, top.col),
				})
				matchIdx := -1
				for k := len(stack) - 2; k >= 0; k-- {
					if stack[k].opener == want {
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
		esc = false
	}

	for idx, ln := range lines {
		if inStr != 0 {
			scanBody(ln, 0)
			if inStmt && inStr == 0 && len(stack) == 0 && ternary == 0 && !nextNonBlankStartsWithQuestion(lines, idx+1) {
				closeStmt(ln.end)
			}
			continue
		}

		if isBlankOrCommentLine(ln.text) {
			continue
		}

		if len(stack) > 0 {
			head := parseStatementLineHeadWith(ln.text, allowTemplates)
			swallowed := false
			if head.ok {
				if !head.isState {
					swallowed = true
				} else {
					indented := head.idStart > curStmtLead
					continued := prevLineEndsCont || assignLineEndsWithComma(ln.text, head.eqIdx+1) || nextNonBlankStartsWithCloser(lines, idx+1)
					if !continued && !indented {
						swallowed = true
					}
				}
			}
			if swallowed {
				top := stack[len(stack)-1]
				openers := openersString(stack)
				for _, frame := range stack {
					addIssue(SyntaxIssue{
						Kind:        SyntaxUnclosedDelimiter,
						StatementID: frame.stmtID,
						Line:        frame.line,
						Column:      frame.col,
						Opener:      string(frame.opener),
						Message:     fmt.Sprintf("unclosed %q in statement %q (line %d, column %d) before next statement %q at line %d", string(frame.opener), frame.stmtID, frame.line, frame.col, head.id, ln.num),
					})
				}
				addIssue(SyntaxIssue{
					Kind:        SyntaxSwallowedStatement,
					StatementID: head.id,
					Line:        ln.num,
					Column:      head.idStart + 1,
					Opener:      openers,
					Token:       head.id,
					Message:     fmt.Sprintf("statement %q at line %d is swallowed by unclosed %q from statement %q (line %d, column %d)", head.id, ln.num, openers, top.stmtID, top.line, top.col),
				})
				prevEnd := ln.start
				if prevEnd > 0 && src[prevEnd-1] == '\n' {
					prevEnd--
					if prevEnd > 0 && src[prevEnd-1] == '\r' {
						prevEnd--
					}
				}
				closeStmt(prevEnd)
				stack = nil
				ternary = 0

				recordHead(head, ln)
				inStmt = true
				curStmtID = head.id
				curStmtLead = head.idStart
				curEqOffset = ln.start + head.eqIdx
				curExprStart = ln.start + head.eqIdx + 1
				prevLineEndsCont = false
				scanBody(ln, head.eqIdx+1)
				if inStr == 0 && len(stack) == 0 && ternary == 0 && !nextNonBlankStartsWithQuestion(lines, idx+1) {
					closeStmt(ln.end)
				}
				continue
			}

			scanBody(ln, 0)
			if inStmt && inStr == 0 && len(stack) == 0 && ternary == 0 && !nextNonBlankStartsWithQuestion(lines, idx+1) {
				closeStmt(ln.end)
			}
			continue
		}

		if inStmt {
			if ternary > 0 {
				scanBody(ln, 0)
				if inStr == 0 && len(stack) == 0 && ternary == 0 && !nextNonBlankStartsWithQuestion(lines, idx+1) {
					closeStmt(ln.end)
				}
				continue
			}
			_, first := firstNonSpaceByte(ln.text)
			if first == '?' {
				scanBody(ln, 0)
				if inStr == 0 && len(stack) == 0 && ternary == 0 && !nextNonBlankStartsWithQuestion(lines, idx+1) {
					closeStmt(ln.end)
				}
				continue
			}
			prevEnd := ln.start
			if prevEnd > 0 && src[prevEnd-1] == '\n' {
				prevEnd--
			}
			closeStmt(prevEnd)
		}

		head := parseStatementLineHeadWith(ln.text, allowTemplates)
		if head.ok {
			recordHead(head, ln)
			inStmt = true
			curStmtID = head.id
			curStmtLead = head.idStart
			curEqOffset = ln.start + head.eqIdx
			curExprStart = ln.start + head.eqIdx + 1
			prevLineEndsCont = false
			scanBody(ln, head.eqIdx+1)
			if inStr == 0 && len(stack) == 0 && ternary == 0 && !nextNonBlankStartsWithQuestion(lines, idx+1) {
				closeStmt(ln.end)
			}
			continue
		}

		firstIdx, firstChar := firstNonSpaceByte(ln.text)
		if firstChar == ':' {
			phase1DelimErrs[ln.start+firstIdx] = true
			addIssue(SyntaxIssue{
				Kind:        SyntaxMismatchedDelimiter,
				StatementID: curStmtID,
				Line:        ln.num,
				Column:      firstIdx + 1,
				Token:       ":",
				Message:     "unexpected ':' at top level",
			})
			scanBody(ln, firstIdx+1)
			continue
		}
		if firstChar == ')' || firstChar == ']' || firstChar == '}' {
			scanBody(ln, firstIdx)
			continue
		}
		lineToks := tokenize(ln.text)
		tokDisp := string(firstChar)
		if len(lineToks) > 0 && lineToks[0].t != tEOF {
			tokDisp = tokenDisplay(lineToks[0])
		}
		addIssue(SyntaxIssue{
			Kind:        SyntaxUnexpectedToken,
			StatementID: curStmtID,
			Line:        ln.num,
			Column:      firstIdx + 1,
			Token:       tokDisp,
			Message:     fmt.Sprintf("unexpected top-level token %s (expected statement assignment 'name = ...')", tokDisp),
		})
		scanBody(ln, firstIdx)
	}

	if inStmt {
		closeStmt(len(src))
	}

	if inStr != 0 {
		addIssue(SyntaxIssue{
			Kind:        SyntaxUnclosedString,
			StatementID: strStmtID,
			Line:        strLine,
			Column:      strCol,
			Opener:      string(inStr),
			Message:     fmt.Sprintf("unclosed string literal starting with %q at line %d, column %d", string(inStr), strLine, strCol),
		})
	}
	for _, frame := range stack {
		addIssue(SyntaxIssue{
			Kind:        SyntaxUnclosedDelimiter,
			StatementID: frame.stmtID,
			Line:        frame.line,
			Column:      frame.col,
			Opener:      string(frame.opener),
			Message:     fmt.Sprintf("unclosed %q in statement %q opened at line %d, column %d", string(frame.opener), frame.stmtID, frame.line, frame.col),
		})
	}

	for _, st := range stmts {
		if len(issues) >= maxSyntaxIssues {
			break
		}
		rawTokens := tokenize(src[st.exprStart:st.exprEnd])
		exprTokens := make([]token, 0, len(rawTokens))
		for _, tok := range rawTokens {
			if tok.t == tNewline {
				continue
			}
			tok.start += st.exprStart
			exprTokens = append(exprTokens, tok)
		}
		sp := &syntaxExprParser{
			tokens:          exprTokens,
			stmtID:          st.id,
			eqOffset:        st.eqOffset,
			li:              li,
			phase1DelimErrs: phase1DelimErrs,
			templates:       definedTemplates,
			addIssue:        addIssue,
		}
		sp.parseStatement()
	}

	return issues
}

type syntaxExprParser struct {
	tokens          []token
	pos             int
	depth           int
	stmtID          string
	eqOffset        int
	li              lineIndex
	phase1DelimErrs map[int]bool
	templates       map[string]bool
	addIssue        func(SyntaxIssue)
}

func (p *syntaxExprParser) cur() token {
	if p.pos < len(p.tokens) {
		return p.tokens[p.pos]
	}
	return token{t: tEOF}
}

func (p *syntaxExprParser) next() tokenKind {
	if p.pos+1 < len(p.tokens) {
		return p.tokens[p.pos+1].t
	}
	return tEOF
}

func (p *syntaxExprParser) emit(kind SyntaxIssueKind, offset int, openerStr, tokStr, msg string) {
	line, col := p.li.lineCol(offset)
	p.addIssue(SyntaxIssue{
		Kind:        kind,
		StatementID: p.stmtID,
		Line:        line,
		Column:      col,
		Opener:      openerStr,
		Token:       tokStr,
		Message:     msg,
	})
}

func tokenDisplay(tok token) string {
	switch tok.t {
	case tLParen:
		return "("
	case tRParen:
		return ")"
	case tLBrack:
		return "["
	case tRBrack:
		return "]"
	case tLBrace:
		return "{"
	case tRBrace:
		return "}"
	case tComma:
		return ","
	case tColon:
		return ":"
	case tEquals:
		return "="
	case tEqEq:
		return "=="
	case tNotEq:
		return "!="
	case tNot:
		return "!"
	case tGreater:
		return ">"
	case tGreaterEq:
		return ">="
	case tLess:
		return "<"
	case tLessEq:
		return "<="
	case tAnd:
		return "&&"
	case tOr:
		return "||"
	case tDot:
		return "."
	case tQuestion:
		return "?"
	case tPlus:
		return "+"
	case tMinus:
		return "-"
	case tStar:
		return "*"
	case tSlash:
		return "/"
	case tPercent:
		return "%"
	case tStr:
		return "string literal"
	case tNum:
		return numberString(tok.n)
	case tTrue:
		return "true"
	case tFalse:
		return "false"
	case tNull:
		return "null"
	case tIdent, tType, tStateVar:
		return tok.s
	case tBuiltinCall:
		return "@" + tok.s
	case tEOF:
		return "end of statement"
	}
	return "?"
}

func isExprStart(kind tokenKind) bool {
	switch kind {
	case tStr, tNum, tTrue, tFalse, tNull, tLBrack, tLBrace, tLParen,
		tStateVar, tType, tBuiltinCall, tIdent, tNot, tMinus:
		return true
	}
	return false
}

func isObjectKeyToken(kind tokenKind) bool {
	switch kind {
	case tIdent, tType, tStr, tNum, tStateVar:
		return true
	}
	return false
}

func isExprTerminator(kind tokenKind) bool {
	switch kind {
	case tEOF, tRParen, tRBrack, tRBrace, tComma, tColon:
		return true
	}
	return false
}

func (p *syntaxExprParser) parseStatement() {
	if p.cur().t == tEOF {
		p.emit(SyntaxUnexpectedToken, p.eqOffset, "", "=", fmt.Sprintf("expected expression after '=' in statement %q", p.stmtID))
		return
	}
	p.expr(0)
	for p.cur().t != tEOF {
		tok := p.cur()
		if p.phase1DelimErrs[tok.start] {
			p.pos++
			continue
		}
		if tok.t == tColon {
			p.emit(SyntaxMismatchedDelimiter, tok.start, "", ":", fmt.Sprintf("unexpected ':' in statement %q", p.stmtID))
			p.pos++
			continue
		}
		if tok.t == tRParen || tok.t == tRBrack || tok.t == tRBrace {
			p.emit(SyntaxMismatchedDelimiter, tok.start, "", tokenDisplay(tok), fmt.Sprintf("unexpected closing %q in statement %q", tokenDisplay(tok), p.stmtID))
			p.pos++
			continue
		}
		disp := tokenDisplay(tok)
		p.emit(SyntaxUnexpectedToken, tok.start, "", disp, fmt.Sprintf("unexpected trailing token %s in statement %q", disp, p.stmtID))
		return
	}
}

func (p *syntaxExprParser) expr(minPrec int) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxExpressionDepth {
		p.pos = len(p.tokens)
		return
	}
	p.prefix()
	for infix[p.cur().t].prec > minPrec {
		p.infix()
	}
}

func (p *syntaxExprParser) prefix() {
	tok := p.cur()
	switch tok.t {
	case tStr, tNum, tTrue, tFalse, tNull:
		p.pos++
	case tLBrack:
		p.pos++
		p.list(tRBrack, false)
	case tLBrace:
		p.pos++
		p.object()
	case tStateVar:
		p.pos++
		if p.cur().t == tEquals {
			eqTok := p.cur()
			p.pos++
			if isExprTerminator(p.cur().t) {
				p.emit(SyntaxUnexpectedToken, eqTok.start, "", "=", "expected expression after '=' in state binding")
				return
			}
			p.expr(0)
		}
	case tType:
		if p.next() == tLParen && (!isBuiltin(tok.s) || tok.s == "Action") {
			p.pos += 2
			p.list(tRParen, true)
			return
		}
		p.pos++
	case tBuiltinCall:
		if p.next() == tLParen {
			p.pos += 2
			p.list(tRParen, true)
			return
		}
		p.pos++
	case tIdent:
		if p.next() == tLParen {
			if !p.templates[tok.s] {
				p.emit(
					SyntaxLowercaseCall,
					tok.start,
					"",
					tok.s,
					fmt.Sprintf("%s(...) is not a built-in function or component; OpenUI Lang does not support custom functions — inline the component directly", tok.s),
				)
			}
			p.pos += 2
			p.list(tRParen, true)
			return
		}
		p.pos++
	case tNot, tMinus:
		p.pos++
		if isExprTerminator(p.cur().t) {
			p.emit(SyntaxUnexpectedToken, tok.start, "", tokenDisplay(tok), fmt.Sprintf("expected expression after %q", tokenDisplay(tok)))
			return
		}
		p.expr(precUnary)
	case tLParen:
		p.pos++
		if p.cur().t == tRParen {
			p.emit(SyntaxUnexpectedToken, tok.start, "", "()", "empty parenthesized expression")
			p.pos++
			return
		}
		p.expr(0)
		if p.cur().t == tRParen {
			p.pos++
			return
		}
		if p.cur().t == tEOF {
			return
		}
		if p.cur().t == tColon {
			p.emit(SyntaxMismatchedDelimiter, p.cur().start, "", ":", "unexpected ':' inside parentheses")
			p.pos++
			return
		}
		if !p.phase1DelimErrs[p.cur().start] {
			disp := tokenDisplay(p.cur())
			p.emit(SyntaxUnexpectedToken, p.cur().start, "", disp, fmt.Sprintf("expected ')' before %s", disp))
		}
	default:
		if !p.phase1DelimErrs[tok.start] {
			if tok.t == tColon {
				p.emit(SyntaxMismatchedDelimiter, tok.start, "", ":", "unexpected ':'")
			} else if tok.t == tRParen || tok.t == tRBrack || tok.t == tRBrace {
				p.emit(SyntaxMismatchedDelimiter, tok.start, "", tokenDisplay(tok), fmt.Sprintf("unexpected closing %q", tokenDisplay(tok)))
			} else if tok.t != tEOF {
				disp := tokenDisplay(tok)
				p.emit(SyntaxUnexpectedToken, tok.start, "", disp, fmt.Sprintf("unexpected token %s", disp))
			}
		}
		if tok.t != tEOF {
			p.pos++
		}
	}
}

func (p *syntaxExprParser) list(end tokenKind, allowNamed bool) {
	for p.cur().t != end && p.cur().t != tEOF {
		startPos := p.pos
		if p.cur().t == tComma {
			p.emit(SyntaxUnexpectedToken, p.cur().start, "", ",", "unexpected empty argument before ','")
			p.pos++
			continue
		}
		if allowNamed && p.cur().t == tIdent && p.next() == tColon {
			colonTok := p.tokens[p.pos+1]
			p.pos += 2
			if p.cur().t == tComma || p.cur().t == end || p.cur().t == tEOF {
				p.emit(SyntaxUnexpectedToken, colonTok.start, "", ":", "expected value after ':' in named argument")
			} else {
				p.expr(0)
			}
		} else {
			p.expr(0)
		}
		if p.cur().t == tComma {
			p.pos++
			continue
		}
		if p.cur().t == end || p.cur().t == tEOF {
			break
		}
		if p.cur().t == tColon {
			p.emit(SyntaxMismatchedDelimiter, p.cur().start, "", ":", "unexpected ':'")
			p.pos++
			continue
		}
		if p.phase1DelimErrs[p.cur().start] {
			p.pos++
			continue
		}
		if isExprStart(p.cur().t) {
			disp := tokenDisplay(p.cur())
			p.emit(SyntaxMissingComma, p.cur().start, "", disp, fmt.Sprintf("missing ',' before %s", disp))
			continue
		}
		disp := tokenDisplay(p.cur())
		p.emit(SyntaxUnexpectedToken, p.cur().start, "", disp, fmt.Sprintf("unexpected token %s", disp))
		p.pos++
		if p.pos == startPos {
			p.pos++
		}
	}
	if p.cur().t == end {
		p.pos++
	}
}

func (p *syntaxExprParser) object() {
	for p.cur().t != tRBrace && p.cur().t != tEOF {
		startPos := p.pos
		if p.cur().t == tComma {
			p.emit(SyntaxUnexpectedToken, p.cur().start, "", ",", "unexpected ',' in object literal")
			p.pos++
			continue
		}
		if !isObjectKeyToken(p.cur().t) {
			if !p.phase1DelimErrs[p.cur().start] {
				disp := tokenDisplay(p.cur())
				p.emit(SyntaxUnexpectedToken, p.cur().start, "", disp, fmt.Sprintf("expected object key, got %s", disp))
			}
			p.pos++
			continue
		}
		p.pos++
		if p.cur().t != tColon {
			disp := tokenDisplay(p.cur())
			p.emit(SyntaxUnexpectedToken, p.cur().start, "", disp, fmt.Sprintf("expected ':' after object key, got %s", disp))
			continue
		}
		colonTok := p.cur()
		p.pos++
		if p.cur().t == tRBrace || p.cur().t == tComma || p.cur().t == tEOF {
			p.emit(SyntaxUnexpectedToken, colonTok.start, "", ":", "expected value after ':' in object literal")
		} else {
			p.expr(0)
		}
		if p.cur().t == tComma {
			p.pos++
			continue
		}
		if p.cur().t == tRBrace || p.cur().t == tEOF {
			break
		}
		if p.cur().t == tColon {
			p.emit(SyntaxMismatchedDelimiter, p.cur().start, "", ":", "unexpected ':' in object literal")
			p.pos++
			continue
		}
		if p.phase1DelimErrs[p.cur().start] {
			p.pos++
			continue
		}
		if isObjectKeyToken(p.cur().t) {
			disp := tokenDisplay(p.cur())
			p.emit(SyntaxMissingComma, p.cur().start, "", disp, fmt.Sprintf("missing ',' before %s in object literal", disp))
			continue
		}
		disp := tokenDisplay(p.cur())
		p.emit(SyntaxUnexpectedToken, p.cur().start, "", disp, fmt.Sprintf("unexpected token %s in object literal", disp))
		p.pos++
		if p.pos == startPos {
			p.pos++
		}
	}
	if p.cur().t == tRBrace {
		p.pos++
	}
}

func (p *syntaxExprParser) infix() {
	opTok := p.cur()
	rule := infix[opTok.t]
	p.pos++
	switch rule.op {
	case "?":
		if p.cur().t == tColon || p.cur().t == tEOF {
			p.emit(SyntaxUnexpectedToken, opTok.start, "", "?", "expected expression after '?' in ternary")
		} else {
			p.expr(0)
		}
		if p.cur().t != tColon {
			disp := tokenDisplay(p.cur())
			p.emit(SyntaxUnexpectedToken, p.cur().start, "", disp, "expected ':' in ternary expression")
			return
		}
		colonTok := p.cur()
		p.pos++
		if isExprTerminator(p.cur().t) {
			p.emit(SyntaxUnexpectedToken, colonTok.start, "", ":", "expected expression after ':' in ternary")
			return
		}
		p.expr(0)
	case ".":
		if !isObjectKeyToken(p.cur().t) {
			disp := tokenDisplay(p.cur())
			p.emit(SyntaxUnexpectedToken, p.cur().start, "", disp, fmt.Sprintf("expected property name after '.', got %s", disp))
			return
		}
		p.pos++
	case "[":
		if p.cur().t == tRBrack {
			p.emit(SyntaxUnexpectedToken, opTok.start, "", "[]", "empty index expression")
			p.pos++
			return
		}
		p.expr(0)
		if p.cur().t == tRBrack {
			p.pos++
			return
		}
		if p.cur().t != tEOF && !p.phase1DelimErrs[p.cur().start] {
			disp := tokenDisplay(p.cur())
			p.emit(SyntaxUnexpectedToken, p.cur().start, "", disp, fmt.Sprintf("expected ']' before %s", disp))
		}
	default:
		if isExprTerminator(p.cur().t) {
			p.emit(SyntaxUnexpectedToken, opTok.start, "", rule.op, fmt.Sprintf("expected right-hand operand after %q", rule.op))
			return
		}
		p.expr(rule.prec)
	}
}
