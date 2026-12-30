package openuilang

import "fmt"

const maxWiringBudget = 200_000

type BoundControlSite struct {
	StatementID string
	Component   string
	Label       string
	Prop        string
}

type StateVarUsage struct {
	BoundControls       []BoundControlSite
	WrittenByAction     bool
	ReadInContent       bool
	ReadInSelfStyleOnly bool
	WriteSites          []string
}

type OrphanComponent struct {
	StatementID string
	Component   string
}

type ActionPropIssue struct {
	StatementID string
	Component   string
	Label       string
	Prop        string
	Detail      string
}

type UnresolvedRef struct {
	StatementID string
	Name        string
}

type WiringReport struct {
	DeclaredState        []string
	StateVars            map[string]StateVarUsage
	OrphanComponents     []OrphanComponent
	NonActionProps       []ActionPropIssue
	VerticalFlexBoxes    []string
	UnresolvedRefs       []UnresolvedRef
	BudgetExceeded       bool
	ActionBudgetExceeded bool
}

type stateUsageAcc struct {
	boundControls   []BoundControlSite
	seenBound       map[BoundControlSite]bool
	writtenByAction bool
	readInContent   bool
	readInSelfStyle bool
	writeSites      []string
	seenWriteSite   map[string]bool
}

type actionCheckKey struct {
	id           string
	allowAndSkip bool
	listMode     bool
}

type actionCheckResult struct {
	invalid bool
	detail  string
}

type actionWalkResult struct {
	targets       map[string]bool
	hasSideEffect bool
}

type componentLookupResult struct {
	name string
	ok   bool
}

type wiringAnalyzer struct {
	program              *Program
	lib                  *Library
	stmts                *statementSet
	budget               int
	budgetExceeded       bool
	actionBudget         int
	actionBudgetExceeded bool
	declaredStateSet     map[string]bool
	usage                map[string]*stateUsageAcc
	flowDeps             map[string]map[string]bool
	visitedNormal        map[string]bool
	activeNormal         map[string]bool
	visitedQuery         map[string]bool
	visitedActionScan    map[string]bool
	activeActionScan     map[string]bool
	visitedActionQuery   map[string]bool
	checkedVertChildStmt map[string]bool
	stmtReads            map[string]map[string]bool
	activeReads          map[string]bool
	stmtPendingReads     map[string][]string
	stmtPendingInit      map[string]bool
	stmtActionWalk       map[actionCheckKey]actionWalkResult
	activeActionWalk     map[actionCheckKey]bool
	stmtActionCheck      map[actionCheckKey]actionCheckResult
	activeActionCheck    map[actionCheckKey]bool
	stmtComponent        map[string]componentLookupResult
	activeComponent      map[string]bool
	nonActionProps       []ActionPropIssue
	seenNonAction        map[ActionPropIssue]bool
	verticalFlexBoxes    []string
	seenVertFlex         map[string]bool
}

func (p *Program) AnalyzeWiring() WiringReport {
	report := WiringReport{StateVars: map[string]StateVarUsage{}}
	if p == nil || p.statements == nil {
		return report
	}
	a := &wiringAnalyzer{
		program:              p,
		lib:                  p.lib,
		stmts:                p.statements,
		budget:               maxWiringBudget,
		actionBudget:         maxWiringBudget,
		declaredStateSet:     map[string]bool{},
		usage:                map[string]*stateUsageAcc{},
		flowDeps:             map[string]map[string]bool{},
		visitedNormal:        map[string]bool{},
		activeNormal:         map[string]bool{},
		visitedQuery:         map[string]bool{},
		visitedActionScan:    map[string]bool{},
		activeActionScan:     map[string]bool{},
		visitedActionQuery:   map[string]bool{},
		checkedVertChildStmt: map[string]bool{},
		stmtReads:            map[string]map[string]bool{},
		activeReads:          map[string]bool{},
		stmtPendingReads:     map[string][]string{},
		stmtPendingInit:      map[string]bool{},
		stmtActionWalk:       map[actionCheckKey]actionWalkResult{},
		activeActionWalk:     map[actionCheckKey]bool{},
		stmtActionCheck:      map[actionCheckKey]actionCheckResult{},
		activeActionCheck:    map[actionCheckKey]bool{},
		stmtComponent:        map[string]componentLookupResult{},
		activeComponent:      map[string]bool{},
		seenNonAction:        map[ActionPropIssue]bool{},
		seenVertFlex:         map[string]bool{},
	}

	for _, id := range p.statements.order {
		stmt := p.statements.byID[id]
		if stmt != nil && stmt.kind == stateStatement {
			report.DeclaredState = append(report.DeclaredState, id)
			a.declaredStateSet[id] = true
			a.ensureUsage(id)
		}
	}

	if p.entry != "" {
		a.walkActionsFrom(p.entry)
		a.walkStatement(p.entry)
		a.propagateStateFlow()
	}

	for _, id := range p.Orphans {
		if a.budgetExceeded {
			break
		}
		stmt := p.statements.byID[id]
		if stmt == nil || stmt.kind != valueStatement {
			continue
		}
		if comp, ok := a.exprComponent(stmt.expr, nil); ok {
			report.OrphanComponents = append(report.OrphanComponents, OrphanComponent{
				StatementID: id,
				Component:   comp,
			})
		}
	}

	if len(p.unresolvedRefs) > 0 {
		seenUnres := make(map[UnresolvedRef]bool, len(p.unresolvedRefs))
		for _, ref := range p.unresolvedRefs {
			if ref.StatementID == "" {
				if p.entry != "" {
					ref.StatementID = p.entry
				} else {
					ref.StatementID = "root"
				}
			}
			if !seenUnres[ref] {
				seenUnres[ref] = true
				report.UnresolvedRefs = append(report.UnresolvedRefs, ref)
			}
		}
	} else if len(p.Unresolved) > 0 {
		stmtID := p.entry
		if stmtID == "" {
			stmtID = "root"
		}
		seenUnres := make(map[UnresolvedRef]bool, len(p.Unresolved))
		for _, name := range p.Unresolved {
			ref := UnresolvedRef{StatementID: stmtID, Name: name}
			if !seenUnres[ref] {
				seenUnres[ref] = true
				report.UnresolvedRefs = append(report.UnresolvedRefs, ref)
			}
		}
	}

	for name, acc := range a.usage {
		report.StateVars[name] = StateVarUsage{
			BoundControls:       acc.boundControls,
			WrittenByAction:     acc.writtenByAction,
			ReadInContent:       acc.readInContent,
			ReadInSelfStyleOnly: !acc.readInContent && acc.readInSelfStyle,
			WriteSites:          acc.writeSites,
		}
	}
	report.NonActionProps = a.nonActionProps
	report.VerticalFlexBoxes = a.verticalFlexBoxes
	report.BudgetExceeded = a.budgetExceeded
	report.ActionBudgetExceeded = a.actionBudgetExceeded
	return report
}

