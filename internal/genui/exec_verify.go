package genui

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

const (
	maxExecVerifyProbes      = 48
	maxExecSnapshotNodes     = 40_000
	maxExecVerifyDiagnostics = 8
	maxChoiceAltProbes       = 3
)

type ExecVerifyStats struct {
	ProbesRun      int   `json:"probesRun"`
	ElapsedUS      int64 `json:"elapsedUs"`
	BudgetExceeded bool  `json:"budgetExceeded,omitempty"`
}

type execHash128 struct {
	a uint64
	b uint64
}

func newExecHash() execHash128 {
	return execHash128{a: 14695981039346656037, b: 1099511628211 ^ 0x9e3779b97f4a7c15}
}

func (h *execHash128) writeByte(c byte) {
	h.a ^= uint64(c)
	h.a *= 1099511628211
	h.b ^= uint64(c) + 0x517cc1b727220a95
	h.b *= 0x100000001b3
}

func (h *execHash128) writeUint64(v uint64) {
	for i := 0; i < 8; i++ {
		h.writeByte(byte(v >> (i * 8)))
	}
}

func (h *execHash128) writeString(s string) {
	h.writeUint64(uint64(len(s)))
	for i := 0; i < len(s); i++ {
		h.writeByte(s[i])
	}
}

func (h *execHash128) mixHash(other execHash128) {
	h.writeUint64(other.a)
	h.writeUint64(other.b)
}

type execCorruptFinding struct {
	statement string
	kind      string
}

type execSnapshot struct {
	hash       execHash128
	corrupt    []execCorruptFinding
	corruptSet map[execCorruptFinding]bool
	truncated  bool
}

func isASCIIAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func containsStandaloneToken(s, tok string) bool {
	if len(s) < len(tok) {
		return false
	}
	offset := 0
	for {
		idx := strings.Index(s[offset:], tok)
		if idx < 0 {
			return false
		}
		pos := offset + idx
		end := pos + len(tok)
		leftOK := pos == 0 || !isASCIIAlpha(s[pos-1])
		rightOK := end == len(s) || !isASCIIAlpha(s[end])
		if leftOK && rightOK {
			return true
		}
		offset = pos + 1
	}
}

type sourceCorruptLiterals struct {
	nan    []string
	inf    []string
	posInf []string
	negInf []string
}

func programSourceText(program *openuilang.Program) string {
	if program == nil {
		return ""
	}
	v := reflect.ValueOf(program)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return ""
	}
	f := v.Elem().FieldByName("source")
	if f.IsValid() && f.Kind() == reflect.String {
		return f.String()
	}
	return ""
}

func extractSourceCorruptLiterals(program *openuilang.Program) sourceCorruptLiterals {
	var lits sourceCorruptLiterals
	src := programSourceText(program)
	if src == "" {
		return lits
	}
	seenNan := map[string]bool{}
	seenInf := map[string]bool{}
	seenPosInf := map[string]bool{}
	seenNegInf := map[string]bool{}
	for _, tok := range lexCanonical(src) {
		if tok.kind != cTokStr {
			continue
		}
		val := unquoteCanonString(tok.text)
		if val == "" {
			continue
		}
		if containsStandaloneToken(val, "NaN") && !seenNan[val] {
			seenNan[val] = true
			lits.nan = append(lits.nan, val)
		}
		if containsStandaloneToken(val, "Infinity") && !seenInf[val] {
			seenInf[val] = true
			lits.inf = append(lits.inf, val)
		}
		if containsStandaloneToken(val, "+Inf") && !seenPosInf[val] {
			seenPosInf[val] = true
			lits.posInf = append(lits.posInf, val)
		}
		if containsStandaloneToken(val, "-Inf") && !seenNegInf[val] {
			seenNegInf[val] = true
			lits.negInf = append(lits.negInf, val)
		}
	}
	return lits
}

func hasUncoveredStandaloneToken(s, tok string, sourceLits []string) bool {
	if !containsStandaloneToken(s, tok) {
		return false
	}
	if len(sourceLits) == 0 {
		return true
	}
	covered := make([]bool, len(s))
	for _, lit := range sourceLits {
		if lit == "" || len(lit) > len(s) {
			continue
		}
		off := 0
		for {
			idx := strings.Index(s[off:], lit)
			if idx < 0 {
				break
			}
			start := off + idx
			for k := start; k < start+len(lit); k++ {
				covered[k] = true
			}
			off = start + 1
		}
	}
	off := 0
	for {
		idx := strings.Index(s[off:], tok)
		if idx < 0 {
			return false
		}
		pos := off + idx
		end := pos + len(tok)
		leftOK := pos == 0 || !isASCIIAlpha(s[pos-1])
		rightOK := end == len(s) || !isASCIIAlpha(s[end])
		if leftOK && rightOK {
			allCovered := true
			for k := pos; k < end; k++ {
				if !covered[k] {
					allCovered = false
					break
				}
			}
			if !allCovered {
				return true
			}
		}
		off = pos + 1
	}
}

func detectCorruptString(s string, lits sourceCorruptLiterals) string {
	if strings.Contains(s, "&{[") {
		return "Go pointer leak"
	}
	if hasUncoveredStandaloneToken(s, "NaN", lits.nan) {
		return "NaN"
	}
	if hasUncoveredStandaloneToken(s, "Infinity", lits.inf) {
		return "Infinity"
	}
	if hasUncoveredStandaloneToken(s, "+Inf", lits.posInf) {
		return "+Inf"
	}
	if hasUncoveredStandaloneToken(s, "-Inf", lits.negInf) {
		return "-Inf"
	}
	return ""
}

