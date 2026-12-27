package openuilang

import (
	"fmt"
	"math"
	"strings"
)

const (
	maxStateIDRunes      = 36
	maxNestedPathSteps   = 4
	maxStateMessageRunes = 320
)

type StateIssue struct {
	StatementID string
	Batch       int
	Component   int
	Message     string
}

type effectiveState struct {
	raw       rawStatement
	batch     int
	component int
}

type nestStep struct {
	kind  string
	index int
}

func isNullDeleteTokens(tokens []token) bool {
	return len(tokens) == 1 && tokens[0].t == tNull
}

func LintStateDeclarations(batches ...[]string) []StateIssue {
	var order []string
	var seenOrder map[string]struct{}
	var effective map[string]effectiveState
	for batchIdx, batch := range batches {
		joined := strings.Join(batch, "\n")
		stripped := stripFences(joined)
		exactOffsets := stripped == joined && len(batch) > 0
		compIdx, nextStart := 0, 0
		if exactOffsets {
			nextStart = len(batch[0]) + 1
		}
		for _, raw := range splitStatementsAll(tokenize(stripped), true) {
			if raw.idKind != tStateVar {
				continue
			}
			if batchIdx > 0 && isNullDeleteTokens(raw.tokens) {
				delete(effective, raw.id)
				continue
			}
			if effective == nil {
				seenOrder = map[string]struct{}{}
				effective = map[string]effectiveState{}
			}
			if _, ok := seenOrder[raw.id]; !ok {
				seenOrder[raw.id] = struct{}{}
				order = append(order, raw.id)
			}
			comp := -1
			if exactOffsets {
				for compIdx+1 < len(batch) && nextStart <= raw.start {
					compIdx++
					nextStart += len(batch[compIdx]) + 1
				}
				comp = compIdx
			}
			effective[raw.id] = effectiveState{raw: raw, batch: batchIdx, component: comp}
		}
	}
	var issues []StateIssue
	for _, id := range order {
		entry, ok := effective[id]
		if !ok {
			continue
		}
		if issue, bad := lintStateStatement(entry); bad {
			issues = append(issues, issue)
		}
	}
	return issues
}

