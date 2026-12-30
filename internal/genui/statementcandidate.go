package genui

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/usererror"
)

const (
	statementFaultFloor    = 2
	statementFaultShare    = 10
	maxExtraStateIssueIDs  = 3
	maxExtraStateIDRunes   = 24
	maxStateLintErrorRunes = 440
	maxCalcIDRunes         = 36
	maxCalcPathRunes       = 36
	maxCalcDetailRunes     = 200
	maxExtraCalcFailures   = 3
	maxCalcErrorRunes      = 440
)

type viewMessage[Component any] struct {
	CreateSurface    *componentBatch[Component] `json:"createSurface"`
	UpdateComponents *componentBatch[Component] `json:"updateComponents"`
}

type componentBatch[Component any] struct {
	SurfaceID  string      `json:"surfaceId"`
	CatalogID  string      `json:"catalogId"`
	Components []Component `json:"components"`
}

func (m viewMessage[Component]) batch() *componentBatch[Component] {
	if m.CreateSurface != nil {
		return m.CreateSurface
	}
	return m.UpdateComponents
}

type statementMessage = viewMessage[string]

func WritesStatements(a2ui json.RawMessage) bool {
	var messages []statementMessage
	return json.Unmarshal(a2ui, &messages) == nil && len(messages) > 0 && messages[0].CreateSurface != nil && messages[0].CreateSurface.CatalogID == StatementCatalogID
}

func eachSourceID(value any, seen map[*openuilang.Element]bool, visit func(string)) {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			eachSourceID(item, seen, visit)
		}
	case *openuilang.Object:
		for _, key := range v.Keys {
			eachSourceID(v.Values[key], seen, visit)
		}
	case *openuilang.Element:
		if v == nil || seen[v] {
			return
		}
		seen[v] = true
		if v.Type == "Source" {
			ids, _ := v.Props.Values["sources"].([]any)
			for _, id := range ids {
				if text, ok := id.(string); ok {
					visit(text)
				}
			}
		}
		eachSourceID(v.Props, seen, visit)
	}
}

type DegradedProperty struct {
	Statement string `json:"statement"`
	Component string `json:"component"`
	Property  string `json:"property"`
	Message   string `json:"message"`
}

type CandidateReport struct {
	Degraded []DegradedProperty
}

func validateStatementCandidate(raw []byte, base *BaseView) (CandidateReport, error) {
	var report CandidateReport
	view, err := ReadStatementView(raw)
	if err != nil {
		return report, err
	}
	if err := lintStatementView(view.Statements, base); err != nil {
		return report, err
	}
	library, err := genuikit.Library()
	if err != nil {
		return report, err
	}
	text := ""
	for _, batch := range view.Statements {
		text = openuilang.Overlay(text, strings.Join(batch, "\n"))
	}
	count := len(openuilang.Names(text))
	program := library.Parse(text)
	session := openuilang.NewSession()
	session.Load(program)
	root, problems, callFailures := session.RenderWithDiagnostics()
	if root == nil {
		return report, newValidationError("NO_ROOT", "The view has no root statement, such as root = Col([...]).", "/a2ui/0/createSurface/components", "")
	}
	if err := checkCalculationFailures(library, view.Statements, callFailures, base); err != nil {
		return report, err
	}
	if err := checkSubmitActions(library, view.Statements, program, root, base); err != nil {
		return report, err
	}
	degraded, faults := collectStatementProblems(program.Errors, problems)
	report.Degraded = append(report.Degraded, degraded...)
	for _, name := range program.Unresolved {
		faults = append(faults, fmt.Sprintf("%q is used but never defined", name))
	}
	if allowed := max(statementFaultFloor, count/statementFaultShare); len(faults) > allowed {
		return report, newValidationError("TOO_MANY_FAULTS", fmt.Sprintf("The view has %d faulty statements, more than the %d it may have. The first are: %s.", len(faults), allowed, strings.Join(faults[:min(3, len(faults))], "; ")), "/a2ui", "")
	}
	var missing error
	eachSourceID(root, map[*openuilang.Element]bool{}, func(id string) {
		if _, ok := view.Sources[id]; !ok && missing == nil {
			missing = newValidationError("MISSING_SOURCE", fmt.Sprintf("A Source names %q, which is not in the view's sources.", id), "/sources", "")
		}
	})
	if missing != nil {
		return report, missing
	}
	for _, statement := range tableCellSource(root) {
		property := DegradedProperty{
			Statement: statement,
			Component: "Source",
			Property:  "sources",
			Message:   "A Source in a Table cell is drawn without its source footer, so this cell's provenance is not displayed.",
		}
		if !slices.Contains(report.Degraded, property) {
			report.Degraded = append(report.Degraded, property)
		}
	}
	report.Degraded = appendControlValueDiagnostics(report.Degraded, root, session)
	return report, nil
}

