package openuilang

import (
	"regexp"
	"strings"
)

type Stream struct {
	lib          *Library
	buf          string
	cleaned      string
	completedEnd int
	completed    *statementSet
	count        int
}

func (l *Library) NewStream() *Stream {
	return &Stream{lib: l, completed: newStatementSet()}
}

func (s *Stream) Push(chunk string) *Program {
	s.buf += chunk
	return s.result()
}

func (s *Stream) Finish() *Program { return s.lib.Parse(s.buf) }

func (s *Stream) refresh() {
	next := preprocessWith(s.buf, s.lib.templates)
	if !strings.HasPrefix(next, s.cleaned[:s.completedEnd]) {
		s.completedEnd, s.count = 0, 0
		s.completed = newStatementSet()
	}
	s.cleaned = next
}

func (s *Stream) scanCompleted() int {
	depth, ternary := 0, 0
	var inStr byte
	esc := false
	start := s.completedEnd
	text := s.cleaned
	for i := s.completedEnd; i < len(text); i++ {
		c := text[i]
		switch {
		case esc:
			esc = false
		case c == '\\' && inStr != 0:
			esc = true
		case inStr != 0:
			if c == inStr {
				inStr = 0
			}
		case c == '"' || c == '\'':
			inStr = c
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth = max(0, depth-1)
		case c == '?' && depth == 0:
			ternary++
		case c == ':' && depth == 0 && ternary > 0:
			ternary--
		case c == '\n' && depth <= 0 && ternary <= 0:
			peek := i + 1
			for peek < len(text) && strings.IndexByte(" \t\r\n", text[peek]) >= 0 {
				peek++
			}
			if peek < len(text) && text[peek] == '?' {
				continue
			}
			if statement := strings.TrimSpace(text[start:i]); statement != "" {
				s.count += parseStatements(statement, s.completed, s.lib.namedArgs, s.lib.templates)
			}
			start, s.completedEnd = i+1, i+1
		}
	}
	return start
}

var trailingState = regexp.MustCompile(`\$\w+$`)

func (s *Stream) result() (program *Program) {
	defer func() {
		if recover() != nil {
			program = s.lib.emptyProgram(false)
			program.Errors = []Error{{Source: "parser", Code: "parse-exception", Message: "the parser failed"}}
		}
	}()
	s.refresh()
	pending := strings.TrimSpace(s.cleaned[s.scanCompleted():])
	closed, incomplete := autoClose(pending)
	var raws []rawStatement
	if pending != "" {
		raws = splitStatementsAllWith(tokenize(closed), false, s.lib.templates)
	}
	if len(raws) == 0 {
		if s.count == 0 {
			prog := s.lib.emptyProgram(pending == "" || incomplete)
			prog.source = s.buf
			return prog
		}
		prog := s.lib.build(s.completed.clone(), incomplete, nil)
		prog.source = s.buf
		return prog
	}
	all := s.completed.clone()
	partial := &partialRef{pending: map[*statement]bool{}}
	for _, raw := range raws {
		if _, done := s.completed.byID[raw.id]; done && incomplete {
			continue
		}
		stmt := classify(raw, parseExpressionWithOptions(raw.tokens, s.lib.namedArgs, s.lib.templates))
		all.set(stmt)
		partial.pending[stmt] = true
	}
	if tail := trailingState.FindString(s.buf); tail != "" && strings.HasSuffix(pending, tail) {
		before := pending[:len(pending)-len(tail)]
		earlier := false
		for at := strings.Index(before, tail); at >= 0; {
			end := at + len(tail)
			if end >= len(before) || !isWord(before[end]) {
				earlier = true
				break
			}
			next := strings.Index(before[end:], tail)
			if next < 0 {
				break
			}
			at = end + next
		}
		if !earlier {
			partial.name = tail
		}
	}
	prog := s.lib.build(all, incomplete, partial)
	prog.source = s.buf
	return prog
}

type sourceStatement struct {
	id         string
	isTemplate bool
	params     []string
	expr       *node
	raw        string
}

func sourceStatements(input string) []sourceStatement {
	var out []sourceStatement
	for _, raw := range splitStatementsAllWith(tokenize(input), false, true) {
		end := raw.end
		if end < 0 || end > len(input) {
			end = len(input)
		}
		out = append(out, sourceStatement{
			id:         raw.id,
			isTemplate: raw.isTemplate,
			params:     raw.params,
			expr:       parseExpressionWithOptions(raw.tokens, true, true),
			raw:        strings.TrimRight(input[raw.start:end], " \t\r\n\v\f"),
		})
	}
	return out
}

func Names(text string) []string {
	var names []string
	for _, stmt := range sourceStatements(stripFences(text)) {
		names = append(names, stmt.id)
	}
	return names
}

func RawStatements(text string) map[string]string {
	out := map[string]string{}
	for _, stmt := range sourceStatements(stripFences(text)) {
		out[stmt.id] = stmt.raw
	}
	return out
}

type CallStrings struct {
	Statement string
	Strings   []string
	Literal   bool
}

