package genui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

const (
	maxLocalDelimDepth             = 3
	maxLocalDelimNeighborsPerNode  = 24
	maxLocalDelimNextFrontierNodes = 64
	maxLocalDelimValidations       = 48
)

type localDelimMsgTarget struct {
	msgIdx int
	opKey  string
	text   string
}

type localDelimNeighbor struct {
	text   string
	change CanonicalChange
}

type localDelimSearchNode struct {
	texts   []string
	changes []CanonicalChange
}

type localDelimPassingResult struct {
	data    []byte
	a2ui    json.RawMessage
	changes []CanonicalChange
}

func isLocalDelimOpener(s string) bool {
	return s == "(" || s == "[" || s == "{"
}

func localDelimiterIssues(src string) ([]openuilang.SyntaxIssue, bool) {
	if strings.TrimSpace(src) == "" || strings.Contains(src, "```") {
		return nil, false
	}
	issues := openuilang.CheckSyntax(src)
	hasDelim := false
	for _, iss := range issues {
		switch iss.Kind {
		case openuilang.SyntaxUnclosedDelimiter:
			if !isLocalDelimOpener(iss.Opener) {
				return nil, false
			}
			hasDelim = true
		case openuilang.SyntaxMismatchedDelimiter:
			if !isCanonCloserTokenText(iss.Token) {
				return nil, false
			}
			hasDelim = true
		case openuilang.SyntaxSwallowedStatement:
		default:
			return nil, false
		}
	}
	if !hasDelim {
		return nil, false
	}
	return issues, true
}

func advanceLocalOpenStack(stack []byte, tok canonicalToken) []byte {
	switch tok.kind {
	case cTokLParen, cTokLBrack, cTokLBrace:
		return append(stack, tok.text[0])
	case cTokRParen, cTokRBrack, cTokRBrace:
		if len(stack) > 0 && matchingOpener(tok.text[0]) == stack[len(stack)-1] {
			return stack[:len(stack)-1]
		}
	}
	return stack
}

func localClosersForStack(stack []byte) string {
	var b strings.Builder
	for i := len(stack) - 1; i >= 0; i-- {
		if cl := matchingCloser(stack[i]); cl != 0 {
			b.WriteByte(cl)
		}
	}
	return b.String()
}

func proposeLocalDelimiterNeighbors(src string) []localDelimNeighbor {
	issues, ok := localDelimiterIssues(src)
	if !ok {
		return nil
	}
	lines := splitCanonicalLines(src)
	nonNL := nonNewlineCanonicalTokens(src)
	seen := map[string]bool{}
	var out []localDelimNeighbor
	add := func(next string, ch CanonicalChange) {
		if next == src || seen[next] || len(out) >= maxLocalDelimNeighborsPerNode {
			return
		}
		seen[next] = true
		out = append(out, localDelimNeighbor{text: next, change: ch})
	}

	for _, iss := range issues {
		if iss.Kind != openuilang.SyntaxMismatchedDelimiter {
			continue
		}
		idx, found := findCanonicalTokenAtIssue(src, lines, nonNL, iss)
		if !found {
			continue
		}
		tok := nonNL[idx]
		if idx+1 < len(nonNL) && isCanonCloserKind(nonNL[idx+1].kind) && nonNL[idx+1].text != tok.text {
			other := nonNL[idx+1]
			add(src[:tok.start]+other.text+src[tok.end:other.start]+tok.text+src[other.end:], CanonicalChange{
				Kind:        "mismatched-delim-fix",
				StatementID: iss.StatementID,
				Line:        iss.Line,
				Description: fmt.Sprintf("Transposed mismatched closing delimiters %q.", tok.text+other.text),
			})
		}
		if idx-1 >= 0 && isCanonCloserKind(nonNL[idx-1].kind) && nonNL[idx-1].text != tok.text {
			other := nonNL[idx-1]
			add(src[:other.start]+tok.text+src[other.end:tok.start]+other.text+src[tok.end:], CanonicalChange{
				Kind:        "mismatched-delim-fix",
				StatementID: iss.StatementID,
				Line:        iss.Line,
				Description: fmt.Sprintf("Transposed mismatched closing delimiters %q.", other.text+tok.text),
			})
		}
		var stack []byte
		for _, prev := range nonNL[:idx] {
			stack = advanceLocalOpenStack(stack, prev)
		}
		if len(stack) > 0 {
			want := string(matchingCloser(stack[len(stack)-1]))
			if want != tok.text {
				add(src[:tok.start]+want+src[tok.end:], CanonicalChange{
					Kind:        "mismatched-delim-fix",
					StatementID: iss.StatementID,
					Line:        iss.Line,
					Description: fmt.Sprintf("Replaced mismatched %q with %q for %q.", tok.text, want, iss.Opener),
				})
			}
		}
		wantOpen := matchingOpener(tok.text[0])
		matchIdx := -1
		for k := len(stack) - 1; k >= 0; k-- {
			if stack[k] == wantOpen {
				matchIdx = k
				break
			}
		}
		if matchIdx >= 0 && matchIdx < len(stack)-1 {
			closers := localClosersForStack(stack[matchIdx+1:])
			if closers != "" {
				add(src[:tok.start]+closers+src[tok.start:], CanonicalChange{
					Kind:        "mismatched-delim-fix",
					StatementID: iss.StatementID,
					Line:        iss.Line,
					Description: fmt.Sprintf("Inserted missing closing %q before mismatched %q.", closers, tok.text),
				})
			}
		}
	}

	unclosedLines := map[int]bool{}
	for _, iss := range issues {
		if iss.Kind == openuilang.SyntaxUnclosedDelimiter {
			unclosedLines[iss.Line] = true
		}
	}

	type lineSite struct {
		line     int
		insertAt int
		closers  string
	}
	var sites []lineSite
	var stack []byte
	tokIdx := 0
	lastCodeSite := -1
	for li, ln := range lines {
		lastEnd := -1
		for tokIdx < len(nonNL) && nonNL[tokIdx].start < ln.end {
			tok := nonNL[tokIdx]
			if tok.end <= ln.end {
				stack = advanceLocalOpenStack(stack, tok)
				lastEnd = tok.end
			}
			tokIdx++
		}
		if len(stack) > 0 && lastEnd >= 0 {
			closers := localClosersForStack(stack)
			if closers != "" {
				sites = append(sites, lineSite{line: li + 1, insertAt: lastEnd, closers: closers})
				lastCodeSite = len(sites) - 1
			}
		}
	}
	for i, site := range sites {
		nextLineStartsStmt := false
		for j := site.line; j < len(lines); j++ {
			nt := lines[j]
			if isCanonBlankOrComment(nt.text) {
				continue
			}
			_, isAssign := parseCanonAssignHead(nt.text)
			nextLineStartsStmt = isAssign
			break
		}
		if i == lastCodeSite || nextLineStartsStmt || unclosedLines[site.line] {
			add(src[:site.insertAt]+site.closers+src[site.insertAt:], CanonicalChange{
				Kind:        "eol-close-delimiter",
				Line:        site.line,
				Description: fmt.Sprintf("Appended missing closing %q.", site.closers),
			})
		}
	}
	return out
}

