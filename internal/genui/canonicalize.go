package genui

import (
	"encoding/json"
	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"strings"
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
