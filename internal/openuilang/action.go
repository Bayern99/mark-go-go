package openuilang

import (
	"fmt"
	"reflect"
)

const (
	maxActionProbeDepth = maxEvalDepth
	maxActionProbeWork  = 100_000
)

type probeResult uint8

const (
	probeNone probeResult = iota
	probeFound
	probeLimit
)

type actionProbeMode uint8

const (
	probeItem actionProbeMode = iota
	probeList
	probeSubmit
)

type actionProbeKey struct {
	node *node
	mode actionProbeMode
}

type actionSkipKind uint8

const (
	skipNone actionSkipKind = iota
	skipNull
	skipEmptyAction
)

type condOutcome struct {
	ok        bool
	truthy    bool
	actionErr bool
	reported  bool
	submit    bool
}

type actionItemResult struct {
	plan          *ActionPlan
	raw           any
	skipped       bool
	skipKind      actionSkipKind
	skipCandidate actionSkipKind
	malformed     bool
	submit        bool
	invalid       bool
	reported      bool
}

type actionListResult struct {
	steps         []ActionStep
	items         []any
	raw           any
	submit        bool
	invalid       bool
	malformed     bool
	hasActionPath bool
	notAList      bool
}

func (item actionItemResult) listValue() any {
	if item.skipped {
		if item.malformed || item.submit || item.invalid {
			return &ActionPlan{skipped: true, malformed: item.malformed, Submit: item.submit, Invalid: item.invalid}
		}
		return &ActionPlan{skipped: true}
	}
	if item.plan != nil {
		if !item.malformed && !item.submit && !item.invalid {
			return item.plan
		}
		copied := *item.plan
		if item.malformed {
			copied.malformed = true
		}
		if item.submit {
			copied.Submit = true
		}
		if item.invalid {
			copied.Invalid = true
		}
		return &copied
	}
	if item.skipCandidate == skipEmptyAction {
		return &ActionPlan{empty: true, malformed: item.malformed, Submit: item.submit, Invalid: item.invalid}
	}
	if item.submit || item.invalid {
		return &ActionPlan{malformed: true, Submit: item.submit, Invalid: item.invalid}
	}
	if item.skipCandidate == skipNull {
		return nil
	}
	return item.raw
}

func (r *actionListResult) mergeItem(item actionItemResult, collectItems bool) {
	if item.submit {
		r.submit = true
	}
	if item.invalid {
		r.invalid = true
	}
	if item.malformed {
		r.malformed = true
	}
	if collectItems {
		r.items = append(r.items, item.listValue())
	}
	if item.skipped {
		if !item.malformed {
			r.hasActionPath = true
		}
		return
	}
	if item.skipCandidate != skipNone {
		r.malformed = true
	}
	if item.plan != nil {
		if !collectItems {
			r.steps = append(r.steps, item.plan.Steps...)
		}
		if item.plan.Submit {
			r.submit = true
		}
		if item.plan.Invalid {
			r.invalid = true
		}
		if !item.malformed && item.skipCandidate == skipNone {
			r.hasActionPath = true
		}
	}
}

func (c *evalContext) unpackActionSlice(list []any, res *actionListResult, appendSteps bool) {
	for _, item := range list {
		nested, ok := item.(*ActionPlan)
		if !ok || nested == nil {
			res.malformed = true
			if c.probeSubmitValue(item) != probeNone {
				res.submit = true
				res.invalid = true
			}
			continue
		}
		if nested.Submit {
			res.submit = true
		}
		if nested.Invalid {
			res.invalid = true
		}
		if nested.skipped {
			if nested.malformed {
				res.malformed = true
			} else {
				res.hasActionPath = true
			}
			continue
		}
		if appendSteps {
			res.steps = append(res.steps, nested.Steps...)
		}
		if nested.malformed || nested.empty {
			res.malformed = true
		} else {
			res.hasActionPath = true
		}
	}
}

func isExplicitEmptyAction(n *node) bool {
	return n != nil && n.k == kComp && n.name == "Action" && len(n.args) == 1 && n.args[0] != nil && n.args[0].k == kArr && len(n.args[0].args) == 0
}

func probeCombine(a, b probeResult) probeResult {
	if a == probeFound || b == probeFound {
		return probeFound
	}
	if a == probeLimit || b == probeLimit {
		return probeLimit
	}
	return probeNone
}

func eachVarName(n *node) string {
	if n == nil {
		return ""
	}
	switch n.k {
	case kRef:
		return n.name
	case kStr:
		return n.str
	}
	return ""
}

