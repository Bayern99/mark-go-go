package nativegenui

import (
	"cmp"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	controlHeight    = 40
	controlRadius    = 10
	dateLayout       = "2006-01-02"
	sliderThumbInset = 8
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

type press struct {
	label, form, formScope string
	action                 any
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
	return ok && len(spec.Keys) > 0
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
	val, isDate, ok := fieldValidationValue(e, b)
	if !ok {
		return "", false
	}
	if isDate {
		return validateDateField(val, p.text("min"), p.text("max"), p.value("rules")), true
	}
	return openuilang.ValidateField(val, p.value("rules")), true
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
	if !ok || b.form == "" || len(spec.Keys) == 0 {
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

func (b bound) left(rules, value any) {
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

func (r *Reading) selectable(text ui.Element, pressable int) ui.Element {
	if pressable > 0 {
		return text
	}
	return text.Selectable()
}

func (r *Reading) press(label, form, formScope string, action any) bool {
	r.presses = append(r.presses, press{label, form, formScope, action})
	if r.OnAction != nil {
		r.OnAction()
	}
	return r.settle()
}

func (r *Reading) pressTrigger(label string, at place, action any) {
	if at.popoverToggle == nil {
		r.press(label, at.form, at.formScope, action)
		return
	}
	if action == nil {
		at.popoverToggle()
		return
	}
	if r.press(label, at.form, at.formScope, action) {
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

func (r *Reading) collectFormFields(targetForm, targetScope string) (out []checkedField, matched bool, complete bool) {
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
			fields, matched, _ = r.collectFormFields("", scope)
		} else {
			fields, matched, _ = r.collectFormFields(scope, "")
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

func (r *Reading) valid(form, scope string) bool {
	fields, matched, complete := r.collectFormFields(form, scope)
	if !matched {
		return false
	}
	problemScope := scope
	if problemScope == "" {
		problemScope = form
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
			if press.form == "" {
				ran = false
				continue
			}
			if !r.valid(press.form, press.formScope) {
				r.changed = true
				ran = false
				continue
			}
		} else if press.form != "" && sends(press.action) && !r.valid(press.form, press.formScope) {
			r.changed = true
			ran = false
			continue
		}
		if !hasPlan {
			ran = false
			continue
		}
		before := r.captureSetTargets(plan)
		for _, event := range r.surface.Session.Trigger(press.label, press.form, plan) {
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

func (r *Reading) clearActionInvalidations(plan *openuilang.ActionPlan) {
	r.clearActionInvalidationsFrom(plan, nil)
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

func words(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func amount(value any) float64 {
	switch v := value.(type) {
	case float64:
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v
		}
	case string:
		if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
			return n
		}
	}
	return 0
}

type choice struct {
	value              any
	label, description string
}

func choices(value any) []choice {
	var out []choice
	for _, item := range flatten(value, nil) {
		switch v := item.(type) {
		case *openuilang.Object:
			if v == nil {
				continue
			}
			text := v.Values["label"]
			if text == nil {
				text = v.Values["value"]
			}
			if text == nil {
				continue
			}
			one := choice{value: v.Values["value"], label: words(text), description: words(v.Values["description"])}
			if v.Values["value"] == nil {
				one.value = one.label
			}
			out = append(out, one)
		case string, float64, bool:
			out = append(out, choice{value: v, label: words(v)})
		}
	}
	return out
}

func chosenOptionValue(options []choice, text string) any {
	for _, option := range options {
		if words(option.value) == text {
			return option.value
		}
	}
	return text
}

func (r *Reading) invalidationText(field bound) string {
	if r.invalidations == nil {
		return ""
	}
	if field.binding != nil {
		return r.invalidations[field.binding.Target]
	}
	return r.invalidations["field:"+field.form+"\x00"+field.name]
}

func (r *Reading) resetNotice(field bound) {
	noticeRev := r.noticeRevision()
	ui.Show(func() bool {
		_ = noticeRev.Get()
		return r.invalidationText(field) != ""
	}, func() {
		ui.Text(func() string {
			_ = noticeRev.Get()
			return r.invalidationText(field)
		}).Key("reset").Style(s.FontSize(r.fonts.Label), s.TextColor(s.Palette.Warning), s.MinWidth(0)).Role(ui.RoleAlert)
	})
}

func (r *Reading) fieldLabelRow(children func()) {
	ui.Row().Key("label").Style(s.Gap(4), s.MinWidth(0)).AccessHidden(true).Children(children)
}

func (r *Reading) fieldLabelText(el ui.Element) {
	el.Style(s.FontSize(r.fonts.Field), s.FontWeight(500), s.TextColor(s.Palette.Text), s.MinWidth(0))
}

func (r *Reading) fieldRequiredMark() {
	ui.Text("*").Style(s.FontSize(r.fonts.Field), s.TextColor(s.Palette.Danger))
}

func rowFieldLayoutAttr(at place) s.Attr {
	if !at.row {
		return s.Of(s.MinWidth(0), s.AlignSelf(s.Stretch), s.Width(s.Percent(100)))
	}
	if at.tableCell {
		return s.Of(s.Grow(1), s.Basis(rowFieldBasis), s.MinWidth(0), s.MaxWidth(s.Percent(100)))
	}
	return s.Of(s.Grow(1), s.Basis(rowFieldBasis), s.MinWidth(rowFieldMinWidth), s.MaxWidth(s.Percent(100)))
}

func (r *Reading) fieldFrame(field bound, at place, labelHeader func(), problemFn func() string, control func()) {
	ui.Column().Style(rowFieldLayoutAttr(at), s.Gap(6), s.Align(s.Stretch)).Children(func() {
		if labelHeader != nil {
			labelHeader()
		}
		control()
		ui.Show(func() bool { return problemFn() != "" }, func() {
			ui.Text(problemFn).Key("problem").Style(s.FontSize(r.fonts.Label), s.TextColor(s.Palette.Danger), s.MinWidth(0)).Role(ui.RoleAlert)
		})
		r.resetNotice(field)
	})
}

func (r *Reading) labelled(field bound, at place, label string, required bool, problemFn func() string, control func()) {
	var header func()
	if label != "" {
		header = func() {
			r.fieldLabelRow(func() {
				r.fieldLabelText(ui.Text(label))
				if required {
					r.fieldRequiredMark()
				}
			})
		}
	}
	r.fieldFrame(field, at, header, problemFn, control)
}

func (r *Reading) labelledReactive(field bound, at place, labelFn func() string, requiredFn func() bool, problemFn func() string, control func()) {
	hasLabel := ui.NewMemo(func() bool { return labelFn() != "" })
	r.fieldFrame(field, at, func() {
		ui.Show(hasLabel.Get, func() {
			r.fieldLabelRow(func() {
				r.fieldLabelText(ui.Text(labelFn))
				ui.Show(requiredFn, r.fieldRequiredMark)
			})
		})
	}, problemFn, control)
}

func named(el ui.Element, label, fallback string, required bool) ui.Element {
	if name := fieldAccessName(label, fallback, required); name != "" {
		el.Label(name)
	}
	return el
}

func (r *Reading) button(p props, at place) {
	c := ui.Current()
	tok := portrait.TokensOf(c)
	size := portrait.Sizes.Regular
	switch p.text("size") {
	case "sm":
		size = portrait.Sizes.Compact
	case "lg":
		size = portrait.Sizes.Large
	}
	label, disabled := p.text("label"), p.on("disabled")
	color := p.text("color")
	spec := portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: size, DangerText: color == "danger"}
	if color == "success" {
		spec.Ink = tok.Tones.Success.Ink
	}
	button := r.fonts.ButtonWith(label, label, spec).Disabled(disabled).Style(s.NoShrink(true))
	if !at.tableCell {
		button.Style(s.MaxWidth(s.Percent(100)))
	}
	if p.on("block") {
		button.Style(s.AlignSelf(s.Stretch))
		if at.row {
			button.Style(s.Grow(1))
		}
	} else if !at.row {
		button.Style(s.AlignSelf(s.Start))
	}
	if name := p.text("icon"); name != "" {
		iconInk := tok.Colors.Ink
		if spec.DangerText {
			iconInk = tok.Tones.Danger.Ink
		} else if color == "success" {
			iconInk = tok.Tones.Success.Ink
		}
		button.Children(func() { r.glyph(name, portrait.IconSizes.M*r.fonts.Scale, iconInk) })
	}
	action := p.value("action")
	button.OnClick(func() {
		if disabled {
			return
		}
		r.pressTrigger(label, at, action)
	})
}

func (r *Reading) controlSlot(k slotKey, slot *slotState, depth int, at place) {
	c := ui.Current()
	path := k.path
	initEl, initP := elemProps(slot.val.Peek())
	if initEl == nil {
		return
	}
	state := r.state(path)
	switch initEl.Type {
	case "Button":
		ui.Dynamic(func() {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return
			}
			r.button(p, at)
		})
	case "IconButton":
		ui.Dynamic(func() {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return
			}
			tok := portrait.TokensOf(c)
			label, disabled := p.text("label"), p.on("disabled")
			if label == "" {
				label = p.text("icon")
			}
			look := portrait.ActionSecondary
			if p.text("variant") == "ghost" {
				look = portrait.Quiet
			}
			button := r.fonts.ButtonWith("", label, portrait.ButtonSpec{
				Look:     look,
				Size:     portrait.Sizes.Regular,
				Hint:     p.text("label"),
				Disabled: disabled,
			}).Disabled(disabled).Style(s.Radius(portrait.Radii.Pill), s.NoShrink(true), s.AlignSelf(s.Start))
			iconInk := tok.Colors.Ink
			if look == portrait.Quiet {
				iconInk = tok.Colors.Ink2
			}
			if disabled {
				iconInk = tok.Colors.Ink3
			}
			button.Children(func() { r.glyph(p.text("icon"), portrait.IconSizes.L*r.fonts.Scale, iconInk) })
			action := p.value("action")
			button.OnClick(func() {
				if disabled {
					return
				}
				r.pressTrigger(label, at, action)
			})
		})
	case "Pressable":
		_, acts := initP.value("action").(*openuilang.ActionPlan)
		tile := ui.Column().Key(path).Style(s.Dynamic(func() s.Attr {
			tok := portrait.TokensOf(c)
			_, p := elemProps(slot.val.Get())
			attrs := []s.Attr{s.MinWidth(0), s.Padding(p.space("padding", 0)), s.Align(s.Stretch)}
			if !at.tableCell {
				attrs = append(attrs, s.MaxWidth(s.Percent(100)))
			}
			if color, ok := fillIn(tok, p.text("background")); ok {
				attrs = append(attrs, s.Background(color))
			}
			if name, ok := p.value("radius").(string); ok {
				attrs = append(attrs, s.Radius(radii[name]), s.Overflow(s.Clip))
			} else if radius, ok := p.number("radius"); ok {
				attrs = append(attrs, s.Radius(radius), s.Overflow(s.Clip))
			}
			if at.row && wide(p.value("children")) {
				attrs = append(attrs, s.Grow(1), s.Basis(rowShare))
			}
			if p.on("selected") {
				attrs = append(attrs, s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
			}
			if _, hasAct := p.value("action").(*openuilang.ActionPlan); hasAct {
				attrs = append(attrs, s.Cursor(s.CursorPointer))
			}
			return s.Of(attrs...)
		}))
		if acts {
			tile.Focusable().Role(ui.RoleButton).Selected(func() bool {
				_, p := elemProps(slot.val.Get())
				return p.on("selected")
			})
			tile.OnClick(func() {
				_, p := elemProps(slot.val.Peek())
				if act, ok := p.value("action").(*openuilang.ActionPlan); ok {
					r.pressTrigger("", at, act)
				}
			})
		}
		inner := at
		inner.row = false
		if acts {
			inner.pressable++
		}
		tile.Children(func() {
			if slot.static {
				r.stack(initP.value("children"), path, depth, inner, groupGap, true)
				return
			}
			r.spanSlots(slot, depth, inner, func() float32 { return groupGap }, func() bool { return true }, treatment{})
		})
	case "Form":
		formID := formIdentity(initEl, path)
		inner := at
		inner.row, inner.nested, inner.form, inner.formScope = false, true, formID, formScopeID(initEl, path)
		form := ui.Column().Key(path).Ref(&state.frame).Style(s.Dynamic(func() s.Attr {
			_, p := elemProps(slot.val.Get())
			return formStyleAttr(portrait.TokensOf(c), p, at)
		})).Role(ui.RoleGroup)
		form.Children(func() {
			if slot.static {
				r.stack(initP.value("children"), path, depth, inner, initP.space("gap", 16), false)
				return
			}
			r.spanSlots(slot, depth, inner, func() float32 {
				_, p := elemProps(slot.val.Get())
				return p.space("gap", 16)
			}, func() bool { return false }, treatment{})
		})
	case "Input":
		field := r.bindScoped(initEl, initP, "value", path, at.form, at.formScope)
		numeric := initP.text("type") == "number"
		required := field.required(initP.value("rules"))
		problemFn := r.slotProblemFn(slot, "value", path, at.form, at.formScope)
		initialText := words(field.get())
		mountKey := k.kind + "\x00" + at.formScope
		mount, textSig := claimTextFieldMount(state, mountKey, initialText)
		ui.OnCleanup(func() { releaseTextFieldMount(state, mount) })
		meta := r.newTextFieldMeta(slot, k.kind, path, at.form, at.formScope, initP, required)
		r.labelledReactive(field, at, meta.label.Get, meta.required.Get, problemFn, func() {
			portraitField := r.fonts.TextField(textSig, portrait.FieldSpec{
				InvalidFunc: func() bool { return problemFn() != "" },
			})
			portraitField.Input().Placeholder(meta.placeholder.Get)
			input := portraitField.Input().Element.Label(meta.accessName.Get).Style(s.MinWidth(0))
			portraitField.Frame().Style(s.MinWidth(0))
			input.OnFocus(func(focused bool) {
				if !isCurrentTextFieldMount(state, mount) {
					return
				}
				state.editing = focused
			})
			input.OnChange(func() {
				if !isCurrentTextFieldMount(state, mount) {
					return
				}
				cur := textSig.Peek()
				state.text, state.shown = cur, cur
				e, p, ok := r.peekMatchingElement(slot, k.kind)
				if !ok {
					return
				}
				f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
				switch parsed, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(cur), ",", ""), 64); {
				case !numeric:
					f.set(cur)
					r.settle()
				case strings.TrimSpace(cur) == "":
					f.set(nil)
					r.settle()
				case err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0):
					f.set(parsed)
					r.settle()
				}
			})
			input.OnFocusLeave(func() {
				if !isCurrentTextFieldMount(state, mount) {
					return
				}
				state.editing = false
				e, p, ok := r.peekMatchingElement(slot, k.kind)
				if !ok {
					return
				}
				f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
				shown := words(f.get())
				state.text, state.shown = shown, shown
				if textSig.Peek() != shown {
					textSig.Set(shown)
				}
				f.left(p.value("rules"), f.get())
				r.bumpProblems()
			})
		})
		ui.Watch(func() slotTextValue {
			e, p, ok := r.slotMatchingElement(slot, k.kind)
			if !ok {
				return slotTextValue{}
			}
			return slotTextValue{valid: true, text: words(r.bindScoped(e, p, "value", path, at.form, at.formScope).get())}
		}, func(next, _ slotTextValue) {
			if !next.valid || !isCurrentTextFieldMount(state, mount) {
				return
			}
			if numeric && state.editing {
				return
			}
			if next.text != state.shown {
				state.text, state.shown = next.text, next.text
				if textSig.Peek() != next.text {
					textSig.Set(next.text)
				}
			}
		})
	case "TextArea":
		field := r.bindScoped(initEl, initP, "value", path, at.form, at.formScope)
		required := field.required(initP.value("rules"))
		problemFn := r.slotProblemFn(slot, "value", path, at.form, at.formScope)
		initialText := words(field.get())
		mountKey := k.kind + "\x00" + at.formScope
		mount, textSig := claimTextFieldMount(state, mountKey, initialText)
		ui.OnCleanup(func() { releaseTextFieldMount(state, mount) })
		meta := r.newTextFieldMeta(slot, k.kind, path, at.form, at.formScope, initP, required)
		lastRows := textAreaRows(initP)
		rowsMemo := ui.NewMemo(func() int {
			if _, p, ok := r.slotMatchingElement(slot, k.kind); ok {
				lastRows = textAreaRows(p)
			}
			return lastRows
		})
		r.labelledReactive(field, at, meta.label.Get, meta.required.Get, problemFn, func() {
			area := r.fonts.TextArea(textSig, portrait.AreaSpec{
				RowsFunc:    rowsMemo.Get,
				InvalidFunc: func() bool { return problemFn() != "" },
			})
			area.Placeholder(meta.placeholder.Get)
			area.Element.Label(meta.accessName.Get).Style(s.MinWidth(0))
			area.OnFocus(func(focused bool) {
				if !isCurrentTextFieldMount(state, mount) {
					return
				}
				state.editing = focused
			})
			area.OnChange(func() {
				if !isCurrentTextFieldMount(state, mount) {
					return
				}
				cur := textSig.Peek()
				state.text, state.shown = cur, cur
				e, p, ok := r.peekMatchingElement(slot, k.kind)
				if !ok {
					return
				}
				r.bindScoped(e, p, "value", path, at.form, at.formScope).set(cur)
				r.settle()
			})
			area.OnFocusLeave(func() {
				if !isCurrentTextFieldMount(state, mount) {
					return
				}
				state.editing = false
				e, p, ok := r.peekMatchingElement(slot, k.kind)
				if !ok {
					return
				}
				f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
				f.left(p.value("rules"), f.get())
				r.bumpProblems()
			})
		})
		ui.Watch(func() slotTextValue {
			e, p, ok := r.slotMatchingElement(slot, k.kind)
			if !ok {
				return slotTextValue{}
			}
			return slotTextValue{valid: true, text: words(r.bindScoped(e, p, "value", path, at.form, at.formScope).get())}
		}, func(next, _ slotTextValue) {
			if !next.valid || !isCurrentTextFieldMount(state, mount) {
				return
			}
			if next.text != state.shown {
				state.text, state.shown = next.text, next.text
				if textSig.Peek() != next.text {
					textSig.Set(next.text)
				}
			}
		})
	case "Select":
		field := r.bindScoped(initEl, initP, "value", path, at.form, at.formScope)
		value := words(field.get())
		required := field.required(initP.value("rules"))
		problemFn := r.slotProblemFn(slot, "value", path, at.form, at.formScope)
		options := choices(initP.value("options"))
		if state.textSig == nil {
			state.text = value
			state.textSig = ui.NewSignal(value)
		} else if state.textSig.Peek() != value {
			state.text = value
			state.textSig.Set(value)
		}
		selSig := state.textSig
		r.labelled(field, at, initP.text("label"), required, problemFn, func() {
			placeholder := initP.text("placeholder")
			if placeholder == "" {
				placeholder = "Choose…"
			}
			portraitOptions := make([]portrait.Option, len(options))
			for i, option := range options {
				portraitOptions[i] = portrait.Option{Value: words(option.value), Label: option.label}
			}
			named(r.fonts.Select(selSig, portraitOptions, portrait.SelectSpec{Label: initP.text("label"), Placeholder: placeholder}), initP.text("label"), placeholder, required).Style(s.Grow(1), s.MinWidth(0)).Invalid(func() bool { return problemFn() != "" })
		})
		mounted := false
		ui.Watch(selSig.Get, func(next, prev string) {
			if !mounted {
				mounted = true
				return
			}
			if next == prev {
				return
			}
			e, p := elemProps(slot.val.Peek())
			if e == nil {
				return
			}
			f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
			if words(f.get()) != next {
				state.text = next
				f.set(chosenOptionValue(choices(p.value("options")), next))
				r.settle()
			}
		})
		ui.Watch(func() string {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return ""
			}
			return words(r.bindScoped(e, p, "value", path, at.form, at.formScope).get())
		}, func(v, _ string) {
			if selSig.Peek() != v {
				state.text = v
				selSig.Set(v)
			}
		})
	case "SegmentedControl":
		field := r.bind(initEl, initP, "value", path, at.form)
		value := words(field.get())
		options := choices(initP.value("options"))
		if len(options) == 0 {
			return
		}
		labels := make([]string, len(options))
		current := -1
		for i, option := range options {
			labels[i] = option.label
			if words(option.value) == value && current < 0 {
				current = i
			}
		}
		if state.tabSig == nil {
			state.tab = current
			state.tabSig = ui.NewSignal(current)
		} else if state.tabSig.Peek() != current {
			state.tab = current
			state.tabSig.Set(current)
		}
		tabSig := state.tabSig
		block := initP.on("block")
		segCol := ui.Column().Key(path).Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Gap(6), s.Align(s.Stretch), s.AlignSelf(s.Stretch))
		if at.row && block {
			basis := max(float32(rowFieldBasis), min(float32(len(labels))*56, 320))
			segCol.Style(s.Grow(1), s.Basis(basis))
		} else if at.row {
			_, naturalW := r.measureSegmentLabels(labels)
			segCol.Style(s.Basis(naturalW))
		} else if block {
			segCol.Style(s.AlignSelf(s.Stretch), s.Width(s.Percent(100)))
		}
		room := segCol.Size()
		segCol.Children(func() {
			r.segments(tabSig, labels, block, chosenSegment(path), room)
			r.resetNotice(field)
		})
		mounted := false
		ui.Watch(tabSig.Get, func(next, prev int) {
			if !mounted {
				mounted = true
				return
			}
			if next == prev || next < 0 || next >= len(options) {
				return
			}
			e, p := elemProps(slot.val.Peek())
			if e == nil {
				return
			}
			f := r.bind(e, p, "value", path, at.form)
			if words(f.get()) != words(options[next].value) {
				state.tab = next
				f.set(options[next].value)
				r.settle()
			}
		})
		ui.Watch(func() int {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return -1
			}
			v := words(r.bind(e, p, "value", path, at.form).get())
			for i, option := range options {
				if words(option.value) == v {
					return i
				}
			}
			return -1
		}, func(idx, _ int) {
			if tabSig.Peek() != idx {
				state.tab = idx
				tabSig.Set(idx)
			}
		})
	case "Slider":
		r.sliderSlot(slot, path, at, state)
	case "Checkbox":
		field := r.bindScoped(initEl, initP, "checked", path, at.form, at.formScope)
		checked := field.get() == true
		required := field.required(initP.value("rules"))
		problemFn := r.slotProblemFn(slot, "checked", path, at.form, at.formScope)
		if state.boolSig == nil {
			state.expanded = checked
			state.boolSig = ui.NewSignal(checked)
		} else if state.boolSig.Peek() != checked {
			state.expanded = checked
			state.boolSig.Set(checked)
		}
		boolSig := state.boolSig
		label := initP.text("label")
		lineThrough := initP.on("lineThrough")
		checkCol := ui.Column().Key(path).Style(s.MinWidth(0), s.Gap(4))
		if at.row {
			checkCol.Style(s.MaxWidth(s.Percent(100)))
		}
		checkCol.Children(func() {
			box := named(portrait.Checkbox(boolSig, ""), label, "", required).Style(s.MinWidth(0)).Invalid(func() bool { return problemFn() != "" })
			box.Children(func() {
				ui.Text(label).Style(
					s.FontSize(r.fonts.Body), s.MinWidth(0),
					s.Dynamic(func() s.Attr {
						if boolSig.Get() && lineThrough {
							return s.Of(s.Strikethrough(true), s.TextColor(s.Palette.TextMuted))
						}
						return s.TextColor(s.Palette.Text)
					}),
				).AccessHidden(true)
			})
			box.OnChange(func() {
				next := boolSig.Peek()
				state.expanded = next
				e, p := elemProps(slot.val.Peek())
				if e == nil {
					return
				}
				r.bindScoped(e, p, "checked", path, at.form, at.formScope).set(next)
				r.settle()
			})
			ui.Show(func() bool { return problemFn() != "" }, func() {
				ui.Text(problemFn).Key("problem").Style(s.FontSize(r.fonts.Label), s.TextColor(s.Palette.Danger)).Role(ui.RoleAlert)
			})
			r.resetNotice(field)
		})
		ui.Watch(func() bool {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return false
			}
			return r.bindScoped(e, p, "checked", path, at.form, at.formScope).get() == true
		}, func(v, _ bool) {
			if boolSig.Peek() != v {
				state.expanded = v
				boolSig.Set(v)
			}
		})
	case "RadioGroup":
		r.radiosSlot(slot, path, at, state)
	case "DatePicker":
		r.dateSlot(slot, path, at, state)
	case "Timer":
		r.timerSlot(slot, path, at.form, state)
	case "Flashcard":
		r.flashcardSlot(slot, path, depth, at, state)
	case "Celebration":
		r.celebrationSlot(slot, state)
	}
}