type execMemoEntry struct {
	hash    execHash128
	corrupt []string
}

type execMemoKey struct {
	ptr    any
	inCode bool
}

func snapshotTree(root *openuilang.Element, lits sourceCorruptLiterals) execSnapshot {
	snap := execSnapshot{
		hash:       newExecHash(),
		corruptSet: map[execCorruptFinding]bool{},
	}
	if root == nil {
		return snap
	}
	nodes := 0
	memo := map[execMemoKey]execMemoEntry{}
	active := map[execMemoKey]bool{}

	recordCorrupt := func(owner, kind string) {
		if kind == "" {
			return
		}
		if owner == "" {
			owner = "root"
		}
		f := execCorruptFinding{statement: owner, kind: kind}
		if !snap.corruptSet[f] {
			snap.corruptSet[f] = true
			snap.corrupt = append(snap.corrupt, f)
		}
	}

	var walk func(value any, owner string, inCode bool) (execHash128, []string)
	walk = func(value any, owner string, inCode bool) (execHash128, []string) {
		h := newExecHash()
		if nodes >= maxExecSnapshotNodes {
			snap.truncated = true
			return h, nil
		}
		nodes++

		switch v := value.(type) {
		case nil:
			h.writeByte('0')
			return h, nil
		case bool:
			h.writeByte('B')
			if v {
				h.writeByte(1)
			} else {
				h.writeByte(0)
			}
			return h, nil
		case float64:
			h.writeByte('N')
			switch {
			case math.IsNaN(v):
				h.writeString("NaN")
				if !inCode {
					recordCorrupt(owner, "NaN")
					return h, []string{"NaN"}
				}
			case math.IsInf(v, 1):
				h.writeString("+Inf")
				if !inCode {
					recordCorrupt(owner, "Infinity")
					return h, []string{"Infinity"}
				}
			case math.IsInf(v, -1):
				h.writeString("-Inf")
				if !inCode {
					recordCorrupt(owner, "Infinity")
					return h, []string{"Infinity"}
				}
			default:
				if v == 0 {
					v = 0
				}
				h.writeUint64(math.Float64bits(v))
			}
			return h, nil
		case string:
			h.writeByte('S')
			h.writeString(v)
			if !inCode {
				if kind := detectCorruptString(v, lits); kind != "" {
					recordCorrupt(owner, kind)
					return h, []string{kind}
				}
			}
			return h, nil
		case *openuilang.Binding:
			h.writeByte('V')
			if v != nil {
				h.writeString(v.Target)
			}
			return h, nil
		case *openuilang.ActionPlan:
			h.writeByte('P')
			return h, nil
		case *openuilang.Element:
			if v == nil {
				h.writeByte('0')
				return h, nil
			}
			nextOwner := owner
			if v.StatementID != "" {
				nextOwner = v.StatementID
			}
			mk := execMemoKey{ptr: v, inCode: inCode}
			if cached, ok := memo[mk]; ok {
				for _, k := range cached.corrupt {
					recordCorrupt(nextOwner, k)
				}
				return cached.hash, cached.corrupt
			}
			if active[mk] {
				h.writeByte('C')
				return h, nil
			}
			active[mk] = true
			h.writeByte('E')
			h.writeString(v.Type)
			var foundKinds []string
			seenKind := map[string]bool{}
			addKinds := func(ks []string) {
				for _, k := range ks {
					if !seenKind[k] {
						seenKind[k] = true
						foundKinds = append(foundKinds, k)
					}
				}
			}
			if v.Props != nil {
				isBtn := isActionControlType(v.Type)
				isSelection := v.Type == "Select" || v.Type == "SegmentedControl" || v.Type == "RadioGroup" || v.Type == "Slider"
				isToggle := v.Type == "Checkbox"
				for _, key := range v.Props.Keys {
					if snap.truncated {
						break
					}
					if key == "action" {
						continue
					}
					if isBtn && (key == "variant" || key == "color" || key == "selected") {
						continue
					}
					propVal := v.Props.Values[key]
					if isSelection && key == "value" {
						if _, isBind := propVal.(*openuilang.Binding); isBind {
							continue
						}
					}
					if isToggle && (key == "checked" || key == "value") {
						if _, isBind := propVal.(*openuilang.Binding); isBind {
							continue
						}
					}
					h.writeString(key)
					propCode := inCode || (v.Type == "Code" && key == "code")
					ch, ck := walk(propVal, nextOwner, propCode)
					h.mixHash(ch)
					addKinds(ck)
				}
			}
			delete(active, mk)
			if !snap.truncated {
				memo[mk] = execMemoEntry{hash: h, corrupt: foundKinds}
			}
			return h, foundKinds
		case *openuilang.Object:
			if v == nil {
				h.writeByte('0')
				return h, nil
			}
			mk := execMemoKey{ptr: v, inCode: inCode}
			if cached, ok := memo[mk]; ok {
				for _, k := range cached.corrupt {
					recordCorrupt(owner, k)
				}
				return cached.hash, cached.corrupt
			}
			if active[mk] {
				h.writeByte('C')
				return h, nil
			}
			active[mk] = true
			h.writeByte('O')
			h.writeUint64(uint64(len(v.Keys)))
			var foundKinds []string
			seenKind := map[string]bool{}
			for _, key := range v.Keys {
				if snap.truncated {
					break
				}
				h.writeString(key)
				ch, ck := walk(v.Values[key], owner, inCode)
				h.mixHash(ch)
				for _, k := range ck {
					if !seenKind[k] {
						seenKind[k] = true
						foundKinds = append(foundKinds, k)
					}
				}
			}
			delete(active, mk)
			if !snap.truncated {
				memo[mk] = execMemoEntry{hash: h, corrupt: foundKinds}
			}
			return h, foundKinds
		case []any:
			if len(v) == 0 {
				h.writeByte('A')
				h.writeUint64(0)
				return h, nil
			}
			key, ok := submitContainerKey(v)
			var mk execMemoKey
			if ok {
				mk = execMemoKey{ptr: key, inCode: inCode}
				if cached, exists := memo[mk]; exists {
					for _, k := range cached.corrupt {
						recordCorrupt(owner, k)
					}
					return cached.hash, cached.corrupt
				}
				if active[mk] {
					h.writeByte('C')
					return h, nil
				}
				active[mk] = true
			}
			h.writeByte('A')
			h.writeUint64(uint64(len(v)))
			var foundKinds []string
			seenKind := map[string]bool{}
			for _, item := range v {
				if snap.truncated {
					break
				}
				ch, ck := walk(item, owner, inCode)
				h.mixHash(ch)
				for _, k := range ck {
					if !seenKind[k] {
						seenKind[k] = true
						foundKinds = append(foundKinds, k)
					}
				}
			}
			if ok {
				delete(active, mk)
				if !snap.truncated {
					memo[mk] = execMemoEntry{hash: h, corrupt: foundKinds}
				}
			}
			return h, foundKinds
		default:
			h.writeByte('?')
			return h, nil
		}
	}

	snap.hash, _ = walk(root, normalizeActionStmt(root.StatementID), false)
	return snap
}