func definitelyNotArray(n *node) bool {
	if n == nil {
		return true
	}
	switch n.k {
	case kStr, kNum, kBool, kNull, kObj, kInvalid, kInvalidAction, kAssign:
		return true
	}
	return false
}

func paramIndex(params []paramDef, name string) int {
	for i, p := range params {
		if p.name == name {
			return i
		}
	}
	return -1
}

func validBuiltinActionShape(n *node, resolve func(*node) *node) bool {
	args := n.args
	if hasNamedArgs(args) {
		def := builtinCalls[n.name]
		if def == nil {
			return false
		}
		mapped, bindErrs, excessPos := bindCallArgs(n.name, args, def.params)
		if len(bindErrs) > 0 || excessPos > 0 {
			return false
		}
		args = packPositionalArgs(mapped, def.params)
	}
	resolveArg := func(a *node) *node {
		if a != nil && resolve != nil {
			return resolve(a)
		}
		return a
	}
	switch n.name {
	case "Set":
		if len(args) != 2 || args[1] == nil {
			return false
		}
		target := resolveArg(args[0])
		return target != nil && target.k == kStateRef
	case "Reset":
		if len(args) == 0 {
			return false
		}
		for _, a := range args {
			target := resolveArg(a)
			if target == nil || target.k != kStateRef {
				return false
			}
		}
		return true
	case "Run":
		if len(args) != 1 {
			return false
		}
		target := resolveArg(args[0])
		return target != nil && target.k == kRuntimeRef
	case "OpenUrl":
		return len(args) == 1
	case "ToAssistant":
		return len(args) >= 1 && len(args) <= 2
	}
	return true
}

func (c *evalContext) validBuiltinActionShape(n *node) bool {
	return validBuiltinActionShape(n, nil)
}

func (c *evalContext) isActionConcat(n *node) (*callDef, bool) {
	if n == nil || n.k != kComp || n.name != "Concat" {
		return nil, false
	}
	def := c.lib.calls["Concat"]
	if def == nil || def.kind != "function" {
		return nil, false
	}
	return def, true
}

func (c *evalContext) isActionConcatCallable(n *node) (*callDef, bool) {
	def, ok := c.isActionConcat(n)
	if !ok || c.lib.functions["Concat"] == nil || (c.lib.actionOnly["Concat"] && !c.acting) {
		return nil, false
	}
	return def, true
}

func probeChildren(n *node, fn func(*node) probeResult) probeResult {
	res := probeNone
	check := func(child *node) bool {
		if child == nil {
			return false
		}
		res = probeCombine(res, fn(child))
		return res == probeFound
	}
	for _, child := range n.args {
		if check(child) {
			return probeFound
		}
	}
	for _, entry := range n.mapped {
		if check(entry.value) {
			return probeFound
		}
	}
	for _, entry := range n.entries {
		if check(entry.value) {
			return probeFound
		}
	}
	if check(n.a) || check(n.b) || check(n.c) {
		return probeFound
	}
	return res
}

