package openuilang

import (
	"fmt"
	"maps"
	"strings"
)

const (
	maxWiringBudget  = 200_000
	maxFormInputCap  = 1_000_000
	maxASTMatchDepth = 32
)

type BoundControlSite struct {
	StatementID string
	Component   string
	Label       string
	Prop        string
}

type StateVarUsage struct {
	BoundControls        []BoundControlSite
	WrittenByAction      bool
	ReadInContent        bool
	ReadInSelfStyleOnly  bool
	BoundInSubmittedForm bool
	WriteSites           []string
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

type ActionHazardKind string

const (
	ActionHazardToggleNoticeInversion  ActionHazardKind = "toggle-notice-inversion"
	ActionHazardPostMutateCountPlusOne ActionHazardKind = "post-mutate-count-plus-one"
)

type ActionHazard struct {
	Kind        ActionHazardKind
	StatementID string
	StateVar    string
	Message     string
}

type UnruledSubmitForm struct {
	StatementID string
	InputCount  int
}

type ConditionalNullActionButton struct {
	StatementID string
	Component   string
	Label       string
}

type UnknownComponentRef struct {
	StatementID string
	Name        string
}

type WiringReport struct {
	DeclaredState                []string
	StateVars                    map[string]StateVarUsage
	OrphanComponents             []OrphanComponent
	NonActionProps               []ActionPropIssue
	VerticalFlexBoxes            []string
	UnresolvedRefs               []UnresolvedRef
	ActionHazards                []ActionHazard
	UnruledSubmitForms           []UnruledSubmitForm
	ConditionalNullActionButtons []ConditionalNullActionButton
	UnknownComponents            []UnknownComponentRef
	BudgetExceeded               bool
	ActionBudgetExceeded         bool
}

type stateUsageAcc struct {
	boundControls        []BoundControlSite
	seenBound            map[BoundControlSite]bool
	writtenByAction      bool
	readInContent        bool
	readInSelfStyle      bool
	boundInSubmittedForm bool
	writeSites           []string
	seenWriteSite        map[string]bool
}

type formSubmitScan struct {
	hasSubmit     bool
	hasLiveEffect bool
	targets       map[string]bool
}

type actionTargetScan struct {
	targets       map[string]bool
	hasLiveEffect bool
}

type formSubtreeSummary struct {
	boundEditableVars map[string]bool
	submitTargets     map[string]bool
	inputCount        int
	hasRules          bool
	hasSubmit         bool
	hasLiveEffect     bool
}

type recordedForm struct {
	stmtID  string
	summary *formSubtreeSummary
}

type resolvedArg struct {
	paramName string
	value     *node
}

type actionCheckKey struct {
	id           string
	allowAndSkip bool
	listMode     bool
	scope        string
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
	templates            map[string]*statement
	expandedStmts        map[string]*node
	templateExpansions   int
	templateNodesLeft    int
	usesScopedCache      map[string]bool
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
	actionHazards        []ActionHazard
	seenActionHazard     map[ActionHazard]bool
	checkedActionHazard  map[*node]bool
	condNullButtons      []ConditionalNullActionButton
	seenCondNullBtn      map[ConditionalNullActionButton]bool
	recordedForms        []recordedForm
	seenFormNode         map[*node]bool
	stmtFormSummary      map[string]*formSubtreeSummary
	activeFormSummary    map[string]bool
	stmtSubmitScan       map[string]formSubmitScan
	activeSubmitScan     map[string]bool
	stmtWriteTargets     map[string]actionTargetScan
	activeWriteTargets   map[string]bool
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
		templates:            map[string]*statement{},
		expandedStmts:        map[string]*node{},
		templateNodesLeft:    maxTemplateNodes,
		usesScopedCache:      map[string]bool{},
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
		seenActionHazard:     map[ActionHazard]bool{},
		checkedActionHazard:  map[*node]bool{},
		seenCondNullBtn:      map[ConditionalNullActionButton]bool{},
		seenFormNode:         map[*node]bool{},
		stmtFormSummary:      map[string]*formSubtreeSummary{},
		activeFormSummary:    map[string]bool{},
		stmtSubmitScan:       map[string]formSubmitScan{},
		activeSubmitScan:     map[string]bool{},
		stmtWriteTargets:     map[string]actionTargetScan{},
		activeWriteTargets:   map[string]bool{},
	}

	for _, id := range p.statements.order {
		stmt := p.statements.byID[id]
		if stmt == nil {
			continue
		}
		if stmt.kind == stateStatement {
			report.DeclaredState = append(report.DeclaredState, id)
			a.declaredStateSet[id] = true
			a.ensureUsage(id)
		} else if stmt.kind == templateStatement && p.lib != nil && p.lib.templates && stmt.paramErr == "" && !p.lib.isForbiddenTemplateName(id) {
			a.templates[id] = stmt
		}
	}

	if p.entry != "" {
		a.walkActionsFrom(p.entry)
		a.walkStatement(p.entry)
		a.propagateStateFlow()
		a.finalizeForms(&report)
	}

	for _, id := range p.Orphans {
		if a.budgetExceeded {
			break
		}
		stmt := p.statements.byID[id]
		if stmt == nil || stmt.kind != valueStatement {
			continue
		}
		if comp, ok := a.exprComponent(a.stmtExpr(stmt), nil); ok {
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

	if len(p.Errors) > 0 {
		seenUnknown := map[UnknownComponentRef]bool{}
		for _, err := range p.Errors {
			if err.Code != "unknown-component" {
				continue
			}
			stmtID := err.StatementID
			if stmtID == "" {
				if p.entry != "" {
					stmtID = p.entry
				} else {
					stmtID = "root"
				}
			}
			ref := UnknownComponentRef{StatementID: stmtID, Name: err.Component}
			if !seenUnknown[ref] {
				seenUnknown[ref] = true
				report.UnknownComponents = append(report.UnknownComponents, ref)
			}
		}
	}

	for name, acc := range a.usage {
		report.StateVars[name] = StateVarUsage{
			BoundControls:        acc.boundControls,
			WrittenByAction:      acc.writtenByAction,
			ReadInContent:        acc.readInContent,
			ReadInSelfStyleOnly:  !acc.readInContent && acc.readInSelfStyle,
			BoundInSubmittedForm: acc.boundInSubmittedForm,
			WriteSites:           acc.writeSites,
		}
	}
	report.NonActionProps = a.nonActionProps
	report.VerticalFlexBoxes = a.verticalFlexBoxes
	report.ActionHazards = a.actionHazards
	report.ConditionalNullActionButtons = a.condNullButtons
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

func resolveCallArg(n *node, params []paramDef, propName string) (*node, bool) {
	if n == nil {
		return nil, false
	}
	if !hasNamedArgs(n.args) {
		idx := paramIndex(params, propName)
		if idx >= 0 && idx < len(n.args) {
			return n.args[idx], true
		}
		return nil, false
	}
	pos := 0
	seenNamed := false
	for _, arg := range n.args {
		if arg != nil && arg.k == kNamedArg {
			seenNamed = true
			if arg.name == propName {
				return arg.a, true
			}
			continue
		}
		if !seenNamed {
			if pos < len(params) && params[pos].name == propName {
				return arg, true
			}
			pos++
		}
	}
	return nil, false
}

func resolvedCallArgs(n *node, params []paramDef) []resolvedArg {
	if n == nil || len(n.args) == 0 {
		return nil
	}
	out := make([]resolvedArg, 0, len(n.args))
	if !hasNamedArgs(n.args) {
		for i, arg := range n.args {
			propName := ""
			if i < len(params) {
				propName = params[i].name
			}
			out = append(out, resolvedArg{paramName: propName, value: arg})
		}
		return out
	}
	pos := 0
	seenNamed := false
	seenParam := map[string]bool{}
	for _, arg := range n.args {
		if arg != nil && arg.k == kNamedArg {
			seenNamed = true
			propName := ""
			if paramIndex(params, arg.name) >= 0 && !seenParam[arg.name] {
				propName = arg.name
				seenParam[arg.name] = true
			}
			out = append(out, resolvedArg{paramName: propName, value: arg.a})
			continue
		}
		if seenNamed {
			out = append(out, resolvedArg{value: arg})
			continue
		}
		propName := ""
		if pos < len(params) {
			propName = params[pos].name
			seenParam[propName] = true
		}
		pos++
		out = append(out, resolvedArg{paramName: propName, value: arg})
	}
	return out
}

func resolveDefArgs(n *node, def *callDef) ([]*node, bool) {
	if n == nil {
		return nil, true
	}
	if !hasNamedArgs(n.args) {
		return n.args, true
	}
	if def == nil {
		out := make([]*node, len(n.args))
		for i, arg := range n.args {
			if arg != nil && arg.k == kNamedArg {
				out[i] = arg.a
			} else {
				out[i] = arg
			}
		}
		return out, false
	}
	mapped, bindErrs, excessPos := bindCallArgs(n.name, n.args, def.params)
	return packPositionalArgs(mapped, def.params), len(bindErrs) == 0 && excessPos == 0
}

func (a *wiringAnalyzer) callDefFor(name string) *callDef {
	if a.lib != nil {
		if def := a.lib.calls[name]; def != nil {
			return def
		}
	}
	return builtinCalls[name]
}

func (a *wiringAnalyzer) addActionHazard(h ActionHazard) {
	if !a.seenActionHazard[h] {
		a.seenActionHazard[h] = true
		a.actionHazards = append(a.actionHazards, h)
	}
}

func (a *wiringAnalyzer) addCondNullButton(b ConditionalNullActionButton) {
	if !a.seenCondNullBtn[b] {
		a.seenCondNullBtn[b] = true
		a.condNullButtons = append(a.condNullButtons, b)
	}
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
	name := eachVarName(unwrapArgThunk(n))
	if !isValidWhereVarName(name) {
		return ""
	}
	return name
}

func argThunkScope(n *node, fallback map[string]bool) map[string]bool {
	if n != nil && n.tplCtx != nil {
		return n.tplCtx.scoped
	}
	return fallback
}

func unwrapNamedWithScope(n *node, scoped map[string]bool) (*node, map[string]bool) {
	cur := n
	curScoped := scoped
	for cur != nil {
		if cur.k == kNamedArg {
			cur = cur.a
			continue
		}
		if cur.k == kArgThunk {
			curScoped = argThunkScope(cur, curScoped)
			cur = cur.a
			continue
		}
		break
	}
	return cur, curScoped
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

func (a *wiringAnalyzer) stmtExpr(stmt *statement) *node {
	return a.stmtExprScoped(stmt, nil)
}

func (a *wiringAnalyzer) stmtExprScoped(stmt *statement, scoped map[string]bool) *node {
	if stmt == nil {
		return nil
	}
	if len(a.templates) == 0 || stmt.kind == templateStatement {
		return stmt.expr
	}
	cacheKey := stmt.id
	if len(scoped) > 0 {
		cacheKey = scopeKey(scoped) + "\x01" + stmt.id
	}
	if cached, ok := a.expandedStmts[cacheKey]; ok {
		return cached
	}
	expanded := a.expandTemplatesInNode(stmt.expr, map[string]bool{}, scoped, 0, 0)
	if !a.budgetExceeded {
		a.expandedStmts[cacheKey] = expanded
	}
	return expanded
}

func (a *wiringAnalyzer) lookupTemplate(n *node) (*statement, bool) {
	if n == nil || len(a.templates) == 0 {
		return nil, false
	}
	if n.k == kTemplateCall {
		tpl, ok := a.templates[n.name]
		return tpl, ok
	}
	if n.k == kComp && !n.fn && a.lib != nil && a.lib.templates && !a.lib.isRuntimeCall(n.name) {
		if _, isComp := a.lib.components[n.name]; !isComp {
			tpl, ok := a.templates[n.name]
			return tpl, ok
		}
	}
	return nil, false
}

func (a *wiringAnalyzer) expandTemplatesInNode(n *node, visiting, scoped map[string]bool, tplDepth, astDepth int) *node {
	if n == nil || astDepth > maxMaterializeDepth || !a.step() {
		return n
	}
	if tpl, ok := a.lookupTemplate(n); ok {
		if visiting[tpl.id] || tplDepth >= maxTemplateDepth || a.templateExpansions >= maxTemplateExpansions || a.templateNodesLeft <= 0 {
			return &node{k: kInvalid}
		}
		a.templateExpansions++
		callerCtx := &templateArgCtx{
			visiting: maps.Clone(visiting),
			scoped:   maps.Clone(scoped),
		}
		expandedArgs := make([]*node, len(n.args))
		for i, arg := range n.args {
			expandedArgs[i] = a.expandTemplatesInNode(arg, visiting, scoped, tplDepth+1, astDepth+1)
		}
		bindings := make(map[string]*node, len(tpl.params))
		for _, p := range tpl.params {
			bindings[p] = &node{k: kNull}
		}
		if hasNamedArgs(expandedArgs) {
			mapped, _, _ := bindCallArgs(tpl.id, expandedArgs, tpl.paramDefs)
			for _, entry := range mapped {
				bindings[entry.key] = wrapTemplateArg(entry.value, callerCtx)
			}
		} else {
			for i := 0; i < len(tpl.params) && i < len(expandedArgs); i++ {
				bindings[tpl.params[i]] = wrapTemplateArg(expandedArgs[i], callerCtx)
			}
		}
		body, subOK := substituteTemplateAST(tpl.expr, a.lib, bindings, nil, &a.templateNodesLeft, 0)
		if !subOK {
			return &node{k: kInvalid}
		}
		nextVisiting := cloneScopeWith(visiting, tpl.id)
		return a.expandTemplatesInNode(body, nextVisiting, scoped, tplDepth+1, astDepth+1)
	}
	switch n.k {
	case kComp:
		if len(n.args) == 0 {
			return n
		}
		if varName, varArgIdx, bodyParamName, isLoop := loopBinderInfo(a.lib, n.name, n.args); isLoop {
			nextScoped := cloneScopeWith(scoped, varName)
			var nextArgs []*node
			for i, arg := range n.args {
				if i == varArgIdx {
					continue
				}
				argScoped := scoped
				if varName != "" && isLoopBodyArg(n.args, i, bodyParamName) {
					argScoped = nextScoped
				}
				expanded := a.expandTemplatesInNode(arg, visiting, argScoped, tplDepth, astDepth+1)
				if expanded != arg {
					if nextArgs == nil {
						nextArgs = append([]*node(nil), n.args...)
					}
					nextArgs[i] = expanded
				}
			}
			if nextArgs == nil {
				return n
			}
			out := *n
			out.args = nextArgs
			return &out
		}
		var nextArgs []*node
		for i, arg := range n.args {
			expanded := a.expandTemplatesInNode(arg, visiting, scoped, tplDepth, astDepth+1)
			if expanded != arg {
				if nextArgs == nil {
					nextArgs = append([]*node(nil), n.args...)
				}
				nextArgs[i] = expanded
			}
		}
		if nextArgs == nil {
			return n
		}
		out := *n
		out.args = nextArgs
		return &out
	case kTemplateCall, kArr:
		if len(n.args) == 0 {
			return n
		}
		var nextArgs []*node
		for i, arg := range n.args {
			expanded := a.expandTemplatesInNode(arg, visiting, scoped, tplDepth, astDepth+1)
			if expanded != arg {
				if nextArgs == nil {
					nextArgs = append([]*node(nil), n.args...)
				}
				nextArgs[i] = expanded
			}
		}
		if nextArgs == nil {
			return n
		}
		out := *n
		out.args = nextArgs
		return &out
	case kObj:
		if len(n.entries) == 0 {
			return n
		}
		var nextEntries []objEntry
		for i, entry := range n.entries {
			expanded := a.expandTemplatesInNode(entry.value, visiting, scoped, tplDepth, astDepth+1)
			if expanded != entry.value {
				if nextEntries == nil {
					nextEntries = append([]objEntry(nil), n.entries...)
				}
				nextEntries[i].value = expanded
			}
		}
		if nextEntries == nil {
			return n
		}
		out := *n
		out.entries = nextEntries
		return &out
	case kBinOp, kIndex:
		ea := a.expandTemplatesInNode(n.a, visiting, scoped, tplDepth, astDepth+1)
		eb := a.expandTemplatesInNode(n.b, visiting, scoped, tplDepth, astDepth+1)
		if ea == n.a && eb == n.b {
			return n
		}
		out := *n
		out.a, out.b = ea, eb
		return &out
	case kUnaryOp, kMember, kAssign, kNamedArg:
		ea := a.expandTemplatesInNode(n.a, visiting, scoped, tplDepth, astDepth+1)
		if ea == n.a {
			return n
		}
		out := *n
		out.a = ea
		return &out
	case kTernary:
		ea := a.expandTemplatesInNode(n.a, visiting, scoped, tplDepth, astDepth+1)
		eb := a.expandTemplatesInNode(n.b, visiting, scoped, tplDepth, astDepth+1)
		ec := a.expandTemplatesInNode(n.c, visiting, scoped, tplDepth, astDepth+1)
		if ea == n.a && eb == n.b && ec == n.c {
			return n
		}
		out := *n
		out.a, out.b, out.c = ea, eb, ec
		return &out
	}
	return n
}

func (a *wiringAnalyzer) stmtUsesScoped(name string, scoped map[string]bool) bool {
	if len(scoped) == 0 || a.budgetExceeded {
		return false
	}
	stmt := a.stmts.byID[name]
	if stmt == nil || stmt.kind != valueStatement {
		return false
	}
	key := scopeKey(scoped) + "\x01" + name
	if cached, ok := a.usesScopedCache[key]; ok {
		return cached
	}
	seenStmt := map[string]bool{name: true}
	seenTpl := map[string]bool{}
	res := a.nodeUsesScoped(stmt.expr, scoped, seenStmt, seenTpl, 0)
	if !a.budgetExceeded {
		a.usesScopedCache[key] = res
	}
	return res
}

func (a *wiringAnalyzer) nodeUsesScoped(n *node, scoped, seenStmt, seenTpl map[string]bool, depth int) bool {
	if n == nil || len(scoped) == 0 || depth > maxMaterializeDepth || !a.step() {
		return false
	}
	switch n.k {
	case kRef:
		if scoped[n.name] {
			return true
		}
		if seenStmt[n.name] {
			return false
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return false
		}
		seenStmt[n.name] = true
		return a.nodeUsesScoped(stmt.expr, scoped, seenStmt, seenTpl, depth+1)
	case kComp:
		if varName, varArgIdx, bodyParamName, isLoop := loopBinderInfo(a.lib, n.name, n.args); isLoop {
			for i, arg := range n.args {
				if i == varArgIdx {
					continue
				}
				argScoped := scoped
				argSeenStmt := seenStmt
				argSeenTpl := seenTpl
				if varName != "" && isLoopBodyArg(n.args, i, bodyParamName) && scoped[varName] {
					argScoped = withoutScopeKey(scoped, varName)
					argSeenStmt = map[string]bool{}
					argSeenTpl = map[string]bool{}
				}
				if a.nodeUsesScoped(arg, argScoped, argSeenStmt, argSeenTpl, depth+1) {
					return true
				}
			}
			return false
		}
		for _, arg := range n.args {
			if a.nodeUsesScoped(arg, scoped, seenStmt, seenTpl, depth+1) {
				return true
			}
		}
		if tpl, ok := a.lookupTemplate(n); ok && !seenTpl[tpl.id] {
			seenTpl[tpl.id] = true
			tplScoped := withoutScopeKeys(scoped, tpl.params)
			tplSeenStmt := seenStmt
			tplSeenTpl := seenTpl
			if len(tplScoped) != len(scoped) {
				tplSeenStmt = map[string]bool{}
				tplSeenTpl = maps.Clone(seenTpl)
			}
			if a.nodeUsesScoped(tpl.expr, tplScoped, tplSeenStmt, tplSeenTpl, depth+1) {
				return true
			}
		}
	case kTemplateCall:
		for _, item := range n.args {
			if a.nodeUsesScoped(item, scoped, seenStmt, seenTpl, depth+1) {
				return true
			}
		}
		if tpl, ok := a.templates[n.name]; ok && !seenTpl[n.name] {
			seenTpl[n.name] = true
			tplScoped := withoutScopeKeys(scoped, tpl.params)
			tplSeenStmt := seenStmt
			tplSeenTpl := seenTpl
			if len(tplScoped) != len(scoped) {
				tplSeenStmt = map[string]bool{}
				tplSeenTpl = maps.Clone(seenTpl)
			}
			if a.nodeUsesScoped(tpl.expr, tplScoped, tplSeenStmt, tplSeenTpl, depth+1) {
				return true
			}
		}
	case kArr:
		for _, item := range n.args {
			if a.nodeUsesScoped(item, scoped, seenStmt, seenTpl, depth+1) {
				return true
			}
		}
	case kObj:
		for _, entry := range n.entries {
			if a.nodeUsesScoped(entry.value, scoped, seenStmt, seenTpl, depth+1) {
				return true
			}
		}
	case kBinOp, kIndex:
		return a.nodeUsesScoped(n.a, scoped, seenStmt, seenTpl, depth+1) ||
			a.nodeUsesScoped(n.b, scoped, seenStmt, seenTpl, depth+1)
	case kUnaryOp, kMember, kAssign, kNamedArg:
		return a.nodeUsesScoped(n.a, scoped, seenStmt, seenTpl, depth+1)
	case kArgThunk:
		if n.tplCtx != nil {
			var inter map[string]bool
			for k := range scoped {
				if n.tplCtx.scoped[k] {
					if inter == nil {
						inter = map[string]bool{}
					}
					inter[k] = true
				}
			}
			return a.nodeUsesScoped(n.a, inter, seenStmt, seenTpl, depth+1)
		}
		return a.nodeUsesScoped(n.a, scoped, seenStmt, seenTpl, depth+1)
	case kTernary:
		return a.nodeUsesScoped(n.a, scoped, seenStmt, seenTpl, depth+1) ||
			a.nodeUsesScoped(n.b, scoped, seenStmt, seenTpl, depth+1) ||
			a.nodeUsesScoped(n.c, scoped, seenStmt, seenTpl, depth+1)
	}
	return false
}

func (a *wiringAnalyzer) refScope(id string, scoped map[string]bool) (string, map[string]bool) {
	if len(scoped) > 0 && a.stmtUsesScoped(id, scoped) {
		return scopeKey(scoped) + "\x01" + id, scoped
	}
	return id, nil
}

func (a *wiringAnalyzer) refActionScope(id string, scoped map[string]bool) (string, map[string]bool) {
	if len(scoped) > 0 && a.stmtUsesScoped(id, scoped) {
		return scopeKey(scoped), scoped
	}
	return "", nil
}

func (a *wiringAnalyzer) resolveActionTarget(n *node, scoped map[string]bool, step func() bool) *node {
	if n == nil {
		return nil
	}
	var seen map[string]bool
	cur := n
	curScoped := scoped
	for cur != nil {
		if cur.k == kArgThunk {
			curScoped = argThunkScope(cur, curScoped)
			cur = cur.a
			continue
		}
		if cur.k != kRef {
			return cur
		}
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
		_, curScoped = a.refScope(cur.name, curScoped)
		cur = a.stmtExprScoped(stmt, curScoped)
	}
	return cur
}

func (a *wiringAnalyzer) walkActionsFrom(id string) {
	a.walkActionsFromScoped(id, nil)
}

func (a *wiringAnalyzer) walkActionsFromScoped(id string, scoped map[string]bool) {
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
		if expr := a.stmtExpr(stmt); expr != nil {
			for _, arg := range expr.args {
				a.walkActionsExpr(arg, id, nil)
			}
		}
	case valueStatement:
		cacheKey, nextScoped := a.refScope(id, scoped)
		if a.visitedActionScan[cacheKey] || a.activeActionScan[id] {
			return
		}
		a.activeActionScan[id] = true
		a.walkActionsExpr(a.stmtExprScoped(stmt, nextScoped), id, nextScoped)
		delete(a.activeActionScan, id)
		a.visitedActionScan[cacheKey] = true
	}
}

func (a *wiringAnalyzer) walkActionsExpr(n *node, stmtID string, scoped map[string]bool) {
	if n == nil || !a.stepAction() {
		return
	}
	switch n.k {
	case kArgThunk:
		a.walkActionsExpr(n.a, stmtID, argThunkScope(n, scoped))
	case kRef:
		if scoped[n.name] {
			return
		}
		a.walkActionsFromScoped(n.name, scoped)
	case kArr, kTemplateCall:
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
	case kUnaryOp, kMember, kAssign, kNamedArg:
		a.walkActionsExpr(n.a, stmtID, scoped)
	case kTernary:
		a.walkActionsExpr(n.a, stmtID, scoped)
		a.walkActionsExpr(n.b, stmtID, scoped)
		a.walkActionsExpr(n.c, stmtID, scoped)
	case kComp:
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				a.walkActionsExpr(args[0], stmtID, scoped)
				next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
				for i := 2; i < len(args); i++ {
					a.walkActionsExpr(args[i], stmtID, next)
				}
				return
			}
		}
		if a.lib.isWhereCall(n.name) {
			args, _ := resolveDefArgs(n, a.callDefFor(n.name))
			if len(args) >= 3 {
				a.walkActionsExpr(args[0], stmtID, scoped)
				next := cloneScopeWith(scoped, whereVarName(args[1]))
				for i := 2; i < len(args); i++ {
					a.walkActionsExpr(args[i], stmtID, next)
				}
				return
			}
		}
		if a.lib.isCatalogComponent(n) && isActionComponent(n.name) {
			params := a.lib.components[n.name]
			actionArg, hasAction := resolveCallArg(n, params, "action")
			if hasAction && actionArg != nil && actionArg.k != kNull {
				if check := a.checkActionExpr(actionArg, scoped, false); check.invalid {
					label := ""
					if labelArg, ok := resolveCallArg(n, params, "label"); ok {
						label, _ = a.resolveLiteralStringWith(labelArg, scoped, map[string]bool{}, a.stepAction)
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
			for _, ra := range resolvedCallArgs(n, params) {
				if ra.paramName == "action" {
					continue
				}
				a.walkActionsExpr(ra.value, stmtID, scoped)
			}
			return
		}
		for _, arg := range n.args {
			a.walkActionsExpr(arg, stmtID, scoped)
		}
	}
}

func (a *wiringAnalyzer) walkStatement(id string) {
	a.walkStatementScoped(id, nil)
}

func (a *wiringAnalyzer) walkStatementScoped(id string, scoped map[string]bool) {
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
		if expr := a.stmtExpr(stmt); expr != nil {
			for _, arg := range expr.args {
				a.walkExpr(arg, id, nil, false)
			}
		}
	case valueStatement:
		cacheKey, nextScoped := a.refScope(id, scoped)
		if a.visitedNormal[cacheKey] || a.activeNormal[id] {
			return
		}
		a.activeNormal[id] = true
		a.walkExpr(a.stmtExprScoped(stmt, nextScoped), id, nextScoped, false)
		delete(a.activeNormal, id)
		a.visitedNormal[cacheKey] = true
	}
}

func (a *wiringAnalyzer) walkExpr(n *node, stmtID string, scoped map[string]bool, ignoreDollarValue bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kArgThunk:
		a.walkExpr(n.a, stmtID, argThunkScope(n, scoped), ignoreDollarValue)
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
		a.walkStatementScoped(n.name, scoped)
	case kArr, kTemplateCall:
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
	case kUnaryOp, kMember, kNamedArg:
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
		args, _ := resolveDefArgs(n, a.callDefFor("Set"))
		if len(args) >= 1 {
			if target := a.resolveActionTarget(args[0], scoped, a.step); target != nil && target.k == kStateRef {
				a.markActionWrite(target.name, stmtID)
				for i := 1; i < len(args); i++ {
					a.addFlowDepsToTarget(args[i], scoped, ignoreDollarValue, target.name)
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
		args, _ := resolveDefArgs(n, a.callDefFor("Reset"))
		for _, arg := range args {
			if target := a.resolveActionTarget(arg, scoped, a.step); target != nil && target.k == kStateRef {
				a.markActionWrite(target.name, stmtID)
			} else {
				a.walkExpr(arg, stmtID, scoped, ignoreDollarValue)
			}
		}
		return
	}
	if n.name == "Each" {
		args, _ := resolveDefArgs(n, a.callDefFor("Each"))
		if len(args) >= 3 {
			a.walkExpr(args[0], stmtID, scoped, ignoreDollarValue)
			next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
			for i := 2; i < len(args); i++ {
				a.walkExpr(args[i], stmtID, next, ignoreDollarValue)
			}
			return
		}
	}
	if a.lib.isWhereCall(n.name) {
		args, _ := resolveDefArgs(n, a.callDefFor(n.name))
		if len(args) >= 3 {
			a.walkExpr(args[0], stmtID, scoped, ignoreDollarValue)
			next := cloneScopeWith(scoped, whereVarName(args[1]))
			for i := 2; i < len(args); i++ {
				a.walkExpr(args[i], stmtID, next, ignoreDollarValue)
			}
			return
		}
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
	case kArgThunk:
		a.addFlowDepsToTarget(n.a, argThunkScope(n, scoped), ignoreDollarValue, target)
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
		reads := a.getStmtReadsScoped(n.name, scoped)
		for dep := range reads {
			if !a.step() {
				return
			}
			a.addFlowDep(target, dep)
		}
	case kArr, kTemplateCall:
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
	case kUnaryOp, kMember, kNamedArg:
		a.addFlowDepsToTarget(n.a, scoped, ignoreDollarValue, target)
	case kTernary:
		a.addFlowDepsToTarget(n.a, scoped, ignoreDollarValue, target)
		a.addFlowDepsToTarget(n.b, scoped, ignoreDollarValue, target)
		a.addFlowDepsToTarget(n.c, scoped, ignoreDollarValue, target)
	case kComp:
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				a.addFlowDepsToTarget(args[0], scoped, ignoreDollarValue, target)
				next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
				for i := 2; i < len(args); i++ {
					a.addFlowDepsToTarget(args[i], next, ignoreDollarValue, target)
				}
				return
			}
		}
		if a.lib.isWhereCall(n.name) {
			args, _ := resolveDefArgs(n, a.callDefFor(n.name))
			if len(args) >= 3 {
				a.addFlowDepsToTarget(args[0], scoped, ignoreDollarValue, target)
				next := cloneScopeWith(scoped, whereVarName(args[1]))
				for i := 2; i < len(args); i++ {
					a.addFlowDepsToTarget(args[i], next, ignoreDollarValue, target)
				}
				return
			}
		}
		if n.name == "Set" {
			args, _ := resolveDefArgs(n, a.callDefFor("Set"))
			for i := 1; i < len(args); i++ {
				a.addFlowDepsToTarget(args[i], scoped, ignoreDollarValue, target)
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
	case kArgThunk:
		return a.walkActionExpr(n.a, stmtID, argThunkScope(n, scoped), allowAndSkip)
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
		scopeStr, nextScoped := a.refActionScope(n.name, scoped)
		key := actionCheckKey{id: n.name, allowAndSkip: allowAndSkip, scope: scopeStr}
		if cached, ok := a.stmtActionWalk[key]; ok {
			return cached
		}
		if a.activeActionWalk[key] {
			return actionWalkResult{}
		}
		a.activeActionWalk[key] = true
		res := a.walkActionExpr(a.stmtExprScoped(stmt, nextScoped), stmt.id, nextScoped, allowAndSkip)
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
			args, _ := resolveDefArgs(n, a.callDefFor("Set"))
			if len(args) >= 1 {
				if target := a.resolveActionTarget(args[0], scoped, a.step); target != nil && target.k == kStateRef {
					a.markActionWrite(target.name, stmtID)
					for i := 1; i < len(args); i++ {
						a.addFlowDepsToTarget(args[i], scoped, false, target.name)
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
			args, _ := resolveDefArgs(n, a.callDefFor("Reset"))
			var targets map[string]bool
			hasSideEffect := false
			for _, arg := range args {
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
			args, ok := resolveDefArgs(n, a.callDefFor("Action"))
			if ok && len(args) == 1 {
				a.checkActionStepListHazards(args[0], stmtID, scoped)
				return a.walkActionListExpr(args[0], stmtID, scoped)
			}
			for _, arg := range n.args {
				a.walkExpr(arg, stmtID, scoped, false)
			}
			return actionWalkResult{hasSideEffect: true}
		}
		if a.lib != nil && a.lib.submitActions[n.name] {
			args, ok := resolveDefArgs(n, a.callDefFor(n.name))
			if ok && len(args) == 1 {
				return a.walkActionExpr(args[0], stmtID, scoped, false)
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
	case kArgThunk:
		return a.walkActionListExpr(n.a, stmtID, argThunkScope(n, scoped))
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
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
				res := a.walkActionExpr(args[2], stmtID, next, true)
				if res.hasSideEffect || len(res.targets) == 0 {
					a.walkExpr(args[0], stmtID, scoped, false)
				} else {
					a.addFlowDepsToTargets(args[0], scoped, res.targets)
				}
				return res
			}
		}
		if n.name == "Concat" && a.lib != nil && a.lib.calls["Concat"] != nil {
			args, _ := resolveDefArgs(n, a.lib.calls["Concat"])
			var targets map[string]bool
			owned := false
			hasSideEffect := false
			for _, arg := range args {
				res := a.walkActionListExpr(arg, stmtID, scoped)
				a.mergeActionTargetsInto(&targets, &owned, res.targets)
				hasSideEffect = hasSideEffect || res.hasSideEffect
			}
			return actionWalkResult{targets: targets, hasSideEffect: hasSideEffect}
		}
		if a.lib.isWhereCall(n.name) {
			args, _ := resolveDefArgs(n, a.callDefFor(n.name))
			if len(args) >= 3 {
				res := a.walkActionListExpr(args[0], stmtID, scoped)
				next := cloneScopeWith(scoped, whereVarName(args[1]))
				if res.hasSideEffect || len(res.targets) == 0 {
					a.walkExpr(args[2], stmtID, next, false)
				} else {
					a.addFlowDepsToTargets(args[2], next, res.targets)
				}
				return res
			}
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
		scopeStr, nextScoped := a.refActionScope(n.name, scoped)
		key := actionCheckKey{id: n.name, listMode: true, scope: scopeStr}
		if cached, ok := a.stmtActionWalk[key]; ok {
			return cached
		}
		if a.activeActionWalk[key] {
			return actionWalkResult{}
		}
		a.activeActionWalk[key] = true
		res := a.walkActionListExpr(a.stmtExprScoped(stmt, nextScoped), stmt.id, nextScoped)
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
	if labelArg, ok := resolveCallArg(n, params, "label"); ok {
		label, _ = a.resolveLiteralStringWith(labelArg, scoped, map[string]bool{}, a.step)
	}

	var actionTargets map[string]bool
	hasResolvedAction := false
	if isActionComponent(n.name) {
		if actionArg, ok := resolveCallArg(n, params, "action"); ok {
			hasResolvedAction = true
			if actionArg != nil && actionArg.k != kNull {
				actionTargets = a.walkActionExpr(actionArg, stmtID, scoped, false).targets
				if n.name == "Button" && paramIndex(params, "disabled") >= 0 && a.isConditionalNullAction(actionArg, scoped, map[string]bool{}) {
					disabledArg, hasDisabled := resolveCallArg(n, params, "disabled")
					if !hasDisabled || disabledArg == nil || disabledArg.k == kNull {
						a.addCondNullButton(ConditionalNullActionButton{
							StatementID: stmtID,
							Component:   n.name,
							Label:       label,
						})
					}
				}
			}
		}
	}

	if n.name == "Form" && !a.seenFormNode[n] {
		a.seenFormNode[n] = true
		if childArg, ok := resolveCallArg(n, params, "children"); ok {
			summary := a.collectFormSubtree(childArg, scoped)
			a.recordedForms = append(a.recordedForms, recordedForm{
				stmtID:  stmtID,
				summary: summary,
			})
		}
	}

	if a.isVerticalContainer(n, scoped) {
		if childArg, ok := resolveCallArg(n, params, "children"); ok {
			a.checkVerticalChildren(childArg, stmtID, scoped, map[string]bool{})
		}
	}

	bindable := a.lib.bindable[n.name]
	for _, ra := range resolvedCallArgs(n, params) {
		if a.budgetExceeded {
			return
		}
		if hasResolvedAction && ra.paramName == "action" {
			continue
		}
		if ra.paramName == "" {
			a.walkExpr(ra.value, stmtID, scoped, ignoreDollarValue)
			continue
		}
		if bindable[ra.paramName] {
			a.walkBindableProp(ra.value, stmtID, n.name, label, ra.paramName, scoped, map[string]bool{})
			continue
		}
		if isActionComponent(n.name) && len(actionTargets) > 0 && isSelfStyleProp(n.name, ra.paramName) {
			a.walkSelfStyleExpr(ra.value, scoped, actionTargets, false)
			continue
		}
		a.walkExpr(ra.value, stmtID, scoped, ignoreDollarValue)
	}
}

func (a *wiringAnalyzer) walkSelfStyleExpr(n *node, scoped map[string]bool, actionTargets map[string]bool, ignoreDollarValue bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kArgThunk:
		a.walkSelfStyleExpr(n.a, argThunkScope(n, scoped), actionTargets, ignoreDollarValue)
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
		if len(scoped) > 0 && a.stmtUsesScoped(n.name, scoped) {
			reads := a.getStmtReadsScoped(n.name, scoped)
			for varName := range reads {
				if !a.step() {
					break
				}
				if acc := a.usage[varName]; acc != nil && acc.readInContent {
					continue
				}
				if actionTargets[varName] {
					a.markSelfStyleRead(varName)
					continue
				}
				a.markContentRead(varName)
			}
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
	case kArr, kTemplateCall:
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
	case kUnaryOp, kMember, kNamedArg:
		a.walkSelfStyleExpr(n.a, scoped, actionTargets, ignoreDollarValue)
	case kTernary:
		a.walkSelfStyleExpr(n.a, scoped, actionTargets, ignoreDollarValue)
		a.walkSelfStyleExpr(n.b, scoped, actionTargets, ignoreDollarValue)
		a.walkSelfStyleExpr(n.c, scoped, actionTargets, ignoreDollarValue)
	case kComp:
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				a.walkSelfStyleExpr(args[0], scoped, actionTargets, ignoreDollarValue)
				next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
				for i := 2; i < len(args); i++ {
					a.walkSelfStyleExpr(args[i], next, actionTargets, ignoreDollarValue)
				}
				return
			}
		}
		if a.lib.isWhereCall(n.name) {
			args, _ := resolveDefArgs(n, a.callDefFor(n.name))
			if len(args) >= 3 {
				a.walkSelfStyleExpr(args[0], scoped, actionTargets, ignoreDollarValue)
				next := cloneScopeWith(scoped, whereVarName(args[1]))
				for i := 2; i < len(args); i++ {
					a.walkSelfStyleExpr(args[i], next, actionTargets, ignoreDollarValue)
				}
				return
			}
		}
		if n.name == "Set" {
			args, _ := resolveDefArgs(n, a.callDefFor("Set"))
			for i := 1; i < len(args); i++ {
				a.walkSelfStyleExpr(args[i], scoped, actionTargets, ignoreDollarValue)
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
	return a.getStmtReadsScoped(id, nil)
}

func (a *wiringAnalyzer) getStmtReadsScoped(id string, scoped map[string]bool) map[string]bool {
	cacheKey, nextScoped := a.refScope(id, scoped)
	if cached, ok := a.stmtReads[cacheKey]; ok {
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
		a.collectExprReadsInto(a.stmtExprScoped(stmt, nextScoped), nextScoped, false, &sub)
	} else if stmt.kind == queryStatement || stmt.kind == mutationStatement {
		if expr := a.stmtExpr(stmt); expr != nil {
			for _, arg := range expr.args {
				a.collectExprReadsInto(arg, nil, false, &sub)
			}
		}
	}
	delete(a.activeReads, id)
	if !a.budgetExceeded {
		a.stmtReads[cacheKey] = sub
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
	case kArgThunk:
		a.walkBindableProp(n.a, stmtID, compName, label, propName, argThunkScope(n, scoped), seenRef)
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
		if stmt == nil || stmt.kind != valueStatement {
			a.walkStatementScoped(n.name, scoped)
			return
		}
		_, nextScoped := a.refScope(n.name, scoped)
		expr := a.stmtExprScoped(stmt, nextScoped)
		if expr == nil {
			a.walkStatementScoped(n.name, scoped)
			return
		}
		switch expr.k {
		case kStateRef, kAssign, kTernary, kRef, kArgThunk:
			seenRef[n.name] = true
			a.walkBindableProp(expr, stmtID, compName, label, propName, nextScoped, seenRef)
		default:
			a.walkStatementScoped(n.name, scoped)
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
	case kArgThunk:
		return a.resolveLiteralStringWith(n.a, argThunkScope(n, scoped), seen, step)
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
		_, nextScoped := a.refScope(n.name, scoped)
		seen[n.name] = true
		val, ok := a.resolveLiteralStringWith(a.stmtExprScoped(stmt, nextScoped), nextScoped, seen, step)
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
	case kArgThunk:
		return a.isPositiveLiteralNumber(n.a, argThunkScope(n, scoped), seen)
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
		_, nextScoped := a.refScope(n.name, scoped)
		seen[n.name] = true
		return a.isPositiveLiteralNumber(a.stmtExprScoped(stmt, nextScoped), nextScoped, seen)
	}
	return false
}

func (a *wiringAnalyzer) isVerticalContainer(n *node, scoped map[string]bool) bool {
	switch n.name {
	case "Col", "Card", "Form", "Source":
		return true
	case "Box":
		params := a.lib.components[n.name]
		dir, ok := resolveCallArg(n, params, "direction")
		if !ok || dir == nil || dir.k == kNull {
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
	flexArg, ok := resolveCallArg(n, params, "flex")
	if !ok {
		return false
	}
	return a.isPositiveLiteralNumber(flexArg, scoped, map[string]bool{})
}

func (a *wiringAnalyzer) checkVerticalChildren(n *node, stmtID string, scoped map[string]bool, seenRef map[string]bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kArgThunk:
		a.checkVerticalChildren(n.a, stmtID, argThunkScope(n, scoped), seenRef)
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
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
				a.checkVerticalChildren(args[2], stmtID, next, seenRef)
				return
			}
		}
		if n.name == "Concat" && a.lib != nil && a.lib.calls["Concat"] != nil {
			args, _ := resolveDefArgs(n, a.lib.calls["Concat"])
			for _, arg := range args {
				a.checkVerticalChildren(arg, stmtID, scoped, seenRef)
			}
		}
	case kRef:
		if scoped[n.name] || seenRef[n.name] {
			return
		}
		cacheKey, nextScoped := a.refScope(n.name, scoped)
		if a.checkedVertChildStmt[cacheKey] {
			return
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return
		}
		seenRef[n.name] = true
		a.checkVerticalChildren(a.stmtExprScoped(stmt, nextScoped), stmt.id, nextScoped, seenRef)
		delete(seenRef, n.name)
		if !a.budgetExceeded {
			a.checkedVertChildStmt[cacheKey] = true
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
	case kArgThunk:
		a.collectExprReadsInto(n.a, argThunkScope(n, scoped), ignoreDollarValue, out)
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
		sub := a.getStmtReadsScoped(n.name, scoped)
		*out = a.mergeSet(*out, sub)
	case kArr, kTemplateCall:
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
	case kUnaryOp, kMember, kNamedArg:
		a.collectExprReadsInto(n.a, scoped, ignoreDollarValue, out)
	case kTernary:
		a.collectExprReadsInto(n.a, scoped, ignoreDollarValue, out)
		a.collectExprReadsInto(n.b, scoped, ignoreDollarValue, out)
		a.collectExprReadsInto(n.c, scoped, ignoreDollarValue, out)
	case kComp:
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				a.collectExprReadsInto(args[0], scoped, ignoreDollarValue, out)
				next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
				for i := 2; i < len(args); i++ {
					a.collectExprReadsInto(args[i], next, ignoreDollarValue, out)
				}
				return
			}
		}
		if a.lib.isWhereCall(n.name) {
			args, _ := resolveDefArgs(n, a.callDefFor(n.name))
			if len(args) >= 3 {
				a.collectExprReadsInto(args[0], scoped, ignoreDollarValue, out)
				next := cloneScopeWith(scoped, whereVarName(args[1]))
				for i := 2; i < len(args); i++ {
					a.collectExprReadsInto(args[i], next, ignoreDollarValue, out)
				}
				return
			}
		}
		if n.name == "Set" {
			args, _ := resolveDefArgs(n, a.callDefFor("Set"))
			for i := 1; i < len(args); i++ {
				a.collectExprReadsInto(args[i], scoped, ignoreDollarValue, out)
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
	case kArgThunk:
		return a.checkActionExpr(n.a, argThunkScope(n, scoped), allowAndSkip)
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
		case templateStatement:
			return actionCheckResult{invalid: true, detail: fmt.Sprintf("template %q is not an action expression", n.name)}
		}
		scopeStr, nextScoped := a.refActionScope(n.name, scoped)
		key := actionCheckKey{id: n.name, allowAndSkip: allowAndSkip, scope: scopeStr}
		if cached, ok := a.stmtActionCheck[key]; ok {
			return cached
		}
		if a.activeActionCheck[key] {
			return actionCheckResult{}
		}
		a.activeActionCheck[key] = true
		res := a.checkActionExpr(a.stmtExprScoped(stmt, nextScoped), nextScoped, allowAndSkip)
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
			args, ok := resolveDefArgs(n, a.callDefFor("Action"))
			if !ok || len(args) != 1 {
				return actionCheckResult{invalid: true, detail: "Action expects 1 list argument"}
			}
			return a.checkActionListExpr(args[0], scoped)
		}
		if a.lib != nil && a.lib.submitActions[n.name] {
			args, ok := resolveDefArgs(n, a.callDefFor(n.name))
			if !ok || len(args) != 1 {
				return actionCheckResult{invalid: true, detail: fmt.Sprintf("@%s expects 1 action argument", n.name)}
			}
			if args[0] == nil || args[0].k == kNull {
				return actionCheckResult{invalid: true, detail: fmt.Sprintf("@%s requires an action argument", n.name)}
			}
			return a.checkActionExpr(args[0], scoped, false)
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
	case kTemplateCall:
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
	case kArgThunk:
		return a.checkActionListExpr(n.a, argThunkScope(n, scoped))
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
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
				return a.checkActionExpr(args[2], next, true)
			}
		}
		if n.name == "Concat" && a.lib != nil && a.lib.calls["Concat"] != nil {
			args, _ := resolveDefArgs(n, a.lib.calls["Concat"])
			for _, arg := range args {
				if res := a.checkActionListExpr(arg, scoped); res.invalid {
					return res
				}
			}
			return actionCheckResult{}
		}
		if a.lib.isWhereCall(n.name) {
			args, _ := resolveDefArgs(n, a.callDefFor(n.name))
			if len(args) == 3 {
				return a.checkActionListExpr(args[0], scoped)
			}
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
		scopeStr, nextScoped := a.refActionScope(n.name, scoped)
		key := actionCheckKey{id: n.name, listMode: true, scope: scopeStr}
		if cached, ok := a.stmtActionCheck[key]; ok {
			return cached
		}
		if a.activeActionCheck[key] {
			return actionCheckResult{}
		}
		a.activeActionCheck[key] = true
		res := a.checkActionListExpr(a.stmtExprScoped(stmt, nextScoped), nextScoped)
		delete(a.activeActionCheck, key)
		if !a.actionBudgetExceeded {
			a.stmtActionCheck[key] = res
		}
		return res
	case kStr, kNum, kBool, kNull, kObj, kAssign, kUnaryOp, kBinOp, kTemplateCall:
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
	case kNamedArg:
		return a.exprComponent(n.a, scoped)
	case kArgThunk:
		return a.exprComponent(n.a, argThunkScope(n, scoped))
	case kComp:
		if a.lib.isCatalogComponent(n) {
			return n.name, true
		}
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
				return a.exprComponent(args[2], next)
			}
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
		cacheKey, nextScoped := a.refScope(n.name, scoped)
		if cached, ok := a.stmtComponent[cacheKey]; ok {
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
		comp, ok := a.exprComponent(a.stmtExprScoped(stmt, nextScoped), nextScoped)
		delete(a.activeComponent, n.name)
		if !a.budgetExceeded {
			a.stmtComponent[cacheKey] = componentLookupResult{name: comp, ok: ok}
		}
		return comp, ok
	}
	return "", false
}

func addCapped(a, b int) int {
	if a >= maxFormInputCap || b >= maxFormInputCap || a > maxFormInputCap-b {
		return maxFormInputCap
	}
	return a + b
}

func isFormEditableControl(name string) bool {
	switch name {
	case "Input", "TextArea", "Select", "DatePicker", "RadioGroup", "SegmentedControl", "Checkbox", "Slider":
		return true
	}
	return false
}

func (a *wiringAnalyzer) finalizeForms(report *WiringReport) {
	for _, rf := range a.recordedForms {
		if rf.summary == nil {
			continue
		}
		liveSubmit := rf.summary.hasLiveEffect
		if !liveSubmit {
			for target := range rf.summary.submitTargets {
				if acc := a.usage[target]; acc != nil && acc.readInContent {
					liveSubmit = true
					break
				}
			}
		}
		if liveSubmit {
			for varName := range rf.summary.boundEditableVars {
				a.ensureUsage(varName).boundInSubmittedForm = true
			}
		}
		if rf.summary.hasSubmit && rf.summary.inputCount > 0 && !rf.summary.hasRules {
			report.UnruledSubmitForms = append(report.UnruledSubmitForms, UnruledSubmitForm{
				StatementID: rf.stmtID,
				InputCount:  rf.summary.inputCount,
			})
		}
	}
}

func (a *wiringAnalyzer) mergeFormSummary(dst, src *formSubtreeSummary) *formSubtreeSummary {
	if src == nil {
		return dst
	}
	if dst == nil {
		dst = &formSubtreeSummary{}
	}
	dst.inputCount = addCapped(dst.inputCount, src.inputCount)
	if src.hasRules {
		dst.hasRules = true
	}
	if src.hasSubmit {
		dst.hasSubmit = true
	}
	if src.hasLiveEffect {
		dst.hasLiveEffect = true
	}
	if len(src.boundEditableVars) > 0 {
		dst.boundEditableVars = a.mergeSet(dst.boundEditableVars, src.boundEditableVars)
	}
	if len(src.submitTargets) > 0 {
		dst.submitTargets = a.mergeSet(dst.submitTargets, src.submitTargets)
	}
	return dst
}

func (a *wiringAnalyzer) collectFormSubtree(n *node, scoped map[string]bool) *formSubtreeSummary {
	if n == nil || !a.step() {
		return nil
	}
	switch n.k {
	case kNamedArg:
		return a.collectFormSubtree(n.a, scoped)
	case kArgThunk:
		return a.collectFormSubtree(n.a, argThunkScope(n, scoped))
	case kRef:
		if scoped[n.name] || a.activeFormSummary[n.name] {
			return nil
		}
		cacheKey, nextScoped := a.refScope(n.name, scoped)
		if cached, ok := a.stmtFormSummary[cacheKey]; ok {
			return cached
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return nil
		}
		a.activeFormSummary[n.name] = true
		res := a.collectFormSubtree(a.stmtExprScoped(stmt, nextScoped), nextScoped)
		delete(a.activeFormSummary, n.name)
		if !a.budgetExceeded {
			a.stmtFormSummary[cacheKey] = res
		}
		return res
	case kArr, kTemplateCall:
		var out *formSubtreeSummary
		for _, item := range n.args {
			out = a.mergeFormSummary(out, a.collectFormSubtree(item, scoped))
		}
		return out
	case kObj:
		var out *formSubtreeSummary
		for _, entry := range n.entries {
			out = a.mergeFormSummary(out, a.collectFormSubtree(entry.value, scoped))
		}
		return out
	case kTernary:
		var out *formSubtreeSummary
		out = a.mergeFormSummary(out, a.collectFormSubtree(n.b, scoped))
		out = a.mergeFormSummary(out, a.collectFormSubtree(n.c, scoped))
		return out
	case kComp:
		if n.name == "Form" {
			return nil
		}
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
				var out *formSubtreeSummary
				for i := 2; i < len(args); i++ {
					out = a.mergeFormSummary(out, a.collectFormSubtree(args[i], next))
				}
				return out
			}
			return nil
		}
		if a.lib.isWhereCall(n.name) {
			args, _ := resolveDefArgs(n, a.callDefFor(n.name))
			if len(args) >= 1 {
				return a.collectFormSubtree(args[0], scoped)
			}
			return nil
		}
		var out *formSubtreeSummary
		if a.lib.isCatalogComponent(n) {
			params := a.lib.components[n.name]
			if isFormEditableControl(n.name) {
				bindable := a.lib.bindable[n.name]
				for _, ra := range resolvedCallArgs(n, params) {
					if bindable[ra.paramName] {
						if out == nil {
							out = &formSubtreeSummary{}
						}
						a.collectBindableVars(ra.value, scoped, map[string]bool{}, &out.boundEditableVars)
					}
				}
				if n.name == "Input" || n.name == "TextArea" {
					if out == nil {
						out = &formSubtreeSummary{}
					}
					out.inputCount = addCapped(out.inputCount, 1)
				}
				if rulesArg, ok := resolveCallArg(n, params, "rules"); ok && a.isNonEmptyRules(rulesArg, scoped, map[string]bool{}) {
					if out == nil {
						out = &formSubtreeSummary{}
					}
					out.hasRules = true
				}
			}
			if isActionComponent(n.name) {
				if actionArg, ok := resolveCallArg(n, params, "action"); ok && actionArg != nil && actionArg.k != kNull {
					sub := a.collectSubmitInAction(actionArg, scoped)
					if sub.hasSubmit {
						if out == nil {
							out = &formSubtreeSummary{}
						}
						out.hasSubmit = true
						if sub.hasLiveEffect {
							out.hasLiveEffect = true
						}
						if len(sub.targets) > 0 {
							out.submitTargets = a.mergeSet(out.submitTargets, sub.targets)
						}
					}
				}
			}
			for _, ra := range resolvedCallArgs(n, params) {
				if isActionComponent(n.name) && ra.paramName == "action" {
					continue
				}
				out = a.mergeFormSummary(out, a.collectFormSubtree(ra.value, scoped))
			}
			return out
		}
		for _, arg := range n.args {
			out = a.mergeFormSummary(out, a.collectFormSubtree(arg, scoped))
		}
		return out
	}
	return nil
}

func (a *wiringAnalyzer) collectBindableVars(n *node, scoped map[string]bool, seen map[string]bool, out *map[string]bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kNamedArg:
		a.collectBindableVars(n.a, scoped, seen, out)
	case kArgThunk:
		a.collectBindableVars(n.a, argThunkScope(n, scoped), seen, out)
	case kStateRef, kAssign:
		if *out == nil {
			*out = map[string]bool{}
		}
		(*out)[n.name] = true
	case kTernary:
		a.collectBindableVars(n.b, scoped, seen, out)
		a.collectBindableVars(n.c, scoped, seen, out)
	case kRef:
		if scoped[n.name] || seen[n.name] {
			return
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return
		}
		_, nextScoped := a.refScope(n.name, scoped)
		expr := a.stmtExprScoped(stmt, nextScoped)
		if expr == nil {
			return
		}
		seen[n.name] = true
		a.collectBindableVars(expr, nextScoped, seen, out)
	}
}

func (a *wiringAnalyzer) isNonEmptyRules(n *node, scoped map[string]bool, seen map[string]bool) bool {
	if n == nil || !a.step() {
		return false
	}
	switch n.k {
	case kNull:
		return false
	case kNamedArg:
		return a.isNonEmptyRules(n.a, scoped, seen)
	case kArgThunk:
		return a.isNonEmptyRules(n.a, argThunkScope(n, scoped), seen)
	case kRef:
		if scoped[n.name] || seen[n.name] {
			return false
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return false
		}
		_, nextScoped := a.refScope(n.name, scoped)
		seen[n.name] = true
		return a.isNonEmptyRules(a.stmtExprScoped(stmt, nextScoped), nextScoped, seen)
	case kTernary:
		return a.isNonEmptyRules(n.b, scoped, seen) || a.isNonEmptyRules(n.c, scoped, seen)
	case kObj:
		for _, entry := range n.entries {
			if entry.value == nil || entry.value.k == kNull {
				continue
			}
			if entry.value.k == kBool && !entry.value.boolean {
				continue
			}
			return true
		}
		return false
	default:
		return true
	}
}

func (a *wiringAnalyzer) mergeSubmitScan(dst, src formSubmitScan) formSubmitScan {
	if src.hasSubmit {
		dst.hasSubmit = true
	}
	if src.hasLiveEffect {
		dst.hasLiveEffect = true
	}
	if len(src.targets) > 0 {
		dst.targets = a.mergeSet(dst.targets, src.targets)
	}
	return dst
}

func (a *wiringAnalyzer) mergeActionTargetScan(dst, src actionTargetScan) actionTargetScan {
	if src.hasLiveEffect {
		dst.hasLiveEffect = true
	}
	if len(src.targets) > 0 {
		dst.targets = a.mergeSet(dst.targets, src.targets)
	}
	return dst
}

func (a *wiringAnalyzer) collectSubmitInAction(n *node, scoped map[string]bool) formSubmitScan {
	if n == nil || n.k == kNull || !a.step() {
		return formSubmitScan{}
	}
	switch n.k {
	case kNamedArg:
		return a.collectSubmitInAction(n.a, scoped)
	case kArgThunk:
		return a.collectSubmitInAction(n.a, argThunkScope(n, scoped))
	case kRef:
		if scoped[n.name] || a.activeSubmitScan[n.name] {
			return formSubmitScan{}
		}
		cacheKey, nextScoped := a.refScope(n.name, scoped)
		if cached, ok := a.stmtSubmitScan[cacheKey]; ok {
			return cached
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return formSubmitScan{}
		}
		a.activeSubmitScan[n.name] = true
		res := a.collectSubmitInAction(a.stmtExprScoped(stmt, nextScoped), nextScoped)
		delete(a.activeSubmitScan, n.name)
		if !a.budgetExceeded {
			a.stmtSubmitScan[cacheKey] = res
		}
		return res
	case kTernary:
		var out formSubmitScan
		out = a.mergeSubmitScan(out, a.collectSubmitInAction(n.b, scoped))
		out = a.mergeSubmitScan(out, a.collectSubmitInAction(n.c, scoped))
		return out
	case kBinOp:
		if n.name == "&&" {
			return a.collectSubmitInAction(n.b, scoped)
		}
	case kArr:
		var out formSubmitScan
		for _, item := range n.args {
			out = a.mergeSubmitScan(out, a.collectSubmitInAction(item, scoped))
		}
		return out
	case kComp:
		if a.lib != nil && a.lib.submitActions[n.name] {
			res := formSubmitScan{hasSubmit: true}
			args, ok := resolveDefArgs(n, a.callDefFor(n.name))
			if ok && len(args) == 1 {
				scan := a.collectActionWriteTargets(args[0], scoped)
				res.targets = scan.targets
				res.hasLiveEffect = scan.hasLiveEffect
			}
			return res
		}
		if n.name == "Action" {
			args, ok := resolveDefArgs(n, a.callDefFor("Action"))
			if ok && len(args) == 1 {
				return a.collectSubmitInAction(args[0], scoped)
			}
		}
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				return a.collectSubmitInAction(args[2], cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1]))))
			}
		}
		if n.name == "Concat" && a.lib != nil && a.lib.calls["Concat"] != nil {
			args, _ := resolveDefArgs(n, a.lib.calls["Concat"])
			var out formSubmitScan
			for _, arg := range args {
				out = a.mergeSubmitScan(out, a.collectSubmitInAction(arg, scoped))
			}
			return out
		}
		if a.lib.isWhereCall(n.name) {
			args, _ := resolveDefArgs(n, a.callDefFor(n.name))
			if len(args) >= 1 {
				return a.collectSubmitInAction(args[0], scoped)
			}
		}
	}
	return formSubmitScan{}
}

func (a *wiringAnalyzer) collectActionWriteTargets(n *node, scoped map[string]bool) actionTargetScan {
	if n == nil || n.k == kNull || !a.step() {
		return actionTargetScan{}
	}
	switch n.k {
	case kNamedArg:
		return a.collectActionWriteTargets(n.a, scoped)
	case kArgThunk:
		return a.collectActionWriteTargets(n.a, argThunkScope(n, scoped))
	case kRef:
		if scoped[n.name] || a.activeWriteTargets[n.name] {
			return actionTargetScan{}
		}
		cacheKey, nextScoped := a.refScope(n.name, scoped)
		if cached, ok := a.stmtWriteTargets[cacheKey]; ok {
			return cached
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return actionTargetScan{}
		}
		a.activeWriteTargets[n.name] = true
		res := a.collectActionWriteTargets(a.stmtExprScoped(stmt, nextScoped), nextScoped)
		delete(a.activeWriteTargets, n.name)
		if !a.budgetExceeded {
			a.stmtWriteTargets[cacheKey] = res
		}
		return res
	case kTernary:
		var out actionTargetScan
		out = a.mergeActionTargetScan(out, a.collectActionWriteTargets(n.b, scoped))
		out = a.mergeActionTargetScan(out, a.collectActionWriteTargets(n.c, scoped))
		return out
	case kBinOp:
		if n.name == "&&" {
			return a.collectActionWriteTargets(n.b, scoped)
		}
	case kArr:
		var out actionTargetScan
		for _, item := range n.args {
			out = a.mergeActionTargetScan(out, a.collectActionWriteTargets(item, scoped))
		}
		return out
	case kComp:
		if n.name == "Set" {
			args, _ := resolveDefArgs(n, a.callDefFor("Set"))
			if len(args) >= 1 {
				if target := a.resolveActionTarget(args[0], scoped, a.step); target != nil && target.k == kStateRef {
					return actionTargetScan{targets: map[string]bool{target.name: true}}
				}
			}
			return actionTargetScan{}
		}
		if n.name == "Reset" {
			args, _ := resolveDefArgs(n, a.callDefFor("Reset"))
			var out map[string]bool
			for _, arg := range args {
				if target := a.resolveActionTarget(arg, scoped, a.step); target != nil && target.k == kStateRef {
					if out == nil {
						out = map[string]bool{}
					}
					out[target.name] = true
				}
			}
			return actionTargetScan{targets: out}
		}
		if n.name == "Action" {
			args, ok := resolveDefArgs(n, a.callDefFor("Action"))
			if ok && len(args) == 1 {
				return a.collectActionWriteTargets(args[0], scoped)
			}
		}
		if a.lib != nil && a.lib.submitActions[n.name] {
			args, ok := resolveDefArgs(n, a.callDefFor(n.name))
			if ok && len(args) == 1 {
				return a.collectActionWriteTargets(args[0], scoped)
			}
		}
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				return a.collectActionWriteTargets(args[2], cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1]))))
			}
		}
		if n.name == "Concat" && a.lib != nil && a.lib.calls["Concat"] != nil {
			args, _ := resolveDefArgs(n, a.lib.calls["Concat"])
			var out actionTargetScan
			for _, arg := range args {
				out = a.mergeActionTargetScan(out, a.collectActionWriteTargets(arg, scoped))
			}
			return out
		}
		if a.lib.isWhereCall(n.name) {
			args, _ := resolveDefArgs(n, a.callDefFor(n.name))
			if len(args) >= 1 {
				return a.collectActionWriteTargets(args[0], scoped)
			}
		}
		if a.lib != nil {
			if def := a.lib.calls[n.name]; def != nil && def.kind == "action" {
				if def.builtin {
					if validBuiltinActionShape(n, func(arg *node) *node {
						return a.resolveActionTarget(arg, scoped, a.step)
					}) {
						return actionTargetScan{hasLiveEffect: true}
					}
				} else if _, ok := resolveDefArgs(n, def); ok {
					return actionTargetScan{hasLiveEffect: true}
				}
			}
		}
	}
	return actionTargetScan{}
}