func clipCalcLabel(s string, maxRunes int) string {
	return CutRunes(strings.ToValidUTF8(s, "\uFFFD"), maxRunes)
}

func formatCallFailure(f openuilang.CallFailure) string {
	stmt := clipCalcLabel(f.StatementID, maxCalcIDRunes)
	if stmt == "" {
		stmt = "root"
	}
	fn := clipCalcLabel(f.Function, maxCalcIDRunes)
	path := clipCalcLabel(f.Path, maxCalcPathRunes)
	detail := clipCalcLabel(strings.TrimSpace(f.Detail), maxCalcDetailRunes)
	switch f.Kind {
	case openuilang.CallFailureMissingRequired:
		if detail != "" && path != "" {
			return fmt.Sprintf("Call to @%s in %s failed at %s: %s.", fn, strconv.Quote(stmt), path, detail)
		}
		if detail != "" {
			return fmt.Sprintf("Call to @%s in %s failed: %s.", fn, strconv.Quote(stmt), detail)
		}
		if path != "" {
			return fmt.Sprintf("Call to @%s in %s is missing required parameter %s.", fn, strconv.Quote(stmt), path)
		}
		return fmt.Sprintf("Call to @%s in %s is missing a required parameter.", fn, strconv.Quote(stmt))
	case openuilang.CallFailureTypeMismatch:
		if detail != "" {
			return fmt.Sprintf("Call to @%s in %s failed: %s.", fn, strconv.Quote(stmt), detail)
		}
		if path != "" {
			return fmt.Sprintf("Call to @%s in %s failed due to a type mismatch at %s.", fn, strconv.Quote(stmt), path)
		}
		return fmt.Sprintf("Call to @%s in %s failed due to a type mismatch.", fn, strconv.Quote(stmt))
	default:
		if detail != "" {
			return fmt.Sprintf("Call to @%s in %s failed: %s.", fn, strconv.Quote(stmt), detail)
		}
		if path != "" {
			return fmt.Sprintf("Call to @%s in %s failed during evaluation at %s.", fn, strconv.Quote(stmt), path)
		}
		return fmt.Sprintf("Call to @%s in %s failed during evaluation.", fn, strconv.Quote(stmt))
	}
}

func checkCalculationFailures(library *openuilang.Library, batches [][]string, callFailures []openuilang.CallFailure, base *BaseView) error {
	if len(callFailures) == 0 {
		return nil
	}
	if base != nil && base.statements && len(base.statementBatches) > 0 && hasStatementPrefix(batches, base.statementBatches) {
		touched := map[string]bool{}
		for _, batch := range batches[len(base.statementBatches):] {
			for _, stmt := range batch {
				for _, name := range openuilang.Names(stmt) {
					touched[name] = true
				}
			}
		}
		baseText := ""
		for _, batch := range base.statementBatches {
			baseText = openuilang.Overlay(baseText, strings.Join(batch, "\n"))
		}
		baseProgram := library.Parse(baseText)
		baseSession := openuilang.NewSession()
		baseSession.Load(baseProgram)
		_, _, baseFailures := baseSession.RenderWithDiagnostics()
		baseSet := map[openuilang.CallFailure]bool{}
		for _, f := range baseFailures {
			baseSet[f] = true
		}
		var active []openuilang.CallFailure
		for _, f := range callFailures {
			if !touched[f.StatementID] && baseSet[f] {
				continue
			}
			active = append(active, f)
		}
		callFailures = active
	}
	if len(callFailures) == 0 {
		return nil
	}
	first := callFailures[0]
	stmt := clipCalcLabel(first.StatementID, maxCalcIDRunes)
	if stmt == "" {
		stmt = "root"
	}
	message := formatCallFailure(first)
	if len(callFailures) > 1 {
		totalExtra := len(callFailures) - 1
		limit := min(totalExtra, maxExtraCalcFailures)
		extra := make([]string, limit)
		for i := 0; i < limit; i++ {
			item := callFailures[i+1]
			itemStmt := clipCalcLabel(item.StatementID, maxExtraStateIDRunes)
			if itemStmt == "" {
				itemStmt = "root"
			}
			itemFn := clipCalcLabel(item.Function, maxExtraStateIDRunes)
			extra[i] = fmt.Sprintf("@%s in %s", itemFn, strconv.Quote(itemStmt))
		}
		suffix := strings.Join(extra, ", ")
		if totalExtra > limit {
			suffix += ", …"
		}
		message = fmt.Sprintf("%s (+%d more: %s)", message, totalExtra, suffix)
	}
	message = CutRunes(strings.ToValidUTF8(message, "\uFFFD"), maxCalcErrorRunes)
	return newValidationError("FAILED_CALCULATION", message, "/a2ui", stmt)
}

