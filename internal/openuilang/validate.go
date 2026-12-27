package openuilang

import (
	"encoding/json"
	"fmt"
	"strings"
)

type Error struct {
	Source      string
	Code        string
	Component   string
	Path        string
	Message     string
	StatementID string
	Severity    string
	Degraded    bool
}

func jsType(value any) string {
	switch value.(type) {
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "boolean"
	case []any:
		return "array"
	case undefinedValue:
		return "undefined"
	}
	return "object"
}

func isCompositeSchema(s *Object) bool {
	for _, key := range []string{"$ref", "anyOf", "oneOf", "allOf"} {
		if _, ok := s.Values[key]; ok {
			return true
		}
	}
	return false
}

func scalarInfo(s *Object) (expected string, enum []any, hasEnum bool) {
	if values, ok := s.Values["enum"].([]any); ok {
		return "", values, true
	}
	if value, ok := s.Values["const"]; ok {
		return "", []any{value}, true
	}
	switch s.Values["type"] {
	case "string":
		return "string", nil, false
	case "number", "integer":
		return "number", nil, false
	case "boolean":
		return "boolean", nil, false
	}
	return "", nil, false
}

func jsonText(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "null"
	}
	return string(data)
}

func unionOptions(s *Object) ([]any, bool, bool) {
	if options, ok := s.Values["anyOf"].([]any); ok {
		return options, false, true
	}
	if options, ok := s.Values["oneOf"].([]any); ok {
		return options, true, true
	}
	return nil, false, false
}

func typeListSchema(s *Object) ([]any, bool) {
	types, ok := s.Values["type"].([]any)
	return types, ok && len(types) > 0
}

func typeFromSchema(property any) string {
	s, ok := property.(*Object)
	if !ok {
		return ""
	}
	if name, ok := refName(s); ok {
		return name
	}
	if options, _, ok := unionOptions(s); ok {
		parts := make([]string, 0, len(options))
		for _, option := range options {
			if part := typeFromSchema(option); part != "" {
				parts = append(parts, part)
			}
		}
		return strings.Join(parts, " | ")
	}
	if types, ok := typeListSchema(s); ok {
		parts := make([]string, 0, len(types))
		for _, item := range types {
			if kind, ok := item.(string); ok && kind != "" {
				if kind == "integer" {
					kind = "number"
				}
				parts = append(parts, kind)
			}
		}
		return strings.Join(parts, " | ")
	}
	expected, enum, hasEnum := scalarInfo(s)
	if hasEnum {
		parts := make([]string, len(enum))
		for i, value := range enum {
			parts[i] = jsonText(value)
		}
		return strings.Join(parts, "|")
	}
	if expected != "" {
		return expected
	}
	name, _ := s.Values["type"].(string)
	return name
}

func paramsSignature(component string, params []paramDef) string {
	parts := make([]string, len(params))
	for i, p := range params {
		parts[i] = p.name
		if p.required {
			parts[i] += "*"
		}
		if kind := typeFromSchema(p.schema); kind != "" {
			parts[i] += ": " + kind
		}
	}
	return component + "(" + strings.Join(parts, ", ") + ")"
}

type issueSink struct {
	lib                   *Library
	errors                []Error
	partial               bool
	statement             string
	strict                bool
	allowNullableRequired bool
}

func (s *issueSink) actualKind(value any) string {
	if s.strict {
		if n, ok := value.(float64); ok && !isFiniteNumber(n) {
			return "non-finite number"
		}
		return valueKind(value)
	}
	return jsType(value)
}

func (s *issueSink) issue(code, component, path, message string) {
	s.errors = append(s.errors, Error{Source: "parser", Code: code, Component: component, Path: path, Message: message, StatementID: s.statement})
}

func (s *issueSink) mismatch(component, path, expected, actual string) {
	s.issue("type-mismatch", component, path, fmt.Sprintf("field %q expects %s but got %s", path, expected, actual))
}

