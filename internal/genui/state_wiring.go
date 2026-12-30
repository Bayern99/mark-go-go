package genui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

const (
	maxWiringDiagnostics = 32
	maxWiringWalkWork    = 200_000
)

func isEditableFieldComponent(name string) bool {
	switch name {
	case "Input", "TextArea", "Select", "DatePicker", "RadioGroup", "SegmentedControl", "Checkbox":
		return true
	default:
		return false
	}
}

func firstWriteSiteOrVar(usage openuilang.StateVarUsage, varName string) string {
	for _, site := range usage.WriteSites {
		if site != "" {
			return site
		}
	}
	for _, site := range usage.BoundControls {
		if site.StatementID != "" {
			return site.StatementID
		}
	}
	return varName
}

func collectToAssistantDiagnostics(root *openuilang.Element) []DegradedProperty {
	if root == nil {
		return nil
	}
	type edgeKind uint8
	const (
		edgeNode        edgeKind = 0
		edgeToAssistant edgeKind = 1
	)
	type edge struct {
		kind   edgeKind
		target int
	}
	type graphNode struct {
		value    any
		ownStmt  string
		compType string
		edges    []edge
		parents  []int
	}

	rootStmt := normalizeActionStmt(root.StatementID)
	nodeIndex := map[any]int{}
	var nodes []graphNode
	var childStamp []int
	work := 0
	exceeded := false

	chargeWork := func() bool {
		work++
		if work > maxWiringWalkWork {
			exceeded = true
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
		node := graphNode{value: value}
		if el, isEl := value.(*openuilang.Element); isEl {
			node.ownStmt = el.StatementID
			node.compType = el.Type
		}
		nodes = append(nodes, node)
		childStamp = append(childStamp, 0)
		return id, true, true
	}

	rootID, ok, withinBudget := internNode(root)
	if !withinBudget || !ok {
		return nil
	}

	var seeds []int
	for id := 0; id < len(nodes) && !exceeded; id++ {
		if el, isEl := nodes[id].value.(*openuilang.Element); isEl && isActionControlType(el.Type) && el.Props != nil {
			if val, present := el.Props.Get("action"); present {
				if plan, isPlan := val.(*openuilang.ActionPlan); isPlan && plan.HasToAssistant() {
					nodes[id].edges = append(nodes[id].edges, edge{kind: edgeToAssistant})
					seeds = append(seeds, id)
				}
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
				nodes[id].edges = append(nodes[id].edges, edge{kind: edgeNode, target: childID})
				nodes[childID].parents = append(nodes[childID].parents, id)
			}
			return true
		})
	}
	if exceeded || len(seeds) == 0 {
		return nil
	}

	propagateReverse := func(propagateFrom func(int) bool) []bool {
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

	reaches := propagateReverse(func(int) bool { return true })
	usesOwner := propagateReverse(func(id int) bool { return nodes[id].ownStmt == "" })

	type walkState struct {
		node  int
		owner string
	}
	type walkFrame struct {
		state   walkState
		edgeIdx int
	}

	makeState := func(id int, owner string) (walkState, bool) {
		if !reaches[id] {
			return walkState{}, false
		}
		nextOwner := owner
		if nodes[id].ownStmt != "" {
			nextOwner = nodes[id].ownStmt
		}
		if !usesOwner[id] {
			nextOwner = ""
		}
		return walkState{node: id, owner: nextOwner}, true
	}

	startState, relevant := makeState(rootID, rootStmt)
	if !relevant {
		return nil
	}

	var out []DegradedProperty
	seenOut := map[DegradedProperty]struct{}{}
	seenState := map[walkState]bool{}
	filtered := make([]bool, len(nodes))
	var stack []walkFrame

	pushState := func(state walkState) bool {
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
				if e.kind != edgeNode || reaches[e.target] {
					kept = append(kept, e)
				}
			}
			nodes[state.node].edges = kept
		}
		stack = append(stack, walkFrame{state: state})
		return true
	}

	if !pushState(startState) {
		return nil
	}

	for len(stack) > 0 && !exceeded {
		frame := &stack[len(stack)-1]
		node := &nodes[frame.state.node]
		if frame.edgeIdx >= len(node.edges) {
			stack = stack[:len(stack)-1]
			continue
		}
		e := node.edges[frame.edgeIdx]
		frame.edgeIdx++
		if !chargeWork() {
			break
		}
		switch e.kind {
		case edgeToAssistant:
			prop := DegradedProperty{
				Statement: normalizeActionStmt(frame.state.owner),
				Component: node.compType,
				Property:  "action",
				Message:   "@ToAssistant is not available in a saved view; use local @Set or @Reset actions instead.",
			}
			if _, dup := seenOut[prop]; !dup {
				seenOut[prop] = struct{}{}
				out = append(out, prop)
			}
		case edgeNode:
			nextState, ok := makeState(e.target, frame.state.owner)
			if !ok {
				continue
			}
			if !pushState(nextState) {
				break
			}
		}
	}
	return out
}

