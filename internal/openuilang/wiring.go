package openuilang

const (
	maxWiringBudget  = 200_000
	maxFormInputCap  = 1_000_000
	maxASTMatchDepth = 32
)

type BoundControlSite struct {
	StatementID string
	Component   string
	Label       string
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
		program:             p,
		lib:                 p.lib,
		stmts:               p.statements,
		templates:           map[string]*statement{},
		expandedStmts:       map[string]*node{},
		templateNodesLeft:   maxTemplateNodes,
		usesScopedCache:     map[string]bool{},
		budget:              maxWiringBudget,
		actionBudget:        maxWiringBudget,
		declaredStateSet:    map[string]bool{},
		usage:               map[string]*stateUsageAcc{},
		flowDeps:            map[string]map[string]bool{},
		visitedNormal:       map[string]bool{},
		activeNormal:        map[string]bool{},
		visitedQuery:        map[string]bool{},
		visitedActionScan:   map[string]bool{},
		activeActionScan:    map[string]bool{},
		visitedActionQuery:  map[string]bool{},
		stmtReads:           map[string]map[string]bool{},
		activeReads:         map[string]bool{},
		stmtPendingReads:    map[string][]string{},
		stmtPendingInit:     map[string]bool{},
		stmtActionWalk:      map[actionCheckKey]actionWalkResult{},
		activeActionWalk:    map[actionCheckKey]bool{},
		stmtActionCheck:     map[actionCheckKey]actionCheckResult{},
		activeActionCheck:   map[actionCheckKey]bool{},
		stmtComponent:       map[string]componentLookupResult{},
		activeComponent:     map[string]bool{},
		seenNonAction:       map[ActionPropIssue]bool{},
		seenActionHazard:    map[ActionHazard]bool{},
		checkedActionHazard: map[*node]bool{},
		seenCondNullBtn:     map[ConditionalNullActionButton]bool{},
		seenFormNode:        map[*node]bool{},
		stmtFormSummary:     map[string]*formSubtreeSummary{},
		activeFormSummary:   map[string]bool{},
		stmtSubmitScan:      map[string]formSubmitScan{},
		activeSubmitScan:    map[string]bool{},
		stmtWriteTargets:    map[string]actionTargetScan{},
		activeWriteTargets:  map[string]bool{},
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
					a.addNonActionProp(ActionPropIssue{
						StatementID: stmtID,
						Component:   n.name,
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

func (a *wiringAnalyzer) walkExpr(n *node, stmtID string, scoped map[string]bool, skipBuiltinDollarValue bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kArgThunk:
		a.walkExpr(n.a, stmtID, argThunkScope(n, scoped), skipBuiltinDollarValue)
	case kStateRef:
		if skipBuiltinDollarValue && n.name == "$value" && !a.declaredStateSet["$value"] {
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
			a.walkExpr(item, stmtID, scoped, skipBuiltinDollarValue)
		}
	case kObj:
		for _, entry := range n.entries {
			a.walkExpr(entry.value, stmtID, scoped, skipBuiltinDollarValue)
		}
	case kBinOp, kIndex:
		a.walkExpr(n.a, stmtID, scoped, skipBuiltinDollarValue)
		a.walkExpr(n.b, stmtID, scoped, skipBuiltinDollarValue)
	case kUnaryOp, kMember, kNamedArg:
		a.walkExpr(n.a, stmtID, scoped, skipBuiltinDollarValue)
	case kTernary:
		a.walkExpr(n.a, stmtID, scoped, skipBuiltinDollarValue)
		a.walkExpr(n.b, stmtID, scoped, skipBuiltinDollarValue)
		a.walkExpr(n.c, stmtID, scoped, skipBuiltinDollarValue)
	case kComp:
		a.walkCall(n, stmtID, scoped, skipBuiltinDollarValue)
	}
}

func (a *wiringAnalyzer) walkCall(n *node, stmtID string, scoped map[string]bool, skipBuiltinDollarValue bool) {
	if n.name == "Set" {
		args, _ := resolveDefArgs(n, a.callDefFor("Set"))
		if len(args) >= 1 {
			if target := a.resolveActionTarget(args[0], scoped, a.step); target != nil && target.k == kStateRef {
				a.markActionWrite(target.name, stmtID)
				for i := 1; i < len(args); i++ {
					a.addFlowDepsToTarget(args[i], scoped, skipBuiltinDollarValue, target.name)
				}
				return
			}
		}
		for _, arg := range n.args {
			a.walkExpr(arg, stmtID, scoped, skipBuiltinDollarValue)
		}
		return
	}
	if n.name == "Reset" {
		args, _ := resolveDefArgs(n, a.callDefFor("Reset"))
		for _, arg := range args {
			if target := a.resolveActionTarget(arg, scoped, a.step); target != nil && target.k == kStateRef {
				a.markActionWrite(target.name, stmtID)
			} else {
				a.walkExpr(arg, stmtID, scoped, skipBuiltinDollarValue)
			}
		}
		return
	}
	if n.name == "Each" {
		args, _ := resolveDefArgs(n, a.callDefFor("Each"))
		if len(args) >= 3 {
			a.walkExpr(args[0], stmtID, scoped, skipBuiltinDollarValue)
			next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
			for i := 2; i < len(args); i++ {
				a.walkExpr(args[i], stmtID, next, skipBuiltinDollarValue)
			}
			return
		}
	}
	if a.lib.isWhereCall(n.name) {
		args, _ := resolveDefArgs(n, a.callDefFor(n.name))
		if len(args) >= 3 {
			a.walkExpr(args[0], stmtID, scoped, skipBuiltinDollarValue)
			next := cloneScopeWith(scoped, whereVarName(args[1]))
			for i := 2; i < len(args); i++ {
				a.walkExpr(args[i], stmtID, next, skipBuiltinDollarValue)
			}
			return
		}
	}
	if a.lib.isCatalogComponent(n) {
		a.walkComponent(n, stmtID, scoped, skipBuiltinDollarValue)
		return
	}
	for _, arg := range n.args {
		a.walkExpr(arg, stmtID, scoped, skipBuiltinDollarValue)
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

func (a *wiringAnalyzer) addFlowDepsToTarget(n *node, scoped map[string]bool, skipBuiltinDollarValue bool, target string) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kArgThunk:
		a.addFlowDepsToTarget(n.a, argThunkScope(n, scoped), skipBuiltinDollarValue, target)
	case kStateRef:
		if skipBuiltinDollarValue && n.name == "$value" && !a.declaredStateSet["$value"] {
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
			a.addFlowDepsToTarget(item, scoped, skipBuiltinDollarValue, target)
		}
	case kObj:
		for _, entry := range n.entries {
			a.addFlowDepsToTarget(entry.value, scoped, skipBuiltinDollarValue, target)
		}
	case kBinOp, kIndex:
		a.addFlowDepsToTarget(n.a, scoped, skipBuiltinDollarValue, target)
		a.addFlowDepsToTarget(n.b, scoped, skipBuiltinDollarValue, target)
	case kUnaryOp, kMember, kNamedArg:
		a.addFlowDepsToTarget(n.a, scoped, skipBuiltinDollarValue, target)
	case kTernary:
		a.addFlowDepsToTarget(n.a, scoped, skipBuiltinDollarValue, target)
		a.addFlowDepsToTarget(n.b, scoped, skipBuiltinDollarValue, target)
		a.addFlowDepsToTarget(n.c, scoped, skipBuiltinDollarValue, target)
	case kComp:
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				a.addFlowDepsToTarget(args[0], scoped, skipBuiltinDollarValue, target)
				next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
				for i := 2; i < len(args); i++ {
					a.addFlowDepsToTarget(args[i], next, skipBuiltinDollarValue, target)
				}
				return
			}
		}
		if a.lib.isWhereCall(n.name) {
			args, _ := resolveDefArgs(n, a.callDefFor(n.name))
			if len(args) >= 3 {
				a.addFlowDepsToTarget(args[0], scoped, skipBuiltinDollarValue, target)
				next := cloneScopeWith(scoped, whereVarName(args[1]))
				for i := 2; i < len(args); i++ {
					a.addFlowDepsToTarget(args[i], next, skipBuiltinDollarValue, target)
				}
				return
			}
		}
		if n.name == "Set" {
			args, _ := resolveDefArgs(n, a.callDefFor("Set"))
			for i := 1; i < len(args); i++ {
				a.addFlowDepsToTarget(args[i], scoped, skipBuiltinDollarValue, target)
			}
			return
		}
		if n.name == "Reset" {
			return
		}
		for _, arg := range n.args {
			a.addFlowDepsToTarget(arg, scoped, skipBuiltinDollarValue, target)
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

func (a *wiringAnalyzer) walkComponent(n *node, stmtID string, scoped map[string]bool, skipBuiltinDollarValue bool) {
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

	bindable := a.lib.bindable[n.name]
	for _, ra := range resolvedCallArgs(n, params) {
		if a.budgetExceeded {
			return
		}
		if hasResolvedAction && ra.paramName == "action" {
			continue
		}
		if ra.paramName == "" {
			a.walkExpr(ra.value, stmtID, scoped, skipBuiltinDollarValue)
			continue
		}
		if bindable[ra.paramName] {
			a.walkBindableProp(ra.value, stmtID, n.name, label, scoped, map[string]bool{})
			continue
		}
		if isActionComponent(n.name) && len(actionTargets) > 0 && isSelfStyleProp(n.name, ra.paramName) {
			a.walkSelfStyleExpr(ra.value, scoped, actionTargets, false)
			continue
		}
		a.walkExpr(ra.value, stmtID, scoped, skipBuiltinDollarValue)
	}
}

func (a *wiringAnalyzer) walkSelfStyleExpr(n *node, scoped map[string]bool, actionTargets map[string]bool, skipBuiltinDollarValue bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kArgThunk:
		a.walkSelfStyleExpr(n.a, argThunkScope(n, scoped), actionTargets, skipBuiltinDollarValue)
	case kStateRef:
		if skipBuiltinDollarValue && n.name == "$value" && !a.declaredStateSet["$value"] {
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
			a.walkSelfStyleExpr(item, scoped, actionTargets, skipBuiltinDollarValue)
		}
	case kObj:
		for _, entry := range n.entries {
			a.walkSelfStyleExpr(entry.value, scoped, actionTargets, skipBuiltinDollarValue)
		}
	case kBinOp, kIndex:
		a.walkSelfStyleExpr(n.a, scoped, actionTargets, skipBuiltinDollarValue)
		a.walkSelfStyleExpr(n.b, scoped, actionTargets, skipBuiltinDollarValue)
	case kUnaryOp, kMember, kNamedArg:
		a.walkSelfStyleExpr(n.a, scoped, actionTargets, skipBuiltinDollarValue)
	case kTernary:
		a.walkSelfStyleExpr(n.a, scoped, actionTargets, skipBuiltinDollarValue)
		a.walkSelfStyleExpr(n.b, scoped, actionTargets, skipBuiltinDollarValue)
		a.walkSelfStyleExpr(n.c, scoped, actionTargets, skipBuiltinDollarValue)
	case kComp:
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				a.walkSelfStyleExpr(args[0], scoped, actionTargets, skipBuiltinDollarValue)
				next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
				for i := 2; i < len(args); i++ {
					a.walkSelfStyleExpr(args[i], next, actionTargets, skipBuiltinDollarValue)
				}
				return
			}
		}
		if a.lib.isWhereCall(n.name) {
			args, _ := resolveDefArgs(n, a.callDefFor(n.name))
			if len(args) >= 3 {
				a.walkSelfStyleExpr(args[0], scoped, actionTargets, skipBuiltinDollarValue)
				next := cloneScopeWith(scoped, whereVarName(args[1]))
				for i := 2; i < len(args); i++ {
					a.walkSelfStyleExpr(args[i], next, actionTargets, skipBuiltinDollarValue)
				}
				return
			}
		}
		if n.name == "Set" {
			args, _ := resolveDefArgs(n, a.callDefFor("Set"))
			for i := 1; i < len(args); i++ {
				a.walkSelfStyleExpr(args[i], scoped, actionTargets, skipBuiltinDollarValue)
			}
			return
		}
		if n.name == "Reset" {
			return
		}
		for _, arg := range n.args {
			a.walkSelfStyleExpr(arg, scoped, actionTargets, skipBuiltinDollarValue)
		}
	}
}

func (a *wiringAnalyzer) walkBindableProp(n *node, stmtID, compName, label string, scoped map[string]bool, seenRef map[string]bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kArgThunk:
		a.walkBindableProp(n.a, stmtID, compName, label, argThunkScope(n, scoped), seenRef)
	case kStateRef:
		a.recordBoundControl(n.name, BoundControlSite{
			StatementID: stmtID,
			Component:   compName,
			Label:       label,
		})
	case kAssign:
		a.recordBoundControl(n.name, BoundControlSite{
			StatementID: stmtID,
			Component:   compName,
			Label:       label,
		})
		a.addFlowDepsToTarget(n.a, scoped, true, n.name)
	case kTernary:
		a.walkExpr(n.a, stmtID, scoped, false)
		a.walkBindableProp(n.b, stmtID, compName, label, scoped, seenRef)
		a.walkBindableProp(n.c, stmtID, compName, label, scoped, seenRef)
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
			a.walkBindableProp(expr, stmtID, compName, label, nextScoped, seenRef)
		default:
			a.walkStatementScoped(n.name, scoped)
		}
	default:
		a.walkExpr(n, stmtID, scoped, false)
	}
}
