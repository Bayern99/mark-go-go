package genui

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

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

func normalizeSubmitStmt(stmt string) string {
	if stmt == "" {
		return "root"
	}
	return stmt
}

func batchesMayHaveSubmit(batches [][]string, program *openuilang.Program) bool {
	if program != nil {
		for _, err := range program.Errors {
			if err.Component == "Submit" {
				return true
			}
		}
	}
	found := false
	for _, batch := range batches {
		hasWord := false
		for _, stmt := range batch {
			if strings.Contains(stmt, "Submit") {
				hasWord = true
				break
			}
		}
		if hasWord && openuilang.HasCall(strings.Join(batch, "\n"), "Submit") {
			found = true
			break
		}
	}
	if !found || len(batches) <= 1 {
		return found
	}
	text := ""
	for _, batch := range batches {
		text = openuilang.Overlay(text, strings.Join(batch, "\n"))
	}
	return openuilang.HasCall(text, "Submit")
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
		stmt = normalizeSubmitStmt(stmt)
		item := submitIssue{statement: stmt, message: msg, budgetExceeded: budget}
		if !seenIssue[item] {
			seenIssue[item] = true
			issues = append(issues, item)
		}
	}
	addBudget := func(stmt string) {
		stmt = normalizeSubmitStmt(stmt)
		add(stmt, fmt.Sprintf("@Submit validation in %s exceeded the traversal budget and could not verify all submit actions.", strconv.Quote(clipCalcLabel(stmt, maxCalcIDRunes))), true)
	}
	if program != nil {
		for _, err := range program.Errors {
			if err.Component != "Submit" {
				continue
			}
			stmt := normalizeSubmitStmt(err.StatementID)
			invalidByStmt[stmt] = true
			add(stmt, fmt.Sprintf("@Submit in %s: %s.", strconv.Quote(clipCalcLabel(stmt, maxCalcIDRunes)), err.Message), false)
		}
	}
	if root == nil {
		return issues
	}

	rootStmt := normalizeSubmitStmt(root.StatementID)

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
			stmt := normalizeSubmitStmt(frame.state.owner)
			if !invalidByStmt[stmt] {
				add(stmt, fmt.Sprintf("@Submit in %s requires a valid action such as @Set(...) or Action([...]).", strconv.Quote(clipCalcLabel(stmt, maxCalcIDRunes))), false)
			}
		case submitEdgeSubmit:
			if !frame.state.inForm {
				stmt := normalizeSubmitStmt(frame.state.owner)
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
	stmt := normalizeSubmitStmt(clipCalcLabel(first.statement, maxCalcIDRunes))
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