func StatementRefs(text string) map[string][]string {
	out := map[string][]string{}
	stmts := sourceStatements(stripFences(text))
	templateIDs := map[string]bool{}
	for _, stmt := range stmts {
		if stmt.isTemplate {
			templateIDs[stmt.id] = true
		}
	}
	for _, stmt := range stmts {
		var refs []string
		seen := map[string]bool{}
		var params map[string]bool
		if len(stmt.params) > 0 {
			params = make(map[string]bool, len(stmt.params))
			for _, p := range stmt.params {
				params[p] = true
			}
		}
		walkAST(stmt.expr, func(n *node) {
			var name string
			switch n.k {
			case kRef:
				if params[n.name] {
					return
				}
				name = n.name
			case kTemplateCall:
				name = n.name
			case kComp:
				if !n.fn && templateIDs[n.name] {
					name = n.name
				}
			}
			if name == "" || seen[name] {
				return
			}
			seen[name] = true
			refs = append(refs, name)
		})
		out[stmt.id] = refs
	}
	return out
}

func componentFirstParam(component string) string {
	switch component {
	case "Source":
		return "sources"
	case "Col", "Row", "Box", "Grid", "Card", "Svg", "G", "Carousel", "Pressable", "Form":
		return "children"
	case "Title", "Text", "Caption", "Label", "Badge", "Link", "Markdown", "Quote", "SvgText":
		return "text"
	case "Button":
		return "label"
	case "IconButton":
		return "icon"
	case "Icon":
		return "name"
	case "Image":
		return "src"
	case "Code":
		return "code"
	case "Table":
		return "columns"
	case "Chart":
		return "type"
	case "List":
		return "items"
	case "ListItem":
		return "title"
	}
	return ""
}

func firstArgTarget(call *node, firstParam string) *node {
	if call == nil || len(call.args) == 0 {
		return nil
	}
	if firstParam != "" {
		if call.args[0] != nil && call.args[0].k != kNamedArg {
			return call.args[0]
		}
		for _, arg := range call.args {
			if arg != nil && arg.k == kNamedArg && arg.name == firstParam {
				return arg.a
			}
		}
		return nil
	}
	if call.args[0] != nil && call.args[0].k == kNamedArg {
		return call.args[0].a
	}
	return call.args[0]
}

func FirstArgumentStrings(text, component string) []CallStrings {
	var calls []CallStrings
	firstParam := componentFirstParam(component)
	for _, stmt := range sourceStatements(stripFences(text)) {
		walkAST(stmt.expr, func(call *node) {
			if call.k != kComp || call.name != component {
				return
			}
			first := CallStrings{Statement: stmt.id, Literal: true}
			walkAST(firstArgTarget(call, firstParam), func(n *node) {
				switch n.k {
				case kStr:
					first.Strings = append(first.Strings, n.str)
				case kArr, kNamedArg:
				default:
					first.Literal = false
				}
			})
			calls = append(calls, first)
		})
	}
	return calls
}

func Merge(existing, patch string) string { return merge(existing, patch, true) }

func Overlay(existing, patch string) string { return merge(existing, patch, false) }

func merge(existing, patch string, prune bool) string {
	current, changes := sourceStatements(existing), sourceStatements(stripFences(patch))
	if len(current) == 0 {
		lines := make([]string, len(changes))
		for i, stmt := range changes {
			lines[i] = stmt.raw
		}
		return strings.Join(lines, "\n")
	}
	if len(changes) == 0 {
		return existing
	}
	merged := map[string]sourceStatement{}
	var order []string
	remove := func(id string) {
		delete(merged, id)
		for i, existing := range order {
			if existing == id {
				order = append(order[:i:i], order[i+1:]...)
				return
			}
		}
	}
	set := func(stmt sourceStatement) {
		if _, ok := merged[stmt.id]; !ok {
			order = append(order, stmt.id)
		}
		merged[stmt.id] = stmt
	}
	for _, stmt := range current {
		set(stmt)
	}
	for _, stmt := range changes {
		if stmt.expr.k == kNull {
			remove(stmt.id)
		} else {
			set(stmt)
		}
	}
	if root, ok := merged["root"]; ok && prune {
		reachable := map[string]bool{"root": true}
		queue := []sourceStatement{root}
		for len(queue) > 0 {
			cur := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			var params map[string]bool
			if len(cur.params) > 0 {
				params = make(map[string]bool, len(cur.params))
				for _, p := range cur.params {
					params[p] = true
				}
			}
			walkAST(cur.expr, func(n *node) {
				var name string
				switch n.k {
				case kRef:
					if params[n.name] {
						return
					}
					name = n.name
				case kTemplateCall:
					name = n.name
				case kComp:
					if !n.fn {
						if target, ok := merged[n.name]; ok && target.isTemplate {
							name = n.name
						}
					}
				}
				if name == "" || reachable[name] {
					return
				}
				if target, ok := merged[name]; ok {
					reachable[name] = true
					queue = append(queue, target)
				}
			})
		}
		for _, id := range append([]string(nil), order...) {
			if !reachable[id] && !strings.HasPrefix(id, "$") {
				remove(id)
			}
		}
	}
	lines := make([]string, len(order))
	for i, id := range order {
		lines[i] = merged[id].raw
	}
	return strings.Join(lines, "\n")
}