type submitIssue struct {
	statement      string
	message        string
	budgetExceeded bool
}

type submitSliceKey struct {
	ptr uintptr
	len int
}

type submitEdgeKind uint8

const (
	submitEdgeNode    submitEdgeKind = 0
	submitEdgeInvalid submitEdgeKind = 1
	submitEdgeSubmit  submitEdgeKind = 2
)

type submitEdge struct {
	kind   submitEdgeKind
	target int
}

type submitGraphNode struct {
	value      any
	ownStmt    string
	isForm     bool
	hasInvalid bool
	hasSubmit  bool
	edges      []submitEdge
	parents    []int
}

const maxSubmitWalkWork = 200_000

func isSubmitIdentStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}

func isSubmitIdentPart(c byte) bool {
	return isSubmitIdentStart(c) || c >= '0' && c <= '9'
}

func statementMayCallSubmit(stmt string) bool {
	if !strings.Contains(stmt, "Submit") {
		return false
	}
	n := len(stmt)
	for i := 0; i < n; {
		c := stmt[i]
		if c == '"' || c == '\'' {
			quote := c
			i++
			closed := false
			for i < n {
				if stmt[i] == '\\' {
					i += 2
					continue
				}
				if stmt[i] == quote {
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return true
			}
			continue
		}
		if c == '#' || (c == '/' && i+1 < n && stmt[i+1] == '/') {
			for i < n && stmt[i] != '\n' {
				i++
			}
			continue
		}
		if c == '$' && i+1 < n && isSubmitIdentStart(stmt[i+1]) {
			i += 2
			for i < n && isSubmitIdentPart(stmt[i]) {
				i++
			}
			continue
		}
		if c == '@' && i+1 < n && isSubmitIdentStart(stmt[i+1]) {
			i++
		}
		if isSubmitIdentStart(stmt[i]) {
			start := i
			i++
			for i < n && isSubmitIdentPart(stmt[i]) {
				i++
			}
			if stmt[start:i] == "Submit" {
				j := i
				for j < n {
					switch stmt[j] {
					case ' ', '\t', '\r', '\n':
						j++
					case '#':
						for j < n && stmt[j] != '\n' {
							j++
						}
					case '/':
						if j+1 < n && stmt[j+1] == '/' {
							for j < n && stmt[j] != '\n' {
								j++
							}
						} else {
							j = n + 1
						}
					default:
						if stmt[j] == '(' {
							return true
						}
						j = n + 1
					}
				}
				if j == n {
					return true
				}
			}
			continue
		}
		i++
	}
	return false
}

func batchesMayHaveSubmit(batches [][]string, program *openuilang.Program) bool {
	if program != nil {
		for _, err := range program.Errors {
			if err.Component == "Submit" {
				return true
			}
		}
	}
	for _, batch := range batches {
		for _, stmt := range batch {
			if statementMayCallSubmit(stmt) {
				return true
			}
		}
	}
	return false
}

func submitContainerKey(value any) (any, bool) {
	switch v := value.(type) {
	case *openuilang.Element:
		if v == nil || v.Props == nil || len(v.Props.Keys) == 0 {
			return nil, false
		}
		return v, true
	case *openuilang.Object:
		if v == nil || len(v.Keys) == 0 {
			return nil, false
		}
		return v, true
	case []any:
		if len(v) == 0 {
			return nil, false
		}
		return submitSliceKey{ptr: reflect.ValueOf(v).Pointer(), len: len(v)}, true
	}
	return nil, false
}

func eachSubmitChild(value any, visit func(any) bool) bool {
	switch v := value.(type) {
	case *openuilang.Element:
		if v.Props != nil {
			return visit(v.Props)
		}
	case *openuilang.Object:
		for _, k := range v.Keys {
			if !visit(v.Values[k]) {
				return false
			}
		}
	case []any:
		for _, item := range v {
			if !visit(item) {
				return false
			}
		}
	}
	return true
}

func collectSubmitIssues(program *openuilang.Program, root *openuilang.Element) []submitIssue {
	var issues []submitIssue
	seenIssue := map[submitIssue]bool{}
	invalidByStmt := map[string]bool{}
	add := func(stmt, msg string, budget bool) {
		if stmt == "" {
			stmt = "root"
		}
		item := submitIssue{statement: stmt, message: msg, budgetExceeded: budget}
		if !seenIssue[item] {
			seenIssue[item] = true
			issues = append(issues, item)
		}
	}
	addBudget := func(stmt string) {
		if stmt == "" {
			stmt = "root"
		}
		add(stmt, fmt.Sprintf("@Submit validation in %s exceeded the traversal budget and could not verify all submit actions.", strconv.Quote(clipCalcLabel(stmt, maxCalcIDRunes))), true)
	}
	if program != nil {
		for _, err := range program.Errors {
			if err.Component != "Submit" {
				continue
			}
			stmt := err.StatementID
			if stmt == "" {
				stmt = "root"
			}
			invalidByStmt[stmt] = true
			add(stmt, fmt.Sprintf("@Submit in %s: %s.", strconv.Quote(clipCalcLabel(stmt, maxCalcIDRunes)), err.Message), false)
		}
	}
	if root == nil {
		return issues
	}

	rootStmt := "root"
	if root.StatementID != "" {
		rootStmt = root.StatementID
	}

	nodeIndex := map[any]int{}
	var nodes []submitGraphNode
	var childStamp []int
	work := 0
	budgetExceeded := false

	chargeWork := func() bool {
		work++
		if work > maxSubmitWalkWork {
			budgetExceeded = true
			return false
		}
		return true
	}

	internNode := func(value any) (int, bool, bool) {
		key, ok := submitContainerKey(value)
		if !ok {
			return -1, false, true
		}
		if id, exists := nodeIndex[key]; exists {
			return id, true, true
		}
		if !chargeWork() {
			return -1, false, false
		}
		id := len(nodes)
		nodeIndex[key] = id
		node := submitGraphNode{value: value}
		if el, isEl := value.(*openuilang.Element); isEl {
			node.ownStmt = el.StatementID
			node.isForm = el.Type == "Form"
		}
		nodes = append(nodes, node)
		childStamp = append(childStamp, 0)
		return id, true, true
	}

	rootID, ok, withinBudget := internNode(root)
	if !withinBudget {
		addBudget(rootStmt)
		return issues
	}
	if !ok {
		return issues
	}

	var invalidSeeds, submitSeeds []int
	for id := 0; id < len(nodes) && !budgetExceeded; id++ {
		stamp := id + 1
		eachSubmitChild(nodes[id].value, func(child any) bool {
			if !chargeWork() {
				return false
			}
			if plan, isPlan := child.(*openuilang.ActionPlan); isPlan {
				if plan == nil {
					return true
				}
				if plan.Invalid {
					if !nodes[id].hasInvalid {
						nodes[id].hasInvalid = true
						nodes[id].edges = append(nodes[id].edges, submitEdge{kind: submitEdgeInvalid})
						invalidSeeds = append(invalidSeeds, id)
					}
				} else if plan.Submit {
					if !nodes[id].hasSubmit {
						nodes[id].hasSubmit = true
						nodes[id].edges = append(nodes[id].edges, submitEdge{kind: submitEdgeSubmit})
						submitSeeds = append(submitSeeds, id)
					}
				}
				return true
			}
			childID, isContainer, ok := internNode(child)
			if !ok {
				return false
			}
			if !isContainer || childID == id {
				return true
			}
			if childStamp[childID] != stamp {
				childStamp[childID] = stamp
				nodes[id].edges = append(nodes[id].edges, submitEdge{kind: submitEdgeNode, target: childID})
				nodes[childID].parents = append(nodes[childID].parents, id)
			}
			return true
		})
	}
	if budgetExceeded {
		addBudget(rootStmt)
		return issues
	}
	if len(invalidSeeds) == 0 && len(submitSeeds) == 0 {
		return issues
	}

	propagateReverse := func(seeds []int, allowNode func(int) bool, propagateFrom func(int) bool) []bool {
		if len(seeds) == 0 {
			return nil
		}
		marked := make([]bool, len(nodes))
		queue := make([]int, 0, len(seeds))
		for _, id := range seeds {
			if allowNode(id) && !marked[id] {
				marked[id] = true
				queue = append(queue, id)
			}
		}
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			if !propagateFrom(cur) {
				continue
			}
			for _, parent := range nodes[cur].parents {
				if allowNode(parent) && !marked[parent] {
					marked[parent] = true
					queue = append(queue, parent)
				}
			}
		}
		return marked
	}

	always := func(int) bool { return true }
	nonForm := func(id int) bool { return !nodes[id].isForm }
	noOwnStmt := func(id int) bool { return nodes[id].ownStmt == "" }

	reachesInvalid := propagateReverse(invalidSeeds, always, always)
	reachesOutsideSubmit := propagateReverse(submitSeeds, nonForm, always)
	usesOwnerInvalid := propagateReverse(invalidSeeds, always, noOwnStmt)
	usesOwnerOutside := propagateReverse(submitSeeds, nonForm, noOwnStmt)

	hasBit := func(bits []bool, id int) bool {
		return bits != nil && bits[id]
	}

	type submitState struct {
		node   int
		inForm bool
		owner  string
	}
	type submitFrame struct {
		state   submitState
		edgeIdx int
	}

	makeState := func(id int, inForm bool, owner string) (submitState, bool) {
		node := &nodes[id]
		nextInForm := inForm || node.isForm
		if nextInForm {
			if !hasBit(reachesInvalid, id) {
				return submitState{}, false
			}
		} else {
			if !hasBit(reachesInvalid, id) && !hasBit(reachesOutsideSubmit, id) {
				return submitState{}, false
			}
		}
		nextOwner := owner
		if node.ownStmt != "" {
			nextOwner = node.ownStmt
		}
		if !hasBit(usesOwnerInvalid, id) && (nextInForm || !hasBit(usesOwnerOutside, id)) {
			nextOwner = ""
		}
		return submitState{node: id, inForm: nextInForm, owner: nextOwner}, true
	}

	startState, relevant := makeState(rootID, false, rootStmt)
	if !relevant {
		return issues
	}

	seenState := map[submitState]bool{}
	filtered := make([]bool, len(nodes))
	var stack []submitFrame

	pushState := func(state submitState) bool {
		if seenState[state] {
			return true
		}
		if !chargeWork() {
			return false
		}
		seenState[state] = true
		if !filtered[state.node] {
			filtered[state.node] = true
			edges := nodes[state.node].edges
			kept := edges[:0]
			for _, e := range edges {
				if e.kind != submitEdgeNode || hasBit(reachesInvalid, e.target) || hasBit(reachesOutsideSubmit, e.target) {
					kept = append(kept, e)
				}
			}
			nodes[state.node].edges = kept
		}
		stack = append(stack, submitFrame{state: state})
		return true
	}

	if !pushState(startState) {
		addBudget(rootStmt)
		return issues
	}

	for len(stack) > 0 {
		frame := &stack[len(stack)-1]
		edges := nodes[frame.state.node].edges
		if frame.edgeIdx >= len(edges) {
			stack = stack[:len(stack)-1]
			continue
		}
		edge := edges[frame.edgeIdx]
		frame.edgeIdx++
		if !chargeWork() {
			addBudget(rootStmt)
			return issues
		}
		switch edge.kind {
		case submitEdgeInvalid:
			stmt := frame.state.owner
			if stmt == "" {
				stmt = "root"
			}
			if !invalidByStmt[stmt] {
				add(stmt, fmt.Sprintf("@Submit in %s requires a valid action such as @Set(...) or Action([...]).", strconv.Quote(clipCalcLabel(stmt, maxCalcIDRunes))), false)
			}
		case submitEdgeSubmit:
			if !frame.state.inForm {
				stmt := frame.state.owner
				if stmt == "" {
					stmt = "root"
				}
				add(stmt, fmt.Sprintf("@Submit in %s must be inside a Form.", strconv.Quote(clipCalcLabel(stmt, maxCalcIDRunes))), false)
			}
		case submitEdgeNode:
			nextState, ok := makeState(edge.target, frame.state.inForm, frame.state.owner)
			if !ok {
				continue
			}
			if !pushState(nextState) {
				addBudget(rootStmt)
				return issues
			}
		}
	}
	return issues
}

