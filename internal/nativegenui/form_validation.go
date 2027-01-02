package nativegenui

import (
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/egoist/mygo/ui"
)

const (
	maxFormWalkNodes = 4096
	maxAnonProblems  = 64
)

type problemValueKind uint8

const (
	problemValNil problemValueKind = iota
	problemValString
	problemValNumber
	problemValBool
	problemValOther
)

type problemValue struct {
	kind problemValueKind
	str  string
	num  uint64
	on   bool
}

type problemEntry struct {
	scope string
	value problemValue
	anon  bool
	seq   uint64
}

type formScopeRef struct {
	form, scope string
}

type press struct {
	label  string
	ref    formScopeRef
	action any
}

type checkedField struct {
	key       string
	scope     string
	anon      bool
	rules     any
	value     any
	date      bool
	low, high string
}

type bound struct {
	r                                          *Reading
	name, statementID, form, scope, kind, path string
	inputType                                  string
	binding                                    *openuilang.Binding
	literal                                    any
}

func formIdentity(el *openuilang.Element, path string) string {
	if el != nil && el.StatementID != "" {
		return el.StatementID
	}
	return path
}

func formScopeID(el *openuilang.Element, path string) string {
	id := formIdentity(el, path)
	site := 0
	if el != nil {
		site = el.FormSite()
	}
	return id + "\x00" + path + "\x00" + strconv.Itoa(site)
}

func formScopePath(scope string) (string, bool) {
	first := strings.IndexByte(scope, 0)
	if first < 0 {
		return "", false
	}
	rest := scope[first+1:]
	second := strings.IndexByte(rest, 0)
	if second <= 0 {
		return "", false
	}
	return rest[:second], true
}

func isPathPrefix(path, target string) bool {
	return path == target || (len(path) < len(target) && strings.HasPrefix(target, path) && target[len(path)] == '/')
}

func (r *Reading) bind(e *openuilang.Element, p props, prop, path, form string) bound {
	return r.bindScoped(e, p, prop, path, form, form)
}

func (r *Reading) bindScoped(e *openuilang.Element, p props, prop, path, form, scope string) bound {
	if form == "" {
		scope = ""
	} else if scope == "" {
		scope = form
	}
	b := bound{r: r, form: form, scope: scope, kind: e.Type, path: path, statementID: e.StatementID, name: e.StatementID}
	if e.Type == "Input" {
		b.inputType = inputTypeKey(p)
	}
	if b.name == "" {
		b.name = p.text("label")
	}
	if b.name == "" {
		b.name = path
	}
	if binding, ok := p.value(prop).(*openuilang.Binding); ok {
		b.binding = binding
	} else {
		b.literal = p.value(prop)
	}
	return b
}

func (b bound) kindKey() string {
	if b.kind == "Input" && b.inputType != "" {
		return "Input:" + b.inputType
	}
	return b.kind
}

func (b bound) anonymousUnbound() bool {
	return b.binding == nil && b.statementID == ""
}

func (b bound) problemKey() string {
	if b.binding != nil {
		return b.scope + "\x00" + b.kindKey() + "\x00" + b.statementID + "\x00" + b.binding.Target
	}
	if b.statementID != "" {
		return b.scope + "\x00" + b.kindKey() + "\x00id:" + b.statementID + "\x00"
	}
	return b.scope + "\x00" + b.kindKey() + "\x00anon:" + b.name + "\x00"
}

func hasValidationRules(rules any) bool {
	spec, ok := rules.(*openuilang.Object)
	return ok && spec != nil && len(spec.Keys) > 0
}

func problemValueOf(value any) problemValue {
	switch v := value.(type) {
	case nil:
		return problemValue{kind: problemValNil}
	case string:
		return problemValue{kind: problemValString, str: v}
	case float64:
		if math.IsNaN(v) {
			return problemValue{kind: problemValNumber, num: math.Float64bits(math.NaN())}
		}
		if v == 0 {
			return problemValue{kind: problemValNumber}
		}
		return problemValue{kind: problemValNumber, num: math.Float64bits(v)}
	case bool:
		return problemValue{kind: problemValBool, on: v}
	default:
		return problemValue{kind: problemValOther}
	}
}