type probedControl struct {
	stmt         string
	compType     string
	bindingVar   string
	altValues    []any
	skipNoEffect bool
}

type probedButton struct {
	stmt          string
	compType      string
	label         string
	plan          *openuilang.ActionPlan
	enclosingForm *openuilang.Element
}

type execFormField struct {
	compType   string
	bindingVar string
	literalVal any
	rules      *openuilang.Object
	inputType  string
	options    []any
	minStr     string
	maxStr     string
	minNum     float64
	hasMinNum  bool
	maxNum     float64
	hasMaxNum  bool
}

func isPureExternalActionPlan(plan *openuilang.ActionPlan) bool {
	if plan == nil || len(plan.Steps) == 0 {
		return false
	}
	for _, st := range plan.Steps {
		switch st.Type {
		case "open_url", "continue_conversation", "custom_action", "run":
		default:
			return false
		}
	}
	return true
}

func actionPlanKey(plan *openuilang.ActionPlan) string {
	if plan == nil {
		return "nil"
	}
	var b strings.Builder
	if plan.Submit {
		b.WriteString("S:")
	}
	if plan.Empty() {
		b.WriteString("E:")
	}
	for i, st := range plan.Steps {
		if i > 0 {
			b.WriteByte(';')
		}
		b.WriteString(st.Type)
		if st.Target != "" {
			b.WriteByte(':')
			b.WriteString(st.Target)
		}
		if len(st.Targets) > 0 {
			b.WriteByte(':')
			b.WriteString(strings.Join(st.Targets, ","))
		}
		if st.StatementID != "" {
			b.WriteByte(':')
			b.WriteString(st.StatementID)
		}
	}
	return b.String()
}

func pickChoiceAltValues(el *openuilang.Element, curVal any) []any {
	opts, _ := extractChoiceValues(propValue(el.Props, "options"), maxControlDiagOptions)
	curKey, hasCur := classifyPrimitive(curVal)
	var alts []any
	seen := map[primitiveKey]bool{}
	for _, opt := range opts {
		pk, ok := classifyPrimitive(opt)
		if !ok {
			continue
		}
		if hasCur && samePrimitive(curKey, pk) {
			continue
		}
		if seen[pk] {
			continue
		}
		seen[pk] = true
		alts = append(alts, opt)
	}
	if len(alts) <= maxChoiceAltProbes {
		return alts
	}
	return []any{alts[0], alts[len(alts)/2], alts[len(alts)-1]}
}

func pickSliderAltValues(el *openuilang.Element, curVal any) []any {
	lo, okLo := finiteFloat(propValue(el.Props, "min"))
	hi, okHi := finiteFloat(propValue(el.Props, "max"))
	if !okLo || !okHi || !(hi > lo) {
		return nil
	}
	step, hasStep := finiteFloat(propValue(el.Props, "step"))
	cur, hasCur := finiteFloat(curVal)

	var alts []any
	addAlt := func(v float64) {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return
		}
		if v < lo {
			v = lo
		}
		if v > hi {
			v = hi
		}
		if hasCur && math.Abs(v-cur) <= 1e-12 {
			return
		}
		for _, prev := range alts {
			if pf, ok := prev.(float64); ok && math.Abs(pf-v) <= 1e-12 {
				return
			}
		}
		alts = append(alts, v)
	}

	if hasStep && step > 0 {
		if !hasCur {
			addAlt(lo)
			if lo+step <= hi {
				addAlt(lo + step)
			}
			addAlt(hi)
			return alts
		}
		if cur+step <= hi+SliderStepTolerance(cur+step, lo, hi, step) {
			addAlt(min(cur+step, hi))
		} else if cur-step >= lo-SliderStepTolerance(cur-step, lo, hi, step) {
			addAlt(max(cur-step, lo))
		}
		if math.Abs(hi-cur) >= math.Abs(cur-lo) {
			addAlt(hi)
			addAlt(lo)
		} else {
			addAlt(lo)
			addAlt(hi)
		}
		return alts
	}
	mid := (lo + hi) / 2
	addAlt(mid)
	if !hasCur || math.Abs(hi-cur) >= math.Abs(cur-lo) {
		addAlt(hi)
		addAlt(lo)
	} else {
		addAlt(lo)
		addAlt(hi)
	}
	return alts
}