func (r *Reading) controlStatic(e *openuilang.Element, p props, path string, depth int, at place) bool {
	switch e.Type {
	case "Button", "IconButton", "Pressable", "Form", "Input", "TextArea", "Select", "SegmentedControl", "Slider", "Checkbox", "RadioGroup", "DatePicker", "Timer", "Flashcard", "Celebration":
		slot := &slotState{
			static:    true,
			val:       ui.NewSignalFunc[any](e, nil),
			childKeys: ui.NewSignalFunc([]slotKey(nil), slices.Equal),
			leading:   ui.NewSignal(0),
			prevVal:   ui.NewSignalFunc[any](nil, nil),
			firstVal:  ui.NewSignalFunc[any](nil, nil),
		}
		r.controlSlot(r.slotKeyFor(e, path), slot, depth, at)
		return true
	}
	return false
}

func formatUnit(text, unit string) string {
	switch unit {
	case "":
		return text
	case "$", "€", "£", "¥":
		return unit + text
	case "%":
		return text + unit
	}
	return text + " " + unit
}

func measure(value float64, unit string) string {
	return formatUnit(grouped(value), unit)
}

func (r *Reading) sliderSlot(slot *slotState, path string, at place, state *componentState) {
	initEl, initP := elemProps(slot.val.Peek())
	if initEl == nil {
		return
	}
	field := r.bind(initEl, initP, "value", path, at.form)
	lo, hi := amount(initP.value("min")), amount(initP.value("max"))
	if hi <= lo {
		hi = lo + 1
	}
	step := amount(initP.value("step"))
	current := clampSliderValue(amount(field.get()), lo, hi)
	if state.numSig == nil {
		state.number = current
		state.numSig = ui.NewSignal(current)
	} else if state.numSig.Peek() != current {
		state.number = current
		state.numSig.Set(current)
	}
	numSig := state.numSig
	label := initP.text("label")
	unit := initP.text("unit")
	commit := func(next float64) {
		next = normalizeSliderZero(next)
		if next != numSig.Peek() {
			numSig.Set(next)
		}
		state.number = next
		e, p := elemProps(slot.val.Peek())
		if e == nil {
			return
		}
		f := r.bind(e, p, "value", path, at.form)
		if cur, ok := f.get().(float64); !ok || normalizeSliderZero(cur) != next {
			f.set(next)
			r.settle()
		}
	}

	ui.Column().Key(path).Style(rowFieldLayoutAttr(at), s.Gap(8), s.Align(s.Stretch)).Children(func() {
		ui.Row().Style(s.Gap(12), s.MinWidth(0), s.Justify(s.SpaceBetween), s.Align(s.Center)).AccessHidden(true).Children(func() {
			ui.Text(label).Style(s.FontSize(r.fonts.Field), s.FontWeight(500), s.TextColor(s.Palette.Text), s.MinWidth(0))
			ui.Text(func() string { return formatSliderValue(numSig.Get(), step, unit) }).Style(s.FontSize(r.fonts.Field), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.NoShrink(true))
		})
		slider := portrait.Slider(numSig, lo, hi).Style(s.MinWidth(0))
		if label != "" {
			slider.Label(label)
		} else {
			slider.Label("Value")
		}
		if step > 0 {
			slider.Step(step)
			slider.OnKey(func(ev ui.KeyEvent) bool {
				if ev.Mods != 0 {
					return false
				}
				cur := numSig.Peek()
				var next float64
				switch ev.Key {
				case ui.KeyLeft, ui.KeyDown:
					next = stepSliderValue(cur, lo, hi, step, -1)
				case ui.KeyRight, ui.KeyUp:
					next = stepSliderValue(cur, lo, hi, step, 1)
				case ui.KeyPageDown:
					next = stepSliderValue(cur, lo, hi, step, -10)
				case ui.KeyPageUp:
					next = stepSliderValue(cur, lo, hi, step, 10)
				case ui.KeyHome:
					next = normalizeSliderZero(lo)
				case ui.KeyEnd:
					next = normalizeSliderZero(hi)
				default:
					return false
				}
				commit(next)
				return true
			})
		}
		slider.OnChange(func() {
			commit(snapSliderValue(numSig.Peek(), lo, hi, step))
		})
		r.marks(initP.value("marks"), lo, hi, sliderThumbInset)
		r.resetNotice(field)
	})

	ui.Watch(func() float64 {
		e, p := elemProps(slot.val.Get())
		if e == nil {
			return normalizeSliderZero(lo)
		}
		return clampSliderValue(amount(r.bind(e, p, "value", path, at.form).get()), lo, hi)
	}, func(v, _ float64) {
		if numSig.Peek() != v {
			state.number = v
			numSig.Set(v)
		}
	})
}