func checkSubmitActions(library *openuilang.Library, batches [][]string, program *openuilang.Program, root *openuilang.Element, base *BaseView) error {
	if !batchesMayHaveSubmit(batches, program) {
		return nil
	}
	issues := collectSubmitIssues(program, root)
	if len(issues) == 0 {
		return nil
	}
	if base != nil && base.statements && len(base.statementBatches) > 0 && hasStatementPrefix(batches, base.statementBatches) {
		touched := map[string]bool{}
		for _, batch := range batches[len(base.statementBatches):] {
			for _, stmt := range batch {
				for _, name := range openuilang.Names(stmt) {
					touched[name] = true
				}
			}
		}
		baseText := ""
		for _, batch := range base.statementBatches {
			baseText = openuilang.Overlay(baseText, strings.Join(batch, "\n"))
		}
		baseProgram := library.Parse(baseText)
		baseSession := openuilang.NewSession()
		baseSession.Load(baseProgram)
		baseRoot, _, _ := baseSession.RenderWithDiagnostics()
		baseSet := map[submitIssue]bool{}
		for _, issue := range collectSubmitIssues(baseProgram, baseRoot) {
			baseSet[issue] = true
		}
		var active []submitIssue
		for _, issue := range issues {
			if !issue.budgetExceeded && !touched[issue.statement] && baseSet[issue] {
				continue
			}
			active = append(active, issue)
		}
		issues = active
	}
	if len(issues) == 0 {
		return nil
	}
	first := issues[0]
	stmt := clipCalcLabel(first.statement, maxCalcIDRunes)
	if stmt == "" {
		stmt = "root"
	}
	message := first.message
	if len(issues) > 1 {
		totalExtra := len(issues) - 1
		limit := min(totalExtra, maxExtraCalcFailures)
		extra := make([]string, limit)
		for i := 0; i < limit; i++ {
			extra[i] = strconv.Quote(clipCalcLabel(issues[i+1].statement, maxExtraStateIDRunes))
		}
		suffix := strings.Join(extra, ", ")
		if totalExtra > limit {
			suffix += ", …"
		}
		message = fmt.Sprintf("%s (+%d more: %s)", message, totalExtra, suffix)
	}
	message = CutRunes(strings.ToValidUTF8(message, "\uFFFD"), maxCalcErrorRunes)
	return newValidationError("INVALID_SUBMIT", message, "/a2ui", stmt)
}