func collectWiringDiagnostics(program *openuilang.Program, root *openuilang.Element) []DegradedProperty {
	var found []DegradedProperty
	seen := map[DegradedProperty]struct{}{}
	emit := func(prop DegradedProperty) {
		if prop.Statement == "" {
			prop.Statement = "root"
		}
		if _, dup := seen[prop]; dup {
			return
		}
		seen[prop] = struct{}{}
		found = append(found, prop)
	}

	for _, prop := range collectToAssistantDiagnostics(root) {
		emit(prop)
	}

	if program == nil {
		return found
	}

	wiring := program.AnalyzeWiring()
	declaredSet := make(map[string]bool, len(wiring.DeclaredState))
	for _, varName := range wiring.DeclaredState {
		declaredSet[varName] = true
	}
	if !wiring.BudgetExceeded {
		for _, varName := range wiring.DeclaredState {
			u := wiring.StateVars[varName]
			written := len(u.BoundControls) > 0 || u.WrittenByAction
			if !written {
				continue
			}
			if !u.ReadInContent && !u.ReadInSelfStyleOnly {
				if u.BoundInSubmittedForm {
					continue
				}
				emit(DegradedProperty{
					Statement: firstWriteSiteOrVar(u, varName),
					Component: "State",
					Property:  varName,
					Message:   fmt.Sprintf("State %s is written by controls or actions but never read anywhere in the view; connect it to displayed content, filtered data, or a Form @Submit action.", varName),
				})
			} else if u.ReadInSelfStyleOnly {
				emit(DegradedProperty{
					Statement: firstWriteSiteOrVar(u, varName),
					Component: "State",
					Property:  varName,
					Message:   fmt.Sprintf("State %s only styles the controls that write it and never affects displayed content; connect it to displayed content, filtered data, or a Form @Submit action.", varName),
				})
			}
		}
	}

	stateOrder := make([]string, 0, len(wiring.StateVars))
	stateOrder = append(stateOrder, wiring.DeclaredState...)
	var extraVars []string
	for varName := range wiring.StateVars {
		if !declaredSet[varName] {
			extraVars = append(extraVars, varName)
		}
	}
	sort.Strings(extraVars)
	stateOrder = append(stateOrder, extraVars...)

	for _, varName := range stateOrder {
		u := wiring.StateVars[varName]
		if len(u.BoundControls) < 2 {
			continue
		}
		firstLabel := ""
		firstNorm := ""
		for _, site := range u.BoundControls {
			if !isEditableFieldComponent(site.Component) {
				continue
			}
			trimmed := strings.TrimSpace(site.Label)
			if trimmed == "" {
				continue
			}
			norm := strings.ToLower(trimmed)
			if firstNorm == "" {
				firstLabel = trimmed
				firstNorm = norm
				continue
			}
			if norm != firstNorm {
				stmt := site.StatementID
				if stmt == "" {
					stmt = varName
				}
				emit(DegradedProperty{
					Statement: stmt,
					Component: "State",
					Property:  varName,
					Message:   fmt.Sprintf("State %s is bound to multiple differently labeled controls (%q and %q); give distinct fields their own $state variables.", varName, firstLabel, trimmed),
				})
				break
			}
		}
	}

	if !wiring.BudgetExceeded {
		for _, oc := range wiring.OrphanComponents {
			emit(DegradedProperty{
				Statement: normalizeActionStmt(oc.StatementID),
				Component: oc.Component,
				Property:  "orphan",
				Message:   fmt.Sprintf("Statement %q defines a %s component that is never referenced from root; attach it to the view or remove it.", oc.StatementID, oc.Component),
			})
		}
	}

	for _, ref := range wiring.UnresolvedRefs {
		msg := fmt.Sprintf("Identifier %q is used but never defined.", ref.Name)
		if declaredSet["$"+ref.Name] {
			msg = fmt.Sprintf("Identifier %q is used but never defined; did you mean %q?", ref.Name, "$"+ref.Name)
		}
		emit(DegradedProperty{
			Statement: normalizeActionStmt(ref.StatementID),
			Component: "Reference",
			Property:  ref.Name,
			Message:   msg,
		})
	}

	for _, h := range wiring.ActionHazards {
		var msg string
		switch h.Kind {
		case openuilang.ActionHazardToggleNoticeInversion:
			msg = fmt.Sprintf("Action step hazard (%s): %s. Swap the ternary branches or compute the notice before toggling %s.", h.Kind, h.Message, h.StateVar)
		case openuilang.ActionHazardPostMutateCountPlusOne:
			msg = fmt.Sprintf("Action step hazard (%s): %s. Use @Count(%s) instead of @Count(%s) + 1 after appending or prepending.", h.Kind, h.Message, h.StateVar, h.StateVar)
		default:
			msg = fmt.Sprintf("Action step hazard (%s): %s.", h.Kind, h.Message)
		}
		emit(DegradedProperty{
			Statement: normalizeActionStmt(h.StatementID),
			Component: "Action",
			Property:  string(h.Kind),
			Message:   msg,
		})
	}

	if !wiring.BudgetExceeded {
		for _, f := range wiring.UnruledSubmitForms {
			emit(DegradedProperty{
				Statement: normalizeActionStmt(f.StatementID),
				Component: "Form",
				Property:  "rules",
				Message:   fmt.Sprintf("Form has %d text input(s) with @Submit but no validation rules; add rules (for example {required: true}) to required inputs so @Submit validates before committing.", f.InputCount),
			})
		}
	}

	for _, b := range wiring.ConditionalNullActionButtons {
		comp := b.Component
		if comp == "" {
			comp = "Button"
		}
		emit(DegradedProperty{
			Statement: normalizeActionStmt(b.StatementID),
			Component: comp,
			Property:  "action",
			Message:   fmt.Sprintf("%s uses a conditional null action (cond ? act : null); keep action non-null and pass disabled: true when inactive.", comp),
		})
	}

	for _, uc := range wiring.UnknownComponents {
		emit(DegradedProperty{
			Statement: normalizeActionStmt(uc.StatementID),
			Component: uc.Name,
			Property:  "component",
			Message:   fmt.Sprintf("Unknown component %q; only built-in catalog components exist and custom lowercase helper functions are not supported.", uc.Name),
		})
	}

	return found
}

