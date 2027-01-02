package openuilang

import (
	"maps"
)

type resolvedArg struct {
	paramName string
	value     *node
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
	res := a.scopedWalker().uses(stmt.expr, scoped, map[string]bool{name: true}, map[string]bool{}, 0)
	if !a.budgetExceeded {
		a.usesScopedCache[key] = res
	}
	return res
}

func (a *wiringAnalyzer) scopedWalker() scopedUseWalker {
	return scopedUseWalker{
		lib: a.lib,
		exprForRef: func(name string) *node {
			stmt := a.stmts.byID[name]
			if stmt == nil || stmt.kind != valueStatement {
				return nil
			}
			return stmt.expr
		},
		compTpl: func(n *node) *statement {
			tpl, _ := a.lookupTemplate(n)
			return tpl
		},
		templates: a.templates,
		step:      a.step,
	}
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

func (a *wiringAnalyzer) collectExprReadsInto(n *node, scoped map[string]bool, skipBuiltinDollarValue bool, out *map[string]bool) {
	if n == nil || !a.step() {
		return
	}
	switch n.k {
	case kArgThunk:
		a.collectExprReadsInto(n.a, argThunkScope(n, scoped), skipBuiltinDollarValue, out)
	case kStateRef:
		if skipBuiltinDollarValue && n.name == "$value" && !a.declaredStateSet["$value"] {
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
			a.collectExprReadsInto(item, scoped, skipBuiltinDollarValue, out)
		}
	case kObj:
		for _, entry := range n.entries {
			a.collectExprReadsInto(entry.value, scoped, skipBuiltinDollarValue, out)
		}
	case kBinOp, kIndex:
		a.collectExprReadsInto(n.a, scoped, skipBuiltinDollarValue, out)
		a.collectExprReadsInto(n.b, scoped, skipBuiltinDollarValue, out)
	case kUnaryOp, kMember, kNamedArg:
		a.collectExprReadsInto(n.a, scoped, skipBuiltinDollarValue, out)
	case kTernary:
		a.collectExprReadsInto(n.a, scoped, skipBuiltinDollarValue, out)
		a.collectExprReadsInto(n.b, scoped, skipBuiltinDollarValue, out)
		a.collectExprReadsInto(n.c, scoped, skipBuiltinDollarValue, out)
	case kComp:
		if n.name == "Each" {
			args, _ := resolveDefArgs(n, a.callDefFor("Each"))
			if len(args) >= 3 {
				a.collectExprReadsInto(args[0], scoped, skipBuiltinDollarValue, out)
				next := cloneScopeWith(scoped, eachVarName(unwrapArgThunk(args[1])))
				for i := 2; i < len(args); i++ {
					a.collectExprReadsInto(args[i], next, skipBuiltinDollarValue, out)
				}
				return
			}
		}
		if a.lib.isWhereCall(n.name) {
			args, _ := resolveDefArgs(n, a.callDefFor(n.name))
			if len(args) >= 3 {
				a.collectExprReadsInto(args[0], scoped, skipBuiltinDollarValue, out)
				next := cloneScopeWith(scoped, whereVarName(args[1]))
				for i := 2; i < len(args); i++ {
					a.collectExprReadsInto(args[i], next, skipBuiltinDollarValue, out)
				}
				return
			}
		}
		if n.name == "Set" {
			args, _ := resolveDefArgs(n, a.callDefFor("Set"))
			for i := 1; i < len(args); i++ {
				a.collectExprReadsInto(args[i], scoped, skipBuiltinDollarValue, out)
			}
			return
		}
		if n.name == "Reset" {
			return
		}
		for _, arg := range n.args {
			a.collectExprReadsInto(arg, scoped, skipBuiltinDollarValue, out)
		}
	}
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