func (a *wiringAnalyzer) step() bool {
	if a.budgetExceeded {
		return false
	}
	a.budget--
	if a.budget < 0 {
		a.budgetExceeded = true
		return false
	}
	return true
}

func (a *wiringAnalyzer) stepAction() bool {
	if a.actionBudgetExceeded {
		return false
	}
	a.actionBudget--
	if a.actionBudget < 0 {
		a.actionBudgetExceeded = true
		return false
	}
	return true
}

func (a *wiringAnalyzer) ensureUsage(name string) *stateUsageAcc {
	acc := a.usage[name]
	if acc == nil {
		acc = &stateUsageAcc{}
		a.usage[name] = acc
	}
	return acc
}

func (a *wiringAnalyzer) addFlowDep(target, dep string) {
	if target == "" || dep == "" {
		return
	}
	deps := a.flowDeps[target]
	if deps == nil {
		deps = map[string]bool{}
		a.flowDeps[target] = deps
	}
	deps[dep] = true
}

func (a *wiringAnalyzer) propagateStateFlow() {
	if len(a.flowDeps) == 0 || a.budgetExceeded {
		return
	}
	queue := make([]string, 0, len(a.usage))
	for name, acc := range a.usage {
		if acc.readInContent {
			queue = append(queue, name)
		}
	}
	for head := 0; head < len(queue); head++ {
		target := queue[head]
		for dep := range a.flowDeps[target] {
			if !a.step() {
				return
			}
			acc := a.ensureUsage(dep)
			if !acc.readInContent {
				acc.readInContent = true
				queue = append(queue, dep)
			}
		}
	}
}

func (a *wiringAnalyzer) addWriteSite(acc *stateUsageAcc, stmtID string) {
	if stmtID == "" {
		stmtID = a.program.entry
	}
	if acc.seenWriteSite == nil {
		acc.seenWriteSite = map[string]bool{}
	}
	if !acc.seenWriteSite[stmtID] {
		acc.seenWriteSite[stmtID] = true
		acc.writeSites = append(acc.writeSites, stmtID)
	}
}

func (a *wiringAnalyzer) recordBoundControl(varName string, site BoundControlSite) {
	acc := a.ensureUsage(varName)
	if acc.seenBound == nil {
		acc.seenBound = map[BoundControlSite]bool{}
	}
	if !acc.seenBound[site] {
		acc.seenBound[site] = true
		acc.boundControls = append(acc.boundControls, site)
	}
	a.addWriteSite(acc, site.StatementID)
}

func (a *wiringAnalyzer) markActionWrite(varName, stmtID string) {
	acc := a.ensureUsage(varName)
	acc.writtenByAction = true
	a.addWriteSite(acc, stmtID)
}

func (a *wiringAnalyzer) markContentRead(varName string) {
	a.ensureUsage(varName).readInContent = true
}

func (a *wiringAnalyzer) markSelfStyleRead(varName string) {
	a.ensureUsage(varName).readInSelfStyle = true
}

func (a *wiringAnalyzer) addNonActionProp(issue ActionPropIssue) {
	if !a.seenNonAction[issue] {
		a.seenNonAction[issue] = true
		a.nonActionProps = append(a.nonActionProps, issue)
	}
}

func (a *wiringAnalyzer) addVerticalFlexBox(stmtID string) {
	if stmtID == "" {
		stmtID = a.program.entry
	}
	if !a.seenVertFlex[stmtID] {
		a.seenVertFlex[stmtID] = true
		a.verticalFlexBoxes = append(a.verticalFlexBoxes, stmtID)
	}
}

func cloneScopeWith(scoped map[string]bool, name string) map[string]bool {
	if name == "" {
		return scoped
	}
	next := make(map[string]bool, len(scoped)+1)
	for k := range scoped {
		next[k] = true
	}
	next[name] = true
	return next
}

func whereVarName(n *node) string {
	name := eachVarName(n)
	if !isValidWhereVarName(name) {
		return ""
	}
	return name
}

func isActionComponent(name string) bool {
	return name == "Button" || name == "IconButton" || name == "Pressable"
}

func isSelfStyleProp(compName, propName string) bool {
	switch propName {
	case "variant", "color", "selected":
		return true
	case "background":
		return compName == "Pressable"
	}
	return false
}

func (a *wiringAnalyzer) resolveActionTarget(n *node, scoped map[string]bool, step func() bool) *node {
	if n == nil {
		return nil
	}
	var seen map[string]bool
	cur := n
	curScoped := scoped
	for cur != nil && cur.k == kRef {
		if !step() {
			return cur
		}
		if curScoped[cur.name] {
			return cur
		}
		if seen[cur.name] {
			return cur
		}
		stmt := a.stmts.byID[cur.name]
		if stmt == nil {
			return cur
		}
		if stmt.kind == queryStatement || stmt.kind == mutationStatement {
			return &node{k: kRuntimeRef, name: stmt.id}
		}
		if stmt.kind != valueStatement {
			return cur
		}
		if seen == nil {
			seen = map[string]bool{}
		}
		seen[cur.name] = true
		cur = stmt.expr
		curScoped = nil
	}
	return cur
}

func (a *wiringAnalyzer) walkActionsFrom(id string) {
	if !a.stepAction() {
		return
	}
	stmt := a.stmts.byID[id]
	if stmt == nil {
		return
	}
	switch stmt.kind {
	case queryStatement, mutationStatement:
		if a.visitedActionQuery[id] {
			return
		}
		a.visitedActionQuery[id] = true
		if stmt.expr != nil {
			for _, arg := range stmt.expr.args {
				a.walkActionsExpr(arg, id, nil)
			}
		}
	case valueStatement:
		if a.visitedActionScan[id] || a.activeActionScan[id] {
			return
		}
		a.activeActionScan[id] = true
		a.walkActionsExpr(stmt.expr, id, nil)
		delete(a.activeActionScan, id)
		a.visitedActionScan[id] = true
	}
}