type chosenSegment string

type segmentGrid struct {
	cols int
	wrap bool
}

func (r *Reading) measureSegmentLabels(labels []string) (maxLabelW, naturalRowW float32) {
	segStyle := textStyle{size: r.fonts.Style(portrait.Type.UI).Size, weight: 500}
	naturalRowW = 4 + float32(max(0, len(labels)-1))*2
	for _, label := range labels {
		w := float32(math.Ceil(float64(r.fitted(label, segStyle).natural)))
		maxLabelW = max(maxLabelW, w)
		naturalRowW += w + 20
	}
	return maxLabelW, naturalRowW
}

func (r *Reading) segments(chosen *ui.Signal[int], labels []string, block bool, group chosenSegment, room ui.Reader[ui.Size]) {
	maxLabelW, naturalRowW := r.measureSegmentLabels(labels)
	n := len(labels)
	grid := ui.NewMemo(func() segmentGrid {
		g := segmentGrid{cols: n}
		if !block {
			g.cols = 0
		}
		if n > 1 && room != nil {
			if availW := room.Get().Width; availW > 0 {
				if !block && availW >= naturalRowW {
					return segmentGrid{cols: 0}
				}
				startRow := 1
				if !block {
					startRow = 2
				}
				g.cols, g.wrap = 1, true
				for rows := startRow; rows <= n; rows++ {
					candidate := (n + rows - 1) / rows
					colW := (availW - 4 - float32(candidate-1)*2) / float32(candidate)
					if colW >= maxLabelW+22 {
						g.cols, g.wrap = candidate, false
						break
					}
				}
			}
		}
		return g
	})
	r.fonts.SegmentedWithSpec(chosen, labels, "Choice", portrait.SegmentedSpec{
		Group: string(group),
		Track: func(tok *portrait.Tokens) portrait.Surface {
			return portrait.Surface{From: s.Palette.Text.Alpha(0.08), To: s.Palette.Text.Alpha(0.08), Shadows: portrait.Shadows{{Inset: true, Y: 1, Blur: 2, Color: tok.Reader.TrackShade}}}
		},
		Capsule: func(tok *portrait.Tokens) portrait.Surface {
			return portrait.Surface{From: s.Palette.Background, To: s.Palette.Background, Shadows: portrait.Shadows{{Y: 1, Blur: 2, Color: tok.Reader.RaisedShade}, {Spread: 0.5, Color: s.Palette.Text.Alpha(0.10)}}}
		},
		Wrap: func() bool { return grid.Get().wrap },
	}).Style(s.MinWidth(0), s.Align(s.Stretch), s.Dynamic(func() s.Attr {
		if cols := grid.Get().cols; cols > 0 {
			return s.Of(s.AlignSelf(s.Stretch), s.Width(s.Percent(100)), s.MaxWidth(s.Percent(100)), s.Columns(s.Repeat(cols, s.Fr(1))))
		}
		return s.Of(s.AlignSelf(s.Start), s.MaxWidth(s.Percent(100)))
	}))
}

