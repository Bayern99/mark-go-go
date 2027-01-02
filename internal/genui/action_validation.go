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
	brokenDetail := map[int]string{}
	var brokenSeeds []int

	dag, rootID, withinBudget := buildElementDAG(root, maxActionWalkWork, func(d *elementDAG, id int) {
		if el, isEl := d.nodes[id].value.(*openuilang.Element); isEl {
			if broken, kind := checkEvaluatedActionProp(el); broken {
				brokenDetail[id] = kind
				d.addMarkEdge(id, dagEdgeMark)
				brokenSeeds = append(brokenSeeds, id)
			}
		}
	}, func(_ *elementDAG, _ int, child any) bool {
		_, isPlan := child.(*openuilang.ActionPlan)
		return isPlan
	})
	if dag == nil {
		if !withinBudget {
			addBudget(rootStmt)
		}
		return issues
	}
	if len(brokenSeeds) == 0 {
		return issues
	}

	always := func(int) bool { return true }
	noOwnStmt := func(id int) bool { return dag.nodes[id].ownStmt == "" }

	reachesBroken := dag.propagateReverse(brokenSeeds, always, always)
	usesOwner := dag.propagateReverse(brokenSeeds, always, noOwnStmt)

	makeState := func(id int, prev elementDAGWalkState) (elementDAGWalkState, bool) {
		if !reachesBroken[id] {
			return elementDAGWalkState{}, false
		}
		nextOwner := prev.owner
		if dag.nodes[id].ownStmt != "" {
			nextOwner = dag.nodes[id].ownStmt
		}
		if !usesOwner[id] {
			nextOwner = ""
		}
		return elementDAGWalkState{node: id, owner: nextOwner}, true
	}

	startState, relevant := makeState(rootID, elementDAGWalkState{owner: rootStmt})
	if !relevant {
		return issues
	}

	keepTarget := func(target int) bool { return reachesBroken[target] }
	onMark := func(state elementDAGWalkState, _ uint8, node *elementDAGNode) {
		stmt := normalizeActionStmt(state.owner)
		key := actionStmtComp{statement: stmt, component: node.compType}
		if !staticNonAction[key] {
			add(stmt, formatRuntimeActionIssue(node.compType, stmt, brokenDetail[state.node]), false)
		}
	}

	if !dag.walk(startState, makeState, keepTarget, onMark) {
		addBudget(rootStmt)
	}
	return issues
}

func checkControlActions(library *openuilang.Library, batches [][]string, program *openuilang.Program, root *openuilang.Element, base *BaseView) error {
	issues := collectActionIssues(program, root)
	if len(issues) == 0 {
		return nil
	}
	if delta := newStatementBaseDelta(base, batches, library); delta != nil {
		baseSet := map[actionIssue]bool{}
		for _, issue := range collectActionIssues(delta.baseProgram(), delta.baseRoot()) {
			baseSet[issue] = true
		}
		var active []actionIssue
		for _, issue := range issues {
			if !issue.budgetExceeded && !delta.touched[issue.statement] && baseSet[issue] {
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
		message = summarizeExtraIssues(message, len(issues), maxExtraCalcFailures, func(idx int) string {
			return quoteExtraStatement(issues[idx].statement)
		})
	}
	message = CutRunes(strings.ToValidUTF8(message, "\uFFFD"), maxCalcErrorRunes)
	return newValidationError("INVALID_ACTION", message, "/a2ui", stmt)
}
