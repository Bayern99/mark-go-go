package openuilang

import (
	"fmt"
	"math"
	"strings"
)

type StateDeclAction struct {
	ID     string
	Delete bool
}

func isNullDeleteTokens(tokens []token) bool {
	return len(tokens) == 1 && tokens[0].t == tNull
}

func StateDeclarationActions(text string) []StateDeclAction {
	var out []StateDeclAction
	for _, raw := range splitStatementsAll(tokenize(stripFences(text)), true) {
		if raw.idKind != tStateVar {
			continue
		}
		out = append(out, StateDeclAction{
			ID:     raw.id,
			Delete: isNullDeleteTokens(raw.tokens),
		})
	}
	return out
}

func LintStateDeclarations(text string) []Error {
	return LintStateDeclarationsBatches([]string{text})
}

func LintStateDeclarationsBatches(batches []string) []Error {
	var order []string
	seenOrder := map[string]bool{}
	effective := map[string]rawStatement{}
	for batchIdx, batch := range batches {
		for _, raw := range splitStatementsAll(tokenize(stripFences(batch)), true) {
			if raw.idKind != tStateVar {
				continue
			}
			if batchIdx > 0 && isNullDeleteTokens(raw.tokens) {
				delete(effective, raw.id)
				continue
			}
			if !seenOrder[raw.id] {
				seenOrder[raw.id] = true
				order = append(order, raw.id)
			}
			effective[raw.id] = raw
		}
	}
	var issues []Error
	for _, id := range order {
		raw, ok := effective[id]
		if !ok {
			continue
		}
		if err, bad := lintStateStatement(raw); bad {
			issues = append(issues, err)
		}
	}
	return issues
}

func lintStateStatement(raw rawStatement) (Error, bool) {
	if len(raw.tokens) == 0 {
		return stateDeclError(raw.id, "", "a missing literal value"), true
	}
	checker := &literalChecker{tokens: raw.tokens}
	path, detail, ok := checker.checkValue("")
	if !ok {
		return stateDeclError(raw.id, path, detail), true
	}
	if checker.pos < len(checker.tokens) {
		return stateDeclError(raw.id, "", describeTrailing(checker.tokens, checker.pos)), true
	}
	return Error{}, false
}

type literalChecker struct {
	tokens []token
	pos    int
	depth  int
}

func (c *literalChecker) cur() token {
	if c.pos < len(c.tokens) {
		return c.tokens[c.pos]
	}
	return token{t: tEOF}
}

func (c *literalChecker) peek(offset int) token {
	idx := c.pos + offset
	if idx >= 0 && idx < len(c.tokens) {
		return c.tokens[idx]
	}
	return token{t: tEOF}
}

func (c *literalChecker) checkValue(path string) (string, string, bool) {
	if c.depth > maxExpressionDepth {
		return path, "a value exceeding maximum nesting depth", false
	}
	tok := c.cur()
	switch tok.t {
	case tStr:
		if tok.unterminated {
			return path, "an unterminated string literal", false
		}
		c.pos++
		return "", "", true
	case tTrue, tFalse, tNull:
		c.pos++
		return "", "", true
	case tNum:
		if math.IsNaN(tok.n) || math.IsInf(tok.n, 0) {
			return path, "a non-finite number", false
		}
		c.pos++
		return "", "", true
	case tMinus:
		next := c.peek(1)
		if next.t == tNum {
			if math.IsNaN(next.n) || math.IsInf(next.n, 0) {
				return path, "a non-finite number", false
			}
			if math.Signbit(next.n) {
				return path, `a unary expression ("-")`, false
			}
			c.pos += 2
			return "", "", true
		}
		return path, describeNonLiteral(c.tokens[c.pos:]), false
	case tLBrack:
		return c.checkArray(path)
	case tLBrace:
		return c.checkObject(path)
	default:
		return path, describeNonLiteral(c.tokens[c.pos:]), false
	}
}

func (c *literalChecker) checkArray(path string) (string, string, bool) {
	c.pos++
	c.depth++
	defer func() { c.depth-- }()
	idx := 0
	for c.cur().t != tRBrack && c.cur().t != tEOF {
		elemPath := fmt.Sprintf("%s/%d", path, idx)
		elemStart := c.pos
		if c.cur().t == tComma {
			return elemPath, "an empty list element", false
		}
		p, detail, ok := c.checkValue(elemPath)
		if !ok {
			return p, detail, false
		}
		idx++
		switch c.cur().t {
		case tComma:
			c.pos++
		case tRBrack:
		case tEOF:
			return path, `an unclosed "["`, false
		default:
			return elemPath, describeTrailingInContainer(c.tokens[elemStart:], c.pos-elemStart, `"," or "]"`), false
		}
	}
	if c.cur().t != tRBrack {
		return path, `an unclosed "["`, false
	}
	c.pos++
	return "", "", true
}