func discoverProbes(root *openuilang.Element, baseSess *openuilang.Session, wiring openuilang.WiringReport) ([]probedControl, []probedButton) {
	var controls []probedControl
	var buttons []probedButton
	seenCtrlVar := map[string]bool{}
	type btnDedupKey struct {
		stmt    string
		comp    string
		form    *openuilang.Element
		planKey string
	}
	seenBtn := map[btnDedupKey]bool{}

	type visitKey struct {
		el               *openuilang.Element
		enclosingForm    *openuilang.Element
		inPopoverTrigger bool
	}
	seenVisit := map[visitKey]bool{}
	steps := 0

	var walk func(value any, owner string, enclosingForm *openuilang.Element, inPopoverTrigger bool)
	walk = func(value any, owner string, enclosingForm *openuilang.Element, inPopoverTrigger bool) {
		if steps >= maxExecSnapshotNodes {
			return
		}
		steps++
		switch v := value.(type) {
		case []any:
			for _, item := range v {
				if steps >= maxExecSnapshotNodes {
					return
				}
				switch item.(type) {
				case *openuilang.Element, []any:
					walk(item, owner, enclosingForm, inPopoverTrigger)
				}
			}
		case *openuilang.Element:
			if v == nil {
				return
			}
			if v.StatementID != "" {
				owner = v.StatementID
			}
			vk := visitKey{el: v, enclosingForm: enclosingForm, inPopoverTrigger: inPopoverTrigger}
			if seenVisit[vk] {
				return
			}
			seenVisit[vk] = true
			if v.Props == nil {
				return
			}

			switch v.Type {
			case "Chart", "Svg", "G":
				return
			case "Form":
				walk(propValue(v.Props, "children"), owner, v, false)
				return
			case "Popover":
				walk(propValue(v.Props, "trigger"), owner, enclosingForm, true)
				walk(propValue(v.Props, "content"), owner, enclosingForm, false)
				return
			case "Flashcard":
				walk(propValue(v.Props, "front"), owner, enclosingForm, inPopoverTrigger)
				walk(propValue(v.Props, "back"), owner, enclosingForm, inPopoverTrigger)
				return
			case "List":
				walk(propValue(v.Props, "items"), owner, enclosingForm, inPopoverTrigger)
				return
			case "Table":
				walk(propValue(v.Props, "rows"), owner, enclosingForm, inPopoverTrigger)
				return
			case "Select", "SegmentedControl", "RadioGroup":
				if bind, ok := propValue(v.Props, "value").(*openuilang.Binding); ok && bind != nil && bind.Target != "" {
					usage := wiring.StateVars[bind.Target]
					if !(usage.BoundInSubmittedForm && enclosingForm != nil) && !seenCtrlVar[bind.Target] {
						curVal, _ := baseSess.Get(bind.Target)
						if alts := pickChoiceAltValues(v, curVal); len(alts) > 0 {
							seenCtrlVar[bind.Target] = true
							controls = append(controls, probedControl{
								stmt:       normalizeActionStmt(owner),
								compType:   v.Type,
								bindingVar: bind.Target,
								altValues:  alts,
							})
						}
					}
				}
				return
			case "Checkbox":
				rawBind := propValue(v.Props, "checked")
				if bind, ok := rawBind.(*openuilang.Binding); ok && bind != nil && bind.Target != "" {
					usage := wiring.StateVars[bind.Target]
					lt, _ := propValue(v.Props, "lineThrough").(bool)
					if !(usage.BoundInSubmittedForm && enclosingForm != nil) {
						if !seenCtrlVar[bind.Target] {
							curVal, _ := baseSess.Get(bind.Target)
							alt := any(true)
							if b, ok := curVal.(bool); ok {
								alt = !b
							}
							allCB := len(usage.BoundControls) > 0
							for _, site := range usage.BoundControls {
								if site.Component != "Checkbox" {
									allCB = false
									break
								}
							}
							seenCtrlVar[bind.Target] = true
							controls = append(controls, probedControl{
								stmt:         normalizeActionStmt(owner),
								compType:     v.Type,
								bindingVar:   bind.Target,
								altValues:    []any{alt},
								skipNoEffect: lt && allCB,
							})
						} else if !lt {
							for idx := range controls {
								if controls[idx].bindingVar == bind.Target {
									controls[idx].skipNoEffect = false
									break
								}
							}
						}
					}
				}
				return
			case "Slider":
				if bind, ok := propValue(v.Props, "value").(*openuilang.Binding); ok && bind != nil && bind.Target != "" {
					usage := wiring.StateVars[bind.Target]
					if !(usage.BoundInSubmittedForm && enclosingForm != nil) && !seenCtrlVar[bind.Target] {
						curVal, _ := baseSess.Get(bind.Target)
						if alts := pickSliderAltValues(v, curVal); len(alts) > 0 {
							seenCtrlVar[bind.Target] = true
							controls = append(controls, probedControl{
								stmt:       normalizeActionStmt(owner),
								compType:   v.Type,
								bindingVar: bind.Target,
								altValues:  alts,
							})
						}
					}
				}
				return
			case "Button", "IconButton", "Pressable":
				disabled, _ := propValue(v.Props, "disabled").(bool)
				actVal := propValue(v.Props, "action")
				if !disabled && !(inPopoverTrigger && actVal == nil) {
					if plan, ok := actVal.(*openuilang.ActionPlan); ok && plan != nil && !plan.Invalid && !isPureExternalActionPlan(plan) {
						label, _ := propValue(v.Props, "label").(string)
						dk := btnDedupKey{
							stmt:    normalizeActionStmt(owner),
							comp:    v.Type,
							form:    enclosingForm,
							planKey: actionPlanKey(plan),
						}
						if !seenBtn[dk] {
							seenBtn[dk] = true
							buttons = append(buttons, probedButton{
								stmt:          normalizeActionStmt(owner),
								compType:      v.Type,
								label:         label,
								plan:          plan,
								enclosingForm: enclosingForm,
							})
						}
					}
				}
				if v.Type == "Pressable" {
					walk(propValue(v.Props, "children"), owner, enclosingForm, inPopoverTrigger)
				}
				return
			case "Text":
				textVal := propValue(v.Props, "text")
				switch textVal.(type) {
				case *openuilang.Element, []any:
					walk(textVal, owner, enclosingForm, inPopoverTrigger)
				}
				return
			default:
				if children := propValue(v.Props, "children"); children != nil {
					walk(children, owner, enclosingForm, inPopoverTrigger)
				}
			}
		}
	}

	walk(root, normalizeActionStmt(root.StatementID), nil, false)
	return controls, buttons
}