func (c *evalContext) probeAST(root *node, mode actionProbeMode) probeResult {
	if root == nil {
		return probeNone
	}
	if mode == probeSubmit && (c.noSubmit || len(c.lib.submitActions) == 0) {
		return probeNone
	}
	evalCtx := c.withFaults()
	if evalCtx.faults.probeMemo == nil {
		evalCtx.faults.probeMemo = map[actionProbeKey]probeResult{}
	}
	active := map[actionProbeKey]bool{}

	var visit func(n *node, m actionProbeMode, depth int) probeResult
	visit = func(n *node, m actionProbeMode, depth int) probeResult {
		if n == nil {
			return probeNone
		}
		key := actionProbeKey{node: n, mode: m}
		if cached, ok := evalCtx.faults.probeMemo[key]; ok {
			return cached
		}
		if depth > maxActionProbeDepth || active[key] {
			return probeLimit
		}
		if m == probeSubmit {
			if evalCtx.faults.submitProbeWork >= maxActionProbeWork {
				return probeLimit
			}
			evalCtx.faults.submitProbeWork++
		} else {
			if evalCtx.faults.probeWork >= maxActionProbeWork {
				return probeLimit
			}
			if evalCtx.budget != nil {
				if *evalCtx.budget <= 0 {
					return probeLimit
				}
				*evalCtx.budget--
			}
			evalCtx.faults.probeWork++
		}
		active[key] = true
		defer delete(active, key)

		res := probeNone
		switch m {
		case probeSubmit:
			if n.k == kComp && evalCtx.lib.submitActions[n.name] {
				res = probeFound
				break
			}
			res = probeChildren(n, func(child *node) probeResult {
				return visit(child, probeSubmit, depth+1)
			})
		case probeItem:
			switch n.k {
			case kNamedArg:
				res = visit(n.a, probeItem, depth+1)
			case kComp:
				if n.name == "Action" {
					if len(n.args) == 1 {
						res = visit(n.args[0], probeList, depth+1)
					}
				} else if evalCtx.lib.submitActions[n.name] {
					if len(n.args) == 1 {
						res = visit(n.args[0], probeItem, depth+1)
					}
				} else if def := evalCtx.lib.calls[n.name]; def != nil && def.kind == "action" {
					if !def.builtin || evalCtx.validBuiltinActionShape(n) {
						res = probeFound
					}
				}
			case kTernary:
				res = visit(n.b, probeItem, depth+1)
				if res != probeFound {
					res = probeCombine(res, visit(n.c, probeItem, depth+1))
				}
			case kBinOp:
				if n.name == "&&" {
					res = visit(n.b, probeItem, depth+1)
				}
			}
		case probeList:
			switch n.k {
			case kNamedArg:
				res = visit(n.a, probeList, depth+1)
			case kArr:
				for _, item := range n.args {
					res = probeCombine(res, visit(item, probeItem, depth+1))
					if res == probeFound {
						break
					}
				}
			case kTernary:
				res = visit(n.b, probeList, depth+1)
				if res != probeFound {
					res = probeCombine(res, visit(n.c, probeList, depth+1))
				}
			case kComp:
				if n.name == "Each" && len(n.args) == 3 && eachVarName(n.args[1]) != "" && !definitelyNotArray(n.args[0]) {
					res = visit(n.args[2], probeItem, depth+1)
				} else if def, ok := evalCtx.isActionConcatCallable(n); ok && len(n.args) == len(def.params) {
					if n.hasMap {
						for _, entry := range n.mapped {
							res = probeCombine(res, visit(entry.value, probeList, depth+1))
							if res == probeFound {
								break
							}
						}
					} else {
						for _, arg := range n.args {
							res = probeCombine(res, visit(arg, probeList, depth+1))
							if res == probeFound {
								break
							}
						}
					}
				}
			}
		}
		if res != probeLimit {
			evalCtx.faults.probeMemo[key] = res
		}
		return res
	}
	return visit(root, mode, 0)
}

func (c *evalContext) probeSubmitFailClosed(n *node) bool {
	if c.noSubmit || len(c.lib.submitActions) == 0 {
		return false
	}
	return c.probeAST(n, probeSubmit) != probeNone
}

func (c *evalContext) probeSubmitValue(value any) probeResult {
	if c.noSubmit || len(c.lib.submitActions) == 0 {
		return probeNone
	}
	switch v := value.(type) {
	case *ActionPlan:
		if v != nil && (v.Submit || v.Invalid) {
			return probeFound
		}
		return probeNone
	case []any:
		if len(v) == 0 {
			return probeNone
		}
	case *Object:
		if v == nil || len(v.Keys) == 0 {
			return probeNone
		}
	case *Element:
		if v == nil || v.Props == nil || len(v.Props.Keys) == 0 {
			return probeNone
		}
	default:
		return probeNone
	}
	evalCtx := c.withFaults()
	seenSlice := map[sliceVisitKey]uint8{}
	seenObj := map[*Object]uint8{}
	seenEl := map[*Element]uint8{}
	var walk func(cur any, depth int) probeResult
	walk = func(cur any, depth int) probeResult {
		if depth > maxActionProbeDepth || evalCtx.faults.submitProbeWork >= maxActionProbeWork {
			return probeLimit
		}
		evalCtx.faults.submitProbeWork++
		switch v := cur.(type) {
		case *ActionPlan:
			if v != nil && (v.Submit || v.Invalid) {
				return probeFound
			}
			return probeNone
		case []any:
			if len(v) == 0 {
				return probeNone
			}
			key := sliceVisitKey{ptr: reflect.ValueOf(v).Pointer(), len: len(v)}
			switch seenSlice[key] {
			case visitActive:
				return probeLimit
			case visitDone:
				return probeNone
			}
			seenSlice[key] = visitActive
			res := probeNone
			for _, item := range v {
				res = probeCombine(res, walk(item, depth+1))
				if res == probeFound {
					delete(seenSlice, key)
					return probeFound
				}
			}
			if res == probeNone {
				seenSlice[key] = visitDone
			} else {
				delete(seenSlice, key)
			}
			return res
		case *Object:
			if v == nil || len(v.Keys) == 0 {
				return probeNone
			}
			switch seenObj[v] {
			case visitActive:
				return probeLimit
			case visitDone:
				return probeNone
			}
			seenObj[v] = visitActive
			res := probeNone
			for _, k := range v.Keys {
				res = probeCombine(res, walk(v.Values[k], depth+1))
				if res == probeFound {
					delete(seenObj, v)
					return probeFound
				}
			}
			if res == probeNone {
				seenObj[v] = visitDone
			} else {
				delete(seenObj, v)
			}
			return res
		case *Element:
			if v == nil || v.Props == nil || len(v.Props.Keys) == 0 {
				return probeNone
			}
			switch seenEl[v] {
			case visitActive:
				return probeLimit
			case visitDone:
				return probeNone
			}
			seenEl[v] = visitActive
			res := walk(v.Props, depth+1)
			if res == probeNone {
				seenEl[v] = visitDone
			} else {
				delete(seenEl, v)
			}
			return res
		}
		return probeNone
	}
	return walk(value, 0)
}