func collectStatementProblems(parserErrors, runtimeProblems []openuilang.Error) ([]DegradedProperty, []string) {
	if len(parserErrors) == 0 && len(runtimeProblems) == 0 {
		return nil, nil
	}
	var seenDegraded map[DegradedProperty]struct{}
	var seenFaults map[string]struct{}
	var degraded []DegradedProperty
	var faults []string
	record := func(problem openuilang.Error, runtime bool) {
		if problem.Degraded || (runtime && problem.Source == "runtime" && problem.Severity == "warning") {
			property := DegradedProperty{
				Statement: problem.StatementID,
				Component: problem.Component,
				Property:  strings.TrimPrefix(problem.Path, "/"),
				Message:   problem.Message,
			}
			if seenDegraded == nil {
				seenDegraded = map[DegradedProperty]struct{}{}
			}
			if _, exists := seenDegraded[property]; !exists {
				seenDegraded[property] = struct{}{}
				degraded = append(degraded, property)
			}
			return
		}
		key, fault := problem.StatementID, problem.StatementID+": "+problem.Message
		if key == "" {
			key, fault = problem.Message, problem.Message
		}
		if seenFaults == nil {
			seenFaults = map[string]struct{}{}
		}
		if _, exists := seenFaults[key]; !exists {
			seenFaults[key] = struct{}{}
			faults = append(faults, fault)
		}
	}
	for _, problem := range parserErrors {
		record(problem, false)
	}
	for _, problem := range runtimeProblems {
		record(problem, true)
	}
	return degraded, faults
}