func collectDirectFormFields(formEl *openuilang.Element) []execFormField {
	if formEl == nil || formEl.Props == nil {
		return nil
	}
	var fields []execFormField
	seen := map[*openuilang.Element]bool{}
	steps := 0

	var walk func(value any)
	walk = func(value any) {
		if steps >= maxExecSnapshotNodes {
			return
		}
		steps++
		switch v := value.(type) {
		case []any:
			for _, item := range v {
				if steps >= maxExecSnapshotNodes {
					return
				}
				switch item.(type) {
				case *openuilang.Element, []any:
					walk(item)
				}
			}
		case *openuilang.Element:
			if v == nil || seen[v] {
				return
			}
			seen[v] = true
			if v.Type == "Form" {
				return
			}
			if v.Props == nil {
				return
			}
			switch v.Type {
			case "Input", "TextArea", "Select", "RadioGroup", "DatePicker", "Checkbox", "Slider":
				propName := "value"
				if v.Type == "Checkbox" {
					propName = "checked"
				}
				rawVal := propValue(v.Props, propName)
				f := execFormField{compType: v.Type}
				if bind, ok := rawVal.(*openuilang.Binding); ok && bind != nil {
					f.bindingVar = bind.Target
				} else {
					f.literalVal = rawVal
				}
				if rules, ok := propValue(v.Props, "rules").(*openuilang.Object); ok {
					f.rules = rules
				}
				if t, ok := propValue(v.Props, "type").(string); ok {
					f.inputType = t
				}
				if v.Type == "Select" || v.Type == "RadioGroup" {
					f.options, _ = extractChoiceValues(propValue(v.Props, "options"), maxControlDiagOptions)
				}
				if v.Type == "DatePicker" {
					f.minStr, _ = propValue(v.Props, "min").(string)
					f.maxStr, _ = propValue(v.Props, "max").(string)
				}
				if v.Type == "Slider" {
					f.minNum, f.hasMinNum = finiteFloat(propValue(v.Props, "min"))
					f.maxNum, f.hasMaxNum = finiteFloat(propValue(v.Props, "max"))
				}
				fields = append(fields, f)
				return
			case "Popover":
				walk(propValue(v.Props, "trigger"))
				walk(propValue(v.Props, "content"))
				return
			case "Flashcard":
				walk(propValue(v.Props, "front"))
				walk(propValue(v.Props, "back"))
				return
			case "List":
				walk(propValue(v.Props, "items"))
				return
			case "Table":
				walk(propValue(v.Props, "rows"))
				return
			case "Chart", "Svg", "G":
				return
			default:
				if children := propValue(v.Props, "children"); children != nil {
					walk(children)
				}
			}
		}
	}

	walk(propValue(formEl.Props, "children"))
	return fields
}

func ruleEnabled(rules *openuilang.Object, name string) bool {
	if rules == nil {
		return false
	}
	v, ok := rules.Get(name)
	if !ok || v == nil {
		return false
	}
	if b, isBool := v.(bool); isBool {
		return b
	}
	return true
}

func ruleNumberValue(rules *openuilang.Object, name string) (float64, bool) {
	if rules == nil {
		return 0, false
	}
	v, ok := rules.Get(name)
	if !ok || v == nil {
		return 0, false
	}
	return finiteFloat(v)
}

var isoDatePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func isEmptyRequiredFieldValue(field execFormField, val any) bool {
	if field.compType == "Checkbox" {
		return val != true
	}
	switch v := val.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case *openuilang.Object:
		if v == nil {
			return true
		}
		if inner, ok := v.Get("value"); ok {
			return isEmptyRequiredFieldValue(field, inner)
		}
		return len(v.Keys) == 0
	}
	return false
}