func (a *wiringAnalyzer) resolveExprRef(n *node, scoped map[string]bool, seen map[string]bool) (*node, map[string]bool) {
	cur := n
	curScoped := scoped
	for cur != nil {
		if cur.k == kNamedArg {
			cur = cur.a
			continue
		}
		if cur.k == kArgThunk {
			curScoped = argThunkScope(cur, curScoped)
			cur = cur.a
			continue
		}
		if cur.k != kRef {
			return cur, curScoped
		}
		if !a.step() || curScoped[cur.name] || seen[cur.name] {
			return cur, curScoped
		}
		stmt := a.stmts.byID[cur.name]
		if stmt == nil || stmt.kind != valueStatement {
			return cur, curScoped
		}
		seen[cur.name] = true
		_, curScoped = a.refScope(cur.name, curScoped)
		cur = a.stmtExprScoped(stmt, curScoped)
	}
	return cur, curScoped
}

func (a *wiringAnalyzer) isConditionalNullAction(n *node, scoped map[string]bool, seen map[string]bool) bool {
	resolved, curScoped := a.resolveExprRef(n, scoped, seen)
	if resolved == nil || resolved.k != kTernary {
		return false
	}
	return a.branchHasNull(resolved, curScoped, map[string]bool{}, 0) && a.branchHasNonNull(resolved, curScoped, map[string]bool{}, 0)
}

