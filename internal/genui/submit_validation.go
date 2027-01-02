package genui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

type submitIssue struct {
	statement      string
	message        string
	budgetExceeded bool
}

const maxSubmitWalkWork = 200_000

const (
	submitMarkInvalid = dagEdgeMark
	submitMarkOutside = dagEdgeMarkAlt
)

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
	invalidSeen := map[int]bool{}
	submitSeen := map[int]bool{}
	var invalidSeeds, submitSeeds []int

	dag, rootID, withinBudget := buildElementDAG(root, maxSubmitWalkWork, nil, func(d *elementDAG, id int, child any) bool {
		plan, isPlan := child.(*openuilang.ActionPlan)
		if !isPlan {
			return false
		}
		if plan == nil {
			return true
		}
		if plan.Invalid {
			if !invalidSeen[id] {
				invalidSeen[id] = true
				d.addMarkEdge(id, submitMarkInvalid)
				invalidSeeds = append(invalidSeeds, id)
			}
		} else if plan.Submit {
			if !submitSeen[id] {
				submitSeen[id] = true
				d.addMarkEdge(id, submitMarkOutside)
				submitSeeds = append(submitSeeds, id)
			}
		}
		return true
	})
	if dag == nil {
		if !withinBudget {
			addBudget(rootStmt)
		}
		return issues
	}
	if len(invalidSeeds) == 0 && len(submitSeeds) == 0 {
		return issues
	}

	always := func(int) bool { return true }
	nonForm := func(id int) bool { return !dag.nodes[id].isForm }
	noOwnStmt := func(id int) bool { return dag.nodes[id].ownStmt == "" }

	reachesInvalid := dag.propagateReverse(invalidSeeds, always, always)
	reachesOutsideSubmit := dag.propagateReverse(submitSeeds, nonForm, always)
	usesOwnerInvalid := dag.propagateReverse(invalidSeeds, always, noOwnStmt)
	usesOwnerOutside := dag.propagateReverse(submitSeeds, nonForm, noOwnStmt)

	makeState := func(id int, prev elementDAGWalkState) (elementDAGWalkState, bool) {
		node := &dag.nodes[id]
		nextInForm := prev.inForm || node.isForm
		if nextInForm {
			if !dagBit(reachesInvalid, id) {
				return elementDAGWalkState{}, false
			}
		} else {
			if !dagBit(reachesInvalid, id) && !dagBit(reachesOutsideSubmit, id) {
				return elementDAGWalkState{}, false
			}
		}
		nextOwner := prev.owner
		if node.ownStmt != "" {
			nextOwner = node.ownStmt
		}
		if !dagBit(usesOwnerInvalid, id) && (nextInForm || !dagBit(usesOwnerOutside, id)) {
			nextOwner = ""
		}
		return elementDAGWalkState{node: id, inForm: nextInForm, owner: nextOwner}, true
	}

	startState, relevant := makeState(rootID, elementDAGWalkState{owner: rootStmt})
	if !relevant {
		return issues
	}
	keepTarget := func(target int) bool {
		return dagBit(reachesInvalid, target) || dagBit(reachesOutsideSubmit, target)
	}
	onMark := func(state elementDAGWalkState, kind uint8, _ *elementDAGNode) {
		switch kind {
		case submitMarkInvalid:
			stmt := normalizeSubmitStmt(state.owner)
			if !invalidByStmt[stmt] {
				add(stmt, fmt.Sprintf("@Submit in %s requires a valid action such as @Set(...) or Action([...]).", strconv.Quote(clipCalcLabel(stmt, maxCalcIDRunes))), false)
			}
		case submitMarkOutside:
			if !state.inForm {
				stmt := normalizeSubmitStmt(state.owner)
				add(stmt, fmt.Sprintf("@Submit in %s must be inside a Form.", strconv.Quote(clipCalcLabel(stmt, maxCalcIDRunes))), false)
			}
		}
	}

	if !dag.walk(startState, makeState, keepTarget, onMark) {
		addBudget(rootStmt)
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
	if delta := newStatementBaseDelta(base, batches, library); delta != nil {
		baseSet := map[submitIssue]bool{}
		for _, issue := range collectSubmitIssues(delta.baseProgram(), delta.baseRoot()) {
			baseSet[issue] = true
		}
		var active []submitIssue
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
	stmt := normalizeSubmitStmt(clipCalcLabel(first.statement, maxCalcIDRunes))
	message := first.message
	if len(issues) > 1 {
		message = summarizeExtraIssues(message, len(issues), maxExtraCalcFailures, func(idx int) string {
			return quoteExtraStatement(issues[idx].statement)
		})
	}
	message = CutRunes(strings.ToValidUTF8(message, "\uFFFD"), maxCalcErrorRunes)
	return newValidationError("INVALID_SUBMIT", message, "/a2ui", stmt)
}