func validateExecFormField(field execFormField, sess *openuilang.Session) string {
	val := field.literalVal
	if field.bindingVar != "" {
		val, _ = sess.Get(field.bindingVar)
	}
	if field.compType == "Checkbox" {
		if val == true {
			val = true
		} else {
			val = ""
		}
	}
	if field.rules != nil {
		if msg := openuilang.ValidateField(val, field.rules); msg != "" {
			return msg
		}
	}
	if field.compType == "DatePicker" {
		s, isStr := val.(string)
		trimmed := strings.TrimSpace(s)
		if trimmed != "" {
			if !isStr || !isoDatePattern.MatchString(trimmed) {
				return "invalid date"
			}
			if isoDatePattern.MatchString(field.minStr) && trimmed < field.minStr {
				return "before min date"
			}
			if isoDatePattern.MatchString(field.maxStr) && trimmed > field.maxStr {
				return "after max date"
			}
		}
	}
	return ""
}

func synthesizeValidFieldValue(field execFormField, curVal any) any {
	switch field.compType {
	case "Checkbox":
		return true
	case "Select", "RadioGroup":
		for _, opt := range field.options {
			if _, ok := classifyPrimitive(opt); ok {
				if field.rules == nil || openuilang.ValidateField(opt, field.rules) == "" {
					return opt
				}
			}
		}
		if len(field.options) > 0 {
			return field.options[0]
		}
		return "option"
	case "DatePicker":
		if isoDatePattern.MatchString(field.minStr) {
			return field.minStr
		}
		if isoDatePattern.MatchString(field.maxStr) {
			return field.maxStr
		}
		return "2026-06-15"
	case "Slider":
		if field.hasMinNum {
			return field.minNum
		}
		return float64(1)
	}
	if ruleEnabled(field.rules, "email") {
		return "user@example.com"
	}
	if ruleEnabled(field.rules, "url") {
		return "https://example.com"
	}
	if ruleEnabled(field.rules, "numeric") || field.inputType == "number" {
		n := float64(1)
		if lo, ok := ruleNumberValue(field.rules, "min"); ok && n < lo {
			n = lo
		}
		if hi, ok := ruleNumberValue(field.rules, "max"); ok && n > hi {
			n = hi
		}
		if _, isNum := curVal.(float64); isNum {
			return n
		}
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	s := "sample"
	if minLen, ok := ruleNumberValue(field.rules, "minLength"); ok && int(math.Ceil(minLen)) > len(s) {
		need := min(int(math.Ceil(minLen)), 256)
		s = strings.Repeat("a", need)
	}
	if maxLen, ok := ruleNumberValue(field.rules, "maxLength"); ok && int(math.Floor(maxLen)) > 0 && int(math.Floor(maxLen)) < len(s) {
		s = s[:int(math.Floor(maxLen))]
	}
	return s
}

func findMatchingFormInRoot(root *openuilang.Element, target *openuilang.Element) *openuilang.Element {
	if root == nil || target == nil {
		return nil
	}
	seen := map[*openuilang.Element]bool{}
	steps := 0
	var found *openuilang.Element
	var walk func(value any)
	walk = func(value any) {
		if found != nil || steps >= maxExecSnapshotNodes {
			return
		}
		steps++
		switch v := value.(type) {
		case []any:
			for _, item := range v {
				if found != nil || steps >= maxExecSnapshotNodes {
					return
				}
				switch item.(type) {
				case *openuilang.Element, []any:
					walk(item)
				}
			}
		case *openuilang.Element:
			if v == nil || seen[v] {
				return
			}
			seen[v] = true
			if v.Type == "Form" && v.FormSite() == target.FormSite() && v.StatementID == target.StatementID {
				found = v
				return
			}
			if v.Props == nil {
				return
			}
			switch v.Type {
			case "Chart", "Svg", "G":
				return
			case "Popover":
				walk(propValue(v.Props, "trigger"))
				walk(propValue(v.Props, "content"))
			case "Flashcard":
				walk(propValue(v.Props, "front"))
				walk(propValue(v.Props, "back"))
			case "List":
				walk(propValue(v.Props, "items"))
			case "Table":
				walk(propValue(v.Props, "rows"))
			default:
				if children := propValue(v.Props, "children"); children != nil {
					walk(children)
				}
			}
		}
	}
	walk(root)
	return found
}

func triggerPlanAndFindFailedSet(sess *openuilang.Session, label, form string, plan *openuilang.ActionPlan) string {
	if plan == nil || sess == nil || plan.Invalid || (plan.Submit && form == "") {
		return ""
	}
	failedTarget := ""
	for _, st := range plan.Steps {
		if st.Type == "run" && st.RefType == "mutation" {
			break
		}
		stepPlan := &openuilang.ActionPlan{Steps: []openuilang.ActionStep{st}}
		if st.Type == "set" && st.Target != "" {
			prevVal, existed := sess.Get(st.Target)
			wasPristine := sess.IsPristine(st.Target)
			sess.ResetTo(st.Target, prevVal)
			sess.Trigger(label, form, stepPlan)
			if sess.IsPristine(st.Target) {
				if failedTarget == "" {
					failedTarget = st.Target
				}
				if !existed {
					sess.DeleteField("", st.Target)
				} else if !wasPristine {
					sess.Set(st.Target, prevVal)
				}
			}
			continue
		}
		sess.Trigger(label, form, stepPlan)
	}
	return failedTarget
}

func VerifyProgramExecution(program *openuilang.Program, lib *openuilang.Library) ([]DegradedProperty, ExecVerifyStats) {
	return VerifyProgramExecutionContext(context.Background(), program, lib)
}

func VerifyProgramExecutionContext(ctx context.Context, program *openuilang.Program, lib *openuilang.Library) (diags []DegradedProperty, stats ExecVerifyStats) {
	start := time.Now()
	defer func() {
		stats.ElapsedUS = time.Since(start).Microseconds()
	}()
	if program == nil {
		return nil, stats
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return nil, stats
	}

	seenDiag := map[DegradedProperty]struct{}{}
	emit := func(d DegradedProperty) {
		if len(diags) >= maxExecVerifyDiagnostics {
			return
		}
		if d.Statement == "" {
			d.Statement = "root"
		}
		if _, dup := seenDiag[d]; dup {
			return
		}
		seenDiag[d] = struct{}{}
		diags = append(diags, d)
	}

	baseSess := openuilang.NewSession()
	baseSess.Load(program)
	initRoot, _, initFailures := baseSess.RenderWithDiagnostics()
	if initRoot == nil || ctx.Err() != nil {
		return nil, stats
	}

	initFailureSet := make(map[openuilang.CallFailure]bool, len(initFailures))
	for _, f := range initFailures {
		initFailureSet[f] = true
	}

	sourceLits := extractSourceCorruptLiterals(program)
	initSnap := snapshotTree(initRoot, sourceLits)
	for _, cf := range initSnap.corrupt {
		emit(DegradedProperty{
			Statement: cf.statement,
			Component: "Runtime",
			Property:  "corrupt_text",
			Message:   fmt.Sprintf("Rendered output in %q contains invalid value (%s); guard division, numeric conversion, and formatting against null or zero inputs.", cf.statement, cf.kind),
		})
	}
	if ctx.Err() != nil {
		return nil, stats
	}

	wiring := program.AnalyzeWiring()
	controls, buttons := discoverProbes(initRoot, baseSess, wiring)

	consumeProbe := func() bool {
		if ctx.Err() != nil {
			return false
		}
		if stats.ProbesRun >= maxExecVerifyProbes {
			stats.BudgetExceeded = true
			return false
		}
		stats.ProbesRun++
		return true
	}

	for _, ctrl := range controls {
		if ctx.Err() != nil {
			return nil, stats
		}
		if len(diags) >= maxExecVerifyDiagnostics {
			break
		}
		anyContentChange := false
		anyError := false
		anyTruncated := initSnap.truncated
		probedAny := false

		for _, alt := range ctrl.altValues {
			if ctx.Err() != nil {
				return nil, stats
			}
			if !consumeProbe() {
				break
			}
			probedAny = true
			sess := baseSess.Clone()
			sess.Set(ctrl.bindingVar, alt)
			nextRoot, _, nextFailures := sess.RenderWithDiagnostics()
			for _, f := range nextFailures {
				if !initFailureSet[f] {
					anyError = true
					emit(DegradedProperty{
						Statement: normalizeActionStmt(f.StatementID),
						Component: "Runtime",
						Property:  "branch_error",
						Message:   fmt.Sprintf("Changing %s (%s) triggered a runtime error: %s", ctrl.compType, ctrl.bindingVar, formatCallFailure(f)),
					})
				}
			}
			if nextRoot == nil {
				anyContentChange = true
				break
			}
			nextSnap := snapshotTree(nextRoot, sourceLits)
			if nextSnap.truncated {
				anyTruncated = true
			}
			for _, cf := range nextSnap.corrupt {
				if !initSnap.corruptSet[cf] {
					anyError = true
					emit(DegradedProperty{
						Statement: cf.statement,
						Component: "Runtime",
						Property:  "corrupt_text",
						Message:   fmt.Sprintf("Changing %s (%s) rendered an invalid value (%s) in %q.", ctrl.compType, ctrl.bindingVar, cf.kind, cf.statement),
					})
				}
			}
			if nextSnap.hash != initSnap.hash {
				anyContentChange = true
				break
			}
		}

		usage := wiring.StateVars[ctrl.bindingVar]
		if probedAny && !anyContentChange && !anyError && !anyTruncated && !stats.BudgetExceeded && !wiring.BudgetExceeded && !usage.ReadInContent && !usage.BoundInSubmittedForm && !ctrl.skipNoEffect {
			emit(DegradedProperty{
				Statement: ctrl.stmt,
				Component: "Runtime",
				Property:  "no_effect",
				Message:   fmt.Sprintf("Changing %s (%s) produced no visible content change; connect %s to displayed content, filtered data, or a Form @Submit action.", ctrl.compType, ctrl.bindingVar, ctrl.bindingVar),
			})
		}
		if stats.BudgetExceeded {
			break
		}
	}

	for _, btn := range buttons {
		if ctx.Err() != nil {
			return nil, stats
		}
		if len(diags) >= maxExecVerifyDiagnostics || stats.BudgetExceeded {
			break
		}
		if btn.plan.Submit {
			if btn.enclosingForm == nil {
				continue
			}
			fields := collectDirectFormFields(btn.enclosingForm)
			hasRequired := false
			formVars := map[string]bool{}
			for _, f := range fields {
				if f.bindingVar != "" {
					formVars[f.bindingVar] = true
				}
				if ruleEnabled(f.rules, "required") {
					hasRequired = true
				}
			}

			if hasRequired {
				if !consumeProbe() {
					break
				}
				emptySess := baseSess.Clone()
				clearedRequired := 0
				hasInvalidOrEmptyRequired := false
				for _, f := range fields {
					if !ruleEnabled(f.rules, "required") {
						continue
					}
					if f.bindingVar != "" {
						clearedRequired++
						if f.compType == "Checkbox" {
							emptySess.Set(f.bindingVar, false)
						} else {
							emptySess.Set(f.bindingVar, "")
						}
					} else if isEmptyRequiredFieldValue(f, f.literalVal) || validateExecFormField(f, emptySess) != "" {
						hasInvalidOrEmptyRequired = true
					}
				}
				if !hasInvalidOrEmptyRequired {
					for _, f := range fields {
						if ruleEnabled(f.rules, "required") && validateExecFormField(f, baseSess) != "" {
							hasInvalidOrEmptyRequired = true
							break
						}
					}
				}
				if clearedRequired > 0 || hasInvalidOrEmptyRequired {
					emptyRoot, _, _ := emptySess.RenderWithDiagnostics()
					checkFields := fields
					if matchedForm := findMatchingFormInRoot(emptyRoot, btn.enclosingForm); matchedForm != nil {
						checkFields = collectDirectFormFields(matchedForm)
					}
					blocked := false
					activeRequired := false
					for _, f := range checkFields {
						if ruleEnabled(f.rules, "required") {
							activeRequired = true
						}
						if validateExecFormField(f, emptySess) != "" {
							blocked = true
						}
					}
					if activeRequired && !blocked {
						emptySess.Trigger(btn.label, "form", btn.plan)
						mutatedNonForm := false
						for _, k := range emptySess.ModifiedStateKeys() {
							if !formVars[k] {
								mutatedNonForm = true
								break
							}
						}
						if mutatedNonForm {
							emit(DegradedProperty{
								Statement: btn.stmt,
								Component: "Runtime",
								Property:  "unsafe_submit",
								Message:   fmt.Sprintf("@Submit in %q allowed execution with empty required fields; ensure required inputs bind to $state variables with valid rules.", btn.stmt),
							})
						}
					}
				}
			}

			if !consumeProbe() {
				break
			}
			validSess := baseSess.Clone()
			for _, f := range fields {
				if f.bindingVar == "" {
					continue
				}
				if validateExecFormField(f, validSess) != "" {
					curVal, _ := validSess.Get(f.bindingVar)
					validSess.Set(f.bindingVar, synthesizeValidFieldValue(f, curVal))
				}
			}
			if failedVar := triggerPlanAndFindFailedSet(validSess, btn.label, "form", btn.plan); failedVar != "" {
				emit(DegradedProperty{
					Statement: btn.stmt,
					Component: "Runtime",
					Property:  "action_error",
					Message:   fmt.Sprintf("@Submit in %q failed to evaluate @Set for %s.", btn.stmt, failedVar),
				})
			}
			afterRoot, _, afterFailures := validSess.RenderWithDiagnostics()
			for _, f := range afterFailures {
				if !initFailureSet[f] {
					emit(DegradedProperty{
						Statement: normalizeActionStmt(f.StatementID),
						Component: "Runtime",
						Property:  "action_error",
						Message:   fmt.Sprintf("Submitting form in %q triggered a runtime error: %s", btn.stmt, formatCallFailure(f)),
					})
				}
			}
			if afterRoot != nil {
				afterSnap := snapshotTree(afterRoot, sourceLits)
				for _, cf := range afterSnap.corrupt {
					if !initSnap.corruptSet[cf] {
						emit(DegradedProperty{
							Statement: cf.statement,
							Component: "Runtime",
							Property:  "corrupt_text",
							Message:   fmt.Sprintf("Submitting form in %q rendered an invalid value (%s) in %q.", btn.stmt, cf.kind, cf.statement),
						})
					}
				}
			}
			continue
		}

		if btn.plan.Empty() {
			if !consumeProbe() {
				break
			}
			emit(DegradedProperty{
				Statement: btn.stmt,
				Component: "Runtime",
				Property:  "no_effect",
				Message:   fmt.Sprintf("%s in %q uses an empty Action([]) that has no effect; connect it to a state update action.", btn.compType, btn.stmt),
			})
			continue
		}

		if len(btn.plan.Steps) == 0 {
			continue
		}

		if !consumeProbe() {
			break
		}
		sess := baseSess.Clone()
		if failedVar := triggerPlanAndFindFailedSet(sess, btn.label, "", btn.plan); failedVar != "" {
			emit(DegradedProperty{
				Statement: btn.stmt,
				Component: "Runtime",
				Property:  "action_error",
				Message:   fmt.Sprintf("%s action in %q failed to evaluate @Set for %s (check for invalid function calls or division by zero).", btn.compType, btn.stmt, failedVar),
			})
		}
		afterRoot, _, afterFailures := sess.RenderWithDiagnostics()
		for _, f := range afterFailures {
			if !initFailureSet[f] {
				emit(DegradedProperty{
					Statement: normalizeActionStmt(f.StatementID),
					Component: "Runtime",
					Property:  "action_error",
					Message:   fmt.Sprintf("%s action in %q triggered a runtime error: %s", btn.compType, btn.stmt, formatCallFailure(f)),
				})
			}
		}
		if afterRoot != nil {
			afterSnap := snapshotTree(afterRoot, sourceLits)
			for _, cf := range afterSnap.corrupt {
				if !initSnap.corruptSet[cf] {
					emit(DegradedProperty{
						Statement: cf.statement,
						Component: "Runtime",
						Property:  "corrupt_text",
						Message:   fmt.Sprintf("%s action in %q rendered an invalid value (%s) in %q.", btn.compType, btn.stmt, cf.kind, cf.statement),
					})
				}
			}
		}
	}

	if ctx.Err() != nil {
		return nil, stats
	}
	return diags, stats
}