const markLabelGap = 4

type sliderMark struct {
	at          float32
	label       string
	left, right float32
	drawn       bool
}

func (r *Reading) marks(listed any, lo, hi float64, thumbInset float32) {
	var rawMarks []sliderMark
	for _, item := range flatten(listed, nil) {
		object, ok := item.(*openuilang.Object)
		if !ok || object == nil {
			continue
		}
		value, ok := object.Values["value"].(float64)
		if label := words(object.Values["label"]); ok && value >= lo && value <= hi && label != "" {
			rawMarks = append(rawMarks, sliderMark{at: float32((value - lo) / (hi - lo)), label: label})
		}
	}
	if len(rawMarks) == 0 {
		return
	}
	slices.SortStableFunc(rawMarks, func(a, b sliderMark) int { return cmp.Compare(a.at, b.at) })
	box := ui.Column().Style(s.MinWidth(0), s.Height(16), s.MinHeight(r.fonts.Regular), s.Margin(0, thumbInset, 0, thumbInset)).AccessHidden(true)
	boxSize := box.Size()
	box.Children(func() {
		ui.Dynamic(func() {
			width := boxSize.Get().Width
			marks := slices.Clone(rawMarks)
			first, last := &marks[0], &marks[len(marks)-1]
			first.drawn, last.drawn = true, true
			if width > 0 {
				for i := range marks {
					mark := &marks[i]
					labelWidth := ui.ShapeText(mark.label, s.FontSize(r.fonts.Tick), 0).Width
					switch mark.at {
					case 0:
						mark.left = -thumbInset
					case 1:
						mark.left = width + thumbInset - labelWidth
					default:
						mark.left = mark.at*width - labelWidth/2
					}
					mark.right = mark.left + labelWidth
				}
				before := first
				for i := 1; i < len(marks)-1; i++ {
					if mark := &marks[i]; mark.left >= before.right+markLabelGap && mark.right+markLabelGap <= last.left {
						mark.drawn, before = true, mark
					}
				}
			}
			for i, mark := range marks {
				if !mark.drawn {
					continue
				}
				label := ui.Text(mark.label).Key("mark"+strconv.Itoa(i)).Style(s.FontSize(r.fonts.Tick), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), s.Position(s.Absolute))
				switch mark.at {
				case 0:
					label.Style(s.Left(-thumbInset))
				case 1:
					label.Style(s.Right(-thumbInset))
				default:
					label.Style(s.Left(s.Percent(mark.at*100)), s.TranslatePercent(-50, 0))
				}
			}
		})
	})
}