func (s *issueSink) required(code, component, path, signature string) {
	message := fmt.Sprintf("missing required field %q", path)
	if code == "null-required" {
		message = fmt.Sprintf("required field %q cannot be null", path)
	}
	if signature != "" {
		message += " — signature: " + signature
	}
	s.issue(code, component, path, message)
}

func (s *issueSink) excess(component string, declared, got int) {
	s.issue("excess-args", component, "", fmt.Sprintf("%s takes %d arg(s), got %d (%d excess dropped)", component, declared, got, got-declared))
}

func (s *issueSink) unknownComponent(component string) {
	message := fmt.Sprintf("Unknown component %q — not found in catalog or builtins", component)
	if s.lib != nil && len(s.lib.componentNames) > 0 {
		message += ". Available components: " + strings.Join(s.lib.componentNames, ", ")
	}
	s.issue("unknown-component", component, "", message)
}

func (s *issueSink) unknownFunction(component string) {
	s.issue("unknown-function", component, "", fmt.Sprintf("Unknown function \"@%s\": not a built-in or action step. The call evaluates to null", component))
}

func slotRefNames(s *Object) ([]string, bool) {
	options, ok := s.Values["anyOf"].([]any)
	if !ok {
		options, ok = s.Values["oneOf"].([]any)
	}
	if !ok {
		options = []any{s}
	}
	names := make([]string, 0, len(options))
	all := len(options) > 0
	for _, option := range options {
		object, _ := option.(*Object)
		name, ok := "", false
		if object != nil {
			name, ok = refName(object)
		}
		if !ok {
			all = false
			name = "undefined"
		}
		names = append(names, name)
	}
	return names, all
}

func (s *issueSink) onlyComponentSlot(schema *Object) bool {
	names, all := slotRefNames(schema)
	if !all || s.lib == nil {
		return false
	}
	for _, name := range names {
		if _, ok := s.lib.components[name]; !ok {
			return false
		}
	}
	return true
}

func resolveInvalid(required, hasDefault bool, defaultValue any) (any, bool) {
	if hasDefault {
		return defaultValue, false
	}
	if required {
		return nil, true
	}
	return undefined, false
}

func schemaAllowsElement(schema any) bool {
	spec, ok := schema.(*Object)
	if !ok || spec == nil {
		return true
	}
	if _, hasRef := spec.Values["$ref"].(string); hasRef {
		return true
	}
	if _, hasAll := spec.Values["allOf"]; hasAll {
		return true
	}
	if options, _, ok := unionOptions(spec); ok {
		for _, option := range options {
			if schemaAllowsElement(option) {
				return true
			}
		}
		return false
	}
	if _, ok := typeListSchema(spec); ok {
		return false
	}
	_, typed := spec.Values["type"].(string)
	_, isEnum := spec.Values["enum"].([]any)
	_, isConst := spec.Values["const"]
	return !typed && !isEnum && !isConst
}

func nestedOnlyErrors(errors []Error, basePath string) bool {
	if len(errors) == 0 {
		return false
	}
	prefix := basePath + "/"
	for _, err := range errors {
		if !strings.HasPrefix(err.Path, prefix) {
			return false
		}
	}
	return true
}

func (s *issueSink) validateElement(v *Element, spec *Object, component, path string) (any, bool) {
	if schemaAllowsElement(spec) {
		return v, false
	}
	expected := typeFromSchema(spec)
	if expected == "" {
		expected = "a literal value"
	} else if _, typed := spec.Values["type"].(string); !typed {
		if _, isList := typeListSchema(spec); !isList {
			if _, _, isUnion := unionOptions(spec); !isUnion {
				expected = "a literal value"
			}
		}
	}
	s.mismatch(component, path, expected, fmt.Sprintf("component %q", v.Type))
	return nil, true
}