func (a *wiringAnalyzer) walkActionsExpr(n *node, stmtID string, scoped map[string]bool) {
	if n == nil || !a.stepAction() {
		return
	}
	switch n.k {
	case kRef:
		if scoped[n.name] {
			return
		}
		a.walkActionsFrom(n.name)
	case kArr:
		for _, item := range n.args {
			a.walkActionsExpr(item, stmtID, scoped)
		}
	case kObj:
		for _, entry := range n.entries {
			a.walkActionsExpr(entry.value, stmtID, scoped)
		}
	case kBinOp, kIndex:
		a.walkActionsExpr(n.a, stmtID, scoped)
		a.walkActionsExpr(n.b, stmtID, scoped)
	case kUnaryOp, kMember, kAssign:
		a.walkActionsExpr(n.a, stmtID, scoped)
	case kTernary:
		a.walkActionsExpr(n.a, stmtID, scoped)
		a.walkActionsExpr(n.b, stmtID, scoped)
		a.walkActionsExpr(n.c, stmtID, scoped)
	case kComp:
		if n.name == "Each" && len(n.args) >= 3 {
			a.walkActionsExpr(n.args[0], stmtID, scoped)
			next := cloneScopeWith(scoped, eachVarName(n.args[1]))
			for i := 2; i < len(n.args); i++ {
				a.walkActionsExpr(n.args[i], stmtID, next)
			}
			return
		}
		if a.lib.isWhereCall(n.name) && len(n.args) >= 3 {
			a.walkActionsExpr(n.args[0], stmtID, scoped)
			next := cloneScopeWith(scoped, whereVarName(n.args[1]))
			for i := 2; i < len(n.args); i++ {
				a.walkActionsExpr(n.args[i], stmtID, next)
			}
			return
		}
		actionIdx := -1
		if a.lib.isCatalogComponent(n) && isActionComponent(n.name) {
			params := a.lib.components[n.name]
			actionIdx = paramIndex(params, "action")
			if actionIdx >= 0 && actionIdx < len(n.args) {
				actionArg := n.args[actionIdx]
				if actionArg != nil && actionArg.k != kNull {
					if check := a.checkActionExpr(actionArg, scoped, false); check.invalid {
						label := ""
						if labelIdx := paramIndex(params, "label"); labelIdx >= 0 && labelIdx < len(n.args) {
							label, _ = a.resolveLiteralStringWith(n.args[labelIdx], scoped, map[string]bool{}, a.stepAction)
						}
						a.addNonActionProp(ActionPropIssue{
							StatementID: stmtID,
							Component:   n.name,
							Label:       label,
							Prop:        "action",
							Detail:      check.detail,
						})
					}
				}
			}
		}
		for i, arg := range n.args {
			if i == actionIdx {
				continue
			}
			a.walkActionsExpr(arg, stmtID, scoped)
		}
	}
}

func (a *wiringAnalyzer) walkStatement(id string) {
	if !a.step() {
		return
	}
	stmt := a.stmts.byID[id]
	if stmt == nil {
		return
	}
	switch stmt.kind {
	case queryStatement, mutationStatement:
		if a.visitedQuery[id] {
			return
		}
		a.visitedQuery[id] = true
		if stmt.expr != nil {
			for _, arg := range stmt.expr.args {
				a.walkExpr(arg, id, nil, false)
			}
		}
	case valueStatement:
		if a.visitedNormal[id] || a.activeNormal[id] {
			return
		}
		a.activeNormal[id] = true
		a.walkExpr(stmt.expr, id, nil, false)
		delete(a.activeNormal, id)
		a.visitedNormal[id] = true
	}
}

func (a *wiringAnalyzer) walkExpr(n *node, stmtID string, scoped map[string]bool, ignoreDollarValue bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kStateRef:
		if ignoreDollarValue && n.name == "$value" && !a.declaredStateSet["$value"] {
			return
		}
		a.markContentRead(n.name)
	case kAssign:
		a.markContentRead(n.name)
		a.walkExpr(n.a, stmtID, scoped, true)
	case kRef:
		if scoped[n.name] {
			return
		}
		a.walkStatement(n.name)
	case kArr:
		for _, item := range n.args {
			a.walkExpr(item, stmtID, scoped, ignoreDollarValue)
		}
	case kObj:
		for _, entry := range n.entries {
			a.walkExpr(entry.value, stmtID, scoped, ignoreDollarValue)
		}
	case kBinOp, kIndex:
		a.walkExpr(n.a, stmtID, scoped, ignoreDollarValue)
		a.walkExpr(n.b, stmtID, scoped, ignoreDollarValue)
	case kUnaryOp, kMember:
		a.walkExpr(n.a, stmtID, scoped, ignoreDollarValue)
	case kTernary:
		a.walkExpr(n.a, stmtID, scoped, ignoreDollarValue)
		a.walkExpr(n.b, stmtID, scoped, ignoreDollarValue)
		a.walkExpr(n.c, stmtID, scoped, ignoreDollarValue)
	case kComp:
		a.walkCall(n, stmtID, scoped, ignoreDollarValue)
	}
}

func (a *wiringAnalyzer) walkCall(n *node, stmtID string, scoped map[string]bool, ignoreDollarValue bool) {
	if n.name == "Set" {
		if len(n.args) >= 1 {
			if target := a.resolveActionTarget(n.args[0], scoped, a.step); target != nil && target.k == kStateRef {
				a.markActionWrite(target.name, stmtID)
				for i := 1; i < len(n.args); i++ {
					a.addFlowDepsToTarget(n.args[i], scoped, ignoreDollarValue, target.name)
				}
				return
			}
		}
		for _, arg := range n.args {
			a.walkExpr(arg, stmtID, scoped, ignoreDollarValue)
		}
		return
	}
	if n.name == "Reset" {
		for _, arg := range n.args {
			if target := a.resolveActionTarget(arg, scoped, a.step); target != nil && target.k == kStateRef {
				a.markActionWrite(target.name, stmtID)
			} else {
				a.walkExpr(arg, stmtID, scoped, ignoreDollarValue)
			}
		}
		return
	}
	if n.name == "Each" && len(n.args) >= 3 {
		a.walkExpr(n.args[0], stmtID, scoped, ignoreDollarValue)
		next := cloneScopeWith(scoped, eachVarName(n.args[1]))
		for i := 2; i < len(n.args); i++ {
			a.walkExpr(n.args[i], stmtID, next, ignoreDollarValue)
		}
		return
	}
	if a.lib.isWhereCall(n.name) && len(n.args) >= 3 {
		a.walkExpr(n.args[0], stmtID, scoped, ignoreDollarValue)
		next := cloneScopeWith(scoped, whereVarName(n.args[1]))
		for i := 2; i < len(n.args); i++ {
			a.walkExpr(n.args[i], stmtID, next, ignoreDollarValue)
		}
		return
	}
	if a.lib.isCatalogComponent(n) {
		a.walkComponent(n, stmtID, scoped, ignoreDollarValue)
		return
	}
	for _, arg := range n.args {
		a.walkExpr(arg, stmtID, scoped, ignoreDollarValue)
	}
}

func (a *wiringAnalyzer) mergeActionTargetsInto(dst *map[string]bool, owned *bool, src map[string]bool) {
	if len(src) == 0 {
		return
	}
	if len(*dst) == 0 {
		*dst = src
		*owned = false
		return
	}
	if !*owned {
		copied := make(map[string]bool, len(*dst)+len(src))
		for k := range *dst {
			if !a.step() {
				*dst = copied
				*owned = true
				return
			}
			copied[k] = true
		}
		*dst = copied
		*owned = true
	}
	for k := range src {
		if !a.step() {
			return
		}
		(*dst)[k] = true
	}
}

