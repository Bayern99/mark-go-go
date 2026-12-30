package openuilang

import (
	"fmt"
	"strings"
)

type materializer struct {
	issueSink
	syms         map[string]*node
	unres        []string
	unresRefs    []UnresolvedRef
	visited      map[string]bool
	unreached    map[string]bool
	memo         map[string]any
	incomplete   bool
	pending      map[string]bool
	depth        int
	nextFormSite int
	hasSubmit    bool
}

const maxMaterializeDepth = 400

func containsDynamic(value any) bool {
	switch v := value.(type) {
	case *node, *ActionPlan, *Binding:
		return true
	case []any:
		for _, item := range v {
			if containsDynamic(item) {
				return true
			}
		}
	case *Element:
		return v.dynamic
	case *Object:
		for _, key := range v.Keys {
			if containsDynamic(v.Values[key]) {
				return true
			}
		}
	}
	return false
}

func withStatementID(el *Element, id string) *Element {
	if el.StatementID == "" || el.StatementID == id {
		el.StatementID = id
		return el
	}
	copied := *el
	copied.StatementID = id
	return &copied
}

func (m *materializer) partialStatement(id string) bool {
	return m.incomplete && (m.pending == nil || m.pending[id])
}

func (m *materializer) withStatement(id string, fn func()) {
	previous, partial := m.statement, m.partial
	m.statement, m.partial = id, m.partialStatement(id)
	defer func() { m.statement, m.partial = previous, partial }()
	fn()
}

func (m *materializer) resolveRef(name string, exprMode bool) any {
	target, ok := m.syms[name]
	if m.visited[name] || !ok || m.depth > maxMaterializeDepth {
		m.unres = append(m.unres, name)
		m.unresRefs = append(m.unresRefs, UnresolvedRef{StatementID: m.statement, Name: name})
		if exprMode {
			return &node{k: kPh, name: name}
		}
		return nil
	}
	delete(m.unreached, name)
	if target.k == kComp && isReservedCall(target.name) {
		refType := "query"
		if target.name == "Mutation" {
			refType = "mutation"
		}
		return &node{k: kRuntimeRef, name: name, refType: refType}
	}
	key := "value:" + name
	if exprMode {
		key = "expr:" + name
	}
	if value, ok := m.memo[key]; ok {
		return value
	}
	m.visited[name] = true
	defer delete(m.visited, name)
	var value any
	m.withStatement(name, func() {
		before := len(m.unres)
		if exprMode {
			value = m.expr(target, nil)
			if expression, ok := value.(*node); ok {
				copied := *expression
				copied.statement = name
				value = &copied
			}
		} else {
			value = m.value(target)
			if el, ok := value.(*Element); ok {
				value = withStatementID(el, name)
			} else if expression, ok := value.(*node); ok {
				copied := *expression
				copied.statement = name
				value = &copied
			}
		}
		if len(m.unres) == before {
			m.memo[key] = value
		}
	})
	return value
}

func nameArgs(args []*node, params []paramDef) []objEntry {
	out := []objEntry{}
	for i := 0; i < len(params) && i < len(args); i++ {
		out = append(out, objEntry{params[i].name, args[i]})
	}
	return out
}

func hasNamedArgs(args []*node) bool {
	for _, arg := range args {
		if arg != nil && arg.k == kNamedArg {
			return true
		}
	}
	return false
}

type argBindingError struct {
	code    string
	path    string
	message string
}