func (s *issueSink) validateUnion(value any, spec *Object, options []any, exclusive bool, component, path string) (any, bool) {
	if len(options) == 0 {
		return value, false
	}
	var matched any
	var nestedBranchErrors []Error
	matches := 0
	nestedBranches := 0
	for _, option := range options {
		probe := issueSink{
			lib:                   s.lib,
			partial:               s.partial,
			statement:             s.statement,
			strict:                s.strict,
			allowNullableRequired: s.allowNullableRequired,
		}
		next, bad := probe.validate(value, option, component, path)
		if !bad {
			if matches == 0 {
				matched = next
			}
			matches++
			continue
		}
		if nestedOnlyErrors(probe.errors, path) {
			nestedBranches++
			nestedBranchErrors = probe.errors
		}
	}
	if matches == 1 || (!exclusive && matches > 0) || (s.partial && matches > 0) {
		return matched, false
	}
	if matches == 0 && nestedBranches == 1 {
		s.errors = append(s.errors, nestedBranchErrors...)
		return nil, true
	}
	expected := typeFromSchema(spec)
	if expected == "" {
		expected = "a valid value"
	}
	s.mismatch(component, path, expected, s.actualKind(value))
	return nil, true
}

func (s *issueSink) validateTypeList(value any, spec *Object, types []any, component, path string) (any, bool) {
	branches := make([]any, 0, len(types))
	for _, item := range types {
		kind, ok := item.(string)
		if !ok || kind == "" {
			continue
		}
		branch := spec.clone()
		branch.Set("type", kind)
		branches = append(branches, branch)
	}
	return s.validateUnion(value, spec, branches, false, component, path)
}

func (s *issueSink) validate(value, schema any, component, path string) (any, bool) {
	spec, ok := schema.(*Object)
	if !ok || isNullish(value) {
		return value, false
	}
	switch v := value.(type) {
	case *node:
		return value, false
	case *Element:
		return s.validateElement(v, spec, component, path)
	}
	if isCompositeSchema(spec) {
		if s.onlyComponentSlot(spec) {
			names, _ := slotRefNames(spec)
			actual := jsType(value)
			if actual == "object" {
				actual = "plain object"
			}
			s.mismatch(component, path, strings.Join(names, " | "), actual)
			return nil, true
		}
		if options, exclusive, ok := unionOptions(spec); ok {
			return s.validateUnion(value, spec, options, exclusive, component, path)
		}
		return value, false
	}
	if types, ok := typeListSchema(spec); ok {
		return s.validateTypeList(value, spec, types, component, path)
	}
	switch spec.Values["type"] {
	case "object":
		return s.validateObject(value, spec, component, path)
	case "array":
		return s.validateArray(value, spec, component, path)
	case "null":
		s.mismatch(component, path, "null", s.actualKind(value))
		return nil, true
	}
	expected, enum, hasEnum := scalarInfo(spec)
	if hasEnum {
		if s.partial {
			return value, false
		}
		for _, allowed := range enum {
			if strictEqual(allowed, value) {
				return value, false
			}
		}
		parts := make([]string, len(enum))
		for i, allowed := range enum {
			parts[i] = jsonText(allowed)
		}
		actual := jsonText(value)
		if s.strict {
			actual = valueKind(value)
		}
		s.mismatch(component, path, "one of ["+strings.Join(parts, ", ")+"]", actual)
		return nil, true
	}
	if expected != "" && (!isPrimitive(value) || expected != jsType(value)) {
		s.mismatch(component, path, expected, s.actualKind(value))
		return nil, true
	}
	if s.strict && expected == "number" {
		if n, ok := value.(float64); ok && !isFiniteNumber(n) {
			s.mismatch(component, path, expected, "non-finite number")
			return nil, true
		}
	}
	return value, false
}