func (c *evalContext) checkExtraArgsForSubmit(extras []*node, hasSubmit *bool) {
	if *hasSubmit || c.noSubmit || len(c.lib.submitActions) == 0 {
		return
	}
	for _, extra := range extras {
		switch c.probeAST(extra, probeSubmit) {
		case probeFound:
			beforeActionHard := c.faults.actionHard()
			extraVal := c.evaluate(extra, false)
			if c.faults.actionHard() > beforeActionHard || c.probeSubmitValue(extraVal) != probeNone {
				*hasSubmit = true
				return
			}
		case probeLimit:
			*hasSubmit = true
			return
		}
	}
}

func (c *evalContext) evalActionCond(condNode, guarded *node) condOutcome {
	beforeHard := c.faults.hard()
	beforeActionHard := c.faults.actionHard()
	beforeReported := c.faults.reported
	val := c.evaluate(condNode, false)
	hardErr := c.faults.hard() > beforeHard
	actionErr := c.faults.actionHard() > beforeActionHard
	reported := c.faults.reported > beforeReported
	if hardErr {
		return condOutcome{
			actionErr: true,
			reported:  reported,
			submit:    c.probeSubmitFailClosed(guarded),
		}
	}
	if actionErr && c.probeSubmitFailClosed(guarded) {
		return condOutcome{
			actionErr: true,
			reported:  reported,
			submit:    true,
		}
	}
	return condOutcome{
		ok:        true,
		truthy:    truthy(val),
		actionErr: actionErr,
		reported:  reported,
	}
}

func (c *evalContext) markSubmitOnAbort(nodes []*node, res *actionListResult) {
	if res.submit {
		return
	}
	for _, rem := range nodes {
		if c.probeSubmitFailClosed(rem) {
			res.submit = true
			res.invalid = true
			return
		}
	}
}

func (c *evalContext) customAction(n *node, def *callDef) any {
	evalCtx := c.withFaults()
	beforeActionHard := evalCtx.faults.actionHard()
	args := evalCtx.callArgs(n, def)
	malformed := evalCtx.faults.actionHard() > beforeActionHard || len(n.args) > len(def.params)
	if missesRequired(args, def) {
		return &ActionPlan{malformed: true}
	}
	checked, invalid, firstErr := evalCtx.check(args, def.schema, n.name, "", false)
	params, ok := checked.(*Object)
	if invalid || firstErr != nil || !ok {
		return &ActionPlan{malformed: true}
	}
	return &ActionPlan{
		Steps:     []ActionStep{{Type: "custom_action", Name: n.name, Params: params, custom: true}},
		malformed: malformed,
	}
}