func localDelimiterMessages(data []byte) (map[string]json.RawMessage, []json.RawMessage, []localDelimMsgTarget, bool) {
	if len(data) == 0 || len(data) > maxCanonicalBytes {
		return nil, nil, nil, false
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil || top == nil {
		return nil, nil, nil, false
	}
	rawA2UI, ok := top["a2ui"]
	if !ok {
		return nil, nil, nil, false
	}
	var messages []json.RawMessage
	if err := json.Unmarshal(rawA2UI, &messages); err != nil || len(messages) == 0 {
		return nil, nil, nil, false
	}
	var targets []localDelimMsgTarget
	hasStringComps := false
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
		var comps []string
		if err := json.Unmarshal(op["components"], &comps); err != nil || len(comps) == 0 {
			continue
		}
		hasStringComps = true
		joined := strings.Join(comps, "\n")
		if _, hasDelim := localDelimiterIssues(joined); hasDelim {
			targets = append(targets, localDelimMsgTarget{msgIdx: idx, opKey: opKey, text: joined})
		}
	}
	if !hasStringComps || len(targets) == 0 {
		return nil, nil, nil, false
	}
	return top, messages, targets, true
}

func buildLocalDelimCandidateData(top map[string]json.RawMessage, baseMessages []json.RawMessage, targets []localDelimMsgTarget, texts []string) ([]byte, json.RawMessage, bool) {
	messages := append([]json.RawMessage(nil), baseMessages...)
	for i, target := range targets {
		nextComps := splitCanonicalComponents(texts[i])
		if len(nextComps) == 0 {
			return nil, nil, false
		}
		encodedComps, err := json.Marshal(nextComps)
		if err != nil {
			return nil, nil, false
		}
		var msg map[string]json.RawMessage
		if err := json.Unmarshal(baseMessages[target.msgIdx], &msg); err != nil || msg == nil {
			return nil, nil, false
		}
		var op map[string]json.RawMessage
		if err := json.Unmarshal(msg[target.opKey], &op); err != nil || op == nil {
			return nil, nil, false
		}
		op["components"] = encodedComps
		encodedOp, err := json.Marshal(op)
		if err != nil {
			return nil, nil, false
		}
		msg[target.opKey] = encodedOp
		encodedMsg, err := json.Marshal(msg)
		if err != nil {
			return nil, nil, false
		}
		messages[target.msgIdx] = encodedMsg
	}
	encodedA2UI, err := json.Marshal(messages)
	if err != nil {
		return nil, nil, false
	}
	nextTop := make(map[string]json.RawMessage, len(top))
	for k, v := range top {
		nextTop[k] = v
	}
	nextTop["a2ui"] = encodedA2UI
	encodedTop, err := json.Marshal(nextTop)
	if err != nil {
		return nil, nil, false
	}
	return encodedTop, json.RawMessage(encodedA2UI), true
}