func (r *Reading) radiosSlot(slot *slotState, path string, at place, state *componentState) {
	initEl, initP := elemProps(slot.val.Peek())
	if initEl == nil {
		return
	}
	field := r.bindScoped(initEl, initP, "value", path, at.form, at.formScope)
	value := words(field.get())
	required := field.required(initP.value("rules"))
	problemFn := r.slotProblemFn(slot, "value", path, at.form, at.formScope)
	options := choices(initP.value("options"))
	variant := initP.text("variant")
	if state.textSig == nil {
		state.text = value
		state.textSig = ui.NewSignal(value)
	} else if state.textSig.Peek() != value {
		state.text = value
		state.textSig.Set(value)
	}
	selSig := state.textSig
	r.labelled(field, at, initP.text("label"), required, problemFn, func() {
		group := named(ui.RadioGroup(func() {
			for i, option := range options {
				opt := option
				key := "option" + strconv.Itoa(i)
				optText := words(opt.value)
				if variant != "pills" && variant != "cards" {
					r.fonts.Radio(selSig, optText, opt.label).Key(key)
					continue
				}
				name := opt.label
				if opt.description != "" {
					name += ", " + opt.description
				}
				item := ui.RadioBase(selSig, optText).Key(key).Label(name).
					Style(
						s.Direction(s.Vertical), s.Cursor(s.CursorPointer), s.BorderWidth(1), s.MinWidth(0), s.MaxWidth(s.Percent(100)),
						s.Dynamic(func() s.Attr {
							if selSig.Get() == optText {
								return s.Of(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.10)))
							}
							return s.Of(s.BorderColor(s.Palette.Text.Alpha(0.14)), s.Background(s.Transparent))
						}),
					)
				if variant == "pills" {
					item.Style(s.Radius(999), s.Padding(6, 14))
				} else {
					item.Style(s.Radius(12), s.Padding(12, 14), s.Gap(2), s.AlignSelf(s.Stretch))
				}
				item.Children(func() {
					ui.Text(opt.label).Style(s.FontSize(r.fonts.Field), s.FontWeight(500), s.TextColor(s.Palette.Text), s.MinWidth(0), s.Wrap(true)).AccessHidden(true)
					if opt.description != "" && variant == "cards" {
						ui.Text(opt.description).Style(s.FontSize(r.fonts.Label), s.TextColor(s.Palette.TextMuted), s.MinWidth(0), s.Wrap(true)).AccessHidden(true)
					}
				})
			}
		}), initP.text("label"), "Choice", required).Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)))
		if variant == "pills" {
			group.Style(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))
		} else {
			group.Style(s.Gap(8))
		}
	})
	mounted := false
	ui.Watch(selSig.Get, func(next, prev string) {
		if !mounted {
			mounted = true
			return
		}
		if next == prev {
			return
		}
		e, p := elemProps(slot.val.Peek())
		if e == nil {
			return
		}
		f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
		if words(f.get()) != next {
			state.text = next
			f.set(chosenOptionValue(choices(p.value("options")), next))
			r.settle()
		}
	})
	ui.Watch(func() string {
		e, p := elemProps(slot.val.Get())
		if e == nil {
			return ""
		}
		return words(r.bindScoped(e, p, "value", path, at.form, at.formScope).get())
	}, func(v, _ string) {
		if selSig.Peek() != v {
			state.text = v
			selSig.Set(v)
		}
	})
}