func (c *evalContext) evalActionItem(n *node, allowAndSkip bool) actionItemResult {
	if n == nil {
		return actionItemResult{malformed: true}
	}
	evalCtx := c.withFaults()
	switch n.k {
	case kNull:
		prevStmt, ok := evalCtx.stepNode(n)
		if !ok {
			return actionItemResult{malformed: true}
		}
		evalCtx.leaveNode(prevStmt)
		return actionItemResult{skipCandidate: skipNull}
	case kTernary:
		prevStmt, ok := evalCtx.stepNode(n)
		if !ok {
			sub := evalCtx.probeSubmitFailClosed(n)
			return actionItemResult{malformed: true, submit: sub, invalid: sub}
		}
		defer evalCtx.leaveNode(prevStmt)
		cond := evalCtx.evalActionCond(n.a, n)
		if !cond.ok {
			return actionItemResult{malformed: true, submit: cond.submit, invalid: cond.submit, reported: cond.reported}
		}
		chosen, other := n.c, n.b
		if cond.truthy {
			chosen, other = n.b, n.c
		}
		res := evalCtx.evalActionItem(chosen, allowAndSkip)
		if cond.actionErr {
			res.malformed = true
			if cond.reported {
				res.reported = true
			}
		}
		if res.skipCandidate != skipNone && !res.malformed {
			switch evalCtx.probeAST(other, probeItem) {
			case probeFound:
				res.skipped = true
				res.skipKind = res.skipCandidate
				res.skipCandidate = skipNone
			case probeLimit:
				evalCtx.recordAbort()
				res.malformed = true
				res.skipCandidate = skipNone
			}
		}
		return res
	case kBinOp:
		if allowAndSkip && n.name == "&&" {
			probe := evalCtx.probeAST(n.b, probeItem)
			if probe == probeLimit {
				evalCtx.recordAbort()
				sub := evalCtx.probeSubmitFailClosed(n)
				return actionItemResult{malformed: true, submit: sub, invalid: sub}
			}
			if probe == probeFound {
				prevStmt, ok := evalCtx.stepNode(n)
				if !ok {
					sub := evalCtx.probeSubmitFailClosed(n)
					return actionItemResult{malformed: true, submit: sub, invalid: sub}
				}
				defer evalCtx.leaveNode(prevStmt)
				cond := evalCtx.evalActionCond(n.a, n.b)
				if !cond.ok {
					return actionItemResult{malformed: true, submit: cond.submit, invalid: cond.submit, reported: cond.reported}
				}
				if !cond.truthy {
					return actionItemResult{skipped: !cond.actionErr, malformed: cond.actionErr, reported: cond.reported}
				}
				res := evalCtx.evalActionItem(n.b, allowAndSkip)
				if cond.actionErr {
					res.malformed = true
					if cond.reported {
						res.reported = true
					}
				}
				return res
			}
		}
	case kComp:
		if isExplicitEmptyAction(n) {
			prevStmt, ok := evalCtx.stepNode(n)
			if !ok {
				return actionItemResult{malformed: true}
			}
			evalCtx.leaveNode(prevStmt)
			return actionItemResult{skipCandidate: skipEmptyAction}
		}
	}
	beforeActionHard := evalCtx.faults.actionHard()
	beforeReported := evalCtx.faults.reported
	beforeAborted := evalCtx.faults.aborted
	val := evalCtx.evaluate(n, false)
	actionErr := evalCtx.faults.actionHard() > beforeActionHard
	reported := evalCtx.faults.reported > beforeReported
	aborted := evalCtx.faults.aborted > beforeAborted
	if p, ok := val.(*ActionPlan); ok && p != nil {
		res := actionItemResult{
			plan:      p,
			malformed: actionErr || p.malformed || p.empty,
			submit:    p.Submit,
			invalid:   p.Invalid,
			reported:  reported,
		}
		if (aborted || actionErr) && !res.submit && evalCtx.probeSubmitFailClosed(n) {
			res.submit = true
			res.invalid = true
		}
		return res
	}
	res := actionItemResult{raw: val, malformed: true, reported: reported}
	if evalCtx.probeSubmitValue(val) != probeNone || ((aborted || actionErr) && evalCtx.probeSubmitFailClosed(n)) {
		res.submit = true
		res.invalid = true
	}
	return res
}

