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
	maxPlainDataDepth       = 200
	maxPlainDataWork        = 10_000
	maxWhereItems           = 10_000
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
	locals     *lexicalBinding
	faults     *evalFaults
}

func (c *evalContext) withLocal(name string, value any) evalContext {
	child := *c
	child.locals = &lexicalBinding{name: name, value: value, parent: c.locals}
	return child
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
	case kRef:
		if val, ok := c.locals.lookup(n.name); ok {
			return val
		}
		return c.resolveRef(n.name)
	case kRuntimeRef:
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
		return &Binding{Target: n.name, expr: n.a, locals: c.locals}
	case kNamedArg:
		return c.evaluate(n.a, withSchema)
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
		if c.lib.isWhereCall(n.name) {
			return c.where(n)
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
		at := paramIndex(def.params, entry.key)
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

func (c *evalContext) lookupFunction(n *node) (Function, bool) {
	fn := c.lib.functions[n.name]
	if fn == nil {
		c.reportError("@" + n.name + " has no implementation")
		c.recordFailure()
		c.recordCallFailure(CallFailureEvalError, n.name, "", "function has no implementation")
		return nil, false
	}
	if c.lib.actionOnly[n.name] && !c.acting {
		c.reportError("@" + n.name + " gives a new value each time, so it only runs inside an action such as @Set")
		c.recordFailure()
		c.recordCallFailure(CallFailureEvalError, n.name, "", "only runs inside an action such as @Set")
		return nil, false
	}
	return fn, true
}

func (c *evalContext) invokeFunction(n *node, def *callDef, fn Function, raw *Object) any {
	evalCtx := c.withFaults()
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

func (c *evalContext) function(n *node, def *callDef) any {
	fn, ok := c.lookupFunction(n)
	if !ok {
		return nil
	}
	evalCtx := c.withFaults()
	beforeFailures := evalCtx.faults.failures
	beforeReported := evalCtx.faults.reported
	raw := evalCtx.callArgs(n, def)
	if evalCtx.propagateFailure(n.name, beforeFailures, beforeReported) {
		return nil
	}
	return evalCtx.invokeFunction(n, def, fn, raw)
}

func substituteRef(lib *Library, n *node, name string, value *node) *node {
	return substituteShared(lib, n, name, value, map[*node]*node{})
}

func substituteShared(lib *Library, n *node, name string, value *node, done map[*node]*node) (result *node) {
	if n == nil {
		return nil
	}
	if previous, ok := done[n]; ok {
		return previous
	}
	defer func() { done[n] = result }()
	sub := func(child *node) *node { return substituteShared(lib, child, name, value, done) }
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
	case kUnaryOp, kAssign, kNamedArg:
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
		if (n.name == "Each" || lib.isWhereCall(n.name)) && len(n.args) >= 3 && eachVarName(n.args[1]) == name {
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

func (c *evalContext) where(n *node) any {
	evalCtx := c.withFaults()
	if len(n.args) < 3 {
		detail := fmt.Sprintf("requires 3 arguments (list, varName, predicate), got %d", len(n.args))
		evalCtx.reportError(fmt.Sprintf("@%s %s", n.name, detail))
		evalCtx.recordFailure()
		evalCtx.recordCallFailure(CallFailureMissingRequired, n.name, "", detail)
		return nil
	}
	if len(n.args) > 3 {
		detail := fmt.Sprintf("expects 3 arguments (list, varName, predicate), got %d", len(n.args))
		evalCtx.reportError(fmt.Sprintf("@%s %s", n.name, detail))
		evalCtx.recordFailure()
		evalCtx.recordCallFailure(CallFailureTypeMismatch, n.name, "", detail)
		return nil
	}
	name := eachVarName(n.args[1])
	if !isValidWhereVarName(name) {
		detail := "varName must be a valid identifier"
		evalCtx.reportError(fmt.Sprintf("@%s %s", n.name, detail))
		evalCtx.recordFailure()
		evalCtx.recordCallFailure(CallFailureTypeMismatch, n.name, "/varName", detail)
		return nil
	}
	beforeFailures := evalCtx.faults.failures
	beforeReported := evalCtx.faults.reported
	beforeHard := evalCtx.faults.hard()
	rawList := evalCtx.evaluate(n.args[0], false)
	if evalCtx.propagateFailure(n.name, beforeFailures, beforeReported) {
		return nil
	}
	if evalCtx.faults.hard() > beforeHard {
		evalCtx.recordFailure()
		return nil
	}
	if isNullish(rawList) {
		return []any{}
	}
	list, ok := rawList.([]any)
	if !ok {
		detail := fmt.Sprintf("expects an array, got %s", valueKind(rawList))
		evalCtx.reportError(fmt.Sprintf("@%s %s", n.name, detail))
		evalCtx.recordFailure()
		evalCtx.recordCallFailure(CallFailureTypeMismatch, n.name, "/list", detail)
		return nil
	}
	if len(list) > maxWhereItems {
		detail := fmt.Sprintf("more than %d items", maxWhereItems)
		evalCtx.reportError(fmt.Sprintf("@%s %s", n.name, detail))
		evalCtx.recordFailure()
		evalCtx.recordCallFailure(CallFailureEvalError, n.name, "/list", detail)
		return nil
	}
	out := []any{}
	for _, item := range list {
		if evalCtx.budget != nil && *evalCtx.budget <= 0 {
			detail := "predicate exceeded evaluation budget"
			evalCtx.reportError(fmt.Sprintf("@%s %s", n.name, detail))
			evalCtx.recordAbort()
			evalCtx.recordCallFailure(CallFailureEvalError, n.name, "/predicate", detail)
			return nil
		}
		child := evalCtx.withLocal(name, item)
		beforeIterFailures := child.faults.failures
		beforeIterReported := child.faults.reported
		beforeIterHard := child.faults.hard()
		beforeIterCallFailures := len(child.faults.callFailures)
		beforeIterAborted := child.faults.aborted
		predVal := child.evaluate(n.args[2], false)
		if child.faults.failures > beforeIterFailures || child.faults.hard() > beforeIterHard {
			detail := "predicate failed"
			if child.faults.aborted > beforeIterAborted {
				detail = "predicate exceeded evaluation budget"
			}
			if child.faults.reported == beforeIterReported {
				evalCtx.reportError(fmt.Sprintf("@%s failed while evaluating predicate", n.name))
			}
			if len(child.faults.callFailures) == beforeIterCallFailures {
				evalCtx.recordCallFailure(CallFailureEvalError, n.name, "/predicate", detail)
			}
			evalCtx.recordFailure()
			return nil
		}
		if truthy(predVal) {
			out = append(out, item)
		}
	}
	return out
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
			template = substituteRef(c.lib, template, name, literalNode(item))
		}
		child := evalCtx.withLocal(name, item)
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
	context.locals = step.locals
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
	context.locals = binding.locals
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