func (a *wiringAnalyzer) addFlowDepsToTarget(n *node, scoped map[string]bool, ignoreDollarValue bool, target string) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kStateRef:
		if ignoreDollarValue && n.name == "$value" && !a.declaredStateSet["$value"] {
			return
		}
		a.addFlowDep(target, n.name)
	case kAssign:
		a.addFlowDep(target, n.name)
		a.addFlowDepsToTarget(n.a, scoped, true, target)
	case kRef:
		if scoped[n.name] {
			return
		}
		reads := a.getStmtReads(n.name)
		for dep := range reads {
			if !a.step() {
				return
			}
			a.addFlowDep(target, dep)
		}
	case kArr:
		for _, item := range n.args {
			a.addFlowDepsToTarget(item, scoped, ignoreDollarValue, target)
		}
	case kObj:
		for _, entry := range n.entries {
			a.addFlowDepsToTarget(entry.value, scoped, ignoreDollarValue, target)
		}
	case kBinOp, kIndex:
		a.addFlowDepsToTarget(n.a, scoped, ignoreDollarValue, target)
		a.addFlowDepsToTarget(n.b, scoped, ignoreDollarValue, target)
	case kUnaryOp, kMember:
		a.addFlowDepsToTarget(n.a, scoped, ignoreDollarValue, target)
	case kTernary:
		a.addFlowDepsToTarget(n.a, scoped, ignoreDollarValue, target)
		a.addFlowDepsToTarget(n.b, scoped, ignoreDollarValue, target)
		a.addFlowDepsToTarget(n.c, scoped, ignoreDollarValue, target)
	case kComp:
		if n.name == "Each" && len(n.args) >= 3 {
			a.addFlowDepsToTarget(n.args[0], scoped, ignoreDollarValue, target)
			next := cloneScopeWith(scoped, eachVarName(n.args[1]))
			for i := 2; i < len(n.args); i++ {
				a.addFlowDepsToTarget(n.args[i], next, ignoreDollarValue, target)
			}
			return
		}
		if a.lib.isWhereCall(n.name) && len(n.args) >= 3 {
			a.addFlowDepsToTarget(n.args[0], scoped, ignoreDollarValue, target)
			next := cloneScopeWith(scoped, whereVarName(n.args[1]))
			for i := 2; i < len(n.args); i++ {
				a.addFlowDepsToTarget(n.args[i], next, ignoreDollarValue, target)
			}
			return
		}
		if n.name == "Set" {
			for i := 1; i < len(n.args); i++ {
				a.addFlowDepsToTarget(n.args[i], scoped, ignoreDollarValue, target)
			}
			return
		}
		if n.name == "Reset" {
			return
		}
		for _, arg := range n.args {
			a.addFlowDepsToTarget(arg, scoped, ignoreDollarValue, target)
		}
	}
}

func (a *wiringAnalyzer) addFlowDepsToTargets(n *node, scoped map[string]bool, targets map[string]bool) {
	if n == nil || len(targets) == 0 || a.budgetExceeded {
		return
	}
	if len(targets) == 1 {
		for target := range targets {
			a.addFlowDepsToTarget(n, scoped, false, target)
		}
		return
	}
	reads := a.collectExprReads(n, scoped)
	for target := range targets {
		for dep := range reads {
			if !a.step() {
				return
			}
			a.addFlowDep(target, dep)
		}
	}
}