func (a *wiringAnalyzer) branchHasNull(n *node, scoped map[string]bool, seen map[string]bool, depth int) bool {
	if n == nil || depth > maxASTMatchDepth || !a.step() {
		return false
	}
	resolved, curScoped := a.resolveExprRef(n, scoped, seen)
	if resolved == nil || resolved.k == kNull {
		return true
	}
	if resolved.k == kTernary {
		return a.branchHasNull(resolved.b, curScoped, seen, depth+1) || a.branchHasNull(resolved.c, curScoped, seen, depth+1)
	}
	return false
}

func (a *wiringAnalyzer) branchHasNonNull(n *node, scoped map[string]bool, seen map[string]bool, depth int) bool {
	if n == nil || depth > maxASTMatchDepth || !a.step() {
		return false
	}
	resolved, curScoped := a.resolveExprRef(n, scoped, seen)
	if resolved == nil || resolved.k == kNull {
		return false
	}
	if resolved.k == kTernary {
		return a.branchHasNonNull(resolved.b, curScoped, seen, depth+1) || a.branchHasNonNull(resolved.c, curScoped, seen, depth+1)
	}
	return true
}

var negativeStateExactWords = map[string]bool{
	"muted":        true,
	"hidden":       true,
	"disabled":     true,
	"closed":       true,
	"collapsed":    true,
	"excluded":     true,
	"blocked":      true,
	"archived":     true,
	"dismissed":    true,
	"ignored":      true,
	"removed":      true,
	"deleted":      true,
	"inactive":     true,
	"suppressed":   true,
	"snoozed":      true,
	"paused":       true,
	"silenced":     true,
	"off":          true,
	"unsubscribed": true,
}