func sameComparableProblemValue(a, b problemValue) bool {
	return a.kind != problemValOther && a == b
}

func fieldValidationValue(e *openuilang.Element, b bound) (val any, isDate bool, supported bool) {
	if e == nil {
		return nil, false, false
	}
	switch e.Type {
	case "Input", "TextArea":
		return b.get(), false, true
	case "Select", "RadioGroup":
		return words(b.get()), false, true
	case "DatePicker":
		return b.get(), true, true
	case "Checkbox":
		var held any = ""
		if b.get() == true {
			held = true
		}
		return held, false, true
	default:
		return nil, false, false
	}
}

func validateElementField(e *openuilang.Element, p props, b bound) (string, bool) {
	if e == nil {
		return "", false
	}
	return openuilang.ValidateFormControlValue(e.Type, b.get(), p.text("min"), p.text("max"), p.value("rules"), spoken)
}

func (b bound) get() any {
	session := b.r.surface.Session
	if b.binding != nil {
		value, _ := session.Get(b.binding.Target)
		return value
	}
	if b.r.touched[b.form+"\x00"+b.name] {
		return session.Field(b.form, b.name)
	}
	return b.literal
}

func (b bound) set(value any) {
	session := b.r.surface.Session
	if b.binding != nil {
		session.Assign(b.binding, value)
		if b.r.invalidations != nil {
			delete(b.r.invalidations, b.binding.Target)
		}
		b.r.clearTargetProblems(b.binding.Target)
	} else {
		key := b.form + "\x00" + b.name
		session.SetField(b.form, b.kind, b.name, value)
		b.r.touched[key] = true
		if b.r.invalidations != nil {
			delete(b.r.invalidations, "field:"+key)
		}
		b.r.deleteProblem(b.problemKey())
	}
	b.r.bumpNotices()
	b.r.changed = true
	if b.kind != "Timer" && b.r.OnAction != nil {
		b.r.OnAction()
	}
}

func (b bound) required(rules any) bool {
	spec, ok := rules.(*openuilang.Object)
	if !ok || spec == nil || b.form == "" || len(spec.Keys) == 0 {
		return false
	}
	on, _ := spec.Values["required"].(bool)
	return on
}

func (r *Reading) slotProblemFn(slot *slotState, prop, path, form, formScope string) func() string {
	rev := r.problemRevision()
	return func() string {
		_ = rev.Get()
		if form == "" || len(r.problems) == 0 {
			return ""
		}
		e, p := elemProps(slot.val.Get())
		if e == nil {
			return ""
		}
		if e.Type != "DatePicker" && !hasValidationRules(p.value("rules")) {
			return ""
		}
		b := r.bindScoped(e, p, prop, path, form, formScope)
		stored, ok := r.problems[b.problemKey()]
		if !ok || stored == "" {
			return ""
		}
		if problem, checked := validateElementField(e, p, b); checked {
			return problem
		}
		return stored
	}
}

func (b bound) validateOnBlur(rules, value any) {
	if b.form == "" {
		return
	}
	key := b.problemKey()
	if !hasValidationRules(rules) {
		b.r.deleteProblem(key)
		return
	}
	if problem := openuilang.ValidateField(value, rules); problem != "" {
		b.r.setProblem(key, b.scope, problem, problemValueOf(value), b.anonymousUnbound())
	} else {
		b.r.deleteProblem(key)
	}
}

func (r *Reading) press(label string, ref formScopeRef, action any) bool {
	r.presses = append(r.presses, press{label: label, ref: ref, action: action})
	if r.OnAction != nil {
		r.OnAction()
	}
	return r.settle()
}

func (r *Reading) pressTrigger(label string, at place, action any) {
	ref := formScopeRef{form: at.form, scope: at.formScope}
	if at.popoverToggle == nil {
		r.press(label, ref, action)
		return
	}
	if action == nil {
		at.popoverToggle()
		return
	}
	if r.press(label, ref, action) {
		at.popoverToggle()
	}
}