func editDistance(a, b string) int {
	if len(a) == 0 {
		return len(b)
	}
	if len(b) == 0 {
		return len(a)
	}
	if len(a) > 64 || len(b) > 64 {
		return 65
	}
	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min(curr[j-1]+1, min(prev[j]+1, prev[j-1]+cost))
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

func closestParamName(name string, params []paramDef) string {
	best, bestDist := "", 3
	for _, p := range params {
		d := editDistance(strings.ToLower(name), strings.ToLower(p.name))
		if d < bestDist && d < len(name) {
			best, bestDist = p.name, d
		}
	}
	return best
}

func paramNamesList(params []paramDef) string {
	names := make([]string, len(params))
	for i, p := range params {
		names[i] = p.name
	}
	return strings.Join(names, ", ")
}

func bindCallArgs(component string, args []*node, params []paramDef) ([]objEntry, []argBindingError, int) {
	seenNamed := false
	posCount := 0
	excessPos := 0
	bound := map[string]*node{}
	var errs []argBindingError
	for _, arg := range args {
		if arg != nil && arg.k == kNamedArg {
			seenNamed = true
			idx := paramIndex(params, arg.name)
			if idx < 0 {
				var msg string
				if len(params) == 0 {
					msg = fmt.Sprintf("unknown prop %q on %s — %s takes no arguments", arg.name, component, component)
				} else if suggestion := closestParamName(arg.name, params); suggestion != "" {
					msg = fmt.Sprintf("unknown prop %q on %s (did you mean %q?) — valid props: %s", arg.name, component, suggestion, paramNamesList(params))
				} else {
					msg = fmt.Sprintf("unknown prop %q on %s — valid props: %s", arg.name, component, paramNamesList(params))
				}
				errs = append(errs, argBindingError{code: "unknown-prop", path: "/" + arg.name, message: msg})
				continue
			}
			if _, dup := bound[arg.name]; dup {
				errs = append(errs, argBindingError{
					code:    "duplicate-prop",
					path:    "/" + arg.name,
					message: fmt.Sprintf("duplicate argument for prop %q on %s", arg.name, component),
				})
				continue
			}
			val := arg.a
			if val == nil {
				val = &node{k: kNull}
			}
			bound[arg.name] = val
			continue
		}
		if seenNamed {
			errs = append(errs, argBindingError{
				code:    "positional-after-named",
				path:    "",
				message: fmt.Sprintf("positional argument cannot appear after named argument in %s", component),
			})
			continue
		}
		if posCount < len(params) {
			bound[params[posCount].name] = arg
		} else {
			excessPos++
		}
		posCount++
	}
	mapped := make([]objEntry, 0, len(bound))
	for _, p := range params {
		if val, ok := bound[p.name]; ok {
			mapped = append(mapped, objEntry{key: p.name, value: val})
		}
	}
	return mapped, errs, excessPos
}

func packPositionalArgs(mapped []objEntry, params []paramDef) []*node {
	maxIdx := -1
	for _, entry := range mapped {
		if idx := paramIndex(params, entry.key); idx > maxIdx {
			maxIdx = idx
		}
	}
	if maxIdx < 0 {
		return nil
	}
	out := make([]*node, maxIdx+1)
	for i := range out {
		out[i] = &node{k: kNull}
	}
	for _, entry := range mapped {
		if idx := paramIndex(params, entry.key); idx >= 0 {
			out[idx] = entry.value
		}
	}
	return out
}

func (m *materializer) emitBindingErrors(component string, errs []argBindingError, excessPos, declared int) {
	if excessPos > 0 {
		m.excess(component, declared, declared+excessPos)
	}
	for _, e := range errs {
		m.issue(e.code, component, e.path, e.message)
	}
}

func entryIndex(entries []objEntry, key string) int {
	for i, entry := range entries {
		if entry.key == key {
			return i
		}
	}
	return -1
}

func (m *materializer) mapCallArgs(name string, args []*node, def *callDef) ([]objEntry, *CallFailure, bool) {
	prevStrict, prevFnParams := m.strict, m.functionParams
	m.strict = true
	m.functionParams = def.kind == "function"
	defer func() {
		m.strict = prevStrict
		m.functionParams = prevFnParams
	}()
	var mapped []objEntry
	invalid := false
	var firstFailure *CallFailure
	recordFailure := func(kind CallFailureKind, path, detail string) {
		if firstFailure == nil && def.kind == "function" {
			firstFailure = &CallFailure{
				Kind:        kind,
				Function:    name,
				Path:        path,
				StatementID: m.statement,
				Detail:      detail,
			}
		}
	}
	if hasNamedArgs(args) {
		var bindErrs []argBindingError
		var excessPos int
		mapped, bindErrs, excessPos = bindCallArgs(name, args, def.params)
		m.emitBindingErrors(name, bindErrs, excessPos, len(def.params))
		if len(bindErrs) > 0 || excessPos > 0 {
			invalid = true
			if len(bindErrs) > 0 {
				recordFailure(CallFailureTypeMismatch, bindErrs[0].path, bindErrs[0].message)
			} else {
				recordFailure(CallFailureTypeMismatch, "", fmt.Sprintf("%s takes %d arg(s)", name, len(def.params)))
			}
		}
	} else {
		if len(args) > len(def.params) {
			m.excess(name, len(def.params), len(args))
		}
		mapped = nameArgs(args, def.params)
	}
	before := len(m.errors)
	for _, p := range def.params {
		at := entryIndex(mapped, p.name)
		var literal any
		if at >= 0 {
			value, ok := literalValue(mapped[at].value)
			if !ok {
				continue
			}
			literal = value
		}
		if literal == nil {
			if !p.required || p.hasDefault {
				continue
			}
			if at >= 0 && m.functionParams && !functionSchemaRejectsNull(p.schema) {
				continue
			}
			code, detail := "missing-required", ""
			if at >= 0 {
				code, detail = "null-required", "required parameter cannot be null"
			}
			m.required(code, name, "/"+p.name, paramsSignature(name, def.params))
			recordFailure(CallFailureMissingRequired, "/"+p.name, detail)
			invalid = true
			continue
		}
		errBefore := len(m.errors)
		wasNonFinite := m.nonFinite
		m.nonFinite = false
		next, bad := m.validate(literal, p.schema, name, "/"+p.name)
		hitNonFinite := m.nonFinite
		m.nonFinite = wasNonFinite
		if bad && !hitNonFinite {
			next, bad = resolveInvalid(p.required, p.hasDefault, p.defaultVal)
		}
		if bad {
			kind, path, detail := CallFailureTypeMismatch, "/"+p.name, ""
			if len(m.errors) > errBefore {
				first := m.errors[errBefore]
				path = first.Path
				detail = first.Message
				if first.Code == "missing-required" || first.Code == "null-required" {
					kind = CallFailureMissingRequired
				}
			}
			recordFailure(kind, path, detail)
			invalid = true
		} else if _, drop := next.(undefinedValue); drop {
			mapped = append(mapped[:at:at], mapped[at+1:]...)
		} else {
			mapped[at].value = literalNode(next)
		}
	}
	if def.kind == "action" && len(m.errors) > before {
		invalid = true
	}
	return mapped, firstFailure, !invalid
}

func (m *materializer) submitCall(n *node, args []*node, def *callDef) *node {
	m.hasSubmit = true
	out := *n
	if hasNamedArgs(args) {
		mapped, bindErrs, excessPos := bindCallArgs(n.name, args, def.params)
		m.emitBindingErrors(n.name, bindErrs, excessPos, len(def.params))
		if len(bindErrs) > 0 || excessPos > 0 {
			out.args = []*node{{k: kInvalidAction}}
			return &out
		}
		args = packPositionalArgs(mapped, def.params)
	}
	out.args = args
	if len(args) == 0 {
		if !m.partial {
			m.required("missing-required", n.name, "/action", paramsSignature(n.name, def.params))
		}
		return &out
	}
	if len(args) > 1 {
		m.excess(n.name, 1, len(args))
		return &out
	}
	arg := args[0]
	if arg == nil || arg.k == kNull {
		if !m.partial {
			m.required("null-required", n.name, "/action", paramsSignature(n.name, def.params))
		}
		return &out
	}
	switch arg.k {
	case kStr:
		m.mismatch(n.name, "/action", "ActionExpression", "string")
	case kNum:
		m.mismatch(n.name, "/action", "ActionExpression", "number")
	case kBool:
		m.mismatch(n.name, "/action", "ActionExpression", "boolean")
	case kArr:
		m.mismatch(n.name, "/action", "ActionExpression", "array")
	case kObj:
		m.mismatch(n.name, "/action", "ActionExpression", "object")
	case kAssign:
		m.mismatch(n.name, "/action", "ActionExpression", "binding")
	case kStateRef:
		m.mismatch(n.name, "/action", "ActionExpression", "state value")
	case kBinOp, kUnaryOp:
		m.mismatch(n.name, "/action", "ActionExpression", "expression")
	case kComp:
		if target := m.lib.calls[arg.name]; target != nil {
			if target.kind != "action" {
				m.mismatch(n.name, "/action", "ActionExpression", "function @"+arg.name)
			}
		} else if _, isComp := m.lib.components[arg.name]; isComp {
			m.mismatch(n.name, "/action", "ActionExpression", fmt.Sprintf("component %q", arg.name))
		}
	}
	return &out
}

func (m *materializer) call(n *node, args []*node) *node {
	out := *n
	out.args = args
	def := m.lib.calls[n.name]
	if def == nil {
		return &out
	}
	if def.lazy || def.builtin {
		if !hasNamedArgs(args) {
			return &out
		}
		mapped, bindErrs, excessPos := bindCallArgs(n.name, args, def.params)
		m.emitBindingErrors(n.name, bindErrs, excessPos, len(def.params))
		if len(bindErrs) > 0 || excessPos > 0 {
			if def.kind == "action" {
				return &node{k: kInvalidAction}
			}
			path, detail := "", fmt.Sprintf("%s takes %d arg(s)", n.name, len(def.params))
			if len(bindErrs) > 0 {
				path, detail = bindErrs[0].path, bindErrs[0].message
			}
			return &node{
				k: kInvalid,
				failure: &CallFailure{
					Kind:        CallFailureTypeMismatch,
					Function:    n.name,
					Path:        path,
					StatementID: m.statement,
					Detail:      detail,
				},
			}
		}
		out.args = packPositionalArgs(mapped, def.params)
		return &out
	}
	if m.lib.submitActions[n.name] {
		return m.submitCall(n, args, def)
	}
	mapped, failure, ok := m.mapCallArgs(n.name, args, def)
	if ok {
		out.mapped, out.hasMap = mapped, true
		return &out
	}
	if def.kind == "action" {
		return &node{k: kInvalidAction}
	}
	return &node{k: kInvalid, failure: failure}
}

func isValidWhereVarName(name string) bool {
	if len(name) == 0 || !isAlpha(name[0]) {
		return false
	}
	for i := 1; i < len(name); i++ {
		if !isWord(name[i]) {
			return false
		}
	}
	return name != "true" && name != "false" && name != "null"
}

func actualNodeKind(n *node) string {
	if n == nil {
		return "null"
	}
	switch n.k {
	case kStr:
		if n.str == "" {
			return "empty string"
		}
		if strings.TrimSpace(n.str) == "" {
			return "blank string"
		}
		return "string"
	case kNum:
		return "number"
	case kBool:
		return "boolean"
	case kNull:
		return "null"
	case kArr:
		return "array"
	case kObj:
		return "object"
	case kStateRef:
		return "state reference"
	case kAssign:
		return "binding"
	default:
		return "expression"
	}
}

func (m *materializer) whereCall(n *node, scoped map[string]bool) *node {
	def := m.lib.calls[n.name]
	rawArgs := n.args
	if hasNamedArgs(n.args) {
		mapped, bindErrs, excessPos := bindCallArgs(n.name, n.args, def.params)
		m.emitBindingErrors(n.name, bindErrs, excessPos, len(def.params))
		if len(bindErrs) > 0 || excessPos > 0 {
			path, detail := "", fmt.Sprintf("expects 3 arguments (list, varName, predicate), got %d", len(n.args))
			if len(bindErrs) > 0 {
				path, detail = bindErrs[0].path, bindErrs[0].message
			}
			return &node{
				k: kInvalid,
				failure: &CallFailure{
					Kind:        CallFailureTypeMismatch,
					Function:    n.name,
					Path:        path,
					StatementID: m.statement,
					Detail:      detail,
				},
			}
		}
		for _, p := range def.params {
			if entryIndex(mapped, p.name) < 0 {
				m.required("missing-required", n.name, "/"+p.name, paramsSignature(n.name, def.params))
				return &node{
					k: kInvalid,
					failure: &CallFailure{
						Kind:        CallFailureMissingRequired,
						Function:    n.name,
						Path:        "/" + p.name,
						StatementID: m.statement,
						Detail:      fmt.Sprintf("missing required argument %q", p.name),
					},
				}
			}
		}
		rawArgs = packPositionalArgs(mapped, def.params)
	} else {
		if len(n.args) < 3 {
			path := "/predicate"
			if len(n.args) == 0 {
				path = "/list"
			} else if len(n.args) == 1 {
				path = "/varName"
			}
			sig := ""
			if def != nil {
				sig = paramsSignature(n.name, def.params)
			}
			m.required("missing-required", n.name, path, sig)
			return &node{
				k: kInvalid,
				failure: &CallFailure{
					Kind:        CallFailureMissingRequired,
					Function:    n.name,
					Path:        path,
					StatementID: m.statement,
					Detail:      fmt.Sprintf("requires 3 arguments (list, varName, predicate), got %d", len(n.args)),
				},
			}
		}
		if len(n.args) > 3 {
			m.excess(n.name, 3, len(n.args))
			return &node{
				k: kInvalid,
				failure: &CallFailure{
					Kind:        CallFailureTypeMismatch,
					Function:    n.name,
					StatementID: m.statement,
					Detail:      fmt.Sprintf("expects 3 arguments (list, varName, predicate), got %d", len(n.args)),
				},
			}
		}
	}
	name := eachVarName(rawArgs[1])
	if !isValidWhereVarName(name) {
		m.mismatch(n.name, "/varName", "valid variable name", actualNodeKind(rawArgs[1]))
		return &node{
			k: kInvalid,
			failure: &CallFailure{
				Kind:        CallFailureTypeMismatch,
				Function:    n.name,
				Path:        "/varName",
				StatementID: m.statement,
				Detail:      "varName must be a valid identifier",
			},
		}
	}
	next := map[string]bool{name: true}
	for key := range scoped {
		next[key] = true
	}
	out := *n
	out.args = []*node{
		m.expr(rawArgs[0], scoped),
		rawArgs[1],
		m.expr(rawArgs[2], next),
	}
	return &out
}

func (m *materializer) lazyBuiltin(n *node, scoped map[string]bool) *node {
	if m.lib.isWhereCall(n.name) {
		return m.whereCall(n, scoped)
	}
	def := m.lib.calls[n.name]
	if def == nil || def.kind != "function" || !def.lazy {
		return nil
	}
	rawArgs := n.args
	if hasNamedArgs(n.args) {
		mapped, bindErrs, excessPos := bindCallArgs(n.name, n.args, def.params)
		m.emitBindingErrors(n.name, bindErrs, excessPos, len(def.params))
		if len(bindErrs) > 0 || excessPos > 0 {
			path, detail := "", fmt.Sprintf("%s takes %d arg(s)", n.name, len(def.params))
			if len(bindErrs) > 0 {
				path, detail = bindErrs[0].path, bindErrs[0].message
			}
			return &node{
				k: kInvalid,
				failure: &CallFailure{
					Kind:        CallFailureTypeMismatch,
					Function:    n.name,
					Path:        path,
					StatementID: m.statement,
					Detail:      detail,
				},
			}
		}
		rawArgs = packPositionalArgs(mapped, def.params)
		if len(rawArgs) < 3 {
			out := *n
			out.args = m.exprs(rawArgs, scoped)
			return &out
		}
	} else if len(n.args) < 3 {
		return nil
	}
	name := ""
	switch rawArgs[1].k {
	case kRef:
		name = rawArgs[1].name
	case kStr:
		name = rawArgs[1].str
	}
	if name == "" {
		if hasNamedArgs(n.args) {
			out := *n
			out.args = m.exprs(rawArgs, scoped)
			return &out
		}
		return nil
	}
	next := map[string]bool{name: true}
	for key := range scoped {
		next[key] = true
	}
	out := *n
	out.args = make([]*node, len(rawArgs))
	for i, arg := range rawArgs {
		switch i {
		case 0:
			out.args[i] = m.expr(arg, scoped)
		case 1:
			out.args[i] = arg
		default:
			out.args[i] = m.expr(arg, next)
		}
	}
	return &out
}

func (m *materializer) exprs(list []*node, scoped map[string]bool) []*node {
	out := make([]*node, len(list))
	for i, item := range list {
		out[i] = m.expr(item, scoped)
	}
	return out
}

func (m *materializer) expr(n *node, scoped map[string]bool) *node {
	m.depth++
	defer func() { m.depth-- }()
	if n == nil || m.depth > maxMaterializeDepth {
		return &node{k: kNull}
	}
	out := *n
	switch n.k {
	case kRef:
		if scoped[n.name] {
			return n
		}
		return m.resolveRef(n.name, true).(*node)
	case kComp:
		if n.fn && !m.lib.isRuntimeCall(n.name) {
			m.unknownFunction(n.name)
			return &node{k: kInvalid}
		}
		if lazy := m.lazyBuiltin(n, scoped); lazy != nil {
			return lazy
		}
		args := m.exprs(n.args, scoped)
		if m.lib.isRuntimeCall(n.name) {
			return m.call(n, args)
		}
		out.args = args
		if params, ok := m.lib.components[n.name]; ok {
			if hasNamedArgs(args) {
				mapped, bindErrs, excessPos := bindCallArgs(n.name, args, params)
				m.emitBindingErrors(n.name, bindErrs, excessPos, len(params))
				out.mapped, out.hasMap = mapped, true
			} else {
				out.mapped, out.hasMap = nameArgs(args, params), true
			}
			if n.name == "Form" {
				m.nextFormSite++
				out.formSite = m.nextFormSite
			}
			return &out
		}
		m.unknownComponent(n.name)
		return &out
	case kArr:
		out.args = m.exprs(n.args, scoped)
	case kObj:
		out.entries = make([]objEntry, len(n.entries))
		for i, entry := range n.entries {
			out.entries[i] = objEntry{entry.key, m.expr(entry.value, scoped)}
		}
	case kBinOp, kIndex:
		out.a, out.b = m.expr(n.a, scoped), m.expr(n.b, scoped)
	case kUnaryOp, kMember, kAssign, kNamedArg:
		out.a = m.expr(n.a, scoped)
	case kTernary:
		out.a, out.b, out.c = m.expr(n.a, scoped), m.expr(n.b, scoped), m.expr(n.c, scoped)
	default:
		return n
	}
	return &out
}

func (m *materializer) value(n *node) any {
	m.depth++
	defer func() { m.depth-- }()
	if m.depth > maxMaterializeDepth {
		return nil
	}
	switch n.k {
	case kRef:
		return m.resolveRef(n.name, false)
	case kStr:
		return n.str
	case kNum:
		return n.num
	case kBool:
		return n.boolean
	case kNull, kPh:
		return nil
	case kArr:
		items := []any{}
		for _, item := range n.args {
			if item.k == kPh {
				continue
			}
			value := m.value(item)
			if value == nil && (item.k == kComp || item.k == kRef) {
				continue
			}
			items = append(items, value)
		}
		return items
	case kObj:
		out := NewObject()
		for _, entry := range n.entries {
			out.Set(entry.key, m.value(entry.value))
		}
		return out
	case kComp:
		return m.component(n)
	}
	return m.expr(n, nil)
}

func (m *materializer) component(n *node) any {
	name := n.name
	if n.fn && !m.lib.isRuntimeCall(name) {
		m.unknownFunction(name)
		return nil
	}
	if isReservedCall(name) {
		m.issue("inline-reserved", name, "", name+"() must be declared as a top-level statement, not used inline as a value")
		return nil
	}
	if m.lib.isRuntimeCall(name) {
		if lazy := m.lazyBuiltin(n, nil); lazy != nil {
			return lazy
		}
		return m.call(n, m.exprs(n.args, nil))
	}
	params, ok := m.lib.components[name]
	if !ok {
		m.unknownComponent(name)
		return nil
	}
	props := NewObject()
	drop := false
	var drawnWithDefault []int
	applyParam := func(param paramDef, argNode *node) {
		value := m.value(argNode)
		props.Set(param.name, value)
		if param.schema == nil {
			return
		}
		before := len(m.errors)
		next, bad := m.validate(value, param.schema, name, "/"+param.name)
		if bad {
			next, bad = resolveInvalid(param.required, param.hasDefault, param.defaultVal)
			if bad {
				drop = true
				return
			}
			if !param.required {
				for at := before; at < len(m.errors); at++ {
					drawnWithDefault = append(drawnWithDefault, at)
				}
			}
		}
		if _, gone := next.(undefinedValue); gone {
			props.Delete(param.name)
		} else {
			props.Set(param.name, next)
		}
	}
	if hasNamedArgs(n.args) {
		mapped, bindErrs, excessPos := bindCallArgs(name, n.args, params)
		m.emitBindingErrors(name, bindErrs, excessPos, len(params))
		for _, entry := range mapped {
			if idx := paramIndex(params, entry.key); idx >= 0 {
				applyParam(params[idx], entry.value)
			}
		}
	} else {
		for i := 0; i < len(params) && i < len(n.args); i++ {
			applyParam(params[i], n.args[i])
		}
		if len(n.args) > len(params) {
			m.excess(name, len(params), len(n.args))
		}
	}
	missing := false
	for _, p := range params {
		value, present := props.Get(p.name)
		if !p.required || (present && value != nil) {
			continue
		}
		if p.hasDefault {
			props.Set(p.name, p.defaultVal)
			continue
		}
		code := "missing-required"
		if present {
			code = "null-required"
		}
		m.required(code, name, "/"+p.name, paramsSignature(name, params))
		missing = true
	}
	if missing || drop {
		return nil
	}
	for _, at := range drawnWithDefault {
		m.errors[at].Degraded = true
	}
	el := &Element{Type: name, Props: props}
	if name == "Form" {
		m.nextFormSite++
		el.formSite = m.nextFormSite
	}
	for _, key := range props.Keys {
		if containsDynamic(props.Values[key]) {
			el.dynamic = true
			break
		}
	}
	return el
}
