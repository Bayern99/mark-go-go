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

type WiringReport struct {
	DeclaredState     []string
	StateVars         map[string]StateVarUsage
	OrphanComponents  []OrphanComponent
	NonActionProps    []ActionPropIssue
	VerticalFlexBoxes []string
	BudgetExceeded    bool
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
	declaredStateSet     map[string]bool
	usage                map[string]*stateUsageAcc
	visitedNormal        map[string]bool
	activeNormal         map[string]bool
	visitedQuery         map[string]bool
	checkedVertChildStmt map[string]bool
	stmtReads            map[string]map[string]bool
	activeReads          map[string]bool
	stmtActionWrites     map[string]map[string]bool
	activeActWrites      map[string]bool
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
		declaredStateSet:     map[string]bool{},
		usage:                map[string]*stateUsageAcc{},
		visitedNormal:        map[string]bool{},
		activeNormal:         map[string]bool{},
		visitedQuery:         map[string]bool{},
		checkedVertChildStmt: map[string]bool{},
		stmtReads:            map[string]map[string]bool{},
		activeReads:          map[string]bool{},
		stmtActionWrites:     map[string]map[string]bool{},
		activeActWrites:      map[string]bool{},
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
		a.walkStatement(p.entry)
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

func (a *wiringAnalyzer) ensureUsage(name string) *stateUsageAcc {
	acc := a.usage[name]
	if acc == nil {
		acc = &stateUsageAcc{}
		a.usage[name] = acc
	}
	return acc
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

func isActionComponent(name string) bool {
	return name == "Button" || name == "IconButton" || name == "Pressable"
}

func isSelfStyleProp(name string) bool {
	return name == "variant" || name == "color" || name == "selected"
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
		if len(n.args) >= 1 && n.args[0] != nil && n.args[0].k == kStateRef {
			a.markActionWrite(n.args[0].name, stmtID)
		} else if len(n.args) >= 1 {
			a.walkExpr(n.args[0], stmtID, scoped, ignoreDollarValue)
		}
		for i := 1; i < len(n.args); i++ {
			a.walkExpr(n.args[i], stmtID, scoped, ignoreDollarValue)
		}
		return
	}
	if n.name == "Reset" {
		for _, arg := range n.args {
			if arg != nil && arg.k == kStateRef {
				a.markActionWrite(arg.name, stmtID)
			} else {
				a.walkExpr(arg, stmtID, scoped, ignoreDollarValue)
			}
		}
		return
	}
	if (n.name == "Each" || a.lib.isWhereCall(n.name)) && len(n.args) >= 3 {
		a.walkExpr(n.args[0], stmtID, scoped, ignoreDollarValue)
		next := cloneScopeWith(scoped, eachVarName(n.args[1]))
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

func (a *wiringAnalyzer) walkComponent(n *node, stmtID string, scoped map[string]bool, ignoreDollarValue bool) {
	params := a.lib.components[n.name]
	label := ""
	if labelIdx := paramIndex(params, "label"); labelIdx >= 0 && labelIdx < len(n.args) {
		label, _ = a.resolveLiteralString(n.args[labelIdx], scoped, map[string]bool{})
	}

	var actionTargets map[string]bool
	if isActionComponent(n.name) {
		if actionIdx := paramIndex(params, "action"); actionIdx >= 0 && actionIdx < len(n.args) {
			actionArg := n.args[actionIdx]
			if actionArg != nil && actionArg.k != kNull {
				if check := a.checkActionExpr(actionArg, scoped, false); check.invalid {
					a.addNonActionProp(ActionPropIssue{
						StatementID: stmtID,
						Component:   n.name,
						Label:       label,
						Prop:        "action",
						Detail:      check.detail,
					})
				}
				actionTargets = a.collectActionWrites(actionArg, scoped)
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
		if i >= len(params) {
			a.walkExpr(arg, stmtID, scoped, ignoreDollarValue)
			continue
		}
		propName := params[i].name
		if bindable[propName] {
			a.walkBindableProp(arg, stmtID, n.name, label, propName, scoped, map[string]bool{})
			continue
		}
		if isActionComponent(n.name) && len(actionTargets) > 0 && isSelfStyleProp(propName) {
			reads := a.collectExprReads(arg, scoped)
			for varName := range reads {
				if !a.step() {
					return
				}
				if actionTargets[varName] {
					a.markSelfStyleRead(varName)
				} else {
					a.markContentRead(varName)
				}
			}
			continue
		}
		a.walkExpr(arg, stmtID, scoped, ignoreDollarValue)
	}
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
		a.walkExpr(n.a, stmtID, scoped, true)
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

func (a *wiringAnalyzer) resolveLiteralString(n *node, scoped map[string]bool, seen map[string]bool) (string, bool) {
	if n == nil || !a.step() {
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
		val, ok := a.resolveLiteralString(stmt.expr, nil, seen)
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
		if str, ok := a.resolveLiteralString(dir, scoped, map[string]bool{}); ok {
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
		if cached, ok := a.stmtReads[n.name]; ok {
			*out = a.mergeSet(*out, cached)
			return
		}
		if a.activeReads[n.name] {
			return
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil {
			return
		}
		a.activeReads[n.name] = true
		var sub map[string]bool
		if stmt.kind == valueStatement {
			a.collectExprReadsInto(stmt.expr, nil, false, &sub)
		} else if (stmt.kind == queryStatement || stmt.kind == mutationStatement) && stmt.expr != nil {
			for _, arg := range stmt.expr.args {
				a.collectExprReadsInto(arg, nil, false, &sub)
			}
		}
		delete(a.activeReads, n.name)
		if !a.budgetExceeded {
			a.stmtReads[n.name] = sub
		}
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
		if (n.name == "Each" || a.lib.isWhereCall(n.name)) && len(n.args) >= 3 {
			a.collectExprReadsInto(n.args[0], scoped, ignoreDollarValue, out)
			next := cloneScopeWith(scoped, eachVarName(n.args[1]))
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

func (a *wiringAnalyzer) collectActionWrites(n *node, scoped map[string]bool) map[string]bool {
	var out map[string]bool
	a.collectActionWritesInto(n, scoped, &out)
	return out
}

func (a *wiringAnalyzer) collectActionWritesInto(n *node, scoped map[string]bool, out *map[string]bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kRef:
		if scoped[n.name] {
			return
		}
		if cached, ok := a.stmtActionWrites[n.name]; ok {
			*out = a.mergeSet(*out, cached)
			return
		}
		if a.activeActWrites[n.name] {
			return
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return
		}
		a.activeActWrites[n.name] = true
		var sub map[string]bool
		a.collectActionWritesInto(stmt.expr, nil, &sub)
		delete(a.activeActWrites, n.name)
		if !a.budgetExceeded {
			a.stmtActionWrites[n.name] = sub
		}
		*out = a.mergeSet(*out, sub)
	case kArr:
		for _, item := range n.args {
			a.collectActionWritesInto(item, scoped, out)
		}
	case kTernary:
		a.collectActionWritesInto(n.b, scoped, out)
		a.collectActionWritesInto(n.c, scoped, out)
	case kBinOp:
		if n.name == "&&" {
			a.collectActionWritesInto(n.b, scoped, out)
		}
	case kComp:
		if n.name == "Set" {
			if len(n.args) >= 1 && n.args[0] != nil && n.args[0].k == kStateRef {
				if *out == nil {
					*out = map[string]bool{}
				}
				(*out)[n.args[0].name] = true
			}
			return
		}
		if n.name == "Reset" {
			for _, arg := range n.args {
				if arg != nil && arg.k == kStateRef {
					if *out == nil {
						*out = map[string]bool{}
					}
					(*out)[arg.name] = true
				}
			}
			return
		}
		if n.name == "Each" && len(n.args) >= 3 {
			next := cloneScopeWith(scoped, eachVarName(n.args[1]))
			a.collectActionWritesInto(n.args[2], next, out)
			return
		}
		if n.name == "Action" || (a.lib != nil && a.lib.submitActions[n.name]) || (n.name == "Concat" && a.lib != nil && a.lib.calls["Concat"] != nil) {
			for _, arg := range n.args {
				a.collectActionWritesInto(arg, scoped, out)
			}
		}
	}
}

func (a *wiringAnalyzer) checkActionExpr(n *node, scoped map[string]bool, allowAndSkip bool) actionCheckResult {
	if n == nil || n.k == kNull || !a.step() {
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
		if !a.budgetExceeded {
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
	if !a.step() {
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
		if !a.budgetExceeded {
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