func sends(action any) bool {
	plan, ok := action.(*openuilang.ActionPlan)
	if !ok {
		return true
	}
	for _, step := range plan.Steps {
		if step.Type == "continue_conversation" || step.Type == "custom_action" || step.Type == "run" && step.RefType == "mutation" {
			return true
		}
	}
	return false
}

func (r *Reading) collectFormFields(target formScopeRef) (out []checkedField, matched bool, complete bool) {
	targetForm, targetScope := target.form, target.scope
	if r.surface == nil || r.surface.tree == nil || (targetForm == "" && targetScope == "") {
		return nil, false, false
	}
	targetPath, hasTargetPath := formScopePath(targetScope)
	if targetScope != "" && !hasTargetPath {
		return nil, false, false
	}

	budget := maxFormWalkNodes
	truncated := false
	done := false
	active := map[*openuilang.Element]bool{}
	noForm := map[*openuilang.Element]bool{}
	noField := map[*openuilang.Element]bool{}

	aborted := func() bool {
		return truncated || done
	}
	charge := func() bool {
		if aborted() {
			return false
		}
		if budget <= 0 {
			truncated = true
			return false
		}
		budget--
		return true
	}

	var walk func(value any, path, form, scope string, inList, inTarget bool, depth int) bool
	walkFlattened := func(value any, prefix, form, scope string, childInList, inTarget bool, depth int) bool {
		idx := 0
		relevant := false
		var flat func(val any, flatDepth int)
		flat = func(val any, flatDepth int) {
			if aborted() {
				return
			}
			switch list := val.(type) {
			case nil:
				charge()
				return
			case []any:
				if flatDepth > maxStatementDepth {
					truncated = true
					return
				}
				if !charge() {
					return
				}
				for _, item := range list {
					flat(item, flatDepth+1)
					if aborted() {
						return
					}
				}
			default:
				childPath := prefix + "/" + strconv.Itoa(idx)
				idx++
				if !inTarget && hasTargetPath && !isPathPrefix(childPath, targetPath) {
					if !charge() {
						return
					}
					return
				}
				if walk(val, childPath, form, scope, childInList, inTarget, depth) {
					relevant = true
				}
			}
		}
		flat(value, 0)
		return relevant
	}

	walk = func(value any, path, form, scope string, inList, inTarget bool, depth int) bool {
		if aborted() {
			return false
		}
		if depth > maxStatementDepth {
			truncated = true
			return false
		}
		if !inTarget && hasTargetPath && !isPathPrefix(path, targetPath) {
			return false
		}
		switch v := value.(type) {
		case []any:
			if !charge() {
				return false
			}
			return walkFlattened(v, path, form, scope, false, inTarget, depth+1)
		case *openuilang.Element:
			if v == nil {
				return false
			}
			if !charge() {
				return false
			}
			if active[v] {
				truncated = true
				return false
			}
			if inTarget {
				if v.Type == "Form" {
					if targetScope != "" {
						return false
					}
				} else if noField[v] {
					return false
				}
			} else if !hasTargetPath && noForm[v] {
				return false
			}

			p := props{v.Props}
			nextForm, nextScope, nextInTarget := form, scope, inTarget
			matchedHere := false
			relevant := false

			if v.Type == "Form" {
				nextForm = formIdentity(v, path)
				nextScope = formScopeID(v, path)
				if targetScope != "" {
					if nextScope == targetScope {
						matched = true
						matchedHere = true
						nextInTarget = true
					} else {
						nextInTarget = false
					}
				} else if nextForm == targetForm {
					matched = true
					matchedHere = true
					nextInTarget = true
				} else {
					nextInTarget = false
				}
				if !matchedHere && !inTarget && hasTargetPath && path == targetPath {
					done = true
					return false
				}
				relevant = true
			} else if !inTarget && hasTargetPath && path == targetPath {
				done = true
				return false
			}

			if inTarget {
				switch v.Type {
				case "Input", "TextArea", "Select", "RadioGroup", "DatePicker", "Checkbox":
					relevant = true
					prop := "value"
					if v.Type == "Checkbox" {
						prop = "checked"
					}
					b := r.bindScoped(v, p, prop, path, form, scope)
					rules := p.value("rules")
					isDate := v.Type == "DatePicker"
					var val any
					if isDate || hasValidationRules(rules) {
						val, isDate, _ = fieldValidationValue(v, b)
					}
					out = append(out, checkedField{
						key:   b.problemKey(),
						scope: scope,
						anon:  b.anonymousUnbound(),
						rules: rules,
						value: val,
						date:  isDate,
						low:   p.text("min"),
						high:  p.text("max"),
					})
				}
			}

			active[v] = true
			childRelevant := false
			switch v.Type {
			case "Flashcard":
				for _, side := range []string{"front", "back"} {
					sidePrefix := path + "/" + side
					if !nextInTarget && hasTargetPath && !isPathPrefix(sidePrefix, targetPath) {
						continue
					}
					if walkFlattened(p.value(side), sidePrefix, nextForm, nextScope, false, nextInTarget, depth+1) {
						childRelevant = true
					}
				}
			case "Popover":
				for _, part := range []string{"trigger", "content"} {
					partPrefix := path + "/" + part
					if !nextInTarget && hasTargetPath && !isPathPrefix(partPrefix, targetPath) {
						continue
					}
					if walkFlattened(p.value(part), partPrefix, nextForm, nextScope, false, nextInTarget, depth+1) {
						childRelevant = true
					}
				}
			case "List":
				if walkFlattened(p.value("items"), path, nextForm, nextScope, true, nextInTarget, depth+1) {
					childRelevant = true
				}
			case "ListItem":
				base := path
				if !inList {
					base += "/0"
				}
				if nextInTarget || !hasTargetPath || isPathPrefix(base, targetPath) {
					if walkFlattened(p.value("children"), base, nextForm, nextScope, false, nextInTarget, depth+1) {
						childRelevant = true
					}
				}
			case "Table":
				list, _ := p.value("rows").([]any)
				for rowIdx, row := range list {
					if !charge() {
						break
					}
					rowPrefix := path + "/" + strconv.Itoa(rowIdx)
					if !nextInTarget && hasTargetPath && !isPathPrefix(rowPrefix, targetPath) {
						continue
					}
					if cells, ok := row.([]any); ok {
						for colIdx, cell := range cells {
							if aborted() {
								break
							}
							cellPath := rowPrefix + "/" + strconv.Itoa(colIdx)
							if !nextInTarget && hasTargetPath && !isPathPrefix(cellPath, targetPath) {
								if !charge() {
									break
								}
								continue
							}
							if walk(cell, cellPath, nextForm, nextScope, false, nextInTarget, depth+1) {
								childRelevant = true
							}
						}
					}
				}
			case "Text":
				if run, ok := p.value("text").([]any); ok {
					if walkFlattened(run, path, nextForm, nextScope, false, nextInTarget, depth+1) {
						childRelevant = true
					}
				}
			default:
				if children := p.value("children"); children != nil {
					if walkFlattened(children, path, nextForm, nextScope, false, nextInTarget, depth+1) {
						childRelevant = true
					}
				}
			}
			delete(active, v)

			if matchedHere && targetScope != "" {
				done = true
			}
			relevant = relevant || childRelevant
			if !truncated && !done && !relevant {
				if inTarget {
					noField[v] = true
				} else if !hasTargetPath {
					noForm[v] = true
				}
			}
			return relevant
		default:
			if inTarget {
				charge()
			}
			return false
		}
	}

	walk(r.surface.tree, "root", "", "", false, false, 0)
	return out, matched, matched && !truncated
}