func (a *wiringAnalyzer) walkActionExpr(n *node, stmtID string, scoped map[string]bool, allowAndSkip bool) actionWalkResult {
	if n == nil || n.k == kNull || !a.step() {
		return actionWalkResult{}
	}
	switch n.k {
	case kRef:
		if scoped[n.name] {
			return actionWalkResult{hasSideEffect: true}
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil {
			return actionWalkResult{}
		}
		if stmt.kind != valueStatement {
			a.walkStatement(n.name)
			return actionWalkResult{hasSideEffect: true}
		}
		key := actionCheckKey{id: n.name, allowAndSkip: allowAndSkip}
		if cached, ok := a.stmtActionWalk[key]; ok {
			return cached
		}
		if a.activeActionWalk[key] {
			return actionWalkResult{}
		}
		a.activeActionWalk[key] = true
		res := a.walkActionExpr(stmt.expr, stmt.id, nil, allowAndSkip)
		delete(a.activeActionWalk, key)
		if !a.budgetExceeded {
			a.stmtActionWalk[key] = res
		}
		return res
	case kTernary:
		resB := a.walkActionExpr(n.b, stmtID, scoped, allowAndSkip)
		resC := a.walkActionExpr(n.c, stmtID, scoped, allowAndSkip)
		var targets map[string]bool
		owned := false
		a.mergeActionTargetsInto(&targets, &owned, resB.targets)
		a.mergeActionTargetsInto(&targets, &owned, resC.targets)
		hasSideEffect := resB.hasSideEffect || resC.hasSideEffect
		if hasSideEffect || len(targets) == 0 {
			a.walkExpr(n.a, stmtID, scoped, false)
		} else {
			a.addFlowDepsToTargets(n.a, scoped, targets)
		}
		return actionWalkResult{targets: targets, hasSideEffect: hasSideEffect}
	case kBinOp:
		if allowAndSkip && n.name == "&&" {
			resB := a.walkActionExpr(n.b, stmtID, scoped, true)
			if resB.hasSideEffect || len(resB.targets) == 0 {
				a.walkExpr(n.a, stmtID, scoped, false)
			} else {
				a.addFlowDepsToTargets(n.a, scoped, resB.targets)
			}
			return resB
		}
		a.walkExpr(n, stmtID, scoped, false)
		return actionWalkResult{hasSideEffect: true}
	case kComp:
		if n.name == "Set" {
			if len(n.args) >= 1 {
				if target := a.resolveActionTarget(n.args[0], scoped, a.step); target != nil && target.k == kStateRef {
					a.markActionWrite(target.name, stmtID)
					for i := 1; i < len(n.args); i++ {
						a.addFlowDepsToTarget(n.args[i], scoped, false, target.name)
					}
					return actionWalkResult{targets: map[string]bool{target.name: true}}
				}
			}
			for _, arg := range n.args {
				a.walkExpr(arg, stmtID, scoped, false)
			}
			return actionWalkResult{hasSideEffect: true}
		}
		if n.name == "Reset" {
			var targets map[string]bool
			hasSideEffect := false
			for _, arg := range n.args {
				if target := a.resolveActionTarget(arg, scoped, a.step); target != nil && target.k == kStateRef {
					a.markActionWrite(target.name, stmtID)
					if targets == nil {
						targets = map[string]bool{}
					}
					targets[target.name] = true
				} else {
					a.walkExpr(arg, stmtID, scoped, false)
					hasSideEffect = true
				}
			}
			return actionWalkResult{targets: targets, hasSideEffect: hasSideEffect}
		}
		if n.name == "Action" {
			if len(n.args) == 1 {
				return a.walkActionListExpr(n.args[0], stmtID, scoped)
			}
			for _, arg := range n.args {
				a.walkExpr(arg, stmtID, scoped, false)
			}
			return actionWalkResult{hasSideEffect: true}
		}
		if a.lib != nil && a.lib.submitActions[n.name] {
			if len(n.args) == 1 {
				return a.walkActionExpr(n.args[0], stmtID, scoped, false)
			}
			for _, arg := range n.args {
				a.walkExpr(arg, stmtID, scoped, false)
			}
			return actionWalkResult{hasSideEffect: true}
		}
		a.walkExpr(n, stmtID, scoped, false)
		return actionWalkResult{hasSideEffect: true}
	default:
		a.walkExpr(n, stmtID, scoped, false)
		return actionWalkResult{hasSideEffect: true}
	}
}

func (a *wiringAnalyzer) walkActionListExpr(n *node, stmtID string, scoped map[string]bool) actionWalkResult {
	if n == nil || !a.step() {
		return actionWalkResult{}
	}
	switch n.k {
	case kArr:
		var targets map[string]bool
		owned := false
		hasSideEffect := false
		for _, item := range n.args {
			res := a.walkActionExpr(item, stmtID, scoped, true)
			a.mergeActionTargetsInto(&targets, &owned, res.targets)
			hasSideEffect = hasSideEffect || res.hasSideEffect
		}
		return actionWalkResult{targets: targets, hasSideEffect: hasSideEffect}
	case kTernary:
		resB := a.walkActionListExpr(n.b, stmtID, scoped)
		resC := a.walkActionListExpr(n.c, stmtID, scoped)
		var targets map[string]bool
		owned := false
		a.mergeActionTargetsInto(&targets, &owned, resB.targets)
		a.mergeActionTargetsInto(&targets, &owned, resC.targets)
		hasSideEffect := resB.hasSideEffect || resC.hasSideEffect
		if hasSideEffect || len(targets) == 0 {
			a.walkExpr(n.a, stmtID, scoped, false)
		} else {
			a.addFlowDepsToTargets(n.a, scoped, targets)
		}
		return actionWalkResult{targets: targets, hasSideEffect: hasSideEffect}
	case kComp:
		if n.name == "Each" && len(n.args) >= 3 {
			next := cloneScopeWith(scoped, eachVarName(n.args[1]))
			res := a.walkActionExpr(n.args[2], stmtID, next, true)
			if res.hasSideEffect || len(res.targets) == 0 {
				a.walkExpr(n.args[0], stmtID, scoped, false)
			} else {
				a.addFlowDepsToTargets(n.args[0], scoped, res.targets)
			}
			return res
		}
		if n.name == "Concat" && a.lib != nil && a.lib.calls["Concat"] != nil {
			var targets map[string]bool
			owned := false
			hasSideEffect := false
			for _, arg := range n.args {
				res := a.walkActionListExpr(arg, stmtID, scoped)
				a.mergeActionTargetsInto(&targets, &owned, res.targets)
				hasSideEffect = hasSideEffect || res.hasSideEffect
			}
			return actionWalkResult{targets: targets, hasSideEffect: hasSideEffect}
		}
		if a.lib.isWhereCall(n.name) && len(n.args) >= 3 {
			res := a.walkActionListExpr(n.args[0], stmtID, scoped)
			next := cloneScopeWith(scoped, whereVarName(n.args[1]))
			if res.hasSideEffect || len(res.targets) == 0 {
				a.walkExpr(n.args[2], stmtID, next, false)
			} else {
				a.addFlowDepsToTargets(n.args[2], next, res.targets)
			}
			return res
		}
		a.walkExpr(n, stmtID, scoped, false)
		return actionWalkResult{hasSideEffect: true}
	case kRef:
		if scoped[n.name] {
			return actionWalkResult{hasSideEffect: true}
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil {
			return actionWalkResult{}
		}
		if stmt.kind != valueStatement {
			a.walkStatement(n.name)
			return actionWalkResult{hasSideEffect: true}
		}
		key := actionCheckKey{id: n.name, listMode: true}
		if cached, ok := a.stmtActionWalk[key]; ok {
			return cached
		}
		if a.activeActionWalk[key] {
			return actionWalkResult{}
		}
		a.activeActionWalk[key] = true
		res := a.walkActionListExpr(stmt.expr, stmt.id, nil)
		delete(a.activeActionWalk, key)
		if !a.budgetExceeded {
			a.stmtActionWalk[key] = res
		}
		return res
	default:
		a.walkExpr(n, stmtID, scoped, false)
		return actionWalkResult{hasSideEffect: true}
	}
}

func (a *wiringAnalyzer) walkComponent(n *node, stmtID string, scoped map[string]bool, ignoreDollarValue bool) {
	params := a.lib.components[n.name]
	label := ""
	if labelIdx := paramIndex(params, "label"); labelIdx >= 0 && labelIdx < len(n.args) {
		label, _ = a.resolveLiteralStringWith(n.args[labelIdx], scoped, map[string]bool{}, a.step)
	}

	actionIdx := -1
	var actionTargets map[string]bool
	if isActionComponent(n.name) {
		actionIdx = paramIndex(params, "action")
		if actionIdx >= 0 && actionIdx < len(n.args) {
			actionArg := n.args[actionIdx]
			if actionArg != nil && actionArg.k != kNull {
				actionTargets = a.walkActionExpr(actionArg, stmtID, scoped, false).targets
			}
		}
	}

	if a.isVerticalContainer(n, scoped) {
		if childIdx := paramIndex(params, "children"); childIdx >= 0 && childIdx < len(n.args) {
			a.checkVerticalChildren(n.args[childIdx], stmtID, scoped, map[string]bool{})
		}
	}

	bindable := a.lib.bindable[n.name]
	for i, arg := range n.args {
		if a.budgetExceeded {
			return
		}
		if i == actionIdx {
			continue
		}
		if i >= len(params) {
			a.walkExpr(arg, stmtID, scoped, ignoreDollarValue)
			continue
		}
		propName := params[i].name
		if bindable[propName] {
			a.walkBindableProp(arg, stmtID, n.name, label, propName, scoped, map[string]bool{})
			continue
		}
		if isActionComponent(n.name) && len(actionTargets) > 0 && isSelfStyleProp(n.name, propName) {
			a.walkSelfStyleExpr(arg, scoped, actionTargets, false)
			continue
		}
		a.walkExpr(arg, stmtID, scoped, ignoreDollarValue)
	}
}

func (a *wiringAnalyzer) walkSelfStyleExpr(n *node, scoped map[string]bool, actionTargets map[string]bool, ignoreDollarValue bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kStateRef:
		if ignoreDollarValue && n.name == "$value" && !a.declaredStateSet["$value"] {
			return
		}
		if actionTargets[n.name] {
			a.markSelfStyleRead(n.name)
		} else {
			a.markContentRead(n.name)
		}
	case kAssign:
		if actionTargets[n.name] {
			a.markSelfStyleRead(n.name)
		} else {
			a.markContentRead(n.name)
		}
		a.walkSelfStyleExpr(n.a, scoped, actionTargets, true)
	case kRef:
		if scoped[n.name] {
			return
		}
		pending := a.getStmtPendingReads(n.name)
		i := 0
		for i < len(pending) {
			if !a.step() {
				break
			}
			varName := pending[i]
			if acc := a.usage[varName]; acc != nil && acc.readInContent {
				last := len(pending) - 1
				pending[i] = pending[last]
				pending = pending[:last]
				continue
			}
			if actionTargets[varName] {
				a.markSelfStyleRead(varName)
				i++
				continue
			}
			a.markContentRead(varName)
			last := len(pending) - 1
			pending[i] = pending[last]
			pending = pending[:last]
		}
		if a.stmtPendingInit[n.name] {
			a.stmtPendingReads[n.name] = pending
		}
	case kArr:
		for _, item := range n.args {
			a.walkSelfStyleExpr(item, scoped, actionTargets, ignoreDollarValue)
		}
	case kObj:
		for _, entry := range n.entries {
			a.walkSelfStyleExpr(entry.value, scoped, actionTargets, ignoreDollarValue)
		}
	case kBinOp, kIndex:
		a.walkSelfStyleExpr(n.a, scoped, actionTargets, ignoreDollarValue)
		a.walkSelfStyleExpr(n.b, scoped, actionTargets, ignoreDollarValue)
	case kUnaryOp, kMember:
		a.walkSelfStyleExpr(n.a, scoped, actionTargets, ignoreDollarValue)
	case kTernary:
		a.walkSelfStyleExpr(n.a, scoped, actionTargets, ignoreDollarValue)
		a.walkSelfStyleExpr(n.b, scoped, actionTargets, ignoreDollarValue)
		a.walkSelfStyleExpr(n.c, scoped, actionTargets, ignoreDollarValue)
	case kComp:
		if n.name == "Each" && len(n.args) >= 3 {
			a.walkSelfStyleExpr(n.args[0], scoped, actionTargets, ignoreDollarValue)
			next := cloneScopeWith(scoped, eachVarName(n.args[1]))
			for i := 2; i < len(n.args); i++ {
				a.walkSelfStyleExpr(n.args[i], next, actionTargets, ignoreDollarValue)
			}
			return
		}
		if a.lib.isWhereCall(n.name) && len(n.args) >= 3 {
			a.walkSelfStyleExpr(n.args[0], scoped, actionTargets, ignoreDollarValue)
			next := cloneScopeWith(scoped, whereVarName(n.args[1]))
			for i := 2; i < len(n.args); i++ {
				a.walkSelfStyleExpr(n.args[i], next, actionTargets, ignoreDollarValue)
			}
			return
		}
		if n.name == "Set" {
			for i := 1; i < len(n.args); i++ {
				a.walkSelfStyleExpr(n.args[i], scoped, actionTargets, ignoreDollarValue)
			}
			return
		}
		if n.name == "Reset" {
			return
		}
		for _, arg := range n.args {
			a.walkSelfStyleExpr(arg, scoped, actionTargets, ignoreDollarValue)
		}
	}
}

func (a *wiringAnalyzer) getStmtReads(id string) map[string]bool {
	if cached, ok := a.stmtReads[id]; ok {
		return cached
	}
	if a.activeReads[id] {
		return nil
	}
	stmt := a.stmts.byID[id]
	if stmt == nil {
		return nil
	}
	a.activeReads[id] = true
	var sub map[string]bool
	if stmt.kind == valueStatement {
		a.collectExprReadsInto(stmt.expr, nil, false, &sub)
	} else if (stmt.kind == queryStatement || stmt.kind == mutationStatement) && stmt.expr != nil {
		for _, arg := range stmt.expr.args {
			a.collectExprReadsInto(arg, nil, false, &sub)
		}
	}
	delete(a.activeReads, id)
	if !a.budgetExceeded {
		a.stmtReads[id] = sub
	}
	return sub
}

func (a *wiringAnalyzer) getStmtPendingReads(id string) []string {
	if a.stmtPendingInit[id] {
		return a.stmtPendingReads[id]
	}
	reads := a.getStmtReads(id)
	if len(reads) == 0 {
		if !a.budgetExceeded {
			a.stmtPendingInit[id] = true
			a.stmtPendingReads[id] = nil
		}
		return nil
	}
	pending := make([]string, 0, len(reads))
	for varName := range reads {
		if acc := a.usage[varName]; acc != nil && acc.readInContent {
			continue
		}
		pending = append(pending, varName)
	}
	if !a.budgetExceeded {
		a.stmtPendingInit[id] = true
		a.stmtPendingReads[id] = pending
	}
	return pending
}

func (a *wiringAnalyzer) walkBindableProp(n *node, stmtID, compName, label, propName string, scoped map[string]bool, seenRef map[string]bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kStateRef:
		a.recordBoundControl(n.name, BoundControlSite{
			StatementID: stmtID,
			Component:   compName,
			Label:       label,
			Prop:        propName,
		})
	case kAssign:
		a.recordBoundControl(n.name, BoundControlSite{
			StatementID: stmtID,
			Component:   compName,
			Label:       label,
			Prop:        propName,
		})
		a.addFlowDepsToTarget(n.a, scoped, true, n.name)
	case kTernary:
		a.walkExpr(n.a, stmtID, scoped, false)
		a.walkBindableProp(n.b, stmtID, compName, label, propName, scoped, seenRef)
		a.walkBindableProp(n.c, stmtID, compName, label, propName, scoped, seenRef)
	case kRef:
		if scoped[n.name] || seenRef[n.name] {
			return
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement || stmt.expr == nil {
			a.walkStatement(n.name)
			return
		}
		switch stmt.expr.k {
		case kStateRef, kAssign, kTernary, kRef:
			seenRef[n.name] = true
			a.walkBindableProp(stmt.expr, stmtID, compName, label, propName, nil, seenRef)
		default:
			a.walkStatement(n.name)
		}
	default:
		a.walkExpr(n, stmtID, scoped, false)
	}
}

func (a *wiringAnalyzer) resolveLiteralStringWith(n *node, scoped map[string]bool, seen map[string]bool, step func() bool) (string, bool) {
	if n == nil || !step() {
		return "", false
	}
	switch n.k {
	case kStr:
		return n.str, true
	case kRef:
		if scoped[n.name] || seen[n.name] {
			return "", false
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return "", false
		}
		seen[n.name] = true
		val, ok := a.resolveLiteralStringWith(stmt.expr, nil, seen, step)
		delete(seen, n.name)
		return val, ok
	}
	return "", false
}

func (a *wiringAnalyzer) isPositiveLiteralNumber(n *node, scoped map[string]bool, seen map[string]bool) bool {
	if n == nil || !a.step() {
		return false
	}
	switch n.k {
	case kNum:
		return n.num > 0 && isFiniteNumber(n.num)
	case kTernary:
		return a.isPositiveLiteralNumber(n.b, scoped, seen) || a.isPositiveLiteralNumber(n.c, scoped, seen)
	case kRef:
		if scoped[n.name] || seen[n.name] {
			return false
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return false
		}
		seen[n.name] = true
		return a.isPositiveLiteralNumber(stmt.expr, nil, seen)
	}
	return false
}

func (a *wiringAnalyzer) isVerticalContainer(n *node, scoped map[string]bool) bool {
	switch n.name {
	case "Col", "Card", "Form", "Source":
		return true
	case "Box":
		params := a.lib.components[n.name]
		idx := paramIndex(params, "direction")
		if idx < 0 || idx >= len(n.args) {
			return true
		}
		dir := n.args[idx]
		if dir == nil || dir.k == kNull {
			return true
		}
		if str, ok := a.resolveLiteralStringWith(dir, scoped, map[string]bool{}, a.step); ok {
			return str == "col"
		}
		return false
	}
	return false
}

func (a *wiringAnalyzer) boxHasPositiveFlex(n *node, scoped map[string]bool) bool {
	params := a.lib.components[n.name]
	idx := paramIndex(params, "flex")
	if idx < 0 || idx >= len(n.args) {
		return false
	}
	return a.isPositiveLiteralNumber(n.args[idx], scoped, map[string]bool{})
}

func (a *wiringAnalyzer) checkVerticalChildren(n *node, stmtID string, scoped map[string]bool, seenRef map[string]bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kArr:
		for _, item := range n.args {
			a.checkVerticalChildren(item, stmtID, scoped, seenRef)
		}
	case kTernary:
		a.checkVerticalChildren(n.b, stmtID, scoped, seenRef)
		a.checkVerticalChildren(n.c, stmtID, scoped, seenRef)
	case kComp:
		if n.name == "Box" && a.lib.isCatalogComponent(n) {
			if a.boxHasPositiveFlex(n, scoped) {
				a.addVerticalFlexBox(stmtID)
			}
			return
		}
		if n.name == "Each" && len(n.args) >= 3 {
			next := cloneScopeWith(scoped, eachVarName(n.args[1]))
			a.checkVerticalChildren(n.args[2], stmtID, next, seenRef)
			return
		}
		if n.name == "Concat" && a.lib != nil && a.lib.calls["Concat"] != nil {
			for _, arg := range n.args {
				a.checkVerticalChildren(arg, stmtID, scoped, seenRef)
			}
		}
	case kRef:
		if scoped[n.name] || seenRef[n.name] || a.checkedVertChildStmt[n.name] {
			return
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return
		}
		seenRef[n.name] = true
		a.checkVerticalChildren(stmt.expr, stmt.id, nil, seenRef)
		delete(seenRef, n.name)
		if !a.budgetExceeded {
			a.checkedVertChildStmt[n.name] = true
		}
	}
}