func (r *orchestratorRun) validateLocalDelimProgram(ctx context.Context, a2ui json.RawMessage, sources map[string]AgentSource) bool {
	mSources := sources
	mA2UI := a2ui
	if r.base != nil {
		merged, mergedA2UI, err := r.base.Merge(a2ui, sources)
		if err != nil {
			return false
		}
		mSources, mA2UI = merged, mergedA2UI
	}
	content, _, err := r.assembleAndValidateWithTelemetry(ctx, mSources, mA2UI, false)
	if err != nil || ctx.Err() != nil {
		return false
	}
	diagReport, diagErr := validateStatementCandidateContext(ctx, content, r.base)
	if diagErr != nil || len(BlockingDegraded(diagReport.Degraded)) > 0 {
		return false
	}
	view, err := ReadStatementView(content)
	if err != nil {
		return false
	}
	mergedText := ""
	for _, batch := range view.Statements {
		mergedText = openuilang.Overlay(mergedText, strings.Join(batch, "\n"))
	}
	lib, err := genuikit.Library()
	if err != nil {
		return false
	}
	prog := lib.Parse(mergedText)
	if prog == nil || prog.Incomplete || len(prog.Unresolved) > 0 || len(prog.AnalyzeWiring().UnresolvedRefs) > 0 {
		return false
	}
	for _, pe := range prog.Errors {
		if !pe.Degraded && pe.Severity != "warning" {
			return false
		}
	}
	return true
}

func (r *orchestratorRun) repairDelimitersBeforeModelRepair(ctx context.Context, data []byte, sources map[string]AgentSource) ([]byte, json.RawMessage, []CanonicalChange, bool) {
	top, messages, targets, ok := localDelimiterMessages(data)
	if !ok {
		return nil, nil, nil, false
	}
	initialTexts := make([]string, len(targets))
	for i, t := range targets {
		initialTexts[i] = t.text
	}
	_, initialA2UI, built := buildLocalDelimCandidateData(top, messages, targets, initialTexts)
	if !built {
		return nil, nil, nil, false
	}
	if ctx.Err() != nil {
		return nil, nil, nil, false
	}
	if r.validateLocalDelimProgram(ctx, initialA2UI, sources) {
		return nil, nil, nil, false
	}

	initialKey := strings.Join(initialTexts, "\x00")
	visited := map[string]bool{initialKey: true}
	frontier := []localDelimSearchNode{{texts: initialTexts}}
	passing := map[string]localDelimPassingResult{}
	validations := 0
	budgetExhausted := false

	for depth := 1; depth <= maxLocalDelimDepth && len(frontier) > 0 && !budgetExhausted; depth++ {
		var nextFrontier []localDelimSearchNode
		nextSeen := map[string]bool{}
		for _, node := range frontier {
			perParentAdded := 0
			for i := range targets {
				neighbors := proposeLocalDelimiterNeighbors(node.texts[i])
				for _, nb := range neighbors {
					nextTexts := append([]string(nil), node.texts...)
					nextTexts[i] = nb.text
					key := strings.Join(nextTexts, "\x00")
					if visited[key] {
						continue
					}
					visited[key] = true
					perParentAdded++
					if perParentAdded > maxLocalDelimNeighborsPerNode {
						budgetExhausted = true
						break
					}
					nextChanges := append(append([]CanonicalChange(nil), node.changes...), nb.change)
					candNode := localDelimSearchNode{texts: nextTexts, changes: nextChanges}
					cleanSyntax := true
					for _, t := range nextTexts {
						if len(openuilang.CheckSyntax(t)) > 0 {
							cleanSyntax = false
							break
						}
					}
					if !cleanSyntax {
						if depth < maxLocalDelimDepth && !nextSeen[key] {
							nextSeen[key] = true
							nextFrontier = append(nextFrontier, candNode)
							if len(nextFrontier) > maxLocalDelimNextFrontierNodes {
								budgetExhausted = true
								break
							}
						}
						continue
					}
					if validations >= maxLocalDelimValidations {
						budgetExhausted = true
						break
					}
					validations++
					candData, candA2UI, okBuild := buildLocalDelimCandidateData(top, messages, targets, nextTexts)
					if !okBuild || ctx.Err() != nil {
						continue
					}
					if r.validateLocalDelimProgram(ctx, candA2UI, sources) {
						if _, exists := passing[key]; !exists {
							passing[key] = localDelimPassingResult{
								data:    candData,
								a2ui:    candA2UI,
								changes: nextChanges,
							}
						}
						if len(passing) > 1 {
							return nil, nil, nil, false
						}
					}
				}
				if budgetExhausted {
					break
				}
			}
			if budgetExhausted {
				break
			}
		}
		frontier = nextFrontier
	}
	if budgetExhausted || len(passing) != 1 || ctx.Err() != nil {
		return nil, nil, nil, false
	}
	for _, res := range passing {
		return res.data, res.a2ui, res.changes, true
	}
	return nil, nil, nil, false
}