func (c *evalContext) evalActionList(n *node, collectItems bool) actionListResult {
	if n == nil {
		return actionListResult{malformed: true, notAList: true}
	}
	evalCtx := c.withFaults()
	switch n.k {
	case kTernary:
		prevStmt, ok := evalCtx.stepNode(n)
		if !ok {
			sub := evalCtx.probeSubmitFailClosed(n)
			return actionListResult{malformed: true, submit: sub, invalid: sub, notAList: true}
		}
		defer evalCtx.leaveNode(prevStmt)
		cond := evalCtx.evalActionCond(n.a, n)
		if !cond.ok {
			return actionListResult{malformed: true, submit: cond.submit, invalid: cond.submit, notAList: true}
		}
		chosen, other := n.c, n.b
		if cond.truthy {
			chosen, other = n.b, n.c
		}
		res := evalCtx.evalActionList(chosen, collectItems)
		if cond.actionErr {
			res.malformed = true
		}
		if !res.hasActionPath && !res.malformed && !res.notAList {
			switch evalCtx.probeAST(other, probeList) {
			case probeFound:
				res.hasActionPath = true
			case probeLimit:
				evalCtx.recordAbort()
				res.malformed = true
			}
		}
		return res
	case kArr:
		prevStmt, ok := evalCtx.stepNode(n)
		if !ok {
			sub := evalCtx.probeSubmitFailClosed(n)
			return actionListResult{malformed: true, submit: sub, invalid: sub, notAList: true}
		}
		defer evalCtx.leaveNode(prevStmt)
		var res actionListResult
		if collectItems {
			res.items = make([]any, 0, len(n.args))
		}
		for i, itemNode := range n.args {
			beforeAborted := evalCtx.faults.aborted
			item := evalCtx.evalActionItem(itemNode, true)
			res.mergeItem(item, collectItems)
			if evalCtx.faults.aborted > beforeAborted {
				evalCtx.markSubmitOnAbort(n.args[i+1:], &res)
				break
			}
		}
		return res
	case kComp:
		if n.name == "Each" {
			return evalCtx.evalActionEach(n, collectItems)
		}
		if def, ok := evalCtx.isActionConcat(n); ok {
			return evalCtx.evalActionConcat(n, def, collectItems)
		}
	}
	beforeActionHard := evalCtx.faults.actionHard()
	beforeAborted := evalCtx.faults.aborted
	raw := evalCtx.evaluate(n, false)
	actionErr := evalCtx.faults.actionHard() > beforeActionHard
	aborted := evalCtx.faults.aborted > beforeAborted
	var res actionListResult
	if actionErr {
		res.malformed = true
	}
	if list, ok := raw.([]any); ok {
		if collectItems {
			res.items = list
		}
		evalCtx.unpackActionSlice(list, &res, !collectItems)
	} else {
		res.malformed = true
		res.notAList = true
		res.raw = raw
		if evalCtx.probeSubmitValue(raw) != probeNone {
			res.submit = true
			res.invalid = true
		}
	}
	if (aborted || actionErr) && !res.submit && evalCtx.probeSubmitFailClosed(n) {
		res.submit = true
		res.invalid = true
	}
	return res
}

func (c *evalContext) evalActionConcat(n *node, def *callDef, collectItems bool) actionListResult {
	prevStmt, ok := c.stepNode(n)
	if !ok {
		sub := c.probeSubmitFailClosed(n)
		return actionListResult{malformed: true, submit: sub, invalid: sub, notAList: true}
	}
	defer c.leaveNode(prevStmt)
	fn, ok := c.lookupFunction(n)
	if !ok {
		sub := c.probeSubmitFailClosed(n)
		return actionListResult{malformed: true, submit: sub, invalid: sub, notAList: true}
	}
	var res actionListResult
	if len(n.args) != len(def.params) {
		res.malformed = true
	}
	named := n.mapped
	if !n.hasMap {
		named = nameArgs(n.args, def.params)
	}
	raw := NewObject()
	beforeFailures := c.faults.failures
	beforeReported := c.faults.reported
	argFailed := false
	operandActionPath := false
	operandMalformed := false
	for i, entry := range named {
		beforeArgFailures := c.faults.failures
		beforeArgHard := c.faults.hard()
		beforeArgInvalid := c.faults.invalid
		beforeArgAborted := c.faults.aborted
		sub := c.evalActionList(entry.value, true)
		if sub.submit {
			res.submit = true
		}
		if sub.invalid {
			res.invalid = true
		}
		if sub.malformed {
			operandMalformed = true
		}
		if sub.hasActionPath {
			operandActionPath = true
		}
		if c.faults.hard() > beforeArgHard || (c.faults.invalid > beforeArgInvalid && c.faults.failures > beforeArgFailures) || (sub.notAList && c.faults.failures > beforeArgFailures) {
			argFailed = true
		}
		if c.faults.aborted > beforeArgAborted {
			rem := make([]*node, 0, len(named)-i-1)
			for _, other := range named[i+1:] {
				rem = append(rem, other.value)
			}
			c.markSubmitOnAbort(rem, &res)
			res.malformed = true
			res.notAList = true
			return res
		}
		var val any
		if sub.notAList {
			val = sub.raw
		} else if sub.items != nil {
			val = sub.items
		} else {
			val = []any{}
		}
		at := paramIndex(def.params, entry.key)
		if isNullish(val) && (at < 0 || !def.params[at].required) {
			continue
		}
		raw.Set(entry.key, orNull(val))
	}
	if len(n.args) > len(def.params) && !res.submit {
		c.checkExtraArgsForSubmit(n.args[len(def.params):], &res.submit)
	}
	if argFailed {
		c.propagateFailure(n.name, beforeFailures, beforeReported)
		res.malformed = true
		res.notAList = true
		return res
	}
	beforeActionHard := c.faults.actionHard()
	beforeInvokeFailures := c.faults.failures
	result := c.invokeFunction(n, def, fn, raw)
	if c.faults.actionHard() > beforeActionHard || c.faults.failures > beforeInvokeFailures {
		res.malformed = true
	}
	list, isList := result.([]any)
	if !isList {
		res.malformed = true
		res.notAList = true
		res.raw = result
		if c.probeSubmitValue(result) != probeNone {
			res.submit = true
			res.invalid = true
		}
		return res
	}
	if operandMalformed {
		res.malformed = true
	}
	if operandActionPath {
		res.hasActionPath = true
	}
	if collectItems {
		res.items = list
	}
	c.unpackActionSlice(list, &res, !collectItems)
	return res
}

