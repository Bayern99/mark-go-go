package genui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

const maxActionWalkWork = 200_000

type actionIssue struct {
	statement      string
	message        string
	budgetExceeded bool
}

type actionStmtComp struct {
	statement string
	component string
}

type actionEdgeKind uint8

const (
	actionEdgeNode   actionEdgeKind = 0
	actionEdgeBroken actionEdgeKind = 1
)

type actionEdge struct {
	kind   actionEdgeKind
	target int
}

type actionGraphNode struct {
	value        any
	ownStmt      string
	compType     string
	brokenDetail string
	hasBroken    bool
	edges        []actionEdge
	parents      []int
}

func normalizeActionStmt(stmt string) string {
	if stmt == "" {
		return "root"
	}
	return stmt
}

func isActionControlType(name string) bool {
	return name == "Button" || name == "IconButton" || name == "Pressable"
}

func actionValueKind(value any) string {
	switch value.(type) {
	case []any:
		return "a list"
	case string:
		return "a string"
	case float64:
		return "a number"
	case bool:
		return "a boolean"
	case *openuilang.Object:
		return "an object"
	case *openuilang.Element:
		return "a component"
	case *openuilang.Binding:
		return "a state binding"
	default:
		return "a non-action value"
	}
}

func checkEvaluatedActionProp(el *openuilang.Element) (bool, string) {
	if el == nil || !isActionControlType(el.Type) || el.Props == nil {
		return false, ""
	}
	val, present := el.Props.Get("action")
	if !present || val == nil {
		return false, ""
	}
	if plan, isPlan := val.(*openuilang.ActionPlan); isPlan {
		if plan == nil {
			return false, ""
		}
		if plan.Invalid || plan.Malformed() {
			return true, "malformed"
		}
		return false, ""
	}
	return true, actionValueKind(val)
}

func formatStaticActionIssue(issue openuilang.ActionPropIssue) string {
	stmt := normalizeActionStmt(issue.StatementID)
	comp := issue.Component
	if comp == "" {
		comp = "Button"
	}
	detail := strings.TrimSpace(issue.Detail)
	if strings.Contains(detail, "Action(") || strings.Contains(detail, "@Run(") {
		return fmt.Sprintf("%s action in %s is invalid: %s.", comp, strconv.Quote(clipCalcLabel(stmt, maxCalcIDRunes)), detail)
	}
	return fmt.Sprintf("%s action in %s is invalid: %s; wrap state updates in @Set($var, ...) or use @Reset($var) / Action([...]).", comp, strconv.Quote(clipCalcLabel(stmt, maxCalcIDRunes)), detail)
}

func formatRuntimeActionIssue(comp, stmt, kind string) string {
	stmt = normalizeActionStmt(stmt)
	if comp == "" {
		comp = "Button"
	}
	quoted := strconv.Quote(clipCalcLabel(stmt, maxCalcIDRunes))
	if kind == "malformed" {
		return fmt.Sprintf("%s action in %s is malformed; use valid @Set($var, ...), @Reset($var), or Action([...]) steps.", comp, quoted)
	}
	if kind == "a list" {
		return fmt.Sprintf("%s action in %s evaluated to a list instead of an action; wrap state updates in @Set($var, ...) or wrap multiple actions in Action([...]).", comp, quoted)
	}
	return fmt.Sprintf("%s action in %s evaluated to %s instead of an action; wrap state updates in @Set($var, ...).", comp, quoted, kind)
}

