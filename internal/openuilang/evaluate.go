package openuilang

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

const (
	maxRecordedCallFailures = 64
	maxNonFiniteDepth       = 500
	maxNonFiniteWork        = 100_000
	maxActionProbeDepth     = maxEvalDepth
	maxActionProbeWork      = 100_000
	maxPlainDataDepth       = 200
	maxPlainDataWork        = 10_000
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

type evalFaults struct {
	failures            int
	reported            int
	aborted             int
	diagnosed           int
	invalid             int
	collectCallFailures bool
	callFailures        []CallFailure
	seenCallFailures    map[CallFailure]struct{}
	seenWarnings        map[Error]struct{}
	probeMemo           map[actionProbeKey]probeResult
	probeWork           int
	submitProbeWork     int
}

func (f *evalFaults) hard() int       { return f.reported + f.aborted + f.diagnosed }
func (f *evalFaults) actionHard() int { return f.hard() + f.invalid }

type evalContext struct {
	lib        *Library
	getState   func(string) any
	resolveRef func(string) any
	report     func(code, severity, message string)
	errors     *[]Error
	statement  string
	depth      int
	budget     *int
	acting     bool
	noSubmit   bool
	faults     *evalFaults
}

const maxEvalDepth = 500

func (c *evalContext) state(name string) any { return orNull(c.getState(name)) }

func (c *evalContext) evaluateAll(list []*node) []any {
	out := make([]any, len(list))
	for i, item := range list {
		out[i] = c.evaluate(item, false)
	}
	return out
}

func (c *evalContext) recordAbort() {
	c.recordFailure()
	if c.faults != nil {
		c.faults.aborted++
	}
}

func (c *evalContext) stepNode(n *node) (string, bool) {
	if c.depth+1 > maxEvalDepth {
		c.recordAbort()
		return c.statement, false
	}
	if c.budget != nil {
		if *c.budget <= 0 {
			c.recordAbort()
			return c.statement, false
		}
		*c.budget--
	}
	prevStmt := c.statement
	c.depth++
	if n != nil && n.statement != "" {
		c.statement = n.statement
	}
	return prevStmt, true
}

func (c *evalContext) leaveNode(prevStmt string) {
	c.depth--
	c.statement = prevStmt
}

func (c *evalContext) evaluate(n *node, withSchema bool) any {
	if n == nil {
		return nil
	}
	prevStmt, ok := c.stepNode(n)
	if !ok {
		if n.k == kComp && c.lib.submitActions[n.name] {
			return &ActionPlan{Submit: true, Invalid: true}
		}
		if n.k == kComp && n.name == "Action" && c.probeSubmitFailClosed(n) {
			return &ActionPlan{Submit: true, Invalid: true}
		}
		return nil
	}
	defer c.leaveNode(prevStmt)
	switch n.k {
	case kStr:
		return n.str
	case kNum:
		return n.num
	case kBool:
		return n.boolean
	case kInvalid:
		c.recordFailure()
		if n.failure != nil {
			if c.faults != nil {
				c.faults.diagnosed++
			}
			stmt := n.failure.StatementID
			if stmt == "" {
				stmt = c.currentStatement()
			}
			c.recordCallFailureAt(n.failure.Kind, n.failure.Function, n.failure.Path, stmt, n.failure.Detail)
		} else if c.faults != nil {
			c.faults.invalid++
		}
		return nil
	case kInvalidAction:
		if c.faults != nil {
			c.faults.invalid++
		}
		return &ActionPlan{malformed: true}
	case kStateRef:
		return c.getState(n.name)
	case kRef, kRuntimeRef:
		return c.resolveRef(n.name)
	case kArr:
		return c.evaluateAll(n.args)
	case kObj:
		out := NewObject()
		for _, entry := range n.entries {
			out.Set(entry.key, c.evaluate(entry.value, false))
		}
		return out
	case kComp:
		return c.call(n, withSchema)
	case kBinOp:
		return c.binary(n)
	case kUnaryOp:
		evalCtx := c.withFaults()
		before := evalCtx.faults.hard()
		operand := evalCtx.evaluate(n.a, false)
		if evalCtx.faults.hard() > before {
			return nil
		}
		if n.name == "!" {
			return !truthy(operand)
		}
		return -toNumber(operand)
	case kTernary:
		evalCtx := c.withFaults()
		before := evalCtx.faults.hard()
		cond := evalCtx.evaluate(n.a, false)
		if evalCtx.faults.hard() > before {
			return nil
		}
		if truthy(cond) {
			return evalCtx.evaluate(n.b, false)
		}
		return evalCtx.evaluate(n.c, false)
	case kMember:
		evalCtx := c.withFaults()
		before := evalCtx.faults.hard()
		object := evalCtx.evaluate(n.a, false)
		if evalCtx.faults.hard() > before {
			return nil
		}
		if list, ok := object.([]any); ok {
			if n.name == "length" {
				return float64(len(list))
			}
			out := make([]any, len(list))
			for i, item := range list {
				out[i] = orNull(member(item, n.name))
			}
			return out
		}
		return member(object, n.name)
	case kIndex:
		evalCtx := c.withFaults()
		before := evalCtx.faults.hard()
		object := evalCtx.evaluate(n.a, false)
		if evalCtx.faults.hard() > before {
			return nil
		}
		index := evalCtx.evaluate(n.b, false)
		if evalCtx.faults.hard() > before || isNullish(object) || isNullish(index) {
			return nil
		}
		switch v := object.(type) {
		case []any:
			at := toNumber(index)
			if at >= 0 && at < float64(len(v)) && at == math.Trunc(at) {
				return v[int(at)]
			}
		case *Object:
			value, _ := v.Get(toString(index))
			return value
		}
		return nil
	case kAssign:
		return &Binding{Target: n.name, expr: n.a}
	}
	return nil
}

func member(object any, field string) any {
	index, _ := ParseArrayIndex(field, 0)
	value, found, reason := readFieldStep(object, field, index, false)
	if !found || reason != "" {
		return nil
	}
	return value
}

func (c *evalContext) binary(n *node) any {
	evalCtx := c.withFaults()
	before := evalCtx.faults.hard()
	left := evalCtx.evaluate(n.a, false)
	if evalCtx.faults.hard() > before {
		return nil
	}
	switch n.name {
	case "&&":
		if truthy(left) {
			return evalCtx.evaluate(n.b, false)
		}
		return left
	case "||":
		if truthy(left) {
			return left
		}
		return evalCtx.evaluate(n.b, false)
	}
	right := evalCtx.evaluate(n.b, false)
	if evalCtx.faults.hard() > before {
		return nil
	}
	l, r := toNumber(left), toNumber(right)
	switch n.name {
	case "+":
		_, leftString := left.(string)
		_, rightString := right.(string)
		if leftString || rightString {
			return stringOrEmpty(left) + stringOrEmpty(right)
		}
		return l + r
	case "-":
		return l - r
	case "*":
		return l * r
	case "/":
		if r == 0 {
			return 0.0
		}
		return l / r
	case "%":
		if r == 0 {
			return 0.0
		}
		return math.Mod(l, r)
	case "==":
		return looseEqual(left, right)
	case "!=":
		return !looseEqual(left, right)
	case ">":
		return l > r
	case "<":
		return l < r
	case ">=":
		return l >= r
	case "<=":
		return l <= r
	}
	return nil
}

func (c *evalContext) call(n *node, withSchema bool) any {
	if def := builtinCalls[n.name]; def != nil {
		if def.kind == "action" {
			return c.action(n)
		}
		if n.name == "Each" {
			return c.each(n.args, withSchema)
		}
		return c.builtin(n)
	}
	if def := c.lib.calls[n.name]; def != nil {
		if def.kind == "action" {
			if c.lib.submitActions[n.name] {
				return c.submitAction(n)
			}
			return c.customAction(n, def)
		}
		return c.function(n, def)
	}
	if !n.hasMap {
		return nil
	}
	props := NewObject()
	for _, entry := range n.mapped {
		value := entry.value
		switch {
		case value.k == kStateRef && withSchema && c.lib.bindable[n.name][entry.key]:
			props.Set(entry.key, &Binding{Target: value.name, expr: &node{k: kStateRef, name: "$value"}})
		case value.k == kStateRef && withSchema:
			props.Set(entry.key, c.getState(value.name))
		case value.k == kStateRef:
			props.Set(entry.key, value)
		default:
			props.Set(entry.key, c.evaluate(value, withSchema))
		}
	}
	if withSchema {
		for _, key := range props.Keys {
			switch v := props.Values[key].(type) {
			case *Element:
				props.Values[key] = c.element(v, true)
			case []any:
				for i, item := range v {
					if el, ok := item.(*Element); ok {
						v[i] = c.element(el, true)
					}
				}
			}
		}
	}
	return &Element{Type: n.name, StatementID: n.statement, Props: props, dynamic: true, formSite: n.formSite}
}

func (c *evalContext) callArgs(n *node, def *callDef) *Object {
	named := n.mapped
	if !n.hasMap {
		named = nameArgs(n.args, def.params)
	}
	args := NewObject()
	for _, entry := range named {
		value := c.evaluate(entry.value, false)
		at := -1
		for i, p := range def.params {
			if p.name == entry.key {
				at = i
			}
		}
		if isNullish(value) && (at < 0 || !def.params[at].required) {
			continue
		}
		args.Set(entry.key, orNull(value))
	}
	return args
}

func missesRequired(args *Object, def *callDef) bool {
	allowNull := def.kind == "function"
	for _, p := range def.params {
		if !p.required || p.hasDefault {
			continue
		}
		value, present := args.Get(p.name)
		if !present {
			return true
		}
		if value == nil && (!allowNull || functionSchemaRejectsNull(p.schema)) {
			return true
		}
	}
	return false
}

func (c *evalContext) check(value, schema any, name, path string, functionParams bool) (any, bool, *Error) {
	sink := &issueSink{lib: c.lib, strict: true, functionParams: functionParams}
	checked, invalid := sink.validate(value, schema, name, path)
	for _, e := range sink.errors {
		c.reportError("@" + name + ": " + e.Message)
	}
	return checked, invalid, sink.firstFatal()
}

func (c *evalContext) currentStatement() string {
	if c.statement != "" {
		return c.statement
	}
	return "root"
}

func (c *evalContext) recordCallFailure(kind CallFailureKind, function, path, detail string) {
	c.recordCallFailureAt(kind, function, path, c.currentStatement(), detail)
}

func (c *evalContext) recordCallFailureAt(kind CallFailureKind, function, path, statementID, detail string) {
	if c.faults == nil || !c.faults.collectCallFailures || kind == "" {
		return
	}
	if len(c.faults.callFailures) >= maxRecordedCallFailures {
		return
	}
	if statementID == "" {
		statementID = c.currentStatement()
	}
	failure := CallFailure{
		Kind:        kind,
		Function:    function,
		Path:        path,
		StatementID: statementID,
		Detail:      detail,
	}
	if c.faults.seenCallFailures == nil {
		c.faults.seenCallFailures = map[CallFailure]struct{}{}
	}
	if _, dup := c.faults.seenCallFailures[failure]; dup {
		return
	}
	c.faults.seenCallFailures[failure] = struct{}{}
	c.faults.callFailures = append(c.faults.callFailures, failure)
}

func (c *evalContext) withFaults() *evalContext {
	if c.faults != nil {
		return c
	}
	copied := *c
	copied.faults = &evalFaults{}
	return &copied
}

func (c *evalContext) recordFailure() {
	if c.faults != nil {
		c.faults.failures++
	}
}

func (c *evalContext) propagateFailure(name string, beforeFailures, beforeReported int) bool {
	if c.faults.failures <= beforeFailures {
		return false
	}
	if c.faults.reported == beforeReported {
		c.reportError(fmt.Sprintf("@%s failed because an argument failed to evaluate", name))
	}
	c.recordFailure()
	return true
}

func (c *evalContext) appendError(err Error) {
	if c.errors == nil {
		return
	}
	if err.Severity == "warning" && c.faults != nil {
		if c.faults.seenWarnings == nil {
			c.faults.seenWarnings = map[Error]struct{}{}
		}
		if _, dup := c.faults.seenWarnings[err]; dup {
			return
		}
		c.faults.seenWarnings[err] = struct{}{}
	}
	*c.errors = append(*c.errors, err)
}

func (c *evalContext) reportError(message string) {
	if c.faults != nil {
		c.faults.reported++
	}
	if c.report != nil {
		c.report("runtime-error", "", message)
		return
	}
	c.appendError(Error{Source: "runtime", Code: "runtime-error", StatementID: "root", Message: message})
}

func (c *evalContext) reportWarning(code, message string) {
	if c.report != nil {
		c.report(code, "warning", message)
		return
	}
	c.appendError(Error{Source: "runtime", Code: code, StatementID: "root", Severity: "warning", Message: message})
}

func (c *evalContext) builtin(n *node) any {
	evalCtx := c.withFaults()
	beforeFailures := evalCtx.faults.failures
	beforeReported := evalCtx.faults.reported
	args := evalCtx.evaluateAll(n.args)
	switch n.name {
	case "Sum", "Avg", "Min", "Max", "Count", "First", "Last", "Sort", "Filter", "Round", "Abs", "Floor", "Ceil":
		if evalCtx.propagateFailure(n.name, beforeFailures, beforeReported) {
			return nil
		}
	}
	switch n.name {
	case "Sum", "Avg", "Min", "Max":
		out := aggregateNumeric(n.name, args)
		if out.err != "" {
			evalCtx.reportError(out.err)
			evalCtx.recordFailure()
			failKind := out.failKind
			if failKind == "" && len(n.args) > 0 {
				if n.args[0].k == kNull {
					failKind = CallFailureMissingRequired
				} else if _, isLit := literalValue(n.args[0]); isLit {
					failKind = CallFailureEvalError
				}
			}
			if failKind != "" {
				evalCtx.recordCallFailure(failKind, n.name, out.failPath, out.detail)
			}
			return nil
		}
		if out.warn != "" {
			evalCtx.reportWarning("missing-values", out.warn)
		}
		return out.value
	case "Round", "Abs", "Floor", "Ceil":
		out := numericBuiltin(n.name, args)
		if out.err != "" {
			evalCtx.reportError(out.err)
			evalCtx.recordFailure()
			evalCtx.recordCallFailure(out.failKind, n.name, out.failPath, out.detail)
			return nil
		}
		return out.value
	}
	return builtinFunction(n.name, args)
}

func (c *evalContext) function(n *node, def *callDef) any {
	fn := c.lib.functions[n.name]
	if fn == nil {
		c.reportError("@" + n.name + " has no implementation")
		c.recordFailure()
		c.recordCallFailure(CallFailureEvalError, n.name, "", "function has no implementation")
		return nil
	}
	if c.lib.actionOnly[n.name] && !c.acting {
		c.reportError("@" + n.name + " gives a new value each time, so it only runs inside an action such as @Set")
		c.recordFailure()
		c.recordCallFailure(CallFailureEvalError, n.name, "", "only runs inside an action such as @Set")
		return nil
	}
	evalCtx := c.withFaults()
	beforeFailures := evalCtx.faults.failures
	beforeReported := evalCtx.faults.reported
	raw := evalCtx.callArgs(n, def)
	if evalCtx.propagateFailure(n.name, beforeFailures, beforeReported) {
		return nil
	}
	if missesRequired(raw, def) {
		evalCtx.recordFailure()
		return nil
	}
	checked, invalid, fatal := evalCtx.check(raw, def.schema, n.name, "", true)
	args, ok := checked.(*Object)
	if invalid || !ok {
		evalCtx.recordFailure()
		kind, path, detail := CallFailureTypeMismatch, "", ""
		if fatal != nil {
			path = fatal.Path
			detail = fatal.Message
			if fatal.Code == "missing-required" || fatal.Code == "null-required" {
				kind = CallFailureMissingRequired
			}
		}
		evalCtx.recordCallFailure(kind, n.name, path, detail)
		return nil
	}
	result, err := fn(args)
	if err != nil {
		evalCtx.reportError(fmt.Sprintf("@%s threw: %v", n.name, err))
		evalCtx.recordFailure()
		detail := ""
		var safe SafeDiagnostic
		if errors.As(err, &safe) {
			detail = safe.SafeDetail()
		}
		evalCtx.recordCallFailure(CallFailureEvalError, n.name, "", detail)
		return nil
	}
	if def.returns == nil {
		return result
	}
	checked, invalid, fatal = evalCtx.check(result, def.returns, n.name, "/returns", false)
	if invalid {
		evalCtx.recordFailure()
		detail := ""
		if fatal != nil {
			detail = fatal.Message
		}
		evalCtx.recordCallFailure(CallFailureEvalError, n.name, "/returns", detail)
		return nil
	}
	return orNull(checked)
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

func (c *evalContext) validBuiltinActionShape(n *node) bool {
	switch n.name {
	case "Set":
		return len(n.args) == 2 && n.args[0] != nil && n.args[0].k == kStateRef && n.args[1] != nil
	case "Reset":
		if len(n.args) == 0 {
			return false
		}
		for _, a := range n.args {
			if a == nil || a.k != kStateRef {
				return false
			}
		}
		return true
	case "Run":
		return len(n.args) == 1 && n.args[0] != nil && n.args[0].k == kRuntimeRef
	case "OpenUrl":
		return len(n.args) == 1
	case "ToAssistant":
		return len(n.args) >= 1 && len(n.args) <= 2
	}
	return true
}

func (c *evalContext) isActionConcat(n *node) (*callDef, bool) {
	if n == nil || n.k != kComp || n.name != "Concat" {
		return nil, false
	}
	def := c.lib.calls["Concat"]
	if def == nil || def.kind != "function" || c.lib.functions["Concat"] == nil {
		return nil, false
	}
	if c.lib.actionOnly["Concat"] && !c.acting {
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
				} else if def, ok := evalCtx.isActionConcat(n); ok && len(n.args) == len(def.params) {
					for _, arg := range n.args {
						res = probeCombine(res, visit(arg, probeList, depth+1))
						if res == probeFound {
							break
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
		if depth > maxActionProbeDepth {
			return probeLimit
		}
		if evalCtx.faults.submitProbeWork >= maxActionProbeWork {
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

type actionItemResult struct {
	plan          *ActionPlan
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
	submit        bool
	invalid       bool
	malformed     bool
	hasActionPath bool
	notAList      bool
}

func (r *actionListResult) mergePlan(p *ActionPlan) {
	if p == nil {
		return
	}
	r.steps = append(r.steps, p.Steps...)
	if p.Submit {
		r.submit = true
	}
	if p.Invalid {
		r.invalid = true
	}
}

func (r *actionListResult) mergeItem(item actionItemResult) {
	if item.submit {
		r.submit = true
	}
	if item.invalid {
		r.invalid = true
	}
	if item.malformed {
		r.malformed = true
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
		r.mergePlan(item.plan)
		if !item.malformed && item.skipCandidate == skipNone {
			r.hasActionPath = true
		}
	}
}

func (r *actionListResult) mergeList(sub actionListResult) {
	r.steps = append(r.steps, sub.steps...)
	if sub.submit {
		r.submit = true
	}
	if sub.invalid {
		r.invalid = true
	}
	if sub.malformed {
		r.malformed = true
	}
	if sub.hasActionPath {
		r.hasActionPath = true
	}
}

type condOutcome struct {
	ok        bool
	truthy    bool
	actionErr bool
	reported  bool
	submit    bool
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
	res := actionItemResult{malformed: true, reported: reported}
	if evalCtx.probeSubmitValue(val) != probeNone || ((aborted || actionErr) && evalCtx.probeSubmitFailClosed(n)) {
		res.submit = true
		res.invalid = true
	}
	return res
}

func (c *evalContext) evalActionList(n *node) actionListResult {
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
		res := evalCtx.evalActionList(chosen)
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
		for i, itemNode := range n.args {
			beforeAborted := evalCtx.faults.aborted
			item := evalCtx.evalActionItem(itemNode, true)
			res.mergeItem(item)
			if evalCtx.faults.aborted > beforeAborted {
				evalCtx.markSubmitOnAbort(n.args[i+1:], &res)
				break
			}
		}
		return res
	case kComp:
		if n.name == "Each" {
			return evalCtx.evalActionEach(n)
		}
		if def, ok := evalCtx.isActionConcat(n); ok {
			return evalCtx.evalActionConcat(n, def)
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
		for _, item := range list {
			nested, ok := item.(*ActionPlan)
			if !ok || nested == nil {
				res.malformed = true
				if evalCtx.probeSubmitValue(item) != probeNone {
					res.submit = true
					res.invalid = true
				}
				continue
			}
			res.mergePlan(nested)
			if nested.malformed || nested.empty {
				res.malformed = true
			} else {
				res.hasActionPath = true
			}
		}
	} else {
		res.malformed = true
		res.notAList = true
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

func (c *evalContext) evalActionConcat(n *node, def *callDef) actionListResult {
	prevStmt, ok := c.stepNode(n)
	if !ok {
		sub := c.probeSubmitFailClosed(n)
		return actionListResult{malformed: true, submit: sub, invalid: sub, notAList: true}
	}
	defer c.leaveNode(prevStmt)
	var res actionListResult
	if len(n.args) != len(def.params) {
		res.malformed = true
	}
	argNodes := make([]*node, 0, len(def.params))
	if n.hasMap {
		for _, entry := range n.mapped {
			argNodes = append(argNodes, entry.value)
		}
	} else {
		limit := min(len(n.args), len(def.params))
		argNodes = append(argNodes, n.args[:limit]...)
	}
	if len(argNodes) < len(def.params) {
		for i := len(argNodes); i < len(def.params); i++ {
			if def.params[i].required && !def.params[i].hasDefault {
				res.notAList = true
				res.malformed = true
			}
		}
	}
	for i, argNode := range argNodes {
		beforeAborted := c.faults.aborted
		sub := c.evalActionList(argNode)
		if sub.notAList {
			res.notAList = true
			res.malformed = true
			if sub.submit {
				res.submit = true
			}
			if sub.invalid {
				res.invalid = true
			}
		} else {
			res.mergeList(sub)
		}
		if c.faults.aborted > beforeAborted {
			c.markSubmitOnAbort(argNodes[i+1:], &res)
			break
		}
	}
	if res.notAList {
		res.steps = nil
	}
	if len(n.args) > len(def.params) && !res.submit {
		c.checkExtraArgsForSubmit(n.args[len(def.params):], &res.submit)
	}
	return res
}

func (c *evalContext) evalActionEach(n *node) actionListResult {
	prevStmt, ok := c.stepNode(n)
	if !ok {
		sub := c.probeSubmitFailClosed(n)
		return actionListResult{malformed: true, submit: sub, invalid: sub}
	}
	defer c.leaveNode(prevStmt)
	var res actionListResult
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
	if propagated || actionErr || name == "" {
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
	list, ok := rawList.([]any)
	if !ok {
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
			template = substituteRef(template, name, literalNode(item))
		}
		child := *c
		child.resolveRef = func(ref string) any {
			if ref == name {
				return item
			}
			return c.resolveRef(ref)
		}
		beforeIterAborted := child.faults.aborted
		itemRes := child.evalActionItem(template, true)
		res.mergeItem(itemRes)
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
		res := evalCtx.evalActionList(n.args[0])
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
			plan.Steps = []ActionStep{{Type: "set", Target: n.args[0].name, value: n.args[1]}}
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

func substituteRef(n *node, name string, value *node) *node {
	return substituteShared(n, name, value, map[*node]*node{})
}

func substituteShared(n *node, name string, value *node, done map[*node]*node) (result *node) {
	if n == nil {
		return nil
	}
	if previous, ok := done[n]; ok {
		return previous
	}
	defer func() { done[n] = result }()
	sub := func(child *node) *node { return substituteShared(child, name, value, done) }
	subAll := func(list []*node) ([]*node, bool) {
		var next []*node
		for i, item := range list {
			replaced := sub(item)
			if replaced != item && next == nil {
				next = make([]*node, len(list))
				copy(next[:i], list[:i])
			}
			if next != nil {
				next[i] = replaced
			}
		}
		if next == nil {
			return list, false
		}
		return next, true
	}
	subEntries := func(list []objEntry) ([]objEntry, bool) {
		var next []objEntry
		for i, entry := range list {
			replaced := sub(entry.value)
			if replaced != entry.value && next == nil {
				next = make([]objEntry, len(list))
				copy(next[:i], list[:i])
			}
			if next != nil {
				next[i] = objEntry{entry.key, replaced}
			}
		}
		if next == nil {
			return list, false
		}
		return next, true
	}
	switch n.k {
	case kRef:
		if n.name == name {
			return value
		}
		return n
	case kMember:
		object := sub(n.a)
		if object != nil && object.k == kObj {
			if at := entryIndex(object.entries, n.name); at >= 0 {
				return object.entries[at].value
			}
		}
		if object == n.a {
			return n
		}
		out := *n
		out.a = object
		return &out
	case kIndex, kBinOp:
		a, b := sub(n.a), sub(n.b)
		if a == n.a && b == n.b {
			return n
		}
		out := *n
		out.a, out.b = a, b
		return &out
	case kUnaryOp, kAssign:
		a := sub(n.a)
		if a == n.a {
			return n
		}
		out := *n
		out.a = a
		return &out
	case kTernary:
		a, b, c := sub(n.a), sub(n.b), sub(n.c)
		if a == n.a && b == n.b && c == n.c {
			return n
		}
		out := *n
		out.a, out.b, out.c = a, b, c
		return &out
	case kArr:
		args, changed := subAll(n.args)
		if !changed {
			return n
		}
		out := *n
		out.args = args
		return &out
	case kObj:
		entries, changed := subEntries(n.entries)
		if !changed {
			return n
		}
		out := *n
		out.entries = entries
		return &out
	case kComp:
		if n.name == "Each" && len(n.args) >= 3 && eachVarName(n.args[1]) == name {
			next0 := sub(n.args[0])
			if next0 == n.args[0] {
				return n
			}
			out := *n
			out.args = append([]*node{next0}, n.args[1:]...)
			return &out
		}
		args, argsChanged := subAll(n.args)
		mapped, mapChanged := n.mapped, false
		if n.hasMap {
			mapped, mapChanged = subEntries(n.mapped)
		}
		if !argsChanged && !mapChanged {
			return n
		}
		out := *n
		out.args = args
		if n.hasMap {
			out.mapped = mapped
		}
		return &out
	default:
		return n
	}
}

func plainData(value any) bool {
	work := 0
	return plainDataBounded(value, 0, &work)
}

func plainDataBounded(value any, depth int, work *int) bool {
	if depth > maxPlainDataDepth {
		return false
	}
	*work++
	if *work > maxPlainDataWork {
		return false
	}
	switch v := value.(type) {
	case nil, string, float64, bool:
		return true
	case []any:
		for _, item := range v {
			if !plainDataBounded(item, depth+1, work) {
				return false
			}
		}
		return true
	case *Object:
		if v == nil {
			return true
		}
		for _, key := range v.Keys {
			if !plainDataBounded(v.Values[key], depth+1, work) {
				return false
			}
		}
		return true
	}
	return false
}

func (c *evalContext) each(args []*node, withSchema bool) any {
	if len(args) < 3 {
		return []any{}
	}
	evalCtx := c.withFaults()
	beforeFailures := evalCtx.faults.failures
	beforeReported := evalCtx.faults.reported
	rawList := evalCtx.evaluate(args[0], false)
	if evalCtx.propagateFailure("Each", beforeFailures, beforeReported) {
		return nil
	}
	list, ok := rawList.([]any)
	if !ok {
		return []any{}
	}
	name := eachVarName(args[1])
	if name == "" {
		return []any{}
	}
	out := make([]any, len(list))
	for i, item := range list {
		template := args[2]
		if plainData(item) {
			template = substituteRef(template, name, literalNode(item))
		}
		child := *evalCtx
		child.resolveRef = func(ref string) any {
			if ref == name {
				return item
			}
			return evalCtx.resolveRef(ref)
		}
		result := child.evaluate(template, withSchema)
		if el, ok := result.(*Element); ok && withSchema {
			result = child.element(el, true)
		}
		out[i] = result
	}
	return out
}

func (c *evalContext) element(el *Element, inline bool) *Element {
	if !el.dynamic {
		return el
	}
	out := &Element{Type: el.Type, StatementID: el.StatementID, Props: NewObject(), dynamic: true, formSite: el.formSite}
	ctx := c
	if !inline || el.StatementID != "" {
		scoped := *c
		ctx = &scoped
	}
	if el.StatementID != "" {
		ctx.statement = el.StatementID
	}
	for _, key := range el.Props.Keys {
		if !inline {
			ctx.report = func(code, severity, message string) {
				prefix := fmt.Sprintf("Evaluating prop %q on %s failed: ", key, el.Type)
				path := ""
				if severity == "warning" {
					prefix = fmt.Sprintf("Evaluating prop %q on %s: ", key, el.Type)
					path = "/" + key
				}
				c.appendError(Error{
					Source:      "runtime",
					Code:        code,
					Component:   el.Type,
					Path:        path,
					StatementID: el.StatementID,
					Severity:    severity,
					Message:     prefix + message,
				})
			}
		}
		out.Props.Set(key, ctx.prop(el.Props.Values[key], c.lib.bindable[el.Type][key], inline))
	}
	return out
}

func (c *evalContext) prop(value any, reactive, inline bool) any {
	switch v := value.(type) {
	case *Binding:
		if reactive {
			return v
		}
		return c.state(v.Target)
	case *node:
		if v.k == kStateRef && reactive {
			return &Binding{Target: v.name, expr: &node{k: kStateRef, name: "$value"}}
		}
		switch result := c.evaluate(v, true).(type) {
		case *Element:
			return c.element(result, inline)
		case []any:
			for i, item := range result {
				if el, ok := item.(*Element); ok {
					result[i] = c.element(el, inline)
				}
			}
			return result
		case *Binding:
			if !reactive {
				return c.state(result.Target)
			}
			return result
		case undefinedValue:
			return nil
		default:
			return result
		}
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = c.prop(item, reactive, inline)
		}
		return out
	case *Element:
		return c.element(v, inline)
	case *Object:
		out := NewObject()
		for _, key := range v.Keys {
			out.Set(key, c.prop(v.Values[key], reactive, inline))
		}
		return out
	}
	return value
}

type StateReader func(name string) (any, bool)

const evaluationBudget = 2_000_000

func (p *Program) context(state StateReader, errors *[]Error) *evalContext {
	budget := evaluationBudget
	ctx := &evalContext{lib: p.lib, errors: errors, budget: &budget, noSubmit: !p.hasSubmit, faults: &evalFaults{}}
	ctx.getState = func(name string) any {
		if state != nil {
			if value, ok := state(name); ok {
				return value
			}
		}
		value, _ := p.State.Get(name)
		return value
	}
	ctx.resolveRef = func(name string) any {
		for _, q := range p.queries {
			if q.id == name {
				return ctx.evaluate(q.defaults, false)
			}
		}
		if p.mutations[name] {
			idle := NewObject()
			idle.Set("status", "idle")
			idle.Set("data", nil)
			idle.Set("error", nil)
			return idle
		}
		return nil
	}
	return ctx
}

type sliceVisitKey struct {
	ptr uintptr
	len int
}

const (
	visitActive uint8 = 1
	visitDone   uint8 = 2
)

func containsNonFinite(value any) bool {
	switch v := value.(type) {
	case float64:
		return !isFiniteNumber(v)
	case []any:
		if len(v) == 0 {
			return false
		}
	case *Object:
		if v == nil || len(v.Keys) == 0 {
			return false
		}
	default:
		return false
	}
	seenObj := map[*Object]uint8{}
	seenSlice := map[sliceVisitKey]uint8{}
	work := 0
	var walk func(any, int) bool
	walk = func(cur any, depth int) bool {
		if depth > maxNonFiniteDepth {
			return true
		}
		work++
		if work > maxNonFiniteWork {
			return true
		}
		switch v := cur.(type) {
		case float64:
			return !isFiniteNumber(v)
		case []any:
			if len(v) == 0 {
				return false
			}
			key := sliceVisitKey{ptr: reflect.ValueOf(v).Pointer(), len: len(v)}
			switch seenSlice[key] {
			case visitActive:
				return true
			case visitDone:
				return false
			}
			seenSlice[key] = visitActive
			for _, item := range v {
				if walk(item, depth+1) {
					return true
				}
			}
			seenSlice[key] = visitDone
		case *Object:
			if v == nil || len(v.Keys) == 0 {
				return false
			}
			switch seenObj[v] {
			case visitActive:
				return true
			case visitDone:
				return false
			}
			seenObj[v] = visitActive
			for _, key := range v.Keys {
				if walk(v.Values[key], depth+1) {
					return true
				}
			}
			seenObj[v] = visitDone
		}
		return false
	}
	return walk(value, 0)
}

func (p *Program) Evaluate(state StateReader) (*Element, []Error) {
	root, errors, _ := p.evaluate(state, false)
	return root, errors
}

func (p *Program) EvaluateWithDiagnostics(state StateReader) (*Element, []Error, []CallFailure) {
	return p.evaluate(state, true)
}

func (p *Program) evaluate(state StateReader, collectCallFailures bool) (root *Element, errors []Error, callFailures []CallFailure) {
	defer func() {
		if recover() != nil {
			root = nil
			errors = append(errors, Error{Source: "runtime", Code: "runtime-error", StatementID: "root", Message: "evaluation failed"})
		}
	}()
	ctx := p.context(state, &errors)
	ctx.faults.collectCallFailures = collectCallFailures
	root = p.Root
	if root == nil && p.rootExpr != nil {
		root, _ = ctx.evaluate(p.rootExpr, true).(*Element)
		if root == nil {
			errors = append(errors, Error{Source: "runtime", Code: "no-root", StatementID: "root", Message: "root does not evaluate to a component"})
		}
	}
	if root == nil {
		return nil, errors, ctx.faults.callFailures
	}
	return ctx.element(root, false), errors, ctx.faults.callFailures
}

func (p *Program) evaluateExpression(step ActionStep, state StateReader) (value any, ok bool) {
	defer func() {
		if recover() != nil {
			value = nil
			ok = false
		}
	}()
	context := p.context(state, nil)
	context.acting = true
	value = orNull(context.evaluate(step.value, false))
	if context.faults.hard() > 0 || containsNonFinite(value) {
		return nil, false
	}
	return value, true
}

func (p *Program) EvaluateExpression(step ActionStep, state StateReader) any {
	value, _ := p.evaluateExpression(step, state)
	return value
}

func (p *Program) assigned(binding *Binding, value any, state StateReader) (next any, ok bool) {
	defer func() {
		if recover() != nil {
			next = nil
			ok = false
		}
	}()
	if binding.expr == nil {
		if containsNonFinite(value) {
			return nil, false
		}
		return value, true
	}
	context := p.context(func(name string) (any, bool) {
		if name == "$value" {
			return value, true
		}
		return state(name)
	}, nil)
	context.acting = true
	next = orNull(context.evaluate(binding.expr, false))
	if context.faults.hard() > 0 || containsNonFinite(next) {
		return nil, false
	}
	return next, true
}

func resolveFieldPath(object any, path FieldPath) any {
	value, found, reason := path.Read(object)
	if !found || reason != "" {
		return nil
	}
	return orNull(value)
}

func sortsAsNumber(value any) bool {
	switch v := value.(type) {
	case float64:
		return true
	case string:
		return v != "" && !math.IsNaN(stringToNumber(v))
	}
	return false
}

var collator = collate.New(language.Und)

func builtinFunction(name string, args []any) any {
	arg := func(i int) any {
		if i < len(args) {
			return args[i]
		}
		return nil
	}
	list, isList := arg(0).([]any)
	switch name {
	case "Count":
		return float64(len(list))
	case "First":
		if len(list) > 0 {
			return orNull(list[0])
		}
		return nil
	case "Last":
		if len(list) > 0 {
			return orNull(list[len(list)-1])
		}
		return nil
	case "Sort":
		if !isList {
			return arg(0)
		}
		field := stringOrEmpty(arg(1))
		desc := stringOrEmpty(arg(2)) == "desc"
		out := append([]any{}, list...)
		fieldPath := CompileFieldPath(field, 0, 0)
		key := func(item any) any {
			return resolveFieldPath(item, fieldPath)
		}
		sort.SliceStable(out, func(i, j int) bool {
			a, b := key(out[i]), key(out[j])
			var diff float64
			if sortsAsNumber(a) && sortsAsNumber(b) {
				diff = toNumber(a) - toNumber(b)
			} else {
				diff = float64(collator.CompareString(stringOrEmpty(a), stringOrEmpty(b)))
			}
			if desc {
				return diff > 0
			}
			return diff < 0
		})
		return out
	case "Filter":
		out := []any{}
		field := stringOrEmpty(arg(1))
		op := "=="
		if !isNullish(arg(2)) {
			op = toString(arg(2))
		}
		want := arg(3)
		fieldPath := CompileFieldPath(field, 0, 0)
		for _, item := range list {
			value := resolveFieldPath(item, fieldPath)
			keep := false
			switch op {
			case "==":
				keep = looseEqual(value, want)
			case "!=":
				keep = !looseEqual(value, want)
			case ">":
				keep = toNumber(value) > toNumber(want)
			case "<":
				keep = toNumber(value) < toNumber(want)
			case ">=":
				keep = toNumber(value) >= toNumber(want)
			case "<=":
				keep = toNumber(value) <= toNumber(want)
			case "contains":
				keep = strings.Contains(stringOrEmpty(value), stringOrEmpty(want))
			}
			if keep {
				out = append(out, item)
			}
		}
		return out
	}
	return nil
}