func (r *Reading) bumpScopeValidation(scope string) {
	if scope == "" {
		return
	}
	if r.scopeValidateSeq == nil {
		r.scopeValidateSeq = map[string]uint64{}
	}
	r.scopeValidateSeq[scope]++
}

func (r *Reading) scopeValidateSeqOf(scope string) uint64 {
	if scope == "" || r.scopeValidateSeq == nil {
		return 0
	}
	return r.scopeValidateSeq[scope]
}

func (r *Reading) bumpTargetReset(target string) {
	if target == "" {
		return
	}
	if r.resetSeq == nil {
		r.resetSeq = map[string]uint64{}
	}
	r.resetSeq[target]++
}

func (r *Reading) targetResetSeq(field bound) uint64 {
	if field.binding == nil || field.binding.Target == "" || r.resetSeq == nil {
		return 0
	}
	return r.resetSeq[field.binding.Target]
}

func (r *Reading) setProblem(key, scope, message string, value problemValue, anon bool) {
	if r.problems == nil {
		r.problems = map[string]string{}
	}
	if r.problemMeta == nil {
		r.problemMeta = map[string]problemEntry{}
	}
	r.problemSeq++
	r.problems[key] = message
	r.problemMeta[key] = problemEntry{
		scope: scope,
		value: value,
		anon:  anon,
		seq:   r.problemSeq,
	}
	if anon {
		anonCount := 0
		oldestKey := ""
		var oldestSeq uint64
		for k, meta := range r.problemMeta {
			if !meta.anon {
				continue
			}
			anonCount++
			if oldestKey == "" || meta.seq < oldestSeq {
				oldestKey, oldestSeq = k, meta.seq
			}
		}
		if anonCount > maxAnonProblems && oldestKey != "" {
			r.deleteProblem(oldestKey)
		}
	}
}