func (c *evalContext) evalActionEach(n *node, collectItems bool) actionListResult {
	prevStmt, ok := c.stepNode(n)
	if !ok {
		sub := c.probeSubmitFailClosed(n)
		return actionListResult{malformed: true, submit: sub, invalid: sub}
	}
	defer c.leaveNode(prevStmt)
	var res actionListResult
	if collectItems {
		res.items = []any{}
	}
	if len(n.args) < 3 {
		res.malformed = true
		c.checkExtraArgsForSubmit(n.args, &res.submit)
		return res
	}
	if len(n.args) > 3 {
		res.malformed = true
	}
	name := eachVarName(n.args[1])
	beforeFailures := c.faults.failures
	beforeReported := c.faults.reported
	beforeActionHard := c.faults.actionHard()
	rawList := c.evaluate(n.args[0], false)
	propagated := c.propagateFailure("Each", beforeFailures, beforeReported)
	actionErr := c.faults.actionHard() > beforeActionHard
	list, isList := rawList.([]any)
	if propagated || actionErr || name == "" || !isList {
		res.malformed = true
		if c.probeSubmitFailClosed(n.args[2]) {
			res.submit = true
			res.invalid = true
		}
		if len(n.args) > 3 && !res.submit {
			c.checkExtraArgsForSubmit(n.args[3:], &res.submit)
		}
		return res
	}
	if len(list) == 0 {
		switch c.probeAST(n.args[2], probeItem) {
		case probeFound:
			res.hasActionPath = true
		case probeLimit:
			c.recordAbort()
			res.malformed = true
		default:
			res.malformed = true
		}
		if len(n.args) > 3 && !res.submit {
			c.checkExtraArgsForSubmit(n.args[3:], &res.submit)
		}
		return res
	}
	if collectItems {
		res.items = make([]any, 0, len(list))
	}
	for _, item := range list {
		if c.budget != nil && *c.budget <= 0 {
			c.recordAbort()
			res.malformed = true
			if !res.submit && c.probeSubmitFailClosed(n.args[2]) {
				res.submit = true
				res.invalid = true
			}
			break
		}
		template := n.args[2]
		if plainData(item) {
			template = substituteRef(c.lib, template, name, literalNode(item))
		}
		child := c.withLocal(name, item)
		beforeIterAborted := child.faults.aborted
		itemRes := child.evalActionItem(template, true)
		res.mergeItem(itemRes, collectItems)
		if child.faults.aborted > beforeIterAborted {
			if !res.submit && c.probeSubmitFailClosed(n.args[2]) {
				res.submit = true
				res.invalid = true
			}
			break
		}
	}
	if len(n.args) > 3 && !res.submit {
		c.checkExtraArgsForSubmit(n.args[3:], &res.submit)
	}
	return res
}

