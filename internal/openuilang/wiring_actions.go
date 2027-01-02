package openuilang

import (
	"fmt"
)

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