func (s *issueSink) validateObject(value any, spec *Object, component, path string) (any, bool) {
	object, ok := value.(*Object)
	if !ok {
		if _, plan := value.(*ActionPlan); plan {
			return value, false
		}
		if _, binding := value.(*Binding); binding {
			return value, false
		}
		s.mismatch(component, path, "object", jsType(value))
		return nil, true
	}
	out := object.clone()
	props, _ := spec.Values["properties"].(*Object)
	required := map[string]bool{}
	requiredList, _ := spec.Values["required"].([]any)
	invalid := false
	for _, item := range requiredList {
		key, _ := item.(string)
		required[key] = true
		if s.partial {
			continue
		}
		current, present := object.Get(key)
		if present && !isNullish(current) {
			continue
		}
		var sub any
		if props != nil {
			sub = props.Values[key]
		}
		if fallback, ok := schemaDefault(sub); ok {
			out.Set(key, fallback)
			continue
		}
		if present && current == nil && s.allowNullableRequired && !schemaRejectsNull(sub) {
			continue
		}
		code := "missing-required"
		if present {
			code = "null-required"
		}
		s.required(code, component, path+"/"+key, "")
		invalid = true
	}
	if props != nil {
		for _, key := range props.Keys {
			current, present := object.Get(key)
			if !present || isNullish(current) {
				if s.allowNullableRequired && !required[key] {
					if fallback, ok := schemaDefault(props.Values[key]); ok {
						out.Set(key, fallback)
					}
				}
				continue
			}
			sub := props.Values[key]
			next, bad := s.validate(current, sub, component, path+"/"+key)
			if bad {
				fallback, hasDefault := schemaDefault(sub)
				next, bad = resolveInvalid(required[key], hasDefault, fallback)
				if bad {
					invalid = true
					continue
				}
			}
			if _, drop := next.(undefinedValue); drop {
				out.Delete(key)
			} else {
				out.Set(key, next)
			}
		}
	}
	if invalid {
		return nil, true
	}
	return out, false
}

func allRejectNull(options []any) bool {
	if len(options) == 0 {
		return false
	}
	for _, option := range options {
		if !schemaRejectsNull(option) {
			return false
		}
	}
	return true
}

func schemaRejectsNull(schema any) bool {
	spec, ok := schema.(*Object)
	if !ok || spec == nil {
		return false
	}
	if _, hasRef := spec.Values["$ref"].(string); hasRef {
		return true
	}
	if options, _, ok := unionOptions(spec); ok {
		return allRejectNull(options)
	}
	if options, ok := spec.Values["allOf"].([]any); ok {
		for _, option := range options {
			if schemaRejectsNull(option) {
				return true
			}
		}
		return false
	}
	switch t := spec.Values["type"].(type) {
	case string:
		if t != "" && t != "null" {
			return true
		}
	case []any:
		if len(t) > 0 {
			allowsNull := false
			for _, item := range t {
				if kind, ok := item.(string); ok && kind == "null" {
					allowsNull = true
					break
				}
			}
			if !allowsNull {
				return true
			}
		}
	}
	if values, ok := spec.Values["enum"].([]any); ok {
		for _, allowed := range values {
			if allowed == nil {
				return false
			}
		}
		return true
	}
	if value, ok := spec.Values["const"]; ok {
		return value != nil
	}
	return false
}

func (s *issueSink) validateArray(value any, spec *Object, component, path string) (any, bool) {
	list, ok := value.([]any)
	if !ok {
		s.mismatch(component, path, "array", s.actualKind(value))
		return nil, true
	}
	items, ok := spec.Values["items"].(*Object)
	if !ok {
		return value, false
	}
	strictItems := s.strict && !s.onlyComponentSlot(items)
	rejectNull := strictItems && schemaRejectsNull(items)
	out := make([]any, 0, len(list))
	for i, item := range list {
		itemPath := fmt.Sprintf("%s/%d", path, i)
		if isNullish(item) && rejectNull {
			expected := typeFromSchema(items)
			if expected == "" {
				expected = "non-null value"
			}
			s.mismatch(component, itemPath, expected, "null")
			return nil, true
		}
		next, bad := s.validate(item, items, component, itemPath)
		if bad {
			if strictItems {
				return nil, true
			}
			continue
		}
		out = append(out, next)
	}
	return out, false
}