func (r *Reading) deleteProblem(key string) {
	delete(r.problems, key)
	delete(r.problemMeta, key)
}

func (r *Reading) clearTargetProblems(target string) {
	if target == "" || len(r.problems) == 0 {
		return
	}
	suffix := "\x00" + target
	for key := range r.problems {
		if strings.HasSuffix(key, suffix) {
			r.deleteProblem(key)
		}
	}
}

func (r *Reading) reconcileProblems() bool {
	if len(r.problems) == 0 || r.surface == nil || r.surface.tree == nil {
		return false
	}
	scopes := map[string]bool{}
	for key := range r.problems {
		if meta, ok := r.problemMeta[key]; ok && meta.scope != "" {
			scopes[meta.scope] = true
		}
	}
	if len(scopes) == 0 {
		return false
	}
	changed := false
	for scope := range scopes {
		var fields []checkedField
		var matched bool
		if _, ok := formScopePath(scope); ok {
			fields, matched, _ = r.collectFormFields(formScopeRef{scope: scope})
		} else {
			fields, matched, _ = r.collectFormFields(formScopeRef{form: scope})
		}
		if !matched {
			continue
		}
		type checkState struct {
			valueChanged bool
			problem      string
		}
		seen := map[string]checkState{}
		for _, field := range fields {
			if _, active := r.problems[field.key]; !active {
				continue
			}
			st := seen[field.key]
			if !field.date && !hasValidationRules(field.rules) {
				seen[field.key] = st
				continue
			}
			if meta, ok := r.problemMeta[field.key]; ok && meta.value != problemValueOf(field.value) {
				st.valueChanged = true
			} else if st.problem == "" {
				var problem string
				if field.date {
					problem = validateDateField(field.value, field.low, field.high, field.rules)
				} else {
					problem = openuilang.ValidateField(field.value, field.rules)
				}
				if problem != "" {
					st.problem = problem
				}
			}
			seen[field.key] = st
		}
		for key, st := range seen {
			if st.valueChanged || st.problem == "" {
				r.deleteProblem(key)
				changed = true
			} else if r.problems[key] != st.problem {
				r.problems[key] = st.problem
				changed = true
			}
		}
	}
	return changed
}

func (r *Reading) valid(ref formScopeRef) bool {
	fields, matched, complete := r.collectFormFields(ref)
	if !matched {
		return false
	}
	problemScope := ref.scope
	if problemScope == "" {
		problemScope = ref.form
	}
	r.bumpScopeValidation(problemScope)
	bumped := map[string]bool{problemScope: true}
	ok := complete
	failed := map[string]bool{}
	for _, field := range fields {
		if field.date && field.scope != "" && !bumped[field.scope] {
			r.bumpScopeValidation(field.scope)
			bumped[field.scope] = true
		}
		var problem string
		if field.date {
			problem = validateDateField(field.value, field.low, field.high, field.rules)
		} else if hasValidationRules(field.rules) {
			problem = openuilang.ValidateField(field.value, field.rules)
		}
		if problem != "" {
			fieldScope := field.scope
			if fieldScope == "" {
				fieldScope = problemScope
			}
			r.setProblem(field.key, fieldScope, problem, problemValueOf(field.value), field.anon)
			failed[field.key] = true
			ok = false
		}
	}
	for _, field := range fields {
		if !failed[field.key] {
			r.deleteProblem(field.key)
		}
	}
	return ok
}