func spoken(day string) string {
	if parsed, err := time.Parse(dateLayout, day); err == nil {
		return parsed.Format("Jan 2, 2006")
	}
	return day
}

func (r *Reading) dateSlot(slot *slotState, path string, at place, state *componentState) {
	c := ui.Current()
	initEl, initP := elemProps(slot.val.Peek())
	if initEl == nil {
		return
	}
	field := r.bindScoped(initEl, initP, "value", path, at.form, at.formScope)
	iso, parsed, _ := canonicalISODate(words(field.get()))
	required := field.required(initP.value("rules"))
	baseProblem := r.slotProblemFn(slot, "value", path, at.form, at.formScope)
	curReset := r.targetResetSeq(field)
	curValidate := r.scopeValidateSeqOf(field.scope)
	if state.note != "" && (state.resetSeq != curReset || state.validateSeq != curValidate) {
		state.note = ""
	}
	state.resetSeq = curReset
	state.validateSeq = curValidate
	if state.textSig == nil || state.textSig.Peek() != iso {
		state.text = iso
		state.date = parsed
		state.textSig = ui.NewSignal(iso)
	}
	if state.noteSig == nil || state.noteSig.Peek() != state.note {
		state.noteSig = ui.NewSignal(state.note)
	}
	daySig := state.textSig
	noteSig := state.noteSig
	problemFn := func() string {
		if note := noteSig.Get(); note != "" {
			return note
		}
		return baseProblem()
	}
	syncSelected := func(raw string) {
		nextISO, nextDate, _ := canonicalISODate(raw)
		state.text = nextISO
		state.date = nextDate
		if daySig.Peek() != nextISO {
			daySig.Set(nextISO)
		}
	}
	open := ui.NewSignal(false)
	label := initP.text("label")
	r.labelled(field, at, label, required, problemFn, func() {
		trigger := r.dateTrigger(c, daySig, open, problemFn)
		named(trigger, label, "Date", required).Invalid(func() bool { return problemFn() != "" })
		portrait.PopoverWithSpec(trigger, open, portrait.PopoverSpec{
			Placement: ui.Placement{
				Side:   ui.SideBottom,
				Align:  s.Start,
				Offset: portrait.Form.PopoverPad,
			},
			OnPanel: func(panel ui.Element) {
				panel.Style(s.MinWidth(0), s.Align(s.Start))
			},
		}, func() {
			e, p := elemProps(slot.val.Peek())
			low, high := "", ""
			if e != nil {
				low, high = p.text("min"), p.text("max")
			}
			selected, hasSelected := parseISODate(daySig.Peek())
			pickerDate := ui.NewSignal(calendarStartDate(selected, hasSelected, low, high, c.Now()))
			calMounted := false
			ui.Watch(daySig.Get, func(nextISO, _ string) {
				if !calMounted {
					calMounted = true
					return
				}
				if d, ok := parseISODate(nextISO); ok && !pickerDate.Peek().Equal(d) {
					pickerDate.Set(d)
				}
			})
			ui.Calendar(pickerDate).Browse().OnChoose(func(picked time.Time) {
				open.Set(false)
				e, p := elemProps(slot.val.Peek())
				if e == nil {
					return
				}
				f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
				day := normalizedCalendarDay(picked)
				if problem := dateRangeProblem(day, p.text("min"), p.text("max")); problem != "" {
					state.note = problem
					state.resetSeq = r.targetResetSeq(f)
					state.validateSeq = r.scopeValidateSeqOf(f.scope)
					noteSig.Set(problem)
					return
				}
				nextISO := day.Format(dateLayout)
				if _, ok := parseISODate(nextISO); !ok {
					state.note = "Choose a valid date"
					state.resetSeq = r.targetResetSeq(f)
					state.validateSeq = r.scopeValidateSeqOf(f.scope)
					noteSig.Set(state.note)
					return
				}
				state.note = ""
				state.resetSeq = r.targetResetSeq(f)
				state.validateSeq = r.scopeValidateSeqOf(f.scope)
				noteSig.Set("")
				f.set(nextISO)
				r.settle()
				if nextEl, nextP := elemProps(slot.val.Peek()); nextEl != nil {
					syncSelected(words(r.bindScoped(nextEl, nextP, "value", path, at.form, at.formScope).get()))
				} else {
					syncSelected(words(f.get()))
				}
			}).Focus()
		})
	})
	problemRev := r.problemRevision()
	slotMounted := false
	ui.Watch(func() dateSlotSnapshot {
		_ = problemRev.Get()
		e, p := elemProps(slot.val.Get())
		if e == nil {
			return dateSlotSnapshot{}
		}
		f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
		return dateSlotSnapshot{
			raw:         words(f.get()),
			low:         p.text("min"),
			high:        p.text("max"),
			resetSeq:    r.targetResetSeq(f),
			validateSeq: r.scopeValidateSeqOf(f.scope),
		}
	}, func(next, prev dateSlotSnapshot) {
		if !slotMounted {
			slotMounted = true
			return
		}
		syncSelected(next.raw)
		if next != prev {
			state.resetSeq = next.resetSeq
			state.validateSeq = next.validateSeq
			if state.note != "" || noteSig.Peek() != "" {
				state.note = ""
				noteSig.Set("")
			}
		}
	})
}