func appendWiringDiagnostics(degraded []DegradedProperty, program *openuilang.Program, root *openuilang.Element, base *BaseView) []DegradedProperty {
	library, _ := genuikit.Library()
	return appendWiringDiagnosticsWithBatches(degraded, library, nil, program, root, base)
}

func appendWiringDiagnosticsWithBatches(degraded []DegradedProperty, library *openuilang.Library, batches [][]string, program *openuilang.Program, root *openuilang.Element, base *BaseView) []DegradedProperty {
	candidates := collectWiringDiagnostics(program, root)
	if len(candidates) == 0 {
		return degraded
	}
	if base != nil && base.statements && len(base.statementBatches) > 0 && library != nil {
		applyBaseFilter := batches == nil || hasStatementPrefix(batches, base.statementBatches)
		if applyBaseFilter {
			touched := map[string]bool{}
			if batches != nil {
				for _, batch := range batches[len(base.statementBatches):] {
					for _, stmt := range batch {
						for _, name := range openuilang.Names(stmt) {
							touched[name] = true
						}
					}
				}
			} else {
				for id := range base.replace {
					touched[id] = true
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
			baseSet := map[DegradedProperty]struct{}{}
			for _, prop := range collectWiringDiagnostics(baseProgram, baseRoot) {
				baseSet[prop] = struct{}{}
			}
			filtered := make([]DegradedProperty, 0, len(candidates))
			for _, prop := range candidates {
				if _, existed := baseSet[prop]; existed && !touched[prop.Statement] && !touched[prop.Property] {
					continue
				}
				filtered = append(filtered, prop)
			}
			candidates = filtered
		}
	}
	if len(candidates) == 0 {
		return degraded
	}
	seenDiag := make(map[DegradedProperty]struct{}, len(degraded))
	for _, item := range degraded {
		seenDiag[item] = struct{}{}
	}
	added := 0
	for _, prop := range candidates {
		if added >= maxWiringDiagnostics {
			break
		}
		if _, dup := seenDiag[prop]; dup {
			continue
		}
		seenDiag[prop] = struct{}{}
		degraded = append(degraded, prop)
		added++
	}
	return degraded
}