func webAddress(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		return parsed.Host != ""
	case "mailto":
		return true
	}
	return false
}

func (r *Reading) settle() bool {
	c := ui.Current()
	presses := r.presses
	r.presses = nil
	ran := true
	for _, press := range presses {
		plan, hasPlan := press.action.(*openuilang.ActionPlan)
		if hasPlan && plan.Invalid {
			ran = false
			continue
		}
		if hasPlan && plan.Submit {
			if press.ref.form == "" {
				ran = false
				continue
			}
			if !r.valid(press.ref) {
				r.changed = true
				ran = false
				continue
			}
		} else if press.ref.form != "" && sends(press.action) && !r.valid(press.ref) {
			r.changed = true
			ran = false
			continue
		}
		if !hasPlan {
			ran = false
			continue
		}
		before := r.captureSetTargets(plan)
		for _, event := range r.surface.Session.Trigger(press.label, press.ref.form, plan) {
			if address, _ := event.Params.Values["url"].(string); event.Type == "open_url" && webAddress(address) && c != nil {
				c.OpenURL(address)
			}
		}
		r.changed = true
		r.clearActionInvalidationsFrom(plan, before)
	}
	if r.changed {
		r.changed = false
		r.surface.refresh()
		r.reconcileProblems()
		r.syncSlots()
		r.bumpProblems()
		r.bumpNotices()
	}
	return ran
}

type setTargetSnapshot struct {
	value    problemValue
	pristine bool
}

func (r *Reading) captureSetTargets(plan *openuilang.ActionPlan) map[string]setTargetSnapshot {
	if plan == nil || r.surface == nil || r.surface.Session == nil {
		return nil
	}
	if len(r.problems) == 0 && len(r.invalidations) == 0 {
		return nil
	}
	var snap map[string]setTargetSnapshot
	for _, step := range plan.Steps {
		if step.Type == "run" && step.RefType == "mutation" {
			break
		}
		if step.Type != "set" || step.Target == "" {
			continue
		}
		if _, exists := snap[step.Target]; exists {
			continue
		}
		if snap == nil {
			snap = map[string]setTargetSnapshot{}
		}
		val, _ := r.surface.Session.Get(step.Target)
		snap[step.Target] = setTargetSnapshot{
			value:    problemValueOf(val),
			pristine: r.surface.Session.IsPristine(step.Target),
		}
	}
	return snap
}

func (r *Reading) clearActionInvalidationsFrom(plan *openuilang.ActionPlan, before map[string]setTargetSnapshot) {
	if plan == nil {
		return
	}
	for _, step := range plan.Steps {
		switch step.Type {
		case "run":
			if step.RefType == "mutation" {
				return
			}
		case "set":
			if step.Target == "" {
				continue
			}
			prev, hasPrev := before[step.Target]
			wrote := true
			valueChanged := true
			if hasPrev && r.surface != nil && r.surface.Session != nil {
				val, _ := r.surface.Session.Get(step.Target)
				cur := problemValueOf(val)
				wrote = !prev.pristine || !r.surface.Session.IsPristine(step.Target)
				valueChanged = !sameComparableProblemValue(prev.value, cur)
			}
			if r.invalidations != nil && wrote {
				delete(r.invalidations, step.Target)
			}
			if wrote && valueChanged {
				r.clearTargetProblems(step.Target)
			}
		case "reset":
			for _, target := range step.Targets {
				if r.invalidations != nil {
					delete(r.invalidations, target)
				}
				r.clearTargetProblems(target)
				r.bumpTargetReset(target)
			}
		}
	}
}