func checkStatementStateCandidate(raw []byte, base *BaseView) error {
	if !IsStatementView(raw) {
		return nil
	}
	view, err := ReadStatementView(raw)
	if err != nil {
		return nil
	}
	if err := lintStatementView(view.Statements, base); err != nil {
		return NewFailure(FailInvalidOutput, "The generated view is not valid: "+err.Error(), HintInvalidOutput)
	}
	return nil
}

func lintStatementView(batches [][]string, base *BaseView) error {
	if base != nil && base.statements && len(base.statementBatches) > 0 && hasStatementPrefix(batches, base.statementBatches) {
		return lintStatementBatches(batches[len(base.statementBatches):], len(base.statementBatches))
	}
	return lintStatementBatches(batches, 0)
}

func hasStatementPrefix(batches, prefix [][]string) bool {
	if len(batches) <= len(prefix) {
		return false
	}
	for i := range prefix {
		if !slices.Equal(batches[i], prefix[i]) {
			return false
		}
	}
	return true
}

func lintStatementBatches(batches [][]string, batchOffset int) error {
	issues := openuilang.LintStateDeclarations(batches...)
	if len(issues) == 0 {
		return nil
	}
	first := issues[0]
	msgIdx := batchOffset + first.Batch
	op := "updateComponents"
	if msgIdx == 0 {
		op = "createSurface"
	}
	path := fmt.Sprintf("/a2ui/%d/%s/components", msgIdx, op)
	if first.Component >= 0 {
		path = fmt.Sprintf("%s/%d", path, first.Component)
	}
	message := fmt.Sprintf("%s: %s", path, first.Message)
	if len(issues) > 1 {
		totalExtra := len(issues) - 1
		limit := min(totalExtra, maxExtraStateIssueIDs)
		extra := make([]string, limit)
		for i := 0; i < limit; i++ {
			extra[i] = strconv.Quote(CutRunes(strings.ToValidUTF8(issues[i+1].StatementID, "\uFFFD"), maxExtraStateIDRunes))
		}
		suffix := strings.Join(extra, ", ")
		if totalExtra > limit {
			suffix += ", …"
		}
		message = fmt.Sprintf("%s (+%d more: %s)", message, totalExtra, suffix)
	}
	message = CutRunes(strings.ToValidUTF8(message, "\uFFFD"), maxStateLintErrorRunes)
	return newValidationError("INVALID_STATE_DEFAULT", message, path, first.StatementID)
}

type cellSourceVisit struct {
	el        *openuilang.Element
	inCell    bool
	inPopover bool
	owner     string
}