func (a *wiringAnalyzer) mergeSet(dst, src map[string]bool) map[string]bool {
	for k := range src {
		if !a.step() {
			return dst
		}
		if dst == nil {
			dst = map[string]bool{}
		}
		dst[k] = true
	}
	return dst
}

func (a *wiringAnalyzer) collectExprReads(n *node, scoped map[string]bool) map[string]bool {
	var out map[string]bool
	a.collectExprReadsInto(n, scoped, false, &out)
	return out
}

func (a *wiringAnalyzer) collectExprReadsInto(n *node, scoped map[string]bool, ignoreDollarValue bool, out *map[string]bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kStateRef:
		if ignoreDollarValue && n.name == "$value" && !a.declaredStateSet["$value"] {
			return
		}
		if *out == nil {
			*out = map[string]bool{}
		}
		(*out)[n.name] = true
	case kAssign:
		if *out == nil {
			*out = map[string]bool{}
		}
		(*out)[n.name] = true
		a.collectExprReadsInto(n.a, scoped, true, out)
	case kRef:
		if scoped[n.name] {
			return
		}
		sub := a.getStmtReads(n.name)
		*out = a.mergeSet(*out, sub)
	case kArr:
		for _, item := range n.args {
			a.collectExprReadsInto(item, scoped, ignoreDollarValue, out)
		}
	case kObj:
		for _, entry := range n.entries {
			a.collectExprReadsInto(entry.value, scoped, ignoreDollarValue, out)
		}
	case kBinOp, kIndex:
		a.collectExprReadsInto(n.a, scoped, ignoreDollarValue, out)
		a.collectExprReadsInto(n.b, scoped, ignoreDollarValue, out)
	case kUnaryOp, kMember:
		a.collectExprReadsInto(n.a, scoped, ignoreDollarValue, out)
	case kTernary:
		a.collectExprReadsInto(n.a, scoped, ignoreDollarValue, out)
		a.collectExprReadsInto(n.b, scoped, ignoreDollarValue, out)
		a.collectExprReadsInto(n.c, scoped, ignoreDollarValue, out)
	case kComp:
		if n.name == "Each" && len(n.args) >= 3 {
			a.collectExprReadsInto(n.args[0], scoped, ignoreDollarValue, out)
			next := cloneScopeWith(scoped, eachVarName(n.args[1]))
			for i := 2; i < len(n.args); i++ {
				a.collectExprReadsInto(n.args[i], next, ignoreDollarValue, out)
			}
			return
		}
		if a.lib.isWhereCall(n.name) && len(n.args) >= 3 {
			a.collectExprReadsInto(n.args[0], scoped, ignoreDollarValue, out)
			next := cloneScopeWith(scoped, whereVarName(n.args[1]))
			for i := 2; i < len(n.args); i++ {
				a.collectExprReadsInto(n.args[i], next, ignoreDollarValue, out)
			}
			return
		}
		if n.name == "Set" {
			for i := 1; i < len(n.args); i++ {
				a.collectExprReadsInto(n.args[i], scoped, ignoreDollarValue, out)
			}
			return
		}
		if n.name == "Reset" {
			return
		}
		for _, arg := range n.args {
			a.collectExprReadsInto(arg, scoped, ignoreDollarValue, out)
		}
	}
}