func (c *evalContext) submitAction(n *node) *ActionPlan {
	if len(n.args) != 1 {
		c.reportError(fmt.Sprintf("@%s expects 1 action argument", n.name))
		return &ActionPlan{Submit: true, Invalid: true}
	}
	evalCtx := c.withFaults()
	res := evalCtx.evalActionItem(n.args[0], false)
	if res.invalid {
		return &ActionPlan{Submit: true, Invalid: true}
	}
	if res.malformed {
		if !res.reported {
			c.reportError(fmt.Sprintf("@%s requires a valid action", n.name))
		}
		return &ActionPlan{Submit: true, Invalid: true}
	}
	if res.skipped {
		if res.skipKind == skipEmptyAction {
			return &ActionPlan{Submit: true}
		}
		c.reportError(fmt.Sprintf("@%s requires an action argument", n.name))
		return &ActionPlan{Submit: true, Invalid: true}
	}
	if res.skipCandidate == skipEmptyAction {
		c.reportError(fmt.Sprintf("@%s requires a valid action", n.name))
		return &ActionPlan{Submit: true, Invalid: true}
	}
	if res.plan == nil {
		c.reportError(fmt.Sprintf("@%s requires an action argument", n.name))
		return &ActionPlan{Submit: true, Invalid: true}
	}
	if res.plan.Invalid {
		return &ActionPlan{Submit: true, Invalid: true}
	}
	if res.plan.malformed || res.plan.empty {
		c.reportError(fmt.Sprintf("@%s requires a valid action", n.name))
		return &ActionPlan{Submit: true, Invalid: true}
	}
	return &ActionPlan{
		Steps:  append([]ActionStep(nil), res.plan.Steps...),
		Submit: true,
	}
}

func (c *evalContext) action(n *node) any {
	evalCtx := c.withFaults()
	arg := func(i int) any {
		if i < len(n.args) {
			return evalCtx.evaluate(n.args[i], false)
		}
		return nil
	}
	plan := &ActionPlan{}
	switch n.name {
	case "Action":
		if len(n.args) == 0 {
			plan.malformed = true
			return plan
		}
		if len(n.args) > 1 {
			plan.malformed = true
		}
		res := evalCtx.evalActionList(n.args[0], false)
		plan.Steps = res.steps
		plan.Submit = res.submit
		plan.Invalid = res.invalid
		if res.malformed {
			plan.malformed = true
		}
		if !res.hasActionPath && !plan.malformed && len(plan.Steps) == 0 {
			plan.empty = true
		}
		if len(n.args) > 1 && !plan.Submit {
			evalCtx.checkExtraArgsForSubmit(n.args[1:], &plan.Submit)
		}
		if plan.Submit && (plan.Invalid || plan.malformed || plan.empty) {
			if !plan.Invalid {
				c.reportError("@Submit requires a valid action")
			}
			plan.Invalid = true
			plan.Steps = nil
		}
	case "ToAssistant":
		beforeActionHard := evalCtx.faults.actionHard()
		msg := stringOrEmpty(arg(0))
		ctxVal := orNull(arg(1))
		plan.Steps = []ActionStep{{Type: "continue_conversation", Message: msg, Context: ctxVal}}
		if len(n.args) < 1 || len(n.args) > 2 || evalCtx.faults.actionHard() > beforeActionHard {
			plan.malformed = true
		}
	case "OpenUrl":
		beforeActionHard := evalCtx.faults.actionHard()
		urlVal := stringOrEmpty(arg(0))
		plan.Steps = []ActionStep{{Type: "open_url", URL: urlVal}}
		if len(n.args) != 1 || evalCtx.faults.actionHard() > beforeActionHard {
			plan.malformed = true
		}
	case "Run":
		if len(n.args) > 0 && n.args[0] != nil && n.args[0].k == kRuntimeRef {
			plan.Steps = []ActionStep{{Type: "run", StatementID: n.args[0].name, RefType: n.args[0].refType}}
		}
		if len(n.args) != 1 || n.args[0] == nil || n.args[0].k != kRuntimeRef {
			plan.malformed = true
		}
	case "Set":
		if len(n.args) >= 2 && n.args[0] != nil && n.args[0].k == kStateRef {
			plan.Steps = []ActionStep{{Type: "set", Target: n.args[0].name, value: n.args[1], locals: c.locals}}
		}
		if len(n.args) != 2 || n.args[0] == nil || n.args[0].k != kStateRef || n.args[1] == nil {
			plan.malformed = true
		}
	case "Reset":
		var targets []string
		for _, a := range n.args {
			if a != nil && a.k == kStateRef {
				targets = append(targets, a.name)
			} else {
				plan.malformed = true
			}
		}
		if len(targets) > 0 {
			plan.Steps = []ActionStep{{Type: "reset", Targets: targets}}
		}
		if len(n.args) == 0 {
			plan.malformed = true
		}
	}
	return plan
}