func tableCellSource(root *openuilang.Element) []string {
	var found []string
	listed := map[string]bool{}
	seen := map[cellSourceVisit]bool{}
	var walk func(any, bool, bool, string)
	walk = func(value any, inCell, inPopover bool, owner string) {
		switch v := value.(type) {
		case []any:
			for _, item := range v {
				walk(item, inCell, inPopover, owner)
			}
		case *openuilang.Object:
			for _, key := range v.Keys {
				walk(v.Values[key], inCell, inPopover, owner)
			}
		case *openuilang.Element:
			if v == nil {
				return
			}
			if v.StatementID != "" {
				owner = v.StatementID
			}
			key := cellSourceVisit{v, inCell, inPopover, owner}
			if seen[key] {
				return
			}
			seen[key] = true
			if v.Props == nil {
				return
			}
			if v.Type == "Table" {
				rows, _ := v.Props.Values["rows"].([]any)
				for _, row := range rows {
					walk(row, true, false, owner)
				}
				return
			}
			if v.Type == "Source" && inCell && !inPopover {
				name := owner
				if name == "" {
					name = "Table"
				}
				if !listed[name] {
					listed[name] = true
					found = append(found, name)
				}
			}
			if v.Type == "Popover" {
				walk(v.Props.Values["trigger"], inCell, inPopover, owner)
				walk(v.Props.Values["content"], inCell, true, owner)
				return
			}
			walk(v.Props, inCell, inPopover, owner)
		}
	}
	walk(root, false, false, "")
	return found
}

func readStatementBase(text string, ids []string) (*BaseView, error) {
	var file struct {
		Request string            `json:"request"`
		Sources json.RawMessage   `json:"sources"`
		A2UI    []json.RawMessage `json:"a2ui"`
	}
	view, err := ReadStatementView([]byte(text))
	if err != nil {
		return nil, notUpdatable("it is not a valid version 3 view file.")
	}
	_ = json.Unmarshal([]byte(text), &file)
	sources, err := ParseSources(file.Sources)
	if err != nil {
		return nil, notUpdatable("its sources are not valid.")
	}
	base := &BaseView{raw: []byte(text), request: file.Request, sources: sources, messages: file.A2UI, existing: map[string]bool{}, replace: map[string]bool{}, bodies: map[string]string{}, statements: true, statementBatches: view.Statements}
	for _, raw := range file.A2UI {
		var message statementMessage
		_ = json.Unmarshal(raw, &message)
		if message.CreateSurface != nil {
			base.surfaceID = message.CreateSurface.SurfaceID
		}
	}
	for name, raw := range openuilang.RawStatements(base.statementText()) {
		base.existing[name] = true
		base.bodies[name] = raw
	}
	for _, id := range ids {
		if !base.existing[id] {
			return nil, notUpdatable(fmt.Sprintf("it has no statement %q.", id))
		}
		base.replace[id] = true
	}
	return base, nil
}

func (b *BaseView) checkStatements(update json.RawMessage) error {
	var batch struct {
		SurfaceID  string `json:"surfaceId"`
		Components []any  `json:"components"`
	}
	if err := json.Unmarshal(update, &batch); err != nil || len(batch.Components) == 0 {
		return usererror.New(`The agent's message is not an updateComponents with components.`)
	}
	if batch.SurfaceID != b.surfaceID {
		return usererror.Errorf("The agent's update is for the surface %q; the view's surface is %q.", batch.SurfaceID, b.surfaceID)
	}
	seen := map[string]bool{}
	for _, component := range batch.Components {
		statement, ok := component.(string)
		names := openuilang.Names(statement)
		if !ok || len(names) != 1 {
			return usererror.New("The agent's update has a component that is not one statement, such as name = Text(\"...\").")
		}
		name := names[0]
		switch {
		case seen[name]:
			return usererror.Errorf("The agent's update names the statement %q twice.", name)
		case b.existing[name] && !b.replace[name]:
			return usererror.Errorf("The agent's update changes the statement %q, which it was not asked to replace.", name)
		}
		seen[name] = true
	}
	if b.reason == UpdateRefine {
		for _, id := range b.ReplaceIDs() {
			if !seen[id] {
				return usererror.New("The update did not change the selected block.")
			}
			if body := b.bodies[id]; body != "" {
				for _, component := range batch.Components {
					statement, _ := component.(string)
					if names := openuilang.Names(statement); len(names) == 1 && names[0] == id && strings.TrimSpace(statement) == strings.TrimSpace(body) {
						return usererror.New("The update did not change the selected block.")
					}
				}
			}
		}
	}
	var written []string
	for _, component := range batch.Components {
		statement, _ := component.(string)
		written = append(written, statement)
	}
	if err := lintStatementBatches([][]string{written}, len(b.statementBatches)); err != nil {
		return usererror.New(err.Error())
	}
	library, err := genuikit.Library()
	if err != nil {
		return err
	}
	program := library.Parse(openuilang.Overlay(b.statementText(), strings.Join(written, "\n")))
	for _, name := range program.Orphans {
		if !b.existing[name] {
			return usererror.New("The update added a block the view does not use.")
		}
	}
	return nil
}