func (a *wiringAnalyzer) checkActionExpr(n *node, scoped map[string]bool, allowAndSkip bool) actionCheckResult {
	if n == nil || n.k == kNull || !a.stepAction() {
		return actionCheckResult{}
	}
	switch n.k {
	case kRef:
		if scoped[n.name] {
			return actionCheckResult{}
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil {
			return actionCheckResult{}
		}
		switch stmt.kind {
		case stateStatement:
			return actionCheckResult{invalid: true, detail: "state variable is not an action expression"}
		case queryStatement:
			return actionCheckResult{invalid: true, detail: "Query reference must be wrapped in @Run(...)"}
		case mutationStatement:
			return actionCheckResult{invalid: true, detail: "Mutation reference must be wrapped in @Run(...)"}
		}
		key := actionCheckKey{id: n.name, allowAndSkip: allowAndSkip}
		if cached, ok := a.stmtActionCheck[key]; ok {
			return cached
		}
		if a.activeActionCheck[key] {
			return actionCheckResult{}
		}
		a.activeActionCheck[key] = true
		res := a.checkActionExpr(stmt.expr, nil, allowAndSkip)
		delete(a.activeActionCheck, key)
		if !a.actionBudgetExceeded {
			a.stmtActionCheck[key] = res
		}
		return res
	case kTernary:
		if res := a.checkActionExpr(n.b, scoped, allowAndSkip); res.invalid {
			return res
		}
		return a.checkActionExpr(n.c, scoped, allowAndSkip)
	case kBinOp:
		if allowAndSkip && n.name == "&&" {
			return a.checkActionExpr(n.b, scoped, true)
		}
		return actionCheckResult{invalid: true, detail: "expression is not an action expression"}
	case kComp:
		if n.name == "Action" {
			if len(n.args) != 1 {
				return actionCheckResult{invalid: true, detail: "Action expects 1 list argument"}
			}
			return a.checkActionListExpr(n.args[0], scoped)
		}
		if a.lib != nil && a.lib.submitActions[n.name] {
			if len(n.args) != 1 {
				return actionCheckResult{invalid: true, detail: fmt.Sprintf("@%s expects 1 action argument", n.name)}
			}
			if n.args[0] == nil || n.args[0].k == kNull {
				return actionCheckResult{invalid: true, detail: fmt.Sprintf("@%s requires an action argument", n.name)}
			}
			return a.checkActionExpr(n.args[0], scoped, false)
		}
		if a.lib != nil {
			if def := a.lib.calls[n.name]; def != nil {
				if def.kind == "action" {
					if def.builtin && !validBuiltinActionShape(n, func(arg *node) *node {
						return a.resolveActionTarget(arg, scoped, a.stepAction)
					}) {
						if a.actionBudgetExceeded {
							return actionCheckResult{}
						}
						return actionCheckResult{invalid: true, detail: fmt.Sprintf("malformed @%s action", n.name)}
					}
					return actionCheckResult{}
				}
				return actionCheckResult{invalid: true, detail: fmt.Sprintf("function @%s is not an action expression", n.name)}
			}
			if a.lib.isCatalogComponent(n) {
				return actionCheckResult{invalid: true, detail: fmt.Sprintf("component %q is not an action expression", n.name)}
			}
		}
		if n.fn {
			return actionCheckResult{invalid: true, detail: fmt.Sprintf("unknown function @%s is not an action expression", n.name)}
		}
		return actionCheckResult{invalid: true, detail: fmt.Sprintf("%q is not an action expression", n.name)}
	case kArr:
		return actionCheckResult{invalid: true, detail: "array is not an action expression; wrap multiple actions in Action([...])"}
	case kStr:
		return actionCheckResult{invalid: true, detail: "string is not an action expression"}
	case kNum:
		return actionCheckResult{invalid: true, detail: "number is not an action expression"}
	case kBool:
		return actionCheckResult{invalid: true, detail: "boolean is not an action expression"}
	case kObj:
		return actionCheckResult{invalid: true, detail: "object is not an action expression"}
	case kAssign:
		return actionCheckResult{invalid: true, detail: "binding is not an action expression"}
	case kStateRef:
		return actionCheckResult{invalid: true, detail: "state value is not an action expression"}
	case kUnaryOp:
		return actionCheckResult{invalid: true, detail: "expression is not an action expression"}
	case kMember, kIndex:
		return actionCheckResult{}
	default:
		return actionCheckResult{}
	}
}

func (a *wiringAnalyzer) checkActionListExpr(n *node, scoped map[string]bool) actionCheckResult {
	if n == nil {
		return actionCheckResult{invalid: true, detail: "Action expects an array of actions"}
	}
	if !a.stepAction() {
		return actionCheckResult{}
	}
	switch n.k {
	case kArr:
		for _, item := range n.args {
			if res := a.checkActionExpr(item, scoped, true); res.invalid {
				return res
			}
		}
		return actionCheckResult{}
	case kTernary:
		if res := a.checkActionListExpr(n.b, scoped); res.invalid {
			return res
		}
		return a.checkActionListExpr(n.c, scoped)
	case kComp:
		if n.name == "Each" && len(n.args) >= 3 {
			next := cloneScopeWith(scoped, eachVarName(n.args[1]))
			return a.checkActionExpr(n.args[2], next, true)
		}
		if n.name == "Concat" && a.lib != nil && a.lib.calls["Concat"] != nil {
			for _, arg := range n.args {
				if res := a.checkActionListExpr(arg, scoped); res.invalid {
					return res
				}
			}
			return actionCheckResult{}
		}
		if a.lib.isWhereCall(n.name) && len(n.args) == 3 {
			return a.checkActionListExpr(n.args[0], scoped)
		}
		if a.lib != nil {
			if def := a.lib.calls[n.name]; def != nil && def.kind == "action" {
				return actionCheckResult{invalid: true, detail: "Action expects an array of actions, not a single action"}
			}
			if a.lib.isCatalogComponent(n) {
				return actionCheckResult{invalid: true, detail: fmt.Sprintf("Action expects an array of actions, not component %q", n.name)}
			}
		}
		return actionCheckResult{}
	case kRef:
		if scoped[n.name] {
			return actionCheckResult{}
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil {
			return actionCheckResult{}
		}
		if stmt.kind != valueStatement {
			return actionCheckResult{invalid: true, detail: "Action expects an array of actions"}
		}
		key := actionCheckKey{id: n.name, listMode: true}
		if cached, ok := a.stmtActionCheck[key]; ok {
			return cached
		}
		if a.activeActionCheck[key] {
			return actionCheckResult{}
		}
		a.activeActionCheck[key] = true
		res := a.checkActionListExpr(stmt.expr, nil)
		delete(a.activeActionCheck, key)
		if !a.actionBudgetExceeded {
			a.stmtActionCheck[key] = res
		}
		return res
	case kStr, kNum, kBool, kNull, kObj, kAssign, kUnaryOp, kBinOp:
		return actionCheckResult{invalid: true, detail: "Action expects an array of actions"}
	default:
		return actionCheckResult{}
	}
}

func (a *wiringAnalyzer) exprComponent(n *node, scoped map[string]bool) (string, bool) {
	if n == nil || !a.step() {
		return "", false
	}
	switch n.k {
	case kComp:
		if a.lib.isCatalogComponent(n) {
			return n.name, true
		}
		if n.name == "Each" && len(n.args) >= 3 {
			next := cloneScopeWith(scoped, eachVarName(n.args[1]))
			return a.exprComponent(n.args[2], next)
		}
		return "", false
	case kTernary:
		if comp, ok := a.exprComponent(n.b, scoped); ok {
			return comp, true
		}
		return a.exprComponent(n.c, scoped)
	case kArr:
		for _, item := range n.args {
			if comp, ok := a.exprComponent(item, scoped); ok {
				return comp, true
			}
		}
		return "", false
	case kRef:
		if scoped[n.name] {
			return "", false
		}
		if cached, ok := a.stmtComponent[n.name]; ok {
			return cached.name, cached.ok
		}
		if a.activeComponent[n.name] {
			return "", false
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return "", false
		}
		a.activeComponent[n.name] = true
		comp, ok := a.exprComponent(stmt.expr, nil)
		delete(a.activeComponent, n.name)
		if !a.budgetExceeded {
			a.stmtComponent[n.name] = componentLookupResult{name: comp, ok: ok}
		}
		return comp, ok
	}
	return "", false
}