func (r *Reading) timerSlot(slot *slotState, path, form string, state *componentState) {
	c := ui.Current()
	initEl, initP := elemProps(slot.val.Peek())
	if initEl == nil {
		return
	}
	field := r.bind(initEl, initP, "seconds", path, form)
	left := math.Max(0, math.Round(amount(field.get())))
	state.initTimer(left)
	if left > state.number {
		state.number = left
	}
	if state.timer.sig == nil {
		state.timer.sig = ui.NewSignal(state.timer.running())
	}
	if state.numSig == nil {
		state.numSig = ui.NewSignal(left)
	}
	timerSig := state.timer.sig
	leftSig := state.numSig
	var cancel func()
	stopTimer := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(stopTimer)
	var scheduleTick func()
	scheduleTick = func() {
		stopTimer()
		if !state.timer.running() {
			return
		}
		cur := leftSig.Peek()
		if cur <= 0 {
			state.timer.setPhase(timerPaused)
			return
		}
		delay := max(time.Millisecond, time.Second-c.Now().Sub(state.date))
		cancel = c.After(delay, func() {
			cancel = nil
			if !state.timer.running() {
				return
			}
			now := c.Now()
			passed := math.Floor(now.Sub(state.date).Seconds())
			if passed >= 1 {
				next := math.Max(0, leftSig.Peek()-passed)
				state.date = state.date.Add(time.Duration(passed) * time.Second)
				leftSig.Set(next)
				if next == 0 {
					state.timer.setPhase(timerPaused)
				}
				e, p := elemProps(slot.val.Peek())
				if e != nil {
					r.bind(e, p, "seconds", path, form).set(next)
					r.settle()
				}
			}
			if state.timer.running() && leftSig.Peek() > 0 {
				scheduleTick()
			}
		})
	}

	label := initP.text("label")
	ui.Column().Key(path).Style(s.MinWidth(0), s.Gap(8)).Role(ui.RoleGroup).Label(strings.TrimSpace(label + " timer")).Children(func() {
		if label != "" {
			ui.Text(label).Style(s.FontSize(r.fonts.Field), s.FontWeight(500), s.TextColor(s.Palette.TextMuted), s.MinWidth(0))
		}
		ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true), s.MinWidth(0)).Children(func() {
			ui.Text(func() string {
				sec := int(leftSig.Get())
				return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
			}).Style(s.Font(portrait.FontMono), s.FontSize(r.fonts.Clock), s.FontWeight(600), s.TextColor(s.Palette.Text), s.NoShrink(true))
			ui.Show(timerSig.Get, func() {
				r.fonts.ButtonWith("Pause", "Pause", portrait.ButtonSpec{Look: portrait.ActionSecondary}).Key("toggle").
					Disabled(func() bool { return leftSig.Get() == 0 }).
					OnClick(func() {
						stopTimer()
						state.timer.setPhase(timerPaused)
					})
			}, func() {
				r.fonts.ButtonWith("Start", "Start", portrait.ButtonSpec{Look: portrait.ActionSecondary}).Key("toggle").
					Disabled(func() bool { return leftSig.Get() == 0 }).
					OnClick(func() {
						if leftSig.Peek() <= 0 {
							return
						}
						state.startTimer(c.Now(), c.Now)
						scheduleTick()
					})
			})
			r.fonts.ButtonWith("Reset", "Reset timer", portrait.ButtonSpec{Look: portrait.ActionSecondary}).Key("reset").
				Disabled(func() bool { return leftSig.Get() == state.number && !timerSig.Get() }).
				OnClick(func() {
					stopTimer()
					state.timer.setPhase(timerPaused)
					leftSig.Set(state.number)
					e, p := elemProps(slot.val.Peek())
					if e != nil {
						r.bind(e, p, "seconds", path, form).set(state.number)
						r.settle()
					}
				})
		})
		r.resetNotice(field)
	})

	ui.Watch(func() float64 {
		e, p := elemProps(slot.val.Get())
		if e == nil {
			return 0
		}
		return math.Max(0, math.Round(amount(r.bind(e, p, "seconds", path, form).get())))
	}, func(v, _ float64) {
		if v > state.number {
			state.number = v
		}
		if leftSig.Peek() != v {
			leftSig.Set(v)
		}
		if v == 0 && state.timer.running() {
			stopTimer()
			state.timer.setPhase(timerPaused)
		}
	})
}