func (b *BaseView) statementText() string {
	text := ""
	for _, raw := range b.messages {
		var message statementMessage
		_ = json.Unmarshal(raw, &message)
		if batch := message.batch(); batch != nil {
			text = openuilang.Overlay(text, strings.Join(batch.Components, "\n"))
		}
	}
	return text
}

type statementUpdate struct {
	SurfaceID  string   `json:"surfaceId"`
	Components []string `json:"components"`
}

func (b *BaseView) deletingUnreferenced(message json.RawMessage, envelope map[string]json.RawMessage) json.RawMessage {
	var update statementUpdate
	_ = json.Unmarshal(envelope["updateComponents"], &update)
	earlier, written := b.statementText(), strings.Join(update.Components, "\n")
	referenced := map[string]bool{}
	for _, name := range openuilang.Names(openuilang.Merge(earlier, written)) {
		referenced[name] = true
	}
	var deletions []string
	for _, name := range openuilang.Names(openuilang.Overlay(earlier, written)) {
		if !referenced[name] {
			deletions = append(deletions, name+" = null")
		}
	}
	if len(deletions) == 0 {
		return message
	}
	update.Components = append(update.Components, deletions...)
	deleting, _ := json.Marshal(struct {
		Version          json.RawMessage `json:"version,omitempty"`
		UpdateComponents statementUpdate `json:"updateComponents"`
	}{envelope["version"], update})
	return deleting
}

func statementPrompt(b *strings.Builder, base *BaseView, req GenerateRequest) {
	b.WriteString(`Write one strict JSON object, without Markdown fences. A component is a JSON string, so the quotes inside the OpenUI statement must be escaped in the file. Use the JSON escape \u0022 for embedded quotation marks, for example "root = Col([Text(\u0022Title\u0022)])". Raw quotes inside a component string make the file invalid JSON.` + "\n\n")
	if base == nil {
		b.WriteString("Make a complete view for the reader's request, using all relevant sections; when no request is supplied, represent the document's substance. out.json is a JSON object with \"sources\", the source references by id, and \"a2ui\", a list holding exactly one A2UI 1.0 createSurface message for the surface \"view\" with the catalog \"" + StatementCatalogID + "\". Its \"components\" is a list of strings, each one openui-lang statement, and the tree starts at the statement \"root\". Use only the components and functions in the format definition. Leave out the top-level version, language, generatedAt, model and the sources' hash: the app writes them. Every message in a2ui must include \"version\": \"1.0\" beside its operation.\n")
		fmt.Fprintf(b, "New view example: %s\n\n", `{"sources":{},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"`+StatementCatalogID+`","components":["root = Col([Text(\"Title\")])"]}}]}`)
		return
	}
	if req.Reason == UpdateRefine {
		fmt.Fprintf(b, "The reader asked to adjust part of this view. Make an update for the current view below. out.json is a JSON object with \"a2ui\", a list holding exactly one A2UI 1.0 updateComponents message for the surface %q with only the keys \"version\" and \"updateComponents\", and \"sources\", the source references it uses. Its \"components\" is a list of strings, each one openui-lang statement. Replace only these statements, which the reader selected: %s. Keep the names of the statements you replace. ", base.surfaceID, strings.Join(QuoteAll(base.ReplaceIDs()), ", "))
	} else {
		fmt.Fprintf(b, "The document changed since its view was made. Make an update for the current view below. out.json is a JSON object with \"a2ui\", a list holding exactly one A2UI 1.0 updateComponents message for the surface %q with only the keys \"version\" and \"updateComponents\", and \"sources\", the source references it uses. Its \"components\" is a list of strings, each one openui-lang statement. Replace only these statements, whose sources changed: %s. Keep the names of the statements you replace. ", base.surfaceID, strings.Join(QuoteAll(base.ReplaceIDs()), ", "))
	}
	b.WriteString("The message may hold only those statements and new statements they refer to, with names the current view does not use yet; every other statement of the view stays exactly as it is, and the replaced statements may still refer to it. ")
	b.WriteString("Sources may reuse the current view's sources with exactly their existing heading, occurrence and anchor, or add new ids. Leave out the top-level version, language, generatedAt, model and the sources' hash: the app writes them. Every message in a2ui must include \"version\": \"1.0\" beside its operation.\n")
	fmt.Fprintf(b, "Update message shape: %s\n\n", `{"version":"1.0","updateComponents":{"surfaceId":`+strconv.Quote(base.surfaceID)+`,"components":[...]}}`)
}