func lintStateStatement(entry effectiveState) (StateIssue, bool) {
	if len(entry.raw.tokens) == 0 {
		return stateDeclIssue(entry, nil, "a missing literal value"), true
	}
	checker := &literalChecker{tokens: entry.raw.tokens}
	steps, detail, ok := checker.checkValue(nil)
	if !ok {
		return stateDeclIssue(entry, steps, detail), true
	}
	if checker.pos < len(checker.tokens) {
		return stateDeclIssue(entry, nil, describeTrailing(checker.tokens, checker.pos)), true
	}
	return StateIssue{}, false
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

func (c *literalChecker) checkValue(steps []nestStep) ([]nestStep, string, bool) {
	if c.depth > maxExpressionDepth {
		return steps, "a value exceeding maximum nesting depth", false
	}
	tok := c.cur()
	switch tok.t {
	case tStr:
		if tok.unterminated {
			return steps, "an unterminated string literal", false
		}
		c.pos++
		return nil, "", true
	case tTrue, tFalse, tNull:
		c.pos++
		return nil, "", true
	case tNum:
		if math.IsNaN(tok.n) || math.IsInf(tok.n, 0) {
			return steps, "a non-finite number", false
		}
		c.pos++
		return nil, "", true
	case tMinus:
		next := c.peek(1)
		if next.t == tNum {
			if math.IsNaN(next.n) || math.IsInf(next.n, 0) {
				return steps, "a non-finite number", false
			}
			if math.Signbit(next.n) {
				return steps, "a unary expression", false
			}
			c.pos += 2
			return nil, "", true
		}
		return steps, describeNonLiteral(c.tokens[c.pos:]), false
	case tLBrack:
		return c.checkArray(steps)
	case tLBrace:
		return c.checkObject(steps)
	default:
		return steps, describeNonLiteral(c.tokens[c.pos:]), false
	}
}

func (c *literalChecker) checkArray(steps []nestStep) ([]nestStep, string, bool) {
	c.pos++
	c.depth++
	defer func() { c.depth-- }()
	idx := 0
	for c.cur().t != tRBrack && c.cur().t != tEOF {
		elemSteps := append(steps[:len(steps):len(steps)], nestStep{kind: "list", index: idx})
		elemStart := c.pos
		if c.cur().t == tComma {
			return elemSteps, "an empty list element", false
		}
		badSteps, detail, ok := c.checkValue(elemSteps)
		if !ok {
			return badSteps, detail, false
		}
		idx++
		switch c.cur().t {
		case tComma:
			c.pos++
		case tRBrack:
		case tEOF:
			return steps, `an unclosed "["`, false
		default:
			return elemSteps, describeTrailingInContainer(c.tokens[elemStart:], c.pos-elemStart, `"," or "]"`), false
		}
	}
	if c.cur().t != tRBrack {
		return steps, `an unclosed "["`, false
	}
	c.pos++
	return nil, "", true
}

func (c *literalChecker) checkObject(steps []nestStep) ([]nestStep, string, bool) {
	c.pos++
	c.depth++
	defer func() { c.depth-- }()
	idx := 0
	for c.cur().t != tRBrace && c.cur().t != tEOF {
		entrySteps := append(steps[:len(steps):len(steps)], nestStep{kind: "object", index: idx})
		keyTok := c.cur()
		switch keyTok.t {
		case tIdent, tType:
		case tStr:
			if keyTok.unterminated {
				return entrySteps, "an unterminated object key string", false
			}
		case tNum:
			if math.IsNaN(keyTok.n) || math.IsInf(keyTok.n, 0) {
				return entrySteps, "a non-finite numeric object key", false
			}
		default:
			return entrySteps, "an invalid object key", false
		}
		c.pos++
		if c.cur().t != tColon {
			return entrySteps, `missing ":" after object key`, false
		}
		c.pos++
		if c.cur().t == tRBrace || c.cur().t == tComma || c.cur().t == tEOF {
			return entrySteps, "a missing object property value", false
		}
		valStart := c.pos
		badSteps, detail, ok := c.checkValue(entrySteps)
		if !ok {
			return badSteps, detail, false
		}
		idx++
		switch c.cur().t {
		case tComma:
			c.pos++
		case tRBrace:
		case tEOF:
			return steps, `an unclosed "{"`, false
		default:
			return entrySteps, describeTrailingInContainer(c.tokens[valStart:], c.pos-valStart, `"," or "}"`), false
		}
	}
	if c.cur().t != tRBrace {
		return steps, `an unclosed "{"`, false
	}
	c.pos++
	return nil, "", true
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
		return `an unsupported unary "+" expression`
	}
	switch parseExpression(tokens).k {
	case kStateRef:
		return "a state reference"
	case kRef:
		if tokens[0].t == tBuiltinCall {
			return "a function reference"
		}
		return "a reference"
	case kComp:
		if tokens[0].t == tBuiltinCall {
			return "a function call"
		}
		return "a component call"
	case kBinOp:
		return "a binary expression"
	case kUnaryOp:
		return "a unary expression"
	case kTernary:
		return "a ternary expression"
	case kMember:
		return "a member access"
	case kIndex:
		return "an index expression"
	case kAssign:
		return "an assignment expression"
	default:
		if tokens[0].t == tLParen {
			return "a parenthesized expression"
		}
		return "a non-literal expression"
	}
}

func clipUTF8(s string, maxRunes int) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}

func formatNestSteps(steps []nestStep) string {
	if len(steps) == 0 {
		return ""
	}
	limit := min(len(steps), maxNestedPathSteps)
	parts := make([]string, limit)
	for i := 0; i < limit; i++ {
		parts[i] = fmt.Sprintf("%s[%d]", steps[i].kind, steps[i].index)
	}
	joined := strings.Join(parts, "/")
	if len(steps) > maxNestedPathSteps {
		return fmt.Sprintf("depth %d (%s/…)", len(steps), joined)
	}
	return joined
}

func stateDeclIssue(entry effectiveState, steps []nestStep, detail string) StateIssue {
	idLabel := clipUTF8(entry.raw.id, maxStateIDRunes)
	plain := clipUTF8(strings.TrimPrefix(entry.raw.id, "$"), maxStateIDRunes)
	loc := fmt.Sprintf("State declaration %q", idLabel)
	if nest := formatNestSteps(steps); nest != "" {
		loc += " at " + nest
	}
	msg := fmt.Sprintf(
		"%s must be a literal, not %s; use a literal default or a regular statement without \"$\" (%s = ...)",
		loc, detail, plain,
	)
	return StateIssue{
		StatementID: idLabel,
		Batch:       entry.batch,
		Component:   entry.component,
		Message:     clipUTF8(msg, maxStateMessageRunes),
	}
}