func collectActionIssues(program *openuilang.Program, root *openuilang.Element) []actionIssue {
	var issues []actionIssue
	seenIssue := map[actionIssue]bool{}
	staticNonAction := map[actionStmtComp]bool{}

	add := func(stmt, msg string, budget bool) {
		stmt = normalizeActionStmt(stmt)
		item := actionIssue{statement: stmt, message: msg, budgetExceeded: budget}
		if !seenIssue[item] {
			seenIssue[item] = true
			issues = append(issues, item)
		}
	}
	addBudget := func(stmt string) {
		stmt = normalizeActionStmt(stmt)
		add(stmt, fmt.Sprintf("Action validation in %s exceeded the traversal budget and could not verify all control actions.", strconv.Quote(clipCalcLabel(stmt, maxCalcIDRunes))), true)
	}

	if program != nil {
		wiring := program.AnalyzeWiring()
		if wiring.ActionBudgetExceeded {
			addBudget("root")
			return issues
		}
		for _, propIssue := range wiring.NonActionProps {
			stmt := normalizeActionStmt(propIssue.StatementID)
			comp := propIssue.Component
			if comp == "" {
				comp = "Button"
			}
			key := actionStmtComp{statement: stmt, component: comp}
			staticNonAction[key] = true
			add(stmt, formatStaticActionIssue(propIssue), false)
		}
	}

	if root == nil {
		return issues
	}

	rootStmt := normalizeActionStmt(root.StatementID)
	nodeIndex := map[any]int{}
	var nodes []actionGraphNode
	var childStamp []int
	work := 0
	budgetExceeded := false

	chargeWork := func() bool {
		work++
		if work > maxActionWalkWork {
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
		node := actionGraphNode{value: value}
		if el, isEl := value.(*openuilang.Element); isEl {
			node.ownStmt = el.StatementID
			node.compType = el.Type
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

	var brokenSeeds []int
	for id := 0; id < len(nodes) && !budgetExceeded; id++ {
		if el, isEl := nodes[id].value.(*openuilang.Element); isEl {
			if broken, kind := checkEvaluatedActionProp(el); broken {
				nodes[id].hasBroken = true
				nodes[id].brokenDetail = kind
				nodes[id].edges = append(nodes[id].edges, actionEdge{kind: actionEdgeBroken})
				brokenSeeds = append(brokenSeeds, id)
			}
		}
		stamp := id + 1
		eachSubmitChild(nodes[id].value, func(child any) bool {
			if !chargeWork() {
				return false
			}
			if _, isPlan := child.(*openuilang.ActionPlan); isPlan {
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
				nodes[id].edges = append(nodes[id].edges, actionEdge{kind: actionEdgeNode, target: childID})
				nodes[childID].parents = append(nodes[childID].parents, id)
			}
			return true
		})
	}
	if budgetExceeded {
		addBudget(rootStmt)
		return issues
	}
	if len(brokenSeeds) == 0 {
		return issues
	}

	propagateReverse := func(seeds []int, propagateFrom func(int) bool) []bool {
		marked := make([]bool, len(nodes))
		queue := make([]int, 0, len(seeds))
		for _, id := range seeds {
			if !marked[id] {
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
				if !marked[parent] {
					marked[parent] = true
					queue = append(queue, parent)
				}
			}
		}
		return marked
	}

	always := func(int) bool { return true }
	noOwnStmt := func(id int) bool { return nodes[id].ownStmt == "" }

	reachesBroken := propagateReverse(brokenSeeds, always)
	usesOwner := propagateReverse(brokenSeeds, noOwnStmt)

	type actionState struct {
		node  int
		owner string
	}
	type actionFrame struct {
		state   actionState
		edgeIdx int
	}

	makeState := func(id int, owner string) (actionState, bool) {
		if !reachesBroken[id] {
			return actionState{}, false
		}
		node := &nodes[id]
		nextOwner := owner
		if node.ownStmt != "" {
			nextOwner = node.ownStmt
		}
		if !usesOwner[id] {
			nextOwner = ""
		}
		return actionState{node: id, owner: nextOwner}, true
	}

	startState, relevant := makeState(rootID, rootStmt)
	if !relevant {
		return issues
	}

	seenState := map[actionState]bool{}
	filtered := make([]bool, len(nodes))
	var stack []actionFrame

	pushState := func(state actionState) bool {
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
				if e.kind != actionEdgeNode || reachesBroken[e.target] {
					kept = append(kept, e)
				}
			}
			nodes[state.node].edges = kept
		}
		stack = append(stack, actionFrame{state: state})
		return true
	}

	if !pushState(startState) {
		addBudget(rootStmt)
		return issues
	}

	for len(stack) > 0 {
		frame := &stack[len(stack)-1]
		node := &nodes[frame.state.node]
		if frame.edgeIdx >= len(node.edges) {
			stack = stack[:len(stack)-1]
			continue
		}
		edge := node.edges[frame.edgeIdx]
		frame.edgeIdx++
		if !chargeWork() {
			addBudget(rootStmt)
			return issues
		}
		switch edge.kind {
		case actionEdgeBroken:
			stmt := normalizeActionStmt(frame.state.owner)
			key := actionStmtComp{statement: stmt, component: node.compType}
			if !staticNonAction[key] {
				add(stmt, formatRuntimeActionIssue(node.compType, stmt, node.brokenDetail), false)
			}
		case actionEdgeNode:
			nextState, ok := makeState(edge.target, frame.state.owner)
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

func checkControlActions(library *openuilang.Library, batches [][]string, program *openuilang.Program, root *openuilang.Element, base *BaseView) error {
	issues := collectActionIssues(program, root)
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
		baseSet := map[actionIssue]bool{}
		for _, issue := range collectActionIssues(baseProgram, baseRoot) {
			baseSet[issue] = true
		}
		var active []actionIssue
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
	stmt := normalizeActionStmt(clipCalcLabel(first.statement, maxCalcIDRunes))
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
	return newValidationError("INVALID_ACTION", message, "/a2ui", stmt)
}