func (r *Reading) flashcardSlot(slot *slotState, path string, depth int, at place, state *componentState) {
	if state.flippedSig == nil {
		state.flippedSig = ui.NewSignal(state.flipped)
	}
	flippedSig := state.flippedSig
	card := ui.Column().Key(path).Style(
		s.MinWidth(0), s.MinHeight(160), s.Padding(20), s.Gap(8),
		s.Radius(portrait.Radii.L), s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.08)),
		s.Background(s.Palette.Surface), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
	).Focusable().Role(ui.RoleButton).Label(func() string {
		_, p := elemProps(slot.val.Get())
		side, other := "front", "back"
		if flippedSig.Get() {
			side, other = other, side
		}
		return strings.TrimSpace(p.text(side) + " Flashcard, " + side + " side. Press to show the " + other + ".")
	})
	if at.row {
		card.Style(s.Grow(1), s.Basis(rowShare))
	}
	inner := at.inner()
	inner.compact, inner.nested = true, true
	inner.pressable = at.pressable + 1
	renderSide := func(side string) {
		ui.Dynamic(func() {
			_, p := elemProps(slot.val.Get())
			if text, ok := p.value(side).(string); ok {
				ui.Text(text).Key(side).Style(s.Font(portrait.FontSans), s.FontSize(r.fonts.Flip), s.FontWeight(600), s.TextColor(s.Palette.Text), s.TextAlign(s.Center), s.MinWidth(0))
			} else {
				var sideSlot *slotState
				if !slot.static {
					sideSlot = r.slots[path+"/"+side]
				}
				ui.Column().Key(side).Style(s.MinWidth(0), s.AlignSelf(s.Stretch)).Children(func() {
					if sideSlot != nil {
						r.spanSlots(sideSlot, depth, inner, func() float32 { return groupGap }, func() bool { return true }, treatment{})
					} else {
						r.stack(p.value(side), path+"/"+side, depth, inner, groupGap, true)
					}
				})
			}
			if side == "front" {
				if hint := p.text("hint"); hint != "" {
					ui.Text(hint).Key("hint").Style(s.FontSize(r.fonts.Label), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MinWidth(0))
				}
			}
		})
	}
	card.Children(func() {
		ui.Show(flippedSig.Get, func() {
			renderSide("back")
		}, func() {
			renderSide("front")
		})
	})
	card.OnClick(func() {
		next := !flippedSig.Peek()
		state.flipped = next
		flippedSig.Set(next)
	})
}

func (r *Reading) celebrationSlot(slot *slotState, state *componentState) {
	c := ui.Current()
	if state.runningSig == nil {
		state.runningSig = ui.NewSignal(false)
	}
	runningSig := state.runningSig
	duration := portrait.Motion.Celebration

	ui.Watch(func() bool {
		_, p := elemProps(slot.val.Get())
		return p.on("when")
	}, func(when, _ bool) {
		turned := when && !state.flipped && state.started
		state.flipped, state.started = when, true
		if c.Preferences().ReduceMotion || !when {
			state.running = false
			if runningSig.Peek() {
				runningSig.Set(false)
			}
			return
		}
		if turned {
			state.running, state.date = true, c.Now()
			runningSig.Set(true)
		}
	})

	ui.Show(runningSig.Get, func() {
		ui.Column().Style(s.Height(0), s.AlignSelf(s.Stretch)).AccessHidden(true).Draw(func(painter *ui.Painter, box ui.Rect) {
			if !state.running || painter.ReduceMotion() {
				state.running = false
				return
			}
			passed := painter.Now().Sub(state.date)
			if passed >= duration {
				state.running = false
				return
			}
			painter.RepaintNext()
			progress := float32(passed) / float32(duration)
			colors := portrait.TokensIn(painter).Reader.Charts
			for i := range 48 {
				seed := float64(i)
				spread := float32(math.Sin(seed*12.9898)*0.5 + 0.5)
				speed := float32(math.Sin(seed*78.233)*0.5+0.5)*0.6 + 0.4
				sway := float32(math.Sin(seed+float64(progress)*8)) * 10
				x := box.X + box.W*spread + sway
				y := box.Y + progress*speed*260 - 20
				painter.Fill(ui.Rect{X: x, Y: y, W: 6, H: 10}, colors[i%len(colors)].Alpha(1-progress), 2)
			}
		})
	})
}