var negativeStatePrefixes = []string{
	"muted",
	"hidden",
	"disabled",
	"closed",
	"collapsed",
	"excluded",
	"blocked",
	"archived",
	"dismissed",
	"ignored",
	"removed",
	"deleted",
	"inactive",
	"suppressed",
	"snoozed",
	"paused",
	"silenced",
	"unsubscribed",
}

var futureCounterPrefixes = []string{
	"next",
	"counter",
	"seq",
	"upcoming",
}

func splitIdentifierWords(name string) []string {
	name = strings.TrimPrefix(name, "$")
	var words []string
	start := -1
	isLower := func(c byte) bool { return c >= 'a' && c <= 'z' }
	isUpper := func(c byte) bool { return c >= 'A' && c <= 'Z' }
	isLetter := func(c byte) bool { return isLower(c) || isUpper(c) }
	for i := 0; i <= len(name); i++ {
		if i == len(name) || !isLetter(name[i]) {
			if start >= 0 {
				words = append(words, strings.ToLower(name[start:i]))
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
			continue
		}
		if isUpper(name[i]) && (isLower(name[i-1]) || (i+1 < len(name) && isLower(name[i+1]))) {
			words = append(words, strings.ToLower(name[start:i]))
			start = i
		}
	}
	return words
}

func isNegativeSemanticsStateVar(name string) bool {
	for _, w := range splitIdentifierWords(name) {
		if negativeStateExactWords[w] {
			return true
		}
		for _, prefix := range negativeStatePrefixes {
			if strings.HasPrefix(w, prefix) {
				return true
			}
		}
	}
	return false
}

func isFutureCounterStateVar(name string) bool {
	for _, w := range splitIdentifierWords(name) {
		for _, prefix := range futureCounterPrefixes {
			if strings.HasPrefix(w, prefix) {
				return true
			}
		}
	}
	return false
}

var negativeToggleWords = map[string]bool{
	"disabled":     true,
	"off":          true,
	"removed":      true,
	"untracked":    true,
	"unpinned":     true,
	"unliked":      true,
	"unsubscribed": true,
	"cleared":      true,
	"hidden":       true,
	"closed":       true,
}

var positiveToggleWords = map[string]bool{
	"enabled":    true,
	"on":         true,
	"added":      true,
	"tracked":    true,
	"pinned":     true,
	"liked":      true,
	"subscribed": true,
	"active":     true,
	"shown":      true,
	"opened":     true,
}

func extractWordsFromString(s string, into *[]string) {
	start := -1
	for i := 0; i <= len(s); i++ {
		isLetter := i < len(s) && ((s[i] >= 'a' && s[i] <= 'z') || (s[i] >= 'A' && s[i] <= 'Z'))
		if isLetter {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			*into = append(*into, strings.ToLower(s[start:i]))
			start = -1
		}
	}
}

func (a *wiringAnalyzer) extractStringWords(n *node, scoped map[string]bool, seen map[string]bool, depth int) []string {
	var words []string
	var walk func(*node, map[string]bool, int)
	walk = func(cur *node, curScoped map[string]bool, d int) {
		if cur == nil || d > maxASTMatchDepth || !a.step() {
			return
		}
		switch cur.k {
		case kNamedArg:
			walk(cur.a, curScoped, d+1)
		case kArgThunk:
			walk(cur.a, argThunkScope(cur, curScoped), d+1)
		case kStr:
			extractWordsFromString(cur.str, &words)
		case kBinOp:
			if cur.name == "+" {
				walk(cur.a, curScoped, d+1)
				walk(cur.b, curScoped, d+1)
			}
		case kRef:
			if curScoped[cur.name] || seen[cur.name] {
				return
			}
			stmt := a.stmts.byID[cur.name]
			if stmt == nil || stmt.kind != valueStatement {
				return
			}
			_, nextScoped := a.refScope(cur.name, curScoped)
			seen[cur.name] = true
			walk(a.stmtExprScoped(stmt, nextScoped), nextScoped, d+1)
		}
	}
	walk(n, scoped, depth)
	return words
}

func isInvertedTogglePolarity(trueWords, falseWords []string) bool {
	if len(trueWords) == 0 || len(falseWords) == 0 {
		return false
	}
	trueSet := make(map[string]bool, len(trueWords))
	for _, w := range trueWords {
		trueSet[w] = true
	}
	falseSet := make(map[string]bool, len(falseWords))
	for _, w := range falseWords {
		falseSet[w] = true
	}
	trueNeg, truePos := false, false
	for w := range trueSet {
		if falseSet[w] {
			continue
		}
		if negativeToggleWords[w] {
			trueNeg = true
		}
		if positiveToggleWords[w] {
			truePos = true
		}
	}
	falseNeg, falsePos := false, false
	for w := range falseSet {
		if trueSet[w] {
			continue
		}
		if negativeToggleWords[w] {
			falseNeg = true
		}
		if positiveToggleWords[w] {
			falsePos = true
		}
	}
	return trueNeg && !truePos && falsePos && !falseNeg
}

func unwrapNamed(n *node) *node {
	for n != nil && n.k == kNamedArg {
		n = n.a
	}
	return n
}

func unwrapNamedOrThunk(n *node) *node {
	for n != nil && (n.k == kNamedArg || n.k == kArgThunk) {
		n = n.a
	}
	return n
}

func sameExprAST(x, y *node, depth int) bool {
	if depth > maxASTMatchDepth {
		return false
	}
	x, y = unwrapNamedOrThunk(x), unwrapNamedOrThunk(y)
	if x == y {
		return true
	}
	if x == nil || y == nil || x.k != y.k {
		return false
	}
	switch x.k {
	case kStr:
		return x.str == y.str
	case kNum:
		return x.num == y.num
	case kBool:
		return x.boolean == y.boolean
	case kNull:
		return true
	case kStateRef, kRef, kRuntimeRef, kPh:
		return x.name == y.name
	case kUnaryOp, kMember, kAssign:
		return x.name == y.name && sameExprAST(x.a, y.a, depth+1)
	case kBinOp, kIndex:
		return x.name == y.name && sameExprAST(x.a, y.a, depth+1) && sameExprAST(x.b, y.b, depth+1)
	case kTernary:
		return sameExprAST(x.a, y.a, depth+1) && sameExprAST(x.b, y.b, depth+1) && sameExprAST(x.c, y.c, depth+1)
	case kArr:
		if len(x.args) != len(y.args) {
			return false
		}
		for i := range x.args {
			if !sameExprAST(x.args[i], y.args[i], depth+1) {
				return false
			}
		}
		return true
	case kObj:
		if len(x.entries) != len(y.entries) {
			return false
		}
		for i := range x.entries {
			if x.entries[i].key != y.entries[i].key || !sameExprAST(x.entries[i].value, y.entries[i].value, depth+1) {
				return false
			}
		}
		return true
	case kComp, kTemplateCall:
		if x.name != y.name || len(x.args) != len(y.args) {
			return false
		}
		for i := range x.args {
			if !sameExprAST(x.args[i], y.args[i], depth+1) {
				return false
			}
		}
		return true
	}
	return false
}

func (a *wiringAnalyzer) twoArgFnArgs(n *node) (*node, *node, bool) {
	if n == nil || n.k != kComp {
		return nil, nil, false
	}
	if def := a.callDefFor(n.name); def != nil && hasNamedArgs(n.args) {
		args, ok := resolveDefArgs(n, def)
		if !ok || len(args) < 2 {
			return nil, nil, false
		}
		return args[0], args[1], true
	}
	if len(n.args) < 2 {
		return nil, nil, false
	}
	return unwrapNamed(n.args[0]), unwrapNamed(n.args[1]), true
}

func (a *wiringAnalyzer) isCountCallOf(n *node, listVar string, scoped map[string]bool) bool {
	if n == nil {
		return false
	}
	n, scoped = unwrapNamedWithScope(n, scoped)
	if n == nil || n.k != kComp || n.name != "Count" {
		return false
	}
	args, ok := resolveDefArgs(n, a.callDefFor("Count"))
	if !ok || len(args) != 1 {
		return false
	}
	target := a.resolveActionTarget(args[0], scoped, a.step)
	return target != nil && target.k == kStateRef && target.name == listVar
}

func (a *wiringAnalyzer) isCountPlusOne(n *node, listVar string, scoped map[string]bool) bool {
	n, scoped = unwrapNamedWithScope(n, scoped)
	if n == nil || n.k != kBinOp || n.name != "+" {
		return false
	}
	left, leftScoped := unwrapNamedWithScope(n.a, scoped)
	right, rightScoped := unwrapNamedWithScope(n.b, scoped)
	if left == nil || right == nil {
		return false
	}
	if a.isCountCallOf(left, listVar, leftScoped) && right.k == kNum && right.num == 1 {
		return true
	}
	if a.isCountCallOf(right, listVar, rightScoped) && left.k == kNum && left.num == 1 {
		return true
	}
	return false
}

func (a *wiringAnalyzer) containsCountPlusOne(n *node, listVar string, scoped map[string]bool, seen map[string]bool, depth int) bool {
	if n == nil || depth > maxASTMatchDepth || !a.step() {
		return false
	}
	n, scoped = unwrapNamedWithScope(n, scoped)
	if n == nil {
		return false
	}
	if a.isCountPlusOne(n, listVar, scoped) {
		return true
	}
	switch n.k {
	case kRef:
		if scoped[n.name] || seen[n.name] {
			return false
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return false
		}
		_, nextScoped := a.refScope(n.name, scoped)
		seen[n.name] = true
		return a.containsCountPlusOne(a.stmtExprScoped(stmt, nextScoped), listVar, nextScoped, seen, depth+1)
	case kArr, kTemplateCall:
		for _, item := range n.args {
			if a.containsCountPlusOne(item, listVar, scoped, seen, depth+1) {
				return true
			}
		}
	case kObj:
		for _, entry := range n.entries {
			if a.containsCountPlusOne(entry.value, listVar, scoped, seen, depth+1) {
				return true
			}
		}
	case kBinOp, kIndex:
		return a.containsCountPlusOne(n.a, listVar, scoped, seen, depth+1) ||
			a.containsCountPlusOne(n.b, listVar, scoped, seen, depth+1)
	case kUnaryOp, kMember, kAssign:
		return a.containsCountPlusOne(n.a, listVar, scoped, seen, depth+1)
	case kTernary:
		return a.containsCountPlusOne(n.a, listVar, scoped, seen, depth+1) ||
			a.containsCountPlusOne(n.b, listVar, scoped, seen, depth+1) ||
			a.containsCountPlusOne(n.c, listVar, scoped, seen, depth+1)
	case kComp:
		for _, arg := range n.args {
			if a.containsCountPlusOne(arg, listVar, scoped, seen, depth+1) {
				return true
			}
		}
	}
	return false
}

type actionStep struct {
	node   *node
	scoped map[string]bool
}

func (a *wiringAnalyzer) flattenActionSteps(n *node, scoped map[string]bool, seen map[string]bool, out *[]actionStep, depth int) {
	if n == nil || depth > maxASTMatchDepth || !a.step() {
		return
	}
	resolved, curScoped := a.resolveExprRef(n, scoped, seen)
	if resolved == nil {
		return
	}
	switch resolved.k {
	case kArr:
		for _, item := range resolved.args {
			*out = append(*out, actionStep{node: item, scoped: curScoped})
		}
	case kComp:
		if resolved.name == "Concat" && a.lib != nil && a.lib.calls["Concat"] != nil {
			args, _ := resolveDefArgs(resolved, a.lib.calls["Concat"])
			for _, arg := range args {
				a.flattenActionSteps(arg, curScoped, seen, out, depth+1)
			}
		}
	}
}

type toggledEntry struct {
	stepIdx int
	key     *node
}

type mutatedCountEntry struct {
	stepIdx int
	fn      string
}

func (a *wiringAnalyzer) inspectStepSets(n *node, scoped map[string]bool, seen map[string]bool, depth int, visit func(target string, rhs *node, rhsScoped map[string]bool)) {
	if n == nil || depth > maxASTMatchDepth || !a.step() {
		return
	}
	cur, curScoped := a.resolveExprRef(n, scoped, seen)
	if cur == nil {
		return
	}
	switch cur.k {
	case kBinOp:
		if cur.name == "&&" {
			a.inspectStepSets(cur.b, curScoped, seen, depth+1, visit)
		}
	case kTernary:
		a.inspectStepSets(cur.b, curScoped, seen, depth+1, visit)
		a.inspectStepSets(cur.c, curScoped, seen, depth+1, visit)
	case kComp:
		if cur.name == "Set" {
			args, _ := resolveDefArgs(cur, a.callDefFor("Set"))
			if len(args) >= 2 {
				if target := a.resolveActionTarget(args[0], curScoped, a.step); target != nil && target.k == kStateRef {
					visit(target.name, args[1], curScoped)
				}
			}
		}
	}
}

func (a *wiringAnalyzer) checkToggleInversionInExpr(
	n *node,
	scoped map[string]bool,
	seen map[string]bool,
	depth int,
	stmtID string,
	stepIdx int,
	otherVar string,
	toggled map[string][]toggledEntry,
) {
	if n == nil || depth > maxASTMatchDepth || !a.step() {
		return
	}
	cur, scoped := unwrapNamedWithScope(n, scoped)
	if cur == nil {
		return
	}
	switch cur.k {
	case kRef:
		if scoped[cur.name] || seen[cur.name] {
			return
		}
		stmt := a.stmts.byID[cur.name]
		if stmt == nil || stmt.kind != valueStatement {
			return
		}
		_, nextScoped := a.refScope(cur.name, scoped)
		seen[cur.name] = true
		a.checkToggleInversionInExpr(a.stmtExprScoped(stmt, nextScoped), nextScoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
	case kTernary:
		cond, condScoped := a.resolveExprRef(cur.a, scoped, map[string]bool{})
		if cond != nil && cond.k == kComp && cond.name == "Includes" {
			if listArg, keyArg, ok := a.twoArgFnArgs(cond); ok {
				if listTarget := a.resolveActionTarget(listArg, condScoped, a.step); listTarget != nil && listTarget.k == kStateRef && listTarget.name != otherVar && !isNegativeSemanticsStateVar(listTarget.name) {
					entries := toggled[listTarget.name]
					for _, entry := range entries {
						if sameExprAST(keyArg, entry.key, 0) {
							trueWords := a.extractStringWords(cur.b, scoped, map[string]bool{}, 0)
							falseWords := a.extractStringWords(cur.c, scoped, map[string]bool{}, 0)
							if isInvertedTogglePolarity(trueWords, falseWords) {
								a.addActionHazard(ActionHazard{
									Kind:        ActionHazardToggleNoticeInversion,
									StatementID: stmtID,
									StateVar:    listTarget.name,
									Message: fmt.Sprintf(
										"step %d writes %s using @Includes(%s, ...) after step %d already toggled %s; branches appear inverted because step %d reads %s after @Toggle has updated it",
										stepIdx+1, otherVar, listTarget.name, entry.stepIdx+1, listTarget.name, stepIdx+1, listTarget.name,
									),
								})
								break
							}
						}
					}
				}
			}
		}
		a.checkToggleInversionInExpr(cur.a, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
		a.checkToggleInversionInExpr(cur.b, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
		a.checkToggleInversionInExpr(cur.c, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
	case kBinOp, kIndex:
		a.checkToggleInversionInExpr(cur.a, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
		a.checkToggleInversionInExpr(cur.b, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
	case kUnaryOp, kMember, kAssign:
		a.checkToggleInversionInExpr(cur.a, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
	case kArr, kTemplateCall:
		for _, item := range cur.args {
			a.checkToggleInversionInExpr(item, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
		}
	case kObj:
		for _, entry := range cur.entries {
			a.checkToggleInversionInExpr(entry.value, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
		}
	case kComp:
		if cur.name == "Action" {
			return
		}
		for _, arg := range cur.args {
			a.checkToggleInversionInExpr(arg, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
		}
	}
}

func (a *wiringAnalyzer) stepHasPostMutateCountPlusOne(n *node, listVar string, scoped map[string]bool, seen map[string]bool, depth int) bool {
	if n == nil || depth > maxASTMatchDepth || !a.step() {
		return false
	}
	cur, curScoped := a.resolveExprRef(n, scoped, seen)
	if cur == nil {
		return false
	}
	switch cur.k {
	case kBinOp:
		if cur.name == "&&" {
			return a.containsCountPlusOne(cur.a, listVar, curScoped, map[string]bool{}, 0) ||
				a.stepHasPostMutateCountPlusOne(cur.b, listVar, curScoped, seen, depth+1)
		}
	case kTernary:
		return a.containsCountPlusOne(cur.a, listVar, curScoped, map[string]bool{}, 0) ||
			a.stepHasPostMutateCountPlusOne(cur.b, listVar, curScoped, seen, depth+1) ||
			a.stepHasPostMutateCountPlusOne(cur.c, listVar, curScoped, seen, depth+1)
	case kComp:
		if cur.name == "Set" {
			args, _ := resolveDefArgs(cur, a.callDefFor("Set"))
			if len(args) >= 2 {
				if target := a.resolveActionTarget(args[0], curScoped, a.step); target != nil && target.k == kStateRef {
					if isFutureCounterStateVar(target.name) {
						return false
					}
					return a.containsCountPlusOne(args[1], listVar, curScoped, map[string]bool{}, 0)
				}
			}
		}
	}
	return a.containsCountPlusOne(cur, listVar, curScoped, map[string]bool{}, 0)
}

func (a *wiringAnalyzer) checkActionStepListHazards(stepsExpr *node, stmtID string, scoped map[string]bool) {
	resolved, resScoped := a.resolveExprRef(stepsExpr, scoped, map[string]bool{})
	if resolved == nil || a.checkedActionHazard[resolved] {
		return
	}
	a.checkedActionHazard[resolved] = true

	var steps []actionStep
	a.flattenActionSteps(resolved, resScoped, map[string]bool{}, &steps, 0)
	if len(steps) < 2 {
		return
	}

	toggled := map[string][]toggledEntry{}
	mutatedCount := map[string]mutatedCountEntry{}
	var mutatedOrder []string

	for stepIdx, rawStep := range steps {
		if !a.step() {
			return
		}
		step, stepScoped := a.resolveExprRef(rawStep.node, rawStep.scoped, map[string]bool{})
		if step == nil {
			continue
		}

		if len(toggled) > 0 {
			a.inspectStepSets(step, stepScoped, map[string]bool{}, 0, func(otherVar string, rhs *node, rhsScoped map[string]bool) {
				a.checkToggleInversionInExpr(rhs, rhsScoped, map[string]bool{}, 0, stmtID, stepIdx, otherVar, toggled)
			})
		}

		var selfMutateList string
		if step.k == kComp && step.name == "Set" {
			args, _ := resolveDefArgs(step, a.callDefFor("Set"))
			if len(args) >= 2 {
				if target := a.resolveActionTarget(args[0], stepScoped, a.step); target != nil && target.k == kStateRef {
					rhs, rhsScoped := a.resolveExprRef(args[1], stepScoped, map[string]bool{})
					if rhs != nil && rhs.k == kComp && (rhs.name == "Append" || rhs.name == "Prepend") {
						if listArg, _, ok := a.twoArgFnArgs(rhs); ok {
							if listTarget := a.resolveActionTarget(listArg, rhsScoped, a.step); listTarget != nil && listTarget.k == kStateRef && listTarget.name == target.name {
								selfMutateList = target.name
							}
						}
					}
				}
			}
		}

		if len(mutatedCount) > 0 {
			for _, listVar := range mutatedOrder {
				entry, active := mutatedCount[listVar]
				if !active || listVar == selfMutateList {
					continue
				}
				if a.stepHasPostMutateCountPlusOne(step, listVar, stepScoped, map[string]bool{}, 0) {
					a.addActionHazard(ActionHazard{
						Kind:        ActionHazardPostMutateCountPlusOne,
						StatementID: stmtID,
						StateVar:    listVar,
						Message: fmt.Sprintf(
							"step %d evaluates @Count(%s) + 1 after step %d already mutated %s via @%s; %s already grew by 1 so use @Count(%s) instead of @Count(%s) + 1",
							stepIdx+1, listVar, entry.stepIdx+1, listVar, entry.fn, listVar, listVar, listVar,
						),
					})
				}
			}
		}

		if step.k == kComp && step.name == "Set" {
			args, _ := resolveDefArgs(step, a.callDefFor("Set"))
			if len(args) >= 2 {
				if target := a.resolveActionTarget(args[0], stepScoped, a.step); target != nil && target.k == kStateRef {
					rhs, rhsScoped := a.resolveExprRef(args[1], stepScoped, map[string]bool{})
					handled := false
					if rhs != nil && rhs.k == kComp {
						switch rhs.name {
						case "Toggle":
							if listArg, keyArg, ok := a.twoArgFnArgs(rhs); ok {
								if listTarget := a.resolveActionTarget(listArg, rhsScoped, a.step); listTarget != nil && listTarget.k == kStateRef && listTarget.name == target.name {
									if len(toggled[target.name]) < 8 {
										toggled[target.name] = append(toggled[target.name], toggledEntry{stepIdx: stepIdx, key: keyArg})
									}
									delete(mutatedCount, target.name)
									handled = true
								}
							}
						case "Append", "Prepend":
							if listArg, elemArg, ok := a.twoArgFnArgs(rhs); ok {
								if listTarget := a.resolveActionTarget(listArg, rhsScoped, a.step); listTarget != nil && listTarget.k == kStateRef && listTarget.name == target.name {
									if a.containsCountPlusOne(elemArg, target.name, rhsScoped, map[string]bool{}, 0) {
										if _, exists := mutatedCount[target.name]; !exists {
											mutatedOrder = append(mutatedOrder, target.name)
										}
										mutatedCount[target.name] = mutatedCountEntry{stepIdx: stepIdx, fn: rhs.name}
									} else {
										delete(mutatedCount, target.name)
									}
									delete(toggled, target.name)
									handled = true
								}
							}
						}
					}
					if !handled {
						delete(toggled, target.name)
						delete(mutatedCount, target.name)
					}
				}
			}
		} else if step.k == kComp && step.name == "Reset" {
			args, _ := resolveDefArgs(step, a.callDefFor("Reset"))
			for _, arg := range args {
				if target := a.resolveActionTarget(arg, stepScoped, a.step); target != nil && target.k == kStateRef {
					delete(toggled, target.name)
					delete(mutatedCount, target.name)
				}
			}
		}
	}
}