func (c *literalChecker) checkObject(path string) (string, string, bool) {
	c.pos++
	c.depth++
	defer func() { c.depth-- }()
	for c.cur().t != tRBrace && c.cur().t != tEOF {
		keyTok := c.cur()
		var key string
		switch keyTok.t {
		case tIdent, tType:
			key = keyTok.s
		case tStr:
			if keyTok.unterminated {
				return path, "an unterminated object key string", false
			}
			key = keyTok.s
		case tNum:
			if math.IsNaN(keyTok.n) || math.IsInf(keyTok.n, 0) {
				return path, "a non-finite numeric object key", false
			}
			key = numberString(keyTok.n)
		default:
			return path, "an invalid object key", false
		}
		c.pos++
		valPath := path + "/" + key
		if c.cur().t != tColon {
			return valPath, `missing ":" after object key`, false
		}
		c.pos++
		if c.cur().t == tRBrace || c.cur().t == tComma || c.cur().t == tEOF {
			return valPath, "a missing object property value", false
		}
		valStart := c.pos
		p, detail, ok := c.checkValue(valPath)
		if !ok {
			return p, detail, false
		}
		switch c.cur().t {
		case tComma:
			c.pos++
		case tRBrace:
		case tEOF:
			return path, `an unclosed "{"`, false
		default:
			return valPath, describeTrailingInContainer(c.tokens[valStart:], c.pos-valStart, `"," or "}"`), false
		}
	}
	if c.cur().t != tRBrace {
		return path, `an unclosed "{"`, false
	}
	c.pos++
	return "", "", true
}

func describeTrailing(tokens []token, at int) string {
	if at < len(tokens) && infix[tokens[at].t].prec > 0 {
		return describeNonLiteral(tokens)
	}
	return "unexpected trailing tokens after literal"
}

func describeTrailingInContainer(slice []token, at int, expected string) string {
	if at < len(slice) && infix[slice[at].t].prec > 0 {
		return describeNonLiteral(slice)
	}
	return fmt.Sprintf("unexpected token after literal (expected %s)", expected)
}

func describeNonLiteral(tokens []token) string {
	if len(tokens) == 0 {
		return "a missing literal value"
	}
	if tokens[0].t == tPlus {
		return `an unsupported "+" expression`
	}
	expr := parseExpression(tokens)
	switch expr.k {
	case kStateRef:
		return fmt.Sprintf("a state reference (%q)", expr.name)
	case kRef:
		if tokens[0].t == tBuiltinCall {
			return fmt.Sprintf("a function reference (\"@%s\")", expr.name)
		}
		return fmt.Sprintf("a reference (%q)", expr.name)
	case kComp:
		if tokens[0].t == tBuiltinCall {
			return fmt.Sprintf("a call (\"@%s(...)\")", expr.name)
		}
		return fmt.Sprintf("a call (%q)", expr.name+"(...)")
	case kBinOp:
		return fmt.Sprintf("a binary expression (%q)", expr.name)
	case kUnaryOp:
		return fmt.Sprintf("a unary expression (%q)", expr.name)
	case kTernary:
		return "a ternary expression"
	case kMember:
		return fmt.Sprintf("a member access (\".%s\")", expr.name)
	case kIndex:
		return "an index expression"
	case kAssign:
		return fmt.Sprintf("an assignment (%q)", expr.name+" = ...")
	default:
		if tokens[0].t == tLParen {
			return "a parenthesized expression"
		}
		return "a non-literal expression"
	}
}

func stateDeclError(id, path, detail string) Error {
	loc := fmt.Sprintf("State declaration %q", id)
	if path != "" {
		loc += " at " + path
	}
	plain := strings.TrimPrefix(id, "$")
	msg := fmt.Sprintf(
		"%s must initialize with a literal (string, signed finite number, boolean, null, or nested list/object of literals), not %s; use a literal default for %q or move derived expressions to a regular statement such as %s = ...",
		loc, detail, id, plain,
	)
	return Error{
		Source:      "lint",
		Code:        "invalid-state-default",
		Path:        path,
		StatementID: id,
		Message:     msg,
	}
}
