package nativegenui

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/usererror"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func openStatements(data string) (*Surface, error) {
	view, err := genui.ReadStatementView([]byte(data))
	if err != nil {
		return nil, err
	}
	library, err := genuikit.Library()
	if err != nil {
		return nil, err
	}
	text := ""
	for _, batch := range view.Statements {
		text = openuilang.Overlay(text, strings.Join(batch, "\n"))
	}
	program := library.Parse(text)
	s := newStatementSurface(program, view.Sources, view.Request, view.Statements[0], openuilang.NewSession())
	if s.tree == nil {
		return nil, usererror.New("The view has no root component.")
	}
	orphans := map[string]bool{}
	for _, name := range program.Orphans {
		orphans[name] = true
	}
	s.statements = statementNames(text)
	for name := range orphans {
		delete(s.statements, name)
	}
	for _, use := range openuilang.FirstArgumentStrings(text, "Source") {
		if use.Literal && !orphans[use.Statement] {
			s.sourceUses = append(s.sourceUses, use)
		}
	}
	return s, nil
}

func newStatementSurface(program *openuilang.Program, sources map[string]genui.StatementSource, request string, created []string, session *openuilang.Session) *Surface {
	s := &Surface{Sources: make(map[string]Reference, len(sources)), Request: request, program: program, created: created, statements: statementNames(strings.Join(created, "\n"))}
	for _, name := range program.Orphans {
		delete(s.statements, name)
	}
	for id, source := range sources {
		s.Sources[id] = Reference{Heading: source.Heading, Anchor: source.Anchor, Occurrence: source.Occurrence, Hash: source.Hash}
	}
	s.resume(session)
	return s
}

func statementNames(text string) map[string]bool {
	names := map[string]bool{}
	for id := range openuilang.RawStatements(text) {
		names[id] = true
	}
	return names
}

func (s *Surface) resume(session *openuilang.Session) {
	session.Load(s.program)
	s.Session = session
	s.refresh()
}

func shownResetValue(value any) string {
	if n, ok := value.(float64); ok {
		return grouped(n)
	}
	if text := words(value); text != "" {
		return text
	}
	return ""
}

func resetChoiceNotice(label string, previous any) string {
	if label == "" {
		return "This choice was reset because the view changed."
	}
	shown := shownResetValue(previous)
	if shown == "" {
		return "Reset “" + label + "” because the view changed."
	}
	return "Reset “" + label + "”: " + shown + " is no longer an option."
}

func resetRangeNotice(label string) string {
	if label == "" {
		return "This value was reset to fit the new range."
	}
	return "Reset “" + label + "” to fit the new range."
}

func resetTypeNotice(label string) string {
	if label == "" {
		return "This value was reset because its type changed."
	}
	return "Reset “" + label + "” because its value type changed."
}

func finiteAmount(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v, true
		}
	case string:
		if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
			return n, true
		}
	}
	return 0, false
}

func controlBindIdentity(e *openuilang.Element, p props, prop, path, form string) (stateKey, unboundKey, fieldName, display string, binding *openuilang.Binding) {
	fieldName = e.StatementID
	if fieldName == "" {
		fieldName = p.text("label")
	}
	if fieldName == "" {
		fieldName = path
	}
	display = strings.TrimSpace(p.text("label"))
	if b, ok := p.value(prop).(*openuilang.Binding); ok {
		binding = b
		stateKey = b.Target
	} else {
		unboundKey = form + "\x00" + fieldName
		stateKey = "field:" + unboundKey
	}
	return
}

func (s *Surface) adoptSession(session *openuilang.Session, touched map[string]bool, invalidations map[string]string, trackRemovedVars bool) (hadEdits, retained, invalidated bool) {
	if session == nil || s.program == nil {
		return false, false, false
	}
	var removedEditedVars []string
	if s.program.State != nil {
		for _, key := range s.program.State.Keys {
			if !session.IsPristine(key) {
				hadEdits = true
			}
		}
	}
	if trackRemovedVars {
		for _, key := range session.ModifiedStateKeys() {
			hadEdits = true
			if s.program.State == nil {
				removedEditedVars = append(removedEditedVars, key)
			} else if _, ok := s.program.State.Get(key); !ok {
				removedEditedVars = append(removedEditedVars, key)
			}
		}
	}
	if !hadEdits {
		for _, on := range touched {
			if on {
				hadEdits = true
				break
			}
		}
	}
	typeInvalidations := session.Migrate(s.program)
	if len(typeInvalidations) > 0 || len(removedEditedVars) > 0 {
		hadEdits = true
		invalidated = true
	}
	s.Session = session
	s.refresh()

	labels := map[string]string{}
	seenUnbound := map[string]bool{}
	changed := false

	var walk func(value any, path, form string, depth int)
	walk = func(value any, path, form string, depth int) {
		if depth > maxStatementDepth {
			return
		}
		switch v := value.(type) {
		case []any:
			for i, item := range flatten(v, nil) {
				walk(item, path+"/"+strconv.Itoa(i), form, depth+1)
			}
		case *openuilang.Element:
			if v == nil {
				return
			}
			p := props{v.Props}
			nextForm := form
			if v.Type == "Form" {
				nextForm = v.StatementID
				if nextForm == "" {
					nextForm = path
				}
			}
			switch v.Type {
			case "Select", "SegmentedControl", "RadioGroup", "Slider", "Checkbox", "Input", "TextArea", "DatePicker", "Timer":
				prop := "value"
				if v.Type == "Checkbox" {
					prop = "checked"
				}
				if v.Type == "Timer" {
					prop = "seconds"
				}
				stateKey, unboundKey, fieldName, display, binding := controlBindIdentity(v, p, prop, path, nextForm)
				if binding != nil && display != "" && labels[binding.Target] == "" {
					labels[binding.Target] = display
				}
				if binding == nil {
					seenUnbound[unboundKey] = true
				}
				userModified := false
				var curVal any
				if binding != nil {
					userModified = !session.IsPristine(binding.Target)
					curVal, _ = session.Get(binding.Target)
				} else if touched[unboundKey] {
					userModified = true
					curVal = session.Field(nextForm, fieldName)
				}
				if userModified {
					switch v.Type {
					case "Select", "SegmentedControl", "RadioGroup":
						opts := choices(p.value("options"))
						curText := words(curVal)
						if len(opts) > 0 && !slices.ContainsFunc(opts, func(c choice) bool { return words(c.value) == curText }) {
							invalidated = true
							changed = true
							if binding != nil {
								def, _ := s.program.State.Get(binding.Target)
								defText := words(def)
								if !slices.ContainsFunc(opts, func(c choice) bool { return words(c.value) == defText }) && v.Type == "SegmentedControl" {
									def = opts[0].value
								}
								session.ResetTo(binding.Target, def)
							} else {
								delete(touched, unboundKey)
								session.DeleteField(nextForm, fieldName)
							}
							if invalidations != nil {
								invalidations[stateKey] = resetChoiceNotice(display, curVal)
							}
						} else if invalidations != nil {
							delete(invalidations, stateKey)
						}
					case "Slider":
						lo, hi := amount(p.value("min")), amount(p.value("max"))
						if hi <= lo {
							hi = lo + 1
						}
						step := amount(p.value("step"))
						curNum, ok := finiteAmount(curVal)
						offStep := false
						if ok && step > 0 {
							offStep = !genui.SliderValueOnStep(curNum, lo, hi, step)
						}
						if !ok || curNum < lo || curNum > hi || offStep {
							invalidated = true
							changed = true
							if binding != nil {
								def, hasDef := s.program.State.Get(binding.Target)
								fallback := lo
								if hasDef {
									fallback = min(max(amount(def), lo), hi)
								}
								if step > 0 {
									fallback = lo + math.Round((fallback-lo)/step)*step
									fallback, _ = strconv.ParseFloat(strconv.FormatFloat(fallback, 'g', 12, 64), 64)
									fallback = min(max(fallback, lo), hi)
								}
								session.ResetTo(binding.Target, fallback)
							} else {
								delete(touched, unboundKey)
								session.DeleteField(nextForm, fieldName)
							}
							if invalidations != nil {
								invalidations[stateKey] = resetRangeNotice(display)
							}
						} else if invalidations != nil {
							delete(invalidations, stateKey)
						}
					}
				}
			}
			switch v.Type {
			case "Popover":
				for _, part := range []string{"trigger", "content"} {
					for i, item := range flatten(p.value(part), nil) {
						walk(item, path+"/"+part+"/"+strconv.Itoa(i), nextForm, depth+1)
					}
				}
			case "Flashcard":
				for _, side := range []string{"front", "back"} {
					for i, item := range flatten(p.value(side), nil) {
						walk(item, path+"/"+side+"/"+strconv.Itoa(i), nextForm, depth+1)
					}
				}
			case "List":
				for i, item := range flatten(p.value("items"), nil) {
					walk(item, path+"/"+strconv.Itoa(i), nextForm, depth+1)
				}
			case "Table":
				list, _ := p.value("rows").([]any)
				for rowIdx, row := range list {
					if cells, ok := row.([]any); ok {
						for colIdx, cell := range cells {
							walk(cell, path+"/"+strconv.Itoa(rowIdx)+"/"+strconv.Itoa(colIdx), nextForm, depth+1)
						}
					}
				}
			default:
				if children := p.value("children"); children != nil {
					for i, item := range flatten(children, nil) {
						walk(item, path+"/"+strconv.Itoa(i), nextForm, depth+1)
					}
				}
			}
		}
	}
	if s.tree != nil {
		walk(s.tree, "root", "", 0)
	}
	for unboundKey := range touched {
		if !seenUnbound[unboundKey] {
			if trackRemovedVars {
				hadEdits = true
				invalidated = true
			}
			delete(touched, unboundKey)
			form, name, _ := strings.Cut(unboundKey, "\x00")
			session.DeleteField(form, name)
		}
	}
	if invalidations != nil {
		for _, inv := range typeInvalidations {
			invalidations[inv.Name] = resetTypeNotice(labels[inv.Name])
		}
		for key := range invalidations {
			if strings.HasPrefix(key, "field:") {
				if !seenUnbound[strings.TrimPrefix(key, "field:")] {
					delete(invalidations, key)
				}
				continue
			}
			if strings.HasPrefix(key, "$") {
				if s.program.State == nil {
					delete(invalidations, key)
				} else if _, ok := s.program.State.Get(key); !ok {
					delete(invalidations, key)
				}
			}
		}
	}
	if changed {
		s.refresh()
	}
	if s.program.State != nil {
		for _, key := range s.program.State.Keys {
			if !session.IsPristine(key) {
				retained = true
				break
			}
		}
	}
	if !retained {
		for _, on := range touched {
			if on {
				retained = true
				break
			}
		}
	}
	return hadEdits, retained, invalidated
}

func (s *Surface) refresh() {
	program := s.program
	tree, problems := s.Session.Render()
	if tree == nil && s.tree != nil {
		return
	}
	s.tree, s.notices = tree, nil
	s.Nodes, s.owners = map[string]Node{}, map[*openuilang.Element]string{}
	s.own(tree, "")
	seen := map[string]bool{}
	for _, problem := range append(program.Errors, problems...) {
		if problem.Degraded {
			continue
		}
		notice := problem.Message
		if problem.Code == "unknown-component" {
			notice = fmt.Sprintf("“%s” is not a component this app can show.", problem.Component)
		}
		if !seen[notice] {
			seen[notice] = true
			s.notices = append(s.notices, notice)
		}
	}
	for _, name := range program.Unresolved {
		s.notices = append(s.notices, fmt.Sprintf("“%s” is used but never defined.", name))
	}
}

func (s *Surface) own(value any, owner string) {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			s.own(item, owner)
		}
	case *openuilang.Object:
		for _, key := range v.Keys {
			s.own(v.Values[key], owner)
		}
	case *openuilang.Element:
		if v == nil || len(s.owners) > 1<<16 {
			return
		}
		if v.StatementID != "" {
			owner = v.StatementID
		}
		if _, seen := s.owners[v]; seen {
			return
		}
		s.owners[v] = owner
		if v.Type == "Source" {
			n := Node{ID: "source" + strconv.Itoa(len(s.Nodes)), ComponentID: owner}
			for _, id := range flatten(v.Props.Values["sources"], nil) {
				if text, ok := id.(string); ok {
					n.Sources = append(n.Sources, text)
				}
			}
			s.Nodes[n.ID] = n
		}
		s.own(v.Props, owner)
	}
}

func collectSVGProblems(tree *openuilang.Element) map[string]string {
	out := map[string]string{}
	record := func(path, component string, err error) {
		out[path] = fmt.Sprintf("%s was left out: %v", component, err)
	}
	var walkSVG func(children any, path string)
	walkSVG = func(children any, path string) {
		for i, child := range flatten(children, nil) {
			e, ok := child.(*openuilang.Element)
			if !ok || e == nil {
				continue
			}
			at := path + "/" + strconv.Itoa(i)
			p := props{e.Props}
			switch e.Type {
			case "G":
				if _, err := parseSVGTransforms(p.text("transform")); err != nil {
					record(at, "G", err)
					continue
				}
				walkSVG(p.value("children"), at)
			case "Path":
				if _, err := ui.ParsePath(p.text("d")); err != nil {
					record(at, "Path", err)
				}
			case "Polyline":
				if _, err := svgPoints(p.text("points"), false); err != nil {
					record(at, "Polyline", err)
				}
			case "Polygon":
				if _, err := svgPoints(p.text("points"), true); err != nil {
					record(at, "Polygon", err)
				}
			}
		}
	}
	var walk func(value any, path string, depth int)
	walk = func(value any, path string, depth int) {
		if depth > maxStatementDepth {
			return
		}
		switch v := value.(type) {
		case []any:
			for i, item := range flatten(v, nil) {
				walk(item, path+"/"+strconv.Itoa(i), depth+1)
			}
		case *openuilang.Element:
			if v == nil {
				return
			}
			p := props{v.Props}
			switch v.Type {
			case "Svg":
				values, err := svgNumbers(p.text("viewBox"))
				if err == nil && (len(values) != 4 || values[2] <= 0 || values[3] <= 0) {
					err = errors.New("viewBox must be min-x, min-y and a positive width and height")
				}
				if err != nil {
					record(path, "Svg", err)
				} else {
					ratio := float32(values[2]) / float32(values[3])
					if float32(values[2]) <= 0 || float32(values[3]) <= 0 || ratio <= 0 || math.IsInf(float64(ratio), 0) || math.IsNaN(float64(ratio)) {
						record(path, "Svg", errors.New("viewBox is outside the supported coordinate range"))
					}
				}
				walkSVG(p.value("children"), path)
			case "Flashcard":
				walk(p.value("front"), path+"/front", depth+1)
				walk(p.value("back"), path+"/back", depth+1)
			case "Popover":
				walk(p.value("trigger"), path+"/trigger", depth+1)
				walk(p.value("content"), path+"/content", depth+1)
			case "List":
				for i, item := range flatten(p.value("items"), nil) {
					walk(item, path+"/"+strconv.Itoa(i), depth+1)
				}
			case "Table":
				list, _ := p.value("rows").([]any)
				for rowIdx, row := range list {
					if cells, ok := row.([]any); ok {
						for colIdx, cell := range cells {
							walk(cell, path+"/"+strconv.Itoa(rowIdx)+"/"+strconv.Itoa(colIdx), depth+1)
						}
					}
				}
			default:
				if children := p.value("children"); children != nil {
					for i, item := range flatten(children, nil) {
						walk(item, path+"/"+strconv.Itoa(i), depth+1)
					}
				}
			}
		}
	}
	if tree != nil {
		walk(tree, "root", 0)
	}
	return out
}

const (
	maxStatementDepth     = 64
	spaceStep             = 4
	sectionGap            = 24
	groupGap              = 12
	innerGap              = 8
	tightGap              = 4
	framedHangGap         = 16
	readingWidth          = 760
	readingPadding        = 24
	rowShare              = 220
	rowFieldBasis         = 180
	rowFieldMinWidth      = 120
	maxLayoutInspectNodes = 256
)

type place struct {
	compact, nested, row, card, end, tight bool
	colShareWrap                           bool
	tableCell                              bool
	form                                   string
	formScope                              string
	pressable                              int
	popoverToggle                          func()
}

func (at place) inner() place {
	return place{form: at.form, formScope: at.formScope, pressable: at.pressable, tableCell: at.tableCell, popoverToggle: at.popoverToggle}
}

type treatment struct {
	subtitle   bool
	subtitleFn func() bool
	fill       bool
	footer     func()
}

type slotKey struct {
	path      string
	kind      string
	replacing bool
}

type slotState struct {
	val       *ui.Signal[any]
	childKeys *ui.Signal[[]slotKey]
	leading   *ui.Signal[int]
	index     int
	hasPrev   bool
	prevVal   *ui.Signal[any]
	firstVal  *ui.Signal[any]
	static    bool
}

func bindTarget(value any) string {
	if b, ok := value.(*openuilang.Binding); ok && b != nil {
		return b.Target
	}
	return ""
}

func slotKindOf(value any) string {
	switch v := value.(type) {
	case nil:
		return "nil"
	case []any:
		return "slice"
	case *openuilang.Element:
		if v == nil {
			return "nil"
		}
		p := props{v.Props}
		switch v.Type {
		case "Box":
			if p.text("direction") == "row" {
				return "Box:row"
			}
			return "Box:col"
		case "Form":
			return fmt.Sprintf("Form:%s:%d", v.StatementID, v.FormSite())
		case "Input":
			target := bindTarget(p.value("value"))
			label := ""
			if target == "" && v.StatementID == "" {
				label = p.text("label")
			}
			return "Input:" + v.StatementID + ":" + inputTypeKey(p) + ":" + target + ":" + label
		case "TextArea":
			target := bindTarget(p.value("value"))
			label := ""
			if target == "" && v.StatementID == "" {
				label = p.text("label")
			}
			return "TextArea:" + v.StatementID + ":" + target + ":" + label
		case "Checkbox":
			target := bindTarget(p.value("checked"))
			label := ""
			if target == "" {
				label = p.text("label")
			}
			return "Checkbox:" + v.StatementID + ":" + target + ":" + label
		case "Select":
			return "Select:" + v.StatementID + ":" + bindTarget(p.value("value")) + ":" + choiceSignature(p.value("options"))
		case "SegmentedControl":
			return fmt.Sprintf("SegmentedControl:%t:%s", p.on("block"), choiceSignature(p.value("options")))
		case "RadioGroup":
			return "RadioGroup:" + v.StatementID + ":" + bindTarget(p.value("value")) + ":" + p.text("variant") + ":" + choiceSignature(p.value("options"))
		case "DatePicker":
			return "DatePicker:" + v.StatementID + ":" + bindTarget(p.value("value"))
		case "Slider":
			return fmt.Sprintf("Slider:%g:%g:%g:%s", amount(p.value("min")), amount(p.value("max")), amount(p.value("step")), p.text("unit"))
		case "Chart":
			return "Chart:" + chartKindOf(p.text("type"))
		}
		return v.Type
	case string:
		return "string"
	default:
		return "other"
	}
}

func choiceSignature(value any) string {
	opts := choices(value)
	if len(opts) == 0 {
		return ""
	}
	var b strings.Builder
	for i, opt := range opts {
		if i > 0 {
			b.WriteByte('|')
		}
		b.WriteString(words(opt.value))
		b.WriteByte('=')
		b.WriteString(opt.label)
		if opt.description != "" {
			b.WriteByte(':')
			b.WriteString(opt.description)
		}
	}
	return b.String()
}

func chartKindOf(kind string) string {
	switch kind {
	case "bar", "line", "area", "pie", "donut", "scatter":
		return kind
	default:
		return "bar"
	}
}

func (r *Reading) slotKeyFor(value any, path string) slotKey {
	rep := false
	if e, ok := value.(*openuilang.Element); ok && e != nil && e.StatementID != "" && slices.Contains(r.Replacing, e.StatementID) {
		rep = true
	}
	return slotKey{path: path, kind: slotKindOf(value), replacing: rep}
}

func (r *Reading) initSlots() {
	r.slots = map[string]*slotState{}
	r.syncTree(true)
}

func (r *Reading) syncSlots() {
	if r.slots == nil || r.surface == nil {
		return
	}
	r.syncTree(false)
}

func (r *Reading) syncTree(initial bool) {
	if r.surface == nil {
		return
	}
	r.drawingProblems = collectSVGProblems(r.surface.tree)
	budget := max(4096, len(r.surface.Nodes)*2)
	var visit func(value any, path string, depth int, index int, hasPrev bool, prev, first any)
	visit = func(value any, path string, depth int, index int, hasPrev bool, prev, first any) {
		if budget <= 0 || depth > maxStatementDepth {
			return
		}
		budget--
		slot := r.slots[path]
		created := false
		if slot == nil {
			created = true
			slot = &slotState{
				val:       ui.NewSignalFunc[any](value, nil),
				childKeys: ui.NewSignalFunc([]slotKey(nil), slices.Equal),
				leading:   ui.NewSignal(0),
				index:     index,
				hasPrev:   hasPrev,
				prevVal:   ui.NewSignalFunc[any](prev, nil),
				firstVal:  ui.NewSignalFunc[any](first, nil),
			}
			r.slots[path] = slot
		} else {
			slot.index = index
			slot.hasPrev = hasPrev
			if !initial {
				slot.val.Set(value)
				slot.prevVal.Set(prev)
				slot.firstVal.Set(first)
			}
		}

		syncChildren := func(items []any, prefix string) {
			keys := make([]slotKey, len(items))
			var firstItem any
			if len(items) > 0 {
				firstItem = items[0]
			}
			for i, item := range items {
				cp := prefix + "/" + strconv.Itoa(i)
				keys[i] = r.slotKeyFor(item, cp)
				var prevItem any
				if i > 0 {
					prevItem = items[i-1]
				}
				visit(item, cp, depth+1, i, i > 0, prevItem, firstItem)
			}
			if initial || created {
				slot.childKeys = ui.NewSignalFunc(keys, slices.Equal)
			} else if !slices.Equal(slot.childKeys.Peek(), keys) {
				slot.childKeys.Set(keys)
			}
		}

		switch v := value.(type) {
		case []any:
			syncChildren(flatten(v, nil), path)
		case *openuilang.Element:
			if v == nil {
				return
			}
			if v.StatementID != "" && slices.Contains(r.Replacing, v.StatementID) {
				return
			}
			p := props{v.Props}
			switch v.Type {
			case "Col", "Grid", "Card", "Form", "Pressable", "Carousel", "Source":
				syncChildren(flatten(p.value("children"), nil), path)
			case "Row":
				items := flatten(p.value("children"), nil)
				lead := openingLength(items)
				if initial || created {
					slot.leading = ui.NewSignal(lead)
				} else if slot.leading.Peek() != lead {
					slot.leading.Set(lead)
				}
				syncChildren(items, path)
			case "Box":
				items := flatten(p.value("children"), nil)
				if p.text("direction") == "row" {
					lead := openingLength(items)
					if initial || created {
						slot.leading = ui.NewSignal(lead)
					} else if slot.leading.Peek() != lead {
						slot.leading.Set(lead)
					}
				}
				syncChildren(items, path)
			case "List":
				syncChildren(flatten(p.value("items"), nil), path)
			case "ListItem":
				syncChildren(flatten(p.value("children"), nil), path)
			case "Flashcard":
				for _, side := range []string{"front", "back"} {
					if _, isStr := p.value(side).(string); !isStr {
						sidePath := path + "/" + side
						sideSlot := r.slots[sidePath]
						sideItems := flatten(p.value(side), nil)
						sideKeys := make([]slotKey, len(sideItems))
						var firstItem any
						if len(sideItems) > 0 {
							firstItem = sideItems[0]
						}
						for i, item := range sideItems {
							cp := sidePath + "/" + strconv.Itoa(i)
							sideKeys[i] = r.slotKeyFor(item, cp)
							var prevItem any
							if i > 0 {
								prevItem = sideItems[i-1]
							}
							visit(item, cp, depth+1, i, i > 0, prevItem, firstItem)
						}
						if sideSlot == nil {
							r.slots[sidePath] = &slotState{
								val:       ui.NewSignalFunc[any](p.value(side), nil),
								childKeys: ui.NewSignalFunc(sideKeys, slices.Equal),
								leading:   ui.NewSignal(0),
								prevVal:   ui.NewSignalFunc[any](nil, nil),
								firstVal:  ui.NewSignalFunc[any](nil, nil),
							}
						} else if !initial {
							sideSlot.val.Set(p.value(side))
							if !slices.Equal(sideSlot.childKeys.Peek(), sideKeys) {
								sideSlot.childKeys.Set(sideKeys)
							}
						}
					}
				}
			case "Popover":
				for _, part := range []string{"trigger", "content"} {
					partPath := path + "/" + part
					partSlot := r.slots[partPath]
					partItems := flatten(p.value(part), nil)
					partKeys := make([]slotKey, len(partItems))
					var firstItem any
					if len(partItems) > 0 {
						firstItem = partItems[0]
					}
					for i, item := range partItems {
						cp := partPath + "/" + strconv.Itoa(i)
						partKeys[i] = r.slotKeyFor(item, cp)
						var prevItem any
						if i > 0 {
							prevItem = partItems[i-1]
						}
						visit(item, cp, depth+1, i, i > 0, prevItem, firstItem)
					}
					if partSlot == nil {
						r.slots[partPath] = &slotState{
							val:       ui.NewSignalFunc[any](p.value(part), nil),
							childKeys: ui.NewSignalFunc(partKeys, slices.Equal),
							leading:   ui.NewSignal(0),
							prevVal:   ui.NewSignalFunc[any](nil, nil),
							firstVal:  ui.NewSignalFunc[any](nil, nil),
						}
					} else if !initial {
						partSlot.val.Set(p.value(part))
						if !slices.Equal(partSlot.childKeys.Peek(), partKeys) {
							partSlot.childKeys.Set(partKeys)
						}
					}
				}
			}
		}
	}
	visit(r.surface.tree, "root", 0, 0, false, nil, nil)
	rootKeys := []slotKey{r.slotKeyFor(r.surface.tree, "root")}
	if initial || r.rootKeys == nil {
		r.rootKeys = ui.NewSignalFunc(rootKeys, slices.Equal)
	} else if !slices.Equal(r.rootKeys.Peek(), rootKeys) {
		r.rootKeys.Set(rootKeys)
	}
}

func (s *Surface) statementDrawsTable(id string) bool {
	if s == nil || id == "" || s.tree == nil {
		return false
	}
	found := false
	type visit struct {
		el    *openuilang.Element
		scope bool
	}
	seen := map[visit]bool{}
	var walk func(any, bool)
	walk = func(value any, scope bool) {
		if found {
			return
		}
		switch v := value.(type) {
		case []any:
			for _, item := range v {
				walk(item, scope)
			}
		case *openuilang.Object:
			for _, key := range v.Keys {
				walk(v.Values[key], scope)
			}
		case *openuilang.Element:
			if v == nil {
				return
			}
			owner := v.StatementID
			if owner == "" {
				owner = s.owners[v]
			}
			inScope := scope || owner == id
			key := visit{v, inScope}
			if seen[key] {
				return
			}
			seen[key] = true
			if inScope && v.Type == "Table" {
				found = true
				return
			}
			walk(v.Props, inScope)
		}
	}
	walk(s.tree, false)
	return found
}

func (s *Surface) sharedStatement(id string) bool {
	if s == nil || id == "" || s.tree == nil {
		return false
	}
	type tally struct {
		refs, sources int
		cyclic        bool
	}
	add := func(a, b tally) tally {
		return tally{refs: min(2, a.refs+b.refs), sources: min(2, a.sources+b.sources), cyclic: a.cyclic || b.cyclic}
	}
	memo := map[*openuilang.Element]tally{}
	visiting := map[*openuilang.Element]bool{}
	var walk func(any) tally
	walk = func(value any) tally {
		switch v := value.(type) {
		case []any:
			var sum tally
			for _, item := range v {
				sum = add(sum, walk(item))
			}
			return sum
		case *openuilang.Object:
			var sum tally
			for _, key := range v.Keys {
				sum = add(sum, walk(v.Values[key]))
			}
			return sum
		case *openuilang.Element:
			if v == nil {
				return tally{}
			}
			if visiting[v] {
				return tally{cyclic: true}
			}
			if got, ok := memo[v]; ok {
				return got
			}
			visiting[v] = true
			var got tally
			if v.StatementID == id {
				got.refs = 1
			}
			owner := v.StatementID
			if owner == "" {
				owner = s.owners[v]
			}
			if owner == id && v.Type == "Source" {
				got.sources = 1
			}
			got = add(got, walk(v.Props))
			visiting[v] = false
			if !got.cyclic {
				memo[v] = got
			}
			got.cyclic = false
			return got
		}
		return tally{}
	}
	got := walk(s.tree)
	return got.refs > 1 || got.sources > 1
}

func (s *Surface) jumpTarget(id string) *openuilang.Element {
	if id == "" {
		return nil
	}
	return s.findJumpTarget(s.tree, id, nil, map[*openuilang.Element]bool{})
}

func (s *Surface) findJumpTarget(value any, id string, card *openuilang.Element, seen map[*openuilang.Element]bool) *openuilang.Element {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if target := s.findJumpTarget(item, id, card, seen); target != nil {
				return target
			}
		}
	case *openuilang.Object:
		for _, key := range v.Keys {
			if target := s.findJumpTarget(v.Values[key], id, card, seen); target != nil {
				return target
			}
		}
	case *openuilang.Element:
		if v == nil || seen[v] {
			return nil
		}
		seen[v] = true
		if v.Type == "Card" {
			card = v
		}
		if v.StatementID == id || s.owners[v] == id {
			if card != nil {
				return card
			}
			if card = firstStatementCard(v.Props, map[*openuilang.Element]bool{}); card != nil {
				return card
			}
			return v
		}
		return s.findJumpTarget(v.Props, id, card, seen)
	}
	return nil
}

func firstStatementCard(value any, seen map[*openuilang.Element]bool) *openuilang.Element {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if card := firstStatementCard(item, seen); card != nil {
				return card
			}
		}
	case *openuilang.Object:
		for _, key := range v.Keys {
			if card := firstStatementCard(v.Values[key], seen); card != nil {
				return card
			}
		}
	case *openuilang.Element:
		if v == nil || seen[v] {
			return nil
		}
		seen[v] = true
		if v.Type == "Card" {
			return v
		}
		return firstStatementCard(v.Props, seen)
	}
	return nil
}

func (r *Reading) statements() {
	r.initSlots()
	noticeRev := r.noticeRevision()
	ui.Row().Style(mygostyle.Justify(mygostyle.Center), mygostyle.MinWidth(0)).Children(func() {
		ui.Column().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.MaxWidth(readingWidth)).Children(func() {
			ui.For(r.rootKeys, func(k slotKey) slotKey { return k }, func(k slotKey) {
				r.pieceSlot(k, 0, place{}, treatment{})
			})
			ui.Dynamic(func() {
				_ = noticeRev.Get()
				if r.surface == nil {
					return
				}
				for i, notice := range r.surface.notices {
					ui.Text(notice).Key("notice" + strconv.Itoa(i)).Role(ui.RoleAlert).Style(mygostyle.Margin(groupGap, 0, 0, 0))
				}
				paths := make([]string, 0, len(r.drawingProblems))
				for path := range r.drawingProblems {
					paths = append(paths, path)
				}
				slices.Sort(paths)
				for i, path := range paths {
					ui.Text(r.drawingProblems[path]).Key("drawing-notice" + strconv.Itoa(i)).Role(ui.RoleAlert).Style(mygostyle.Margin(groupGap, 0, 0, 0))
				}
			})
		})
	})
}

func flatten(value any, into []any) []any {
	switch v := value.(type) {
	case nil:
	case []any:
		for _, item := range v {
			into = flatten(item, into)
		}
	default:
		into = append(into, v)
	}
	return into
}

func kind(value any) string {
	if e, ok := value.(*openuilang.Element); ok && e != nil {
		return e.Type
	}
	return ""
}

func titleSize(value any) string {
	e, _ := value.(*openuilang.Element)
	if e == nil || e.Type != "Title" {
		return ""
	}
	if size := (props{e.Props}).text("size"); size != "" {
		return size
	}
	return "md"
}

func opens(value any) bool {
	if size := titleSize(value); size == "sm" || size == "md" {
		return true
	}
	if kind(value) != "Row" {
		return false
	}
	for _, child := range flatten((props{value.(*openuilang.Element).Props}).value("children"), nil) {
		if size := titleSize(child); size == "sm" || size == "md" {
			return true
		}
	}
	return false
}

func isPlainText(value any) bool {
	if kind(value) != "Text" {
		return false
	}
	_, plain := (props{value.(*openuilang.Element).Props}).value("text").(string)
	return plain
}

func wide(children any) bool {
	for _, child := range flatten(children, nil) {
		if isWideKind(kind(child)) {
			return true
		}
	}
	return false
}

func isWideKind(name string) bool {
	switch name {
	case "Chart", "Table", "Grid", "Card", "Carousel", "Image", "Svg":
		return true
	}
	return false
}

func isInteractiveFieldKind(name string) bool {
	switch name {
	case "Input", "TextArea", "Select", "DatePicker", "Slider", "SegmentedControl", "Checkbox", "RadioGroup", "Form":
		return true
	}
	return false
}

func isStretchFieldKind(name string) bool {
	switch name {
	case "Input", "TextArea", "Select", "DatePicker", "Slider", "RadioGroup", "Form":
		return true
	}
	return false
}

func isInlineActionKind(name string) bool {
	switch name {
	case "Button", "IconButton", "Pressable", "Badge", "Link":
		return true
	}
	return false
}

func isControlKind(name string) bool {
	if isInteractiveFieldKind(name) {
		return true
	}
	switch name {
	case "Button", "IconButton", "Pressable", "Timer", "Flashcard", "Popover":
		return true
	}
	return false
}

func containsControl(value any) bool {
	budget := maxLayoutInspectNodes
	seen := map[*openuilang.Element]bool{}
	var walk func(any, int) bool
	walk = func(cur any, depth int) bool {
		if depth > maxStatementDepth || budget <= 0 {
			return false
		}
		for _, item := range flatten(cur, nil) {
			if budget <= 0 {
				return false
			}
			e, ok := item.(*openuilang.Element)
			if !ok || e == nil || seen[e] {
				continue
			}
			seen[e] = true
			budget--
			if isControlKind(e.Type) {
				return true
			}
			switch e.Type {
			case "Box", "Col", "Row", "Source", "Pressable", "Form", "Card", "Grid":
				if walk((props{e.Props}).value("children"), depth+1) {
					return true
				}
			}
		}
		return false
	}
	return walk(value, 0)
}

func isZeroLength(value any) bool {
	switch v := value.(type) {
	case float64:
		return v == 0
	case string:
		v = strings.TrimSpace(v)
		if share, err := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 32); err == nil && strings.HasSuffix(v, "%") {
			return share == 0
		}
		if size, err := strconv.ParseFloat(strings.TrimSuffix(v, "px"), 32); err == nil {
			return size == 0
		}
	}
	return false
}

func ignorePositionalZeroBoxSize(p props, items []any) bool {
	if len(items) == 0 {
		return false
	}
	grow, hasFlex := p.number("flex")
	if !hasFlex || grow <= 0 {
		return false
	}
	return isZeroLength(p.value("width")) && isZeroLength(p.value("height"))
}

func containsElementKind(value any, match func(string) bool) bool {
	budget := maxLayoutInspectNodes
	seen := map[*openuilang.Element]bool{}
	var walk func(any, int) bool
	walk = func(cur any, depth int) bool {
		if depth > maxStatementDepth || budget <= 0 {
			return false
		}
		for _, item := range flatten(cur, nil) {
			if budget <= 0 {
				return false
			}
			e, ok := item.(*openuilang.Element)
			if !ok || e == nil || seen[e] {
				continue
			}
			seen[e] = true
			budget--
			if match(e.Type) {
				return true
			}
			switch e.Type {
			case "Box", "Col", "Row", "Source", "Pressable", "Form":
				if walk((props{e.Props}).value("children"), depth+1) {
					return true
				}
			}
		}
		return false
	}
	return walk(value, 0)
}

func containsInteractiveField(value any) bool {
	return containsElementKind(value, isInteractiveFieldKind)
}

func containsStretchField(value any) bool {
	return containsElementKind(value, isStretchFieldKind)
}

func containsWide(value any) bool {
	return containsElementKind(value, isWideKind)
}

func rowInteractiveCount(items []any) int {
	budget := maxLayoutInspectNodes
	seen := map[*openuilang.Element]bool{}
	hasInteractiveOrAction := func(name string) bool {
		return isInteractiveFieldKind(name) || isInlineActionKind(name)
	}
	var countHorizontal func(any, int) int
	countHorizontal = func(cur any, depth int) int {
		if depth > maxStatementDepth || budget <= 0 {
			return 0
		}
		total := 0
		for _, item := range flatten(cur, nil) {
			if budget <= 0 || total >= 3 {
				return total
			}
			e, ok := item.(*openuilang.Element)
			if !ok || e == nil || seen[e] {
				continue
			}
			seen[e] = true
			budget--
			if hasInteractiveOrAction(e.Type) {
				total++
				continue
			}
			switch e.Type {
			case "Row", "Source":
				total += countHorizontal((props{e.Props}).value("children"), depth+1)
			case "Box":
				p := props{e.Props}
				if p.text("direction") == "row" {
					total += countHorizontal(p.value("children"), depth+1)
				} else if containsElementKind(p.value("children"), hasInteractiveOrAction) {
					total++
				}
			case "Col":
				if containsElementKind((props{e.Props}).value("children"), hasInteractiveOrAction) {
					total++
				}
			}
		}
		return total
	}
	return countHorizontal(items, 0)
}

func shouldAutoWrapRow(p props, items []any) bool {
	if _, set := p.value("wrap").(bool); set {
		return false
	}
	if len(items) == 0 {
		return false
	}
	if slices.ContainsFunc(items, isTitleBlock) {
		return true
	}
	if rigid(items) || wide(items) || holds(items, "Col", wide) || holds(items, "Source", wide) || containsWide(items) {
		return true
	}
	if containsInteractiveField(items) {
		return true
	}
	return rowInteractiveCount(items) >= 3
}

func boxFlexAttrs(p props, at place, items []any) []mygostyle.Attr {
	omitZeroSize := ignorePositionalZeroBoxSize(p, items)
	grow, hasFlex := p.number("flex")
	if !hasFlex || grow <= 0 {
		if at.row {
			if _, hasWidth := parseLength(p.value("width")); !hasWidth {
				if containsStretchField(items) {
					if at.tableCell {
						return []mygostyle.Attr{mygostyle.Grow(1), mygostyle.Basis(rowFieldBasis), mygostyle.MaxWidth(mygostyle.Percent(100))}
					}
					return []mygostyle.Attr{mygostyle.Grow(1), mygostyle.Basis(rowFieldBasis), mygostyle.MinWidth(rowFieldMinWidth), mygostyle.MaxWidth(mygostyle.Percent(100))}
				}
				if containsWide(items) {
					return []mygostyle.Attr{mygostyle.Grow(1), mygostyle.Basis(rowShare), mygostyle.MaxWidth(mygostyle.Percent(100))}
				}
			}
		}
		return nil
	}
	if !at.row {
		if !omitZeroSize {
			if h, hasHeight := parseLength(p.value("height")); hasHeight {
				return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(h), mygostyle.NoShrink(true)}
			}
		}
		return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(mygostyle.Fit), mygostyle.NoShrink(true)}
	}
	if !omitZeroSize {
		if w, hasWidth := parseLength(p.value("width")); hasWidth {
			return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(w)}
		}
	}
	if containsInteractiveField(items) {
		if at.tableCell {
			return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(rowFieldBasis), mygostyle.MaxWidth(mygostyle.Percent(100))}
		}
		return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(rowFieldBasis), mygostyle.MinWidth(rowFieldMinWidth), mygostyle.MaxWidth(mygostyle.Percent(100))}
	}
	if containsWide(items) {
		if at.tableCell {
			return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(rowShare), mygostyle.MaxWidth(mygostyle.Percent(100))}
		}
		return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(rowShare), mygostyle.MinWidth(rowFieldMinWidth), mygostyle.MaxWidth(mygostyle.Percent(100))}
	}
	if containsControl(items) {
		return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(mygostyle.Fit), mygostyle.MaxWidth(mygostyle.Percent(100))}
	}
	return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(0)}
}

func colRowShareAttrs(at place, children any) []mygostyle.Attr {
	if !at.row {
		return nil
	}
	if wide(children) || containsWide(children) {
		return []mygostyle.Attr{mygostyle.Grow(1), mygostyle.Basis(rowShare), mygostyle.MaxWidth(mygostyle.Percent(100))}
	}
	if containsStretchField(children) {
		if at.tableCell {
			return []mygostyle.Attr{mygostyle.Grow(1), mygostyle.Basis(rowFieldBasis), mygostyle.MaxWidth(mygostyle.Percent(100))}
		}
		return []mygostyle.Attr{mygostyle.Grow(1), mygostyle.Basis(rowFieldBasis), mygostyle.MinWidth(rowFieldMinWidth), mygostyle.MaxWidth(mygostyle.Percent(100))}
	}
	return nil
}

func holds(children any, parent string, test func(any) bool) bool {
	for _, child := range flatten(children, nil) {
		if kind(child) == parent && test((props{child.(*openuilang.Element).Props}).value("children")) {
			return true
		}
	}
	return false
}

func rigid(children any) bool {
	for _, child := range flatten(children, nil) {
		switch kind(child) {
		case "Badge", "Link", "Label", "Button", "IconButton":
		default:
			return false
		}
	}
	return true
}

func grouping(value any) bool {
	switch kind(value) {
	case "Card", "Source", "Col", "Box":
		return true
	}
	return false
}

func isTitleBlock(value any) bool {
	if kind(value) == "Title" {
		return true
	}
	if kind(value) != "Col" {
		return false
	}
	children := flatten((props{value.(*openuilang.Element).Props}).value("children"), nil)
	for _, child := range children {
		if kind(child) == "Title" {
			return !wide(children)
		}
	}
	return false
}

func openingLength(items []any) int {
	for i, item := range items {
		if isTitleBlock(item) {
			if i == 0 {
				return 0
			}
			return i + 1
		}
		switch kind(item) {
		case "Icon", "Badge", "Label", "IconButton":
		default:
			return 0
		}
	}
	return 0
}

func badgeRow(value any) bool {
	if kind(value) != "Row" {
		return false
	}
	for _, child := range flatten((props{value.(*openuilang.Element).Props}).value("children"), nil) {
		if kind(child) == "Badge" {
			return true
		}
	}
	return false
}

func flowGap(before, after any, tier float32, inCard bool) float32 {
	b, a := kind(before), kind(after)
	switch {
	case !inCard && sourceUnframed(before):
		if sourceHangsFramed(after) {
			return framedHangGap
		}
		return tightGap
	case b == "Title" && (a == "Text" || a == "Caption" || badgeRow(after)):
		return innerGap
	case b == "Caption" && a == "Title":
		return tightGap
	case b == "Title", b == "Text" && a == "Text":
		return groupGap
	}
	return tier
}

func (r *Reading) spanSlots(parentSlot *slotState, depth int, at place, gapFn func() float32, flowsFn func() bool, as treatment) {
	ui.For(parentSlot.childKeys, func(k slotKey) slotKey { return k }, func(k slotKey) {
		childSlot := r.slots[k.path]
		if childSlot == nil {
			return
		}
		childAt := at
		childAt.card = at.card && k.kind != "Card"
		childAs := as

		if childSlot.hasPrev {
			var spacerSize ui.Reader[ui.Size]
			subtitleFn := func() bool {
				if !flowsFn() || !childAt.card || childSlot.index != 1 {
					return false
				}
				first := childSlot.firstVal.Get()
				cur := childSlot.val.Get()
				if kind(first) != "Title" || !opens(first) {
					return false
				}
				switch {
				case kind(cur) == "Caption":
					return true
				case isPlainText(cur):
					p := props{cur.(*openuilang.Element).Props}
					fit := r.fitted(p.text("text"), r.textStyle(childAt, nil, p, true))
					w := float32(0)
					if spacerSize != nil {
						w = spacerSize.Get().Width
					}
					return fit.lines == 1 && (w == 0 || fit.natural <= w+1)
				}
				return false
			}
			childAs.subtitleFn = subtitleFn
			spacer := ui.Column().Key(k.path + "#sp").AccessHidden(true)
			spacerSize = spacer.Size()
			spacerHeight := func() mygostyle.Length {
				gap := gapFn()
				if !flowsFn() {
					return mygostyle.Px(gap)
				}
				if subtitleFn() {
					return mygostyle.Px(2)
				}
				return mygostyle.Px(flowGap(childSlot.prevVal.Get(), childSlot.val.Get(), gap, childAt.card))
			}
			spacer.Style(
				mygostyle.NoShrink(true),
				mygostyle.AlignSelf(mygostyle.Stretch),
				mygostyle.Height(spacerHeight),
			)
		}
		r.pieceSlot(k, depth, childAt, childAs)
	})
}

func (r *Reading) rowChildrenSlots(row ui.Element, slot *slotState, gapFn func() float32, alignFn func() string, path string, depth int, at place) {
	headKeys := ui.NewMemoFunc(func() []slotKey {
		keys := slot.childKeys.Get()
		lead := min(slot.leading.Get(), len(keys))
		if lead <= 0 {
			return nil
		}
		return keys[:lead]
	}, slices.Equal)
	tailKeys := ui.NewMemoFunc(func() []slotKey {
		keys := slot.childKeys.Get()
		lead := min(slot.leading.Get(), len(keys))
		if lead <= 0 {
			return keys
		}
		return keys[lead:]
	}, slices.Equal)
	row.Children(func() {
		ui.Show(func() bool { return len(headKeys.Get()) > 0 }, func() {
			head := ui.Row().Key(path+"#opening").Style(
				mygostyle.MaxWidth(mygostyle.Percent(100)),
				mygostyle.Dynamic(func() mygostyle.Attr {
					attrs := mygostyle.Gap(gapFn())
					if a, ok := crossAlign[alignFn()]; ok {
						attrs = mygostyle.Of(attrs, mygostyle.Align(a))
					}
					return attrs
				}),
			)
			head.Children(func() {
				ui.For(headKeys, func(k slotKey) slotKey { return k }, func(k slotKey) {
					r.pieceSlot(k, depth, at, treatment{})
				})
			})
		})
		ui.For(tailKeys, func(k slotKey) slotKey { return k }, func(k slotKey) {
			r.pieceSlot(k, depth, at, treatment{})
		})
	})
}

func (r *Reading) pieceSlot(k slotKey, depth int, at place, as treatment) {
	if depth > maxStatementDepth {
		return
	}
	slot := r.slots[k.path]
	if slot == nil {
		return
	}
	if k.replacing {
		r.updating(k.path, at)
		return
	}
	switch k.kind {
	case "nil":
		return
	case "slice":
		ui.Column().Key(k.path).Style(mygostyle.MinWidth(0)).Children(func() {
			r.spanSlots(slot, depth+1, at, func() float32 { return groupGap }, func() bool { return false }, treatment{})
		})
	case "string", "other":
		ui.Dynamic(func() {
			val := slot.val.Get()
			text := (props{}).show(val)
			if text == "" {
				return
			}
			r.prose(text, textStyle{size: r.bodySize(at), color: mygostyle.Palette.Text, line: 1.55}, at.pressable)
		})
	default:
		r.elementSlot(k, slot, depth+1, at, as)
	}
}

func (r *Reading) piece(value any, path string, depth int, at place, as treatment) {
	if r.remaining <= 0 || depth > maxStatementDepth {
		if r.remaining == 0 {
			ui.Text("This layout repeats too many components to display.").Key(path).Role(ui.RoleAlert)
			r.remaining--
		}
		return
	}
	r.remaining--
	switch v := value.(type) {
	case nil:
	case []any:
		ui.Column().Key(path).Style(mygostyle.MinWidth(0)).Children(func() { r.stack(v, path, depth+1, at, groupGap, false) })
	case *openuilang.Element:
		if v.StatementID != "" && slices.Contains(r.Replacing, v.StatementID) {
			r.updating(path, at)
			return
		}
		r.elementStatic(v, path, depth+1, at, as)
	case string:
		r.prose(v, textStyle{size: r.bodySize(at), color: mygostyle.Palette.Text, line: 1.55}, at.pressable)
	default:
		if text := (props{}).show(v); text != "" {
			r.prose(text, textStyle{size: r.bodySize(at), color: mygostyle.Palette.Text, line: 1.55}, at.pressable)
		}
	}
}

func (r *Reading) stack(value any, path string, depth int, at place, gap float32, flows bool) {
	items := flatten(value, nil)
	r.span(items, 0, len(items), path, depth, at, gap, flows, treatment{})
}

func (r *Reading) span(items []any, from, to int, path string, depth int, at place, gap float32, flows bool, as treatment) {
	for i := from; i < to; i++ {
		item, itemAt, itemAs := items[i], at, as
		itemAt.card = itemAt.card && kind(item) != "Card"
		if i > 0 {
			space := gap
			if flows {
				space = flowGap(items[i-1], item, gap, itemAt.card)
				if itemAt.card && i == 1 && kind(items[0]) == "Title" && opens(items[0]) {
					if kind(item) == "Caption" {
						itemAs.subtitle = true
						space = 2
					}
				}
			}
			if space > 0 {
				ui.Column().Key(path+"#"+strconv.Itoa(i)).Style(mygostyle.Height(space), mygostyle.NoShrink(true)).AccessHidden(true)
			}
		}
		r.piece(item, path+"/"+strconv.Itoa(i), depth, itemAt, itemAs)
	}
}

func (r *Reading) updating(path string, at place) {
	statusHeight, bar := r.fonts.SubtitleHeight, float32(7)

	g := portrait.GenUI
	padding := g.CardPadding
	bars := 3
	state := r.state(path)
	was := ui.Rect{}
	if state.frame.Valid() {
		was = state.frame.LayoutBounds()
	}
	inset := padding
	frame := ui.Column().Key(path).Style(
		mygostyle.MinWidth(0), mygostyle.Gap(innerGap), mygostyle.Radius(g.CardRadius), mygostyle.Overflow(mygostyle.Clip),
		portrait.SurfaceStyle(func(tok *portrait.Tokens) portrait.Surface { return tok.GenUI.Card }),
	).Busy(true)
	if was.H > 0 {
		inset = min(padding, max(0, (was.H-statusHeight)/2))
		bars = min(bars, max(0, int((was.H-2*inset-statusHeight)/(bar+innerGap))))
		frame.Style(mygostyle.Height(was.H))
	}
	switch {
	case !at.row:
	case was.W > 0:
		frame.Style(mygostyle.Basis(was.W))
	default:
		frame.Style(mygostyle.Grow(1), mygostyle.Basis(rowShare))
	}
	frame.Style(mygostyle.Padding(inset, padding)).Children(func() {
		updatingStatus().Style(mygostyle.Font(portrait.FontSans), mygostyle.FontSize(r.fonts.Label), mygostyle.FixedLineHeight(statusHeight), mygostyle.TextColor(mygostyle.Palette.TextMuted))
		skeleton(bars)
	})
}

func (r *Reading) bodySize(at place) float32 {
	if at.compact {
		return r.fonts.Body
	}
	return r.fonts.Regular
}

func (r *Reading) textStyle(at place, tok *portrait.Tokens, p props, subtitle bool) textStyle {
	size, line := r.fonts.Text(p.text("size"), at.compact, subtitle)
	st := textStyle{size: size, line: line, color: mygostyle.Palette.Text, weight: 400}
	if subtitle {
		st.color = mygostyle.Palette.TextMuted
	}
	if tok != nil {
		if named, ok := inkIn(tok, p.text("color")); ok {
			st.color = named
		}
	}
	switch p.text("weight") {
	case "medium":
		st.weight = 500
	case "semibold":
		st.weight = 600
	}
	st.italic, st.struck = p.on("italic"), p.on("lineThrough")
	if lines, ok := p.number("maxLines"); ok {
		st.lines = int(lines + 0.5)
	}
	if p.on("tabularNums") {
		st.features = "tnum"
	}
	return st
}

type props struct{ values *openuilang.Object }

func (p props) value(name string) any {
	if p.values == nil {
		return nil
	}
	value, _ := p.values.Get(name)
	return value
}

func (p props) text(name string) string {
	switch value := p.value(name).(type) {
	case string:
		return value
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(value)
	}
	return ""
}

func (p props) number(name string) (float32, bool) {
	n, ok := p.value(name).(float64)
	if !ok || n != n || n < 0 {
		return 0, false
	}
	return float32(min(n, 4096)), true
}

func (p props) space(name string, fallback float32) float32 {
	if n, ok := p.number(name); ok {
		return min(n, 64) * spaceStep
	}
	return fallback
}

func (p props) on(name string) bool {
	on, _ := p.value(name).(bool)
	return on
}

var (
	crossAlign = map[string]mygostyle.Alignment{"start": mygostyle.Start, "center": mygostyle.Center, "end": mygostyle.End, "stretch": mygostyle.Stretch, "baseline": mygostyle.Baseline}
	mainAlign  = map[string]mygostyle.Alignment{"start": mygostyle.Start, "center": mygostyle.Center, "end": mygostyle.End, "between": mygostyle.SpaceBetween, "around": mygostyle.SpaceAround, "evenly": mygostyle.SpaceEvenly}
	radii      = map[string]float32{"sm": 6, "md": 10, "lg": 12, "xl": 14, "full": 999}
	hexColor   = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
)

func inkIn(tok *portrait.Tokens, name string) (mygostyle.Color, bool) {
	if tok == nil {
		tok = portrait.Resolve(portrait.DefaultSpace, false)
	}
	name = strings.TrimSpace(name)
	switch name {
	case "":
		return mygostyle.Color{}, false
	case "ink", "info":
		return mygostyle.Palette.Text, true
	case "muted", "faint":
		return mygostyle.Palette.TextMuted, true
	case "canvas":
		return mygostyle.Palette.Background, true
	case "surface":
		return mygostyle.Palette.Text.Alpha(0.04), true
	case "success":
		return tok.Theme.Success.Mix(tok.Theme.Text, 0.35), true
	case "warning":
		return mygostyle.Palette.Warning, true
	case "danger":
		return mygostyle.Palette.Danger, true
	case "purple":
		return tok.Reader.Purple, true
	case "pink":
		return tok.Reader.Pink, true
	case "chart1":
		return tok.Reader.Charts[0], true
	case "chart2":
		return tok.Reader.Charts[1], true
	case "chart3":
		return tok.Reader.Charts[2], true
	case "chart4":
		return tok.Reader.Charts[3], true
	case "chart5":
		return tok.Reader.Charts[4], true
	case "chart6":
		return tok.Reader.Charts[5], true
	}
	if hexColor.MatchString(name) {
		return portrait.ViewColor(name), true
	}
	return mygostyle.Color{}, false
}

func fillIn(tok *portrait.Tokens, name string) (mygostyle.Color, bool) {
	switch strings.TrimSpace(name) {
	case "surface", "info":
		return mygostyle.Palette.Text.Alpha(0.04), true
	case "surface-strong", "border":
		return mygostyle.Palette.Text.Alpha(0.08), true
	case "success", "warning", "danger", "purple", "pink":
		color, _ := inkIn(tok, name)
		return color.Alpha(0.12), true
	}
	return inkIn(tok, name)
}

func arrangeAttr(p props) mygostyle.Attr {
	var attrs []mygostyle.Attr
	if a, ok := crossAlign[p.text("align")]; ok {
		attrs = append(attrs, mygostyle.Align(a))
	}
	if a, ok := mainAlign[p.text("justify")]; ok {
		attrs = append(attrs, mygostyle.Justify(a))
	}
	if p.on("wrap") {
		attrs = append(attrs, mygostyle.Wrap(true))
	}
	return mygostyle.Of(attrs...)
}

func flexAttr(p props) mygostyle.Attr {
	return mygostyle.Of(mygostyle.MinWidth(0), arrangeAttr(p))
}

func containerRadius(p props) (float32, bool) {
	if name, ok := p.value("radius").(string); ok {
		if r, exists := radii[name]; exists {
			return r, true
		}
		if name == "none" {
			return 0, true
		}
	}
	if radius, ok := p.number("radius"); ok {
		return radius, true
	}
	return 0, false
}

func containerSurfaceAttrs(tok *portrait.Tokens, p props) []mygostyle.Attr {
	var attrs []mygostyle.Attr
	if _, ok := p.number("padding"); ok {
		attrs = append(attrs, mygostyle.Padding(p.space("padding", 0)))
	}
	if color, ok := fillIn(tok, p.text("background")); ok {
		attrs = append(attrs, mygostyle.Background(color))
	}
	if radius, ok := containerRadius(p); ok {
		attrs = append(attrs, mygostyle.Radius(radius), mygostyle.Overflow(mygostyle.Clip))
	}
	if p.on("border") {
		attrs = append(attrs, mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Text.Alpha(0.08)))
	}
	return attrs
}

func containerSizeAttrs(p props, at place, items []any) []mygostyle.Attr {
	if ignorePositionalZeroBoxSize(p, items) {
		return nil
	}
	var attrs []mygostyle.Attr
	if w, ok := widthAttr(p.value("width")); ok {
		attrs = append(attrs, w)
		if !at.tableCell {
			attrs = append(attrs, mygostyle.MaxWidth(mygostyle.Percent(100)))
		}
	}
	if h, ok := heightAttr(p.value("height")); ok {
		attrs = append(attrs, h)
	}
	return attrs
}

func hasExplicitWidth(p props, items []any) bool {
	if ignorePositionalZeroBoxSize(p, items) {
		return false
	}
	_, ok := parseLength(p.value("width"))
	return ok
}

func hasPositiveFlex(p props) bool {
	grow, ok := p.number("flex")
	return ok && grow > 0
}

func isFlexShareCol(p props, items []any) bool {
	return hasPositiveFlex(p) && !hasExplicitWidth(p, items) &&
		!containsInteractiveField(items) && !containsWide(items) && !containsControl(items)
}

func rowAutoWrapsFlexCols(p props, at place, items []any) bool {
	if _, set := p.value("wrap").(bool); set || hasExplicitWidth(p, items) || at.tableCell {
		return false
	}
	for _, item := range items {
		e, ok := item.(*openuilang.Element)
		if !ok || e == nil || e.Type != "Col" {
			continue
		}
		cp := props{e.Props}
		if isFlexShareCol(cp, flatten(cp.value("children"), nil)) {
			return true
		}
	}
	return false
}

func colStyleAttr(tok *portrait.Tokens, e *openuilang.Element, p props, at place) mygostyle.Attr {
	items := flatten(p.value("children"), nil)
	var attrs []mygostyle.Attr
	if at.row && isTitleBlock(e) {
		attrs = append(attrs, mygostyle.MaxWidth(mygostyle.Percent(100)), arrangeAttr(p))
	} else {
		attrs = append(attrs, flexAttr(p))
	}
	attrs = append(attrs, containerSurfaceAttrs(tok, p)...)
	attrs = append(attrs, containerSizeAttrs(p, at, items)...)
	if !at.tableCell {
		attrs = append(attrs, mygostyle.MaxWidth(mygostyle.Percent(100)))
	}
	if hasPositiveFlex(p) {
		attrs = append(attrs, boxFlexAttrs(p, at, items)...)
		if at.row && !at.tableCell && at.colShareWrap && isFlexShareCol(p, items) {
			attrs = append(attrs, mygostyle.Basis(rowShare))
		}
	} else if !hasExplicitWidth(p, items) {
		attrs = append(attrs, colRowShareAttrs(at, p.value("children"))...)
	}
	return mygostyle.Of(attrs...)
}

func rowStyleAttr(tok *portrait.Tokens, p props, at place) mygostyle.Attr {
	gap := p.space("gap", innerGap)
	items := flatten(p.value("children"), nil)
	attrs := []mygostyle.Attr{flexAttr(p), mygostyle.Gap(gap)}
	if p.text("align") == "" {
		attrs = append(attrs, mygostyle.Align(mygostyle.Center))
	}
	if shouldAutoWrapRow(p, items) || rowAutoWrapsFlexCols(p, at, items) {
		attrs = append(attrs, mygostyle.Wrap(true))
	}
	attrs = append(attrs, containerSurfaceAttrs(tok, p)...)
	attrs = append(attrs, containerSizeAttrs(p, at, items)...)
	if hasPositiveFlex(p) {
		attrs = append(attrs, boxFlexAttrs(p, at, items)...)
	}
	return mygostyle.Of(attrs...)
}

func cardStyleAttr(tok *portrait.Tokens, p props, at place, as treatment) mygostyle.Attr {
	g := portrait.GenUI
	items := flatten(p.value("children"), nil)
	attrs := []mygostyle.Attr{
		flexAttr(p),
		mygostyle.Padding(p.space("padding", g.CardPadding)),
	}
	if radius, ok := containerRadius(p); ok {
		attrs = append(attrs, mygostyle.Radius(radius), mygostyle.Overflow(mygostyle.Clip))
	} else {
		attrs = append(attrs, mygostyle.Radius(g.CardRadius))
	}
	attrs = append(attrs, containerSizeAttrs(p, at, items)...)
	hasFlex := hasPositiveFlex(p)
	hasWidth := hasExplicitWidth(p, items)
	if hasFlex {
		attrs = append(attrs, boxFlexAttrs(p, at, items)...)
		if at.row {
			attrs = append(attrs, mygostyle.AlignSelf(mygostyle.Stretch))
			if !at.tableCell {
				attrs = append(attrs, mygostyle.MaxWidth(mygostyle.Percent(100)))
			}
		}
	} else if at.row {
		if hasWidth {
			attrs = append(attrs, mygostyle.AlignSelf(mygostyle.Stretch))
		} else {
			attrs = append(attrs, mygostyle.Grow(1), mygostyle.Basis(rowShare), mygostyle.AlignSelf(mygostyle.Stretch))
		}
	} else if as.fill {
		attrs = append(attrs, mygostyle.Grow(1))
	}
	borderVal, hasBorder := p.value("border").(bool)
	if p.text("variant") == "soft" {
		attrs = append(attrs, mygostyle.Background(tok.Colors.Paper))
		if !hasBorder || borderVal {
			attrs = append(attrs, mygostyle.BorderWidth(portrait.Hairline), mygostyle.BorderColor(tok.Colors.Line))
		}
	} else if hasBorder && !borderVal {
		attrs = append(attrs, ui.GradientFill(nil), mygostyle.Background(tok.GenUI.Card.From), mygostyle.BorderWidth(0))
	} else {
		attrs = append(attrs, tok.GenUI.Card.Attr())
		if hasBorder && borderVal {
			attrs = append(attrs, mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Text.Alpha(0.08)))
		}
	}
	if color, ok := fillIn(tok, p.text("background")); ok {
		attrs = append(attrs, ui.GradientFill(nil), mygostyle.Background(color))
	}
	return mygostyle.Of(attrs...)
}

func formStyleAttr(tok *portrait.Tokens, p props, at place) mygostyle.Attr {
	items := flatten(p.value("children"), nil)
	attrs := []mygostyle.Attr{mygostyle.MinWidth(0), mygostyle.Align(mygostyle.Stretch)}
	if a, ok := crossAlign[p.text("align")]; ok {
		attrs = append(attrs, mygostyle.Align(a))
	}
	attrs = append(attrs, containerSurfaceAttrs(tok, p)...)
	attrs = append(attrs, containerSizeAttrs(p, at, items)...)
	hasFlex := hasPositiveFlex(p)
	hasWidth := hasExplicitWidth(p, items)
	if hasFlex {
		attrs = append(attrs, boxFlexAttrs(p, at, items)...)
		if !at.row && !hasWidth {
			attrs = append(attrs, mygostyle.AlignSelf(mygostyle.Stretch), mygostyle.Width(mygostyle.Percent(100)))
		}
	} else if at.row {
		if !hasWidth {
			if at.tableCell {
				attrs = append(attrs, mygostyle.Grow(1), mygostyle.Basis(rowShare), mygostyle.MaxWidth(mygostyle.Percent(100)))
			} else {
				attrs = append(attrs, mygostyle.Grow(1), mygostyle.Basis(rowShare), mygostyle.MinWidth(rowFieldMinWidth), mygostyle.MaxWidth(mygostyle.Percent(100)))
			}
		}
	} else if !hasWidth {
		attrs = append(attrs, mygostyle.AlignSelf(mygostyle.Stretch), mygostyle.Width(mygostyle.Percent(100)))
	}
	return mygostyle.Of(attrs...)
}

func (r *Reading) state(path string) *componentState {
	state := r.states[path]
	if state == nil {
		state = &componentState{}
		r.states[path] = state
	}
	return state
}

func elemProps(v any) (*openuilang.Element, props) {
	e, _ := v.(*openuilang.Element)
	if e == nil {
		return nil, props{}
	}
	return e, props{e.Props}
}

func (r *Reading) elementSlot(k slotKey, slot *slotState, depth int, at place, as treatment) {
	c := ui.Current()
	path := k.path
	initEl, initP := elemProps(slot.val.Peek())
	if initEl == nil {
		return
	}
	switch initEl.Type {
	case "Col":
		inner := at
		inner.row, inner.nested = false, true
		tier := float32(sectionGap)
		if at.nested || at.compact {
			tier = groupGap
		}
		col := ui.Column().Key(path).Ref(&r.state(path).frame).Style(mygostyle.Dynamic(func() mygostyle.Attr {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return mygostyle.Attr{}
			}
			return colStyleAttr(portrait.TokensOf(c), e, p, at)
		}))
		col.Children(func() {
			r.spanSlots(slot, depth, inner,
				func() float32 {
					_, p := elemProps(slot.val.Get())
					return p.space("gap", tier)
				},
				func() bool {
					_, p := elemProps(slot.val.Get())
					_, gapped := p.number("gap")
					return !gapped
				},
				treatment{},
			)
		})
	case "Row":
		inner := at
		inner.row, inner.tight = true, true
		inner.colShareWrap = rowAutoWrapsFlexCols(initP, at, flatten(initP.value("children"), nil))
		row := ui.Row().Key(path).Ref(&r.state(path).frame).Style(mygostyle.Dynamic(func() mygostyle.Attr {
			_, p := elemProps(slot.val.Get())
			return rowStyleAttr(portrait.TokensOf(c), p, at)
		}))
		r.rowChildrenSlots(row, slot,
			func() float32 { _, p := elemProps(slot.val.Get()); return p.space("gap", innerGap) },
			func() string { _, p := elemProps(slot.val.Get()); return p.text("align") },
			path, depth, inner,
		)
	case "Box":
		inner := at
		isRow := initP.text("direction") == "row"
		inner.row = isRow
		inner.tight = true
		inner.colShareWrap = false
		box := ui.Column()
		if isRow {
			box = ui.Row()
		}
		box.Key(path).Ref(&r.state(path).frame).Style(mygostyle.Dynamic(func() mygostyle.Attr {
			tok := portrait.TokensOf(c)
			_, p := elemProps(slot.val.Get())
			items := flatten(p.value("children"), nil)
			attrs := []mygostyle.Attr{flexAttr(p), mygostyle.Padding(p.space("padding", 0))}
			if !isRow {
				attrs = append(attrs, mygostyle.Align(mygostyle.Stretch))
				if a, ok := crossAlign[p.text("align")]; ok {
					attrs = append(attrs, mygostyle.Align(a))
				}
			}
			if color, ok := fillIn(tok, p.text("background")); ok {
				attrs = append(attrs, mygostyle.Background(color))
			}
			if name, ok := p.value("radius").(string); ok {
				attrs = append(attrs, mygostyle.Radius(radii[name]), mygostyle.Overflow(mygostyle.Clip))
			} else if radius, ok := p.number("radius"); ok {
				attrs = append(attrs, mygostyle.Radius(radius), mygostyle.Overflow(mygostyle.Clip))
			}
			if p.on("border") {
				attrs = append(attrs, mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Text.Alpha(0.08)))
			}
			if !ignorePositionalZeroBoxSize(p, items) {
				if w, ok := widthAttr(p.value("width")); ok {
					attrs = append(attrs, w)
					if !at.tableCell {
						attrs = append(attrs, mygostyle.MaxWidth(mygostyle.Percent(100)))
					}
				}
				if h, ok := heightAttr(p.value("height")); ok {
					attrs = append(attrs, h)
				}
			}
			singleImageInRow := at.row && len(items) == 1 && kind(items[0]) == "Image"
			if singleImageInRow {
				attrs = append(attrs, mygostyle.Width(mygostyle.Percent(33)), mygostyle.MinWidth(120), mygostyle.MaxWidth(200), mygostyle.NoShrink(true))
			} else {
				attrs = append(attrs, boxFlexAttrs(p, at, items)...)
			}
			if isRow {
				attrs = append(attrs, mygostyle.Gap(p.space("gap", 0)))
				if shouldAutoWrapRow(p, items) {
					attrs = append(attrs, mygostyle.Wrap(true))
				}
			}
			return mygostyle.Of(attrs...)
		}))
		if items := flatten(initP.value("children"), nil); at.row && len(items) == 1 && kind(items[0]) == "Image" {
			inner.row = false
		}
		if isRow {
			r.rowChildrenSlots(box, slot,
				func() float32 { _, p := elemProps(slot.val.Get()); return p.space("gap", 0) },
				func() string { _, p := elemProps(slot.val.Get()); return p.text("align") },
				path, depth, inner,
			)
		} else {
			box.Children(func() {
				r.spanSlots(slot, depth, inner,
					func() float32 { _, p := elemProps(slot.val.Get()); return p.space("gap", 0) },
					func() bool { return false },
					treatment{},
				)
			})
		}
	case "Grid":
		inner := at
		inner.row, inner.compact, inner.nested = false, true, true
		grid := ui.Box().Key(path).Ref(&r.state(path).frame)
		var extra []mygostyle.Attr
		if at.row {
			extra = append(extra, mygostyle.Grow(1), mygostyle.Basis(rowShare))
		}
		colsFn := gridFrame(grid, func() props { _, p := elemProps(slot.val.Get()); return p }, extra...)
		grid.Children(func() {
			ui.For(slot.childKeys, func(ck slotKey) slotKey { return ck }, func(ck slotKey) {
				childSlot := r.slots[ck.path]
				if childSlot == nil {
					return
				}
				isOrphan := func() bool {
					return gridOrphan(childSlot.index, len(slot.childKeys.Get()), colsFn(), childSlot.val.Get())
				}
				ui.Show(isOrphan, func() {
					ui.Column().Key(path+"#alone").Style(mygostyle.ColumnSpan(-1), mygostyle.MinWidth(0)).Children(func() {
						r.pieceSlot(ck, depth, inner, treatment{})
					})
				}, func() {
					r.pieceSlot(ck, depth, inner, treatment{fill: true})
				})
			})
		})
	case "Card":
		inner := at.inner()
		inner.compact, inner.nested, inner.card = true, true, true
		card := ui.Column().Key(path).Ref(&r.state(path).frame).Style(mygostyle.Dynamic(func() mygostyle.Attr {
			_, p := elemProps(slot.val.Get())
			return cardStyleAttr(portrait.TokensOf(c), p, at, as)
		}))
		framed := initP.text("variant") != "soft"
		r.jump(card, framed, func() bool {
			return r.surface != nil && r.jumpID != "" && r.surface.jumpTarget(r.jumpID) == slot.val.Peek()
		}).Children(func() {
			r.owners.enter(card)
			r.spanSlots(slot, depth, inner,
				func() float32 { _, p := elemProps(slot.val.Get()); return p.space("gap", groupGap) },
				func() bool { _, p := elemProps(slot.val.Get()); _, gapped := p.number("gap"); return !gapped },
				treatment{},
			)
			if as.footer != nil {
				ui.Column().Key("footer-space").Style(mygostyle.Grow(1)).AccessHidden(true)
				as.footer()
			}
			r.owners.leave()
		})
	case "Source":
		r.sourceSlot(k, slot, depth, at, as)
	case "Form", "Input", "TextArea", "Select", "SegmentedControl", "Slider", "Checkbox", "RadioGroup", "DatePicker", "Timer", "Flashcard", "Celebration", "Button", "IconButton", "Pressable":
		r.controlSlot(k, slot, depth, at)
	case "Popover", "Carousel", "Table", "Chart", "Image", "Icon", "Svg":
		r.mediaSlot(k, slot, depth, at)
	case "List":
		ui.Dynamic(func() {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return
			}
			r.list(p, flatten(p.value("items"), nil), path, depth, at)
		})
	case "ListItem":
		ui.Dynamic(func() {
			e, _ := elemProps(slot.val.Get())
			if e == nil {
				return
			}
			r.list(props{}, []any{e}, path, depth, at)
		})
	case "Text":
		isSimpleText := ui.NewMemo(func() bool {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return false
			}
			text, plain := p.value("text").(string)
			return plain && !inlineMark.MatchString(text)
		})
		ui.Show(isSimpleText.Get, func() {
			textEl := ui.Text(func() string {
				_, p := elemProps(slot.val.Get())
				return p.text("text")
			}).Key(path).Style(mygostyle.Dynamic(func() mygostyle.Attr {
				tok := portrait.TokensOf(c)
				_, p := elemProps(slot.val.Get())
				sub := as.subtitle
				if as.subtitleFn != nil {
					sub = as.subtitleFn()
				}
				st := r.textStyle(at, tok, p, sub)
				attrs := []mygostyle.Attr{st.attr(), mygostyle.LineHeight(st.line)}
				if st.whole {
					attrs = append(attrs, mygostyle.NoWrap(true))
				} else {
					attrs = append(attrs, mygostyle.MinWidth(0), mygostyle.Wrap(true))
				}
				if st.lines > 0 {
					attrs = append(attrs, mygostyle.MaxLines(st.lines))
				}
				return mygostyle.Of(attrs...)
			}))
			r.selectable(textEl, at.pressable)
		}, func() {
			ui.Dynamic(func() {
				e, p := elemProps(slot.val.Get())
				if e == nil {
					return
				}
				r.leafElement(e, p, path, depth, at, as)
			})
		})
	default:
		ui.Dynamic(func() {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return
			}
			r.leafElement(e, p, path, depth, at, as)
		})
	}
}

func (r *Reading) sourceSlot(k slotKey, slot *slotState, depth int, at place, as treatment) {
	c := ui.Current()
	path := k.path
	initEl, initP := elemProps(slot.val.Peek())
	if initEl == nil {
		return
	}
	items := flatten(initP.value("children"), nil)
	if at.tableCell {
		if at.row {
			ui.Show(func() bool { return len(slot.childKeys.Get()) > 1 }, func() {
				ui.Column().Key(path).Style(mygostyle.MinWidth(0)).Children(func() {
					inner := at
					inner.row = false
					r.spanSlots(slot, depth, inner, func() float32 { return tightGap }, func() bool { return false }, treatment{})
				})
			}, func() {
				r.spanSlots(slot, depth, at, func() float32 { return tightGap }, func() bool { return false }, treatment{})
			})
			return
		}
		r.spanSlots(slot, depth, at, func() float32 { return tightGap }, func() bool { return false }, treatment{})
		return
	}
	directCard := !at.card && len(items) == 1 && kind(items[0]) == "Card"
	nodeFor := func(e *openuilang.Element, p props) Node {
		n := Node{ID: path}
		if e != nil && r.surface != nil {
			n.ComponentID = r.surface.owners[e]
		}
		for _, id := range flatten(p.value("sources"), nil) {
			if text, ok := id.(string); ok {
				n.Sources = append(n.Sources, text)
			}
		}
		kids := flatten(p.value("children"), nil)
		direct := !at.card && len(kids) == 1 && kind(kids[0]) == "Card"
		n.Framed = at.card || direct || sourceFramed(r.Sources != nil && len(n.Sources) > 0, at.card, direct, kids)
		n.Gutter = !at.row && !at.card && !at.tight && !at.compact
		return n
	}
	nodeEq := func(a, b Node) bool {
		return a.ID == b.ID && a.ComponentID == b.ComponentID && a.Framed == b.Framed && a.Gutter == b.Gutter && slices.Equal(a.Sources, b.Sources)
	}
	nodeMemo := ui.NewMemoFunc(func() Node {
		e, p := elemProps(slot.val.Get())
		return nodeFor(e, p)
	}, nodeEq)
	n := nodeFor(initEl, initP)
	hasFooter := r.Sources != nil && len(n.Sources) > 0
	container := ui.Column().Key(path).Ref(&r.state(path).frame).Style(mygostyle.MinWidth(0))
	frameMemo := ui.NewMemo(func() bool {
		e, p := elemProps(slot.val.Get())
		if e == nil {
			return false
		}
		kids := flatten(p.value("children"), nil)
		direct := !at.card && len(kids) == 1 && kind(kids[0]) == "Card"
		sources := flatten(p.value("sources"), nil)
		return sourceFramed(r.Sources != nil && len(sources) > 0, at.card, direct, kids)
	})
	container.Style(mygostyle.Dynamic(func() mygostyle.Attr {
		if !frameMemo.Get() {
			if hasFooter {
				return mygostyle.Gap(tightGap)
			}
			return mygostyle.Attr{}
		}
		g := portrait.GenUI
		return mygostyle.Of(
			mygostyle.Padding(g.CardPadding), mygostyle.Radius(g.CardRadius),
			portrait.TokensOf(c).GenUI.Card.Attr(),
		)
	}))
	frame := r.jump(container, frameMemo.Peek(), func() bool {
		return r.surface != nil && r.jumpID != "" && r.surface.jumpTarget(r.jumpID) == slot.val.Peek()
	})
	fill := as.fill
	if at.row && (wide(initP.value("children")) || containsWide(initP.value("children"))) {
		frame.Style(mygostyle.Grow(1), mygostyle.Basis(rowShare), mygostyle.AlignSelf(mygostyle.Stretch))
		fill = true
	} else if at.row {
		frame.Style(mygostyle.Dynamic(func() mygostyle.Attr {
			_, p := elemProps(slot.val.Get())
			if wide(p.value("children")) || containsWide(p.value("children")) {
				return mygostyle.Of(mygostyle.Grow(1), mygostyle.Basis(rowShare), mygostyle.AlignSelf(mygostyle.Stretch))
			}
			if containsStretchField(p.value("children")) {
				return rowFieldLayoutAttr(at)
			}
			return mygostyle.Attr{}
		}))
	}
	frame.Children(func() {
		footer := func() {
			if !hasFooter {
				return
			}
			owner := r.owners.owner()
			if !owner.Valid() {
				owner = frame
			}
			ui.Dynamic(func() {
				cur := nodeMemo.Get()
				if r.Sources == nil || len(cur.Sources) == 0 {
					return
				}
				r.owners.enter(owner)
				defer r.owners.leave()
				r.Sources(cur)
			})
		}
		if directCard && hasFooter {
			inner := at
			inner.row = false
			ui.For(slot.childKeys, func(ck slotKey) slotKey { return ck }, func(ck slotKey) {
				r.pieceSlot(ck, depth, inner, treatment{fill: fill, footer: footer})
			})
			return
		}
		tier := float32(sectionGap)
		if at.nested || at.compact {
			tier = groupGap
		}
		inner := at
		inner.row = false
		r.spanSlots(slot, depth, inner, func() float32 { return tier }, func() bool { return true }, treatment{fill: fill})
		if hasFooter && frameMemo.Peek() {
			ui.Column().Key("footer-space").Style(mygostyle.Grow(1)).AccessHidden(true)
		}
		footer()
	})
}

func (r *Reading) leafElement(e *openuilang.Element, p props, path string, depth int, at place, as treatment) {
	c := ui.Current()
	tok := portrait.TokensOf(c)
	sub := as.subtitle
	if as.subtitleFn != nil {
		sub = as.subtitleFn()
	}
	switch e.Type {
	case "Divider":
		ui.Column().Key(path).Style(mygostyle.Height(1), mygostyle.NoShrink(true), mygostyle.Background(mygostyle.Palette.Text.Alpha(0.08))).Role(ui.RoleSeparator)
	case "Spacer":
		ui.Column().Key(path).Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0)).AccessHidden(true)
	case "Title":
		size, line, tracking := r.fonts.Title(p.text("size"), at.compact)
		color := mygostyle.Palette.Text
		if named, ok := inkIn(tok, p.text("color")); ok {
			color = named
		}
		title := ui.Text(p.text("text")).Key(path).Style(
			mygostyle.Font(portrait.FontSans), mygostyle.FontSize(size), mygostyle.FontWeight(600),
			mygostyle.LineHeight(line), mygostyle.LetterSpacing(tracking),
			mygostyle.TextColor(color), mygostyle.Balance(true),
		).Role(ui.RoleHeading)
		if at.row {
			title.Style(mygostyle.MaxWidth(mygostyle.Percent(100)))
		} else {
			title.Style(mygostyle.MinWidth(0))
		}
		r.selectable(title, at.pressable)
	case "Text":
		st := r.textStyle(at, tok, p, sub)
		run, inline := p.value("text").([]any)
		if !inline {
			r.prose(p.text("text"), st, at.pressable)
			return
		}
		ui.Row().Key(path).Style(mygostyle.Wrap(true), mygostyle.GapX(3), mygostyle.Align(mygostyle.Center), mygostyle.MinWidth(0)).Children(func() {
			for i, part := range flatten(run, nil) {
				partPath := path + "/" + strconv.Itoa(i)
				if _, ok := part.(*openuilang.Element); ok {
					inner := at.inner()
					inner.compact, inner.row = true, true
					r.piece(part, partPath, depth, inner, treatment{})
					continue
				}
				text := (props{}).show(part)
				if text = strings.TrimSpace(text); text != "" {
					r.prose(text, st, at.pressable)
				}
			}
		})
	case "Caption":
		st := textStyle{size: r.fonts.Caption, line: 1.6, color: mygostyle.Palette.TextMuted, weight: 400}
		if sub {
			st.size, st.line = r.fonts.Label, r.fonts.SubtitleHeight/r.fonts.Label
		}
		if named, ok := inkIn(tok, p.text("color")); ok {
			st.color = named
		}
		r.prose(p.text("text"), st, at.pressable)
	case "Label":
		r.prose(p.text("text"), textStyle{size: r.fonts.Label, line: 1.4, color: mygostyle.Palette.Text, weight: 500}, at.pressable)
	case "Badge":
		color, tint := mygostyle.Palette.Text, mygostyle.Palette.Text.Alpha(0.06)
		if name := p.text("color"); name != "" && name != "neutral" && name != "info" {
			color, _ = inkIn(tok, name)
			tint, _ = fillIn(tok, name)
		}
		pill := ui.Row().Key(path).Style(
			mygostyle.Gap(5), mygostyle.Padding(3*r.fonts.Scale, 10), mygostyle.MinHeight(r.fonts.BadgeHeight),
			mygostyle.Radius(999), mygostyle.Background(tint), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true),
		)
		if !at.row {
			pill.Style(mygostyle.AlignSelf(mygostyle.Start))
		}
		pill.Children(func() {
			r.glyph(p.text("icon"), r.fonts.Field, color)
			ui.Text(p.text("text")).Style(
				mygostyle.Font(portrait.FontSans), mygostyle.FontSize(r.fonts.Label),
				mygostyle.FontWeight(500), mygostyle.FixedLineHeight(r.fonts.SubtitleHeight), mygostyle.TextColor(color),
			)
		})
	case "Link":
		address := p.text("url")
		if parsed, err := url.Parse(address); err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https" || parsed.Scheme == "mailto") {
			ui.Link(p.text("text"), address).Key(path).Style(mygostyle.FontSize(r.bodySize(at)))
		} else {
			r.prose(p.text("text"), textStyle{size: r.bodySize(at), line: 1.55, color: mygostyle.Palette.Text}, at.pressable)
		}
	case "Markdown":
		ui.Column().Key(path).Style(mygostyle.MinWidth(0)).Children(func() { r.markdown(p.text("text"), &readOnlyMarkdown) })
	case "Quote":
		ui.Row().Key(path).Style(
			mygostyle.MinWidth(0), mygostyle.Align(mygostyle.Stretch), mygostyle.Overflow(mygostyle.Clip),
			mygostyle.Background(mygostyle.Palette.Text.Alpha(0.04)), mygostyle.Radius(0, 12, 12, 0),
		).Children(func() {
			ui.Column().Style(mygostyle.Width(3), mygostyle.NoShrink(true), mygostyle.Background(mygostyle.Palette.Text)).AccessHidden(true)
			ui.Column().Style(mygostyle.Gap(4), mygostyle.Padding(14, 16), mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0)).Children(func() {
				r.prose(p.text("text"), textStyle{size: r.fonts.Regular, line: 1.6, color: mygostyle.Palette.Text}, at.pressable)
				if cite := p.text("cite"); cite != "" {
					r.prose(cite, textStyle{size: r.fonts.Label, line: 1.5, color: mygostyle.Palette.TextMuted}, at.pressable)
				}
			})
		})
	case "Code":
		name := "Code"
		if language := p.text("language"); language != "" {
			name = language + " code"
		}
		ui.Column().Key(path).Style(
			mygostyle.Radius(12), mygostyle.Overflow(mygostyle.Clip),
			mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Text.Alpha(0.08)),
			mygostyle.Background(mygostyle.Palette.Text.Alpha(0.04)), mygostyle.MinWidth(0),
		).Role(ui.RoleGroup).Label(name).Children(func() {
			if language := p.text("language"); language != "" {
				ui.Row().Style(mygostyle.Padding(6, 14)).Children(func() {
					ui.Text(language).Style(mygostyle.FontSize(r.fonts.Caption), mygostyle.TextColor(mygostyle.Palette.TextMuted)).AccessHidden(true)
				})
				ui.Column().Style(mygostyle.Height(1), mygostyle.NoShrink(true), mygostyle.Background(mygostyle.Palette.Text.Alpha(0.08))).AccessHidden(true)
			}
			ui.Column().Style(mygostyle.Padding(14, 16), mygostyle.MinWidth(0)).Children(func() {
				ui.Text(p.text("code")).Style(mygostyle.Font(portrait.FontMono), mygostyle.FontSize(r.fonts.Style(portrait.Type.Code).Size), mygostyle.LineHeight(1.6), mygostyle.MinWidth(0)).Selectable()
			})
		})
	default:
		ui.Textf("“%s” is not a component this app can show.", e.Type).Key(path).Role(ui.RoleAlert)
	}
}

func (r *Reading) elementStatic(e *openuilang.Element, path string, depth int, at place, as treatment) {
	p := props{e.Props}
	switch e.Type {
	case "Col":
		c := ui.Current()
		inner := at
		inner.row, inner.nested = false, true
		tier := float32(sectionGap)
		if at.nested || at.compact {
			tier = groupGap
		}
		_, gapped := p.number("gap")
		col := ui.Column().Key(path).Style(mygostyle.Dynamic(func() mygostyle.Attr {
			return colStyleAttr(portrait.TokensOf(c), e, p, at)
		}))
		col.Children(func() { r.stack(p.value("children"), path, depth, inner, p.space("gap", tier), !gapped) })
	case "Row":
		c := ui.Current()
		inner := at
		inner.row, inner.tight = true, true
		items := flatten(p.value("children"), nil)
		inner.colShareWrap = rowAutoWrapsFlexCols(p, at, items)
		gap := p.space("gap", innerGap)
		row := ui.Row().Key(path).Style(mygostyle.Dynamic(func() mygostyle.Attr {
			return rowStyleAttr(portrait.TokensOf(c), p, at)
		}))
		row.Children(func() {
			leading := openingLength(items)
			if leading > 0 {
				head := ui.Row().Key(path+"#opening").Style(mygostyle.Gap(gap), mygostyle.MaxWidth(mygostyle.Percent(100)))
				if a, ok := crossAlign[p.text("align")]; ok {
					head.Style(mygostyle.Align(a))
				}
				head.Children(func() { r.span(items, 0, leading, path, depth, inner, 0, false, treatment{}) })
			}
			r.span(items, leading, len(items), path, depth, inner, 0, false, treatment{})
		})
	case "Box":
		c := ui.Current()
		tok := portrait.TokensOf(c)
		inner := at
		isRow := p.text("direction") == "row"
		inner.row = isRow
		inner.colShareWrap = false
		box := ui.Column()
		if isRow {
			box = ui.Row()
		}
		box.Key(path).Style(flexAttr(p), mygostyle.Padding(p.space("padding", 0)))
		if !isRow {
			box.Style(mygostyle.Align(mygostyle.Stretch))
			if a, ok := crossAlign[p.text("align")]; ok {
				box.Style(mygostyle.Align(a))
			}
		}
		if color, ok := fillIn(tok, p.text("background")); ok {
			box.Style(mygostyle.Background(color))
		}
		if name, ok := p.value("radius").(string); ok {
			box.Style(mygostyle.Radius(radii[name]), mygostyle.Overflow(mygostyle.Clip))
		} else if radius, ok := p.number("radius"); ok {
			box.Style(mygostyle.Radius(radius), mygostyle.Overflow(mygostyle.Clip))
		}
		if p.on("border") {
			box.Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Text.Alpha(0.08)))
		}
		items := flatten(p.value("children"), nil)
		if !ignorePositionalZeroBoxSize(p, items) {
			if w, ok := widthAttr(p.value("width")); ok {
				box.Style(w)
				if !at.tableCell {
					box.Style(mygostyle.MaxWidth(mygostyle.Percent(100)))
				}
			}
			if h, ok := heightAttr(p.value("height")); ok {
				box.Style(h)
			}
		}
		singleImageInRow := at.row && len(items) == 1 && kind(items[0]) == "Image"
		if singleImageInRow {
			box.Style(mygostyle.Width(mygostyle.Percent(33)), mygostyle.MinWidth(120), mygostyle.MaxWidth(200), mygostyle.NoShrink(true))
			inner.row = false
		} else if attrs := boxFlexAttrs(p, at, items); len(attrs) > 0 {
			box.Style(attrs...)
		}
		gap := p.space("gap", 0)
		if isRow {
			box.Style(mygostyle.Gap(gap))
			if shouldAutoWrapRow(p, items) {
				box.Style(mygostyle.Wrap(true))
			}
			box.Children(func() {
				leading := openingLength(items)
				if leading > 0 {
					head := ui.Row().Key(path+"#opening").Style(mygostyle.Gap(gap), mygostyle.MaxWidth(mygostyle.Percent(100)))
					if a, ok := crossAlign[p.text("align")]; ok {
						head.Style(mygostyle.Align(a))
					}
					head.Children(func() { r.span(items, 0, leading, path, depth, inner, 0, false, treatment{}) })
				}
				r.span(items, leading, len(items), path, depth, inner, 0, false, treatment{})
			})
		} else {
			box.Children(func() { r.stack(items, path, depth, inner, gap, false) })
		}
	case "Grid":
		inner := at
		inner.row, inner.compact, inner.nested = false, true, true
		grid := ui.Box().Key(path)
		var extra []mygostyle.Attr
		if at.row {
			extra = append(extra, mygostyle.Grow(1), mygostyle.Basis(rowShare))
		} else {
			extra = append(extra, mygostyle.AlignSelf(mygostyle.Stretch))
		}
		colsFn := gridFrame(grid, func() props { return p }, extra...)
		items := flatten(p.value("children"), nil)
		grid.Children(func() {
			for i, item := range items {
				itemPath := path + "/" + strconv.Itoa(i)
				if i == len(items)-1 && grouping(item) {
					ui.Show(func() bool { return gridOrphan(i, len(items), colsFn(), item) }, func() {
						ui.Column().Key(itemPath+"#alone").Style(mygostyle.ColumnSpan(-1), mygostyle.MinWidth(0)).Children(func() {
							ui.Dynamic(func() { r.piece(item, itemPath, depth, inner, treatment{}) })
						})
					}, func() {
						ui.Dynamic(func() { r.piece(item, itemPath, depth, inner, treatment{fill: true}) })
					})
					continue
				}
				r.piece(item, itemPath, depth, inner, treatment{fill: true})
			}
		})
	case "Card":
		c := ui.Current()
		inner := at.inner()
		inner.compact, inner.nested, inner.card = true, true, true
		_, gapped := p.number("gap")
		card := ui.Column().Key(path).Style(mygostyle.Dynamic(func() mygostyle.Attr {
			return cardStyleAttr(portrait.TokensOf(c), p, at, as)
		}))
		r.jump(card, p.text("variant") != "soft", func() bool {
			return r.surface != nil && r.jumpID != "" && r.surface.jumpTarget(r.jumpID) == e
		}).Children(func() {
			r.owners.enter(card)
			r.stack(p.value("children"), path, depth, inner, p.space("gap", groupGap), !gapped)
			if as.footer != nil {
				ui.Column().Key("footer-space").Style(mygostyle.Grow(1)).AccessHidden(true)
				as.footer()
			}
			r.owners.leave()
		})
	case "List":
		r.list(p, flatten(p.value("items"), nil), path, depth, at)
	case "ListItem":
		r.list(props{}, []any{e}, path, depth, at)
	case "Source":
		if at.tableCell {
			items := flatten(p.value("children"), nil)
			if at.row && len(items) > 1 {
				ui.Column().Key(path).Style(mygostyle.MinWidth(0)).Children(func() {
					inner := at
					inner.row = false
					r.stack(items, path, depth, inner, tightGap, false)
				})
				return
			}
			r.stack(items, path, depth, at, tightGap, false)
			return
		}
		r.sourceStatic(e, p, path, depth, at, as)
	default:
		if r.mediaStatic(e, p, path, depth, at) || r.controlStatic(e, p, path, depth, at) {
			return
		}
		r.leafElement(e, p, path, depth, at, as)
	}
}

func (r *Reading) sourceStatic(e *openuilang.Element, p props, path string, depth int, at place, as treatment) {
	items := flatten(p.value("children"), nil)
	n := Node{ID: path}
	if r.surface != nil {
		n.ComponentID = r.surface.owners[e]
	}
	for _, id := range flatten(p.value("sources"), nil) {
		if text, ok := id.(string); ok {
			n.Sources = append(n.Sources, text)
		}
	}
	direct := !at.card && len(items) == 1 && kind(items[0]) == "Card"
	n.Framed = at.card || direct || sourceFramed(r.Sources != nil && len(n.Sources) > 0, at.card, direct, items)
	n.Gutter = !at.row && !at.card && !at.tight && !at.compact
	hasFooter := r.Sources != nil && len(n.Sources) > 0
	container := ui.Column().Key(path).Ref(&r.state(path).frame).Style(mygostyle.MinWidth(0))
	framed := sourceFramed(hasFooter, at.card, direct, items)
	if framed {
		g := portrait.GenUI
		container.Style(
			mygostyle.Padding(g.CardPadding), mygostyle.Radius(g.CardRadius),
			portrait.SurfaceStyle(func(tok *portrait.Tokens) portrait.Surface { return tok.GenUI.Card }),
		)
	} else if hasFooter {
		container.Style(mygostyle.Gap(tightGap))
	}
	frame := r.jump(container, framed, func() bool {
		return r.surface != nil && r.jumpID != "" && r.surface.jumpTarget(r.jumpID) == e
	})
	fill := as.fill
	if at.row && (wide(p.value("children")) || containsWide(p.value("children"))) {
		frame.Style(mygostyle.Grow(1), mygostyle.Basis(rowShare), mygostyle.AlignSelf(mygostyle.Stretch))
		fill = true
	} else if at.row && containsStretchField(p.value("children")) {
		frame.Style(rowFieldLayoutAttr(at))
	}
	frame.Children(func() {
		footer := func() {
			if !hasFooter {
				return
			}
			owner := frame
			if at.card || direct {
				if card := r.owners.owner(); card.Valid() {
					owner = card
				}
			}
			r.owners.enter(owner)
			defer r.owners.leave()
			r.Sources(n)
		}
		if direct && hasFooter {
			inner := at
			inner.row = false
			r.piece(items[0], path+"/0", depth, inner, treatment{fill: fill, footer: footer})
			return
		}
		tier := float32(sectionGap)
		if at.nested || at.compact {
			tier = groupGap
		}
		inner := at
		inner.row = false
		r.span(items, 0, len(items), path, depth, inner, tier, true, treatment{fill: fill})
		if hasFooter && framed {
			ui.Column().Key("footer-space").Style(mygostyle.Grow(1)).AccessHidden(true)
		}
		footer()
	})
}

func parseLength(value any) (mygostyle.Length, bool) {
	switch v := value.(type) {
	case float64:
		if v >= 0 {
			return mygostyle.Px(float32(min(v, 4096))), true
		}
	case string:
		v = strings.TrimSpace(v)
		if share, err := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 32); err == nil && share >= 0 && strings.HasSuffix(v, "%") {
			return mygostyle.Percent(float32(min(share, 100))), true
		} else if size, err := strconv.ParseFloat(strings.TrimSuffix(v, "px"), 32); err == nil && size >= 0 {
			return mygostyle.Px(float32(min(size, 4096))), true
		}
	}
	var zero mygostyle.Length
	return zero, false
}

func widthAttr(value any) (mygostyle.Attr, bool) {
	if l, ok := parseLength(value); ok {
		return mygostyle.Width(l), true
	}
	return mygostyle.Attr{}, false
}

func heightAttr(value any) (mygostyle.Attr, bool) {
	if l, ok := parseLength(value); ok {
		return mygostyle.Height(l), true
	}
	return mygostyle.Attr{}, false
}

type textStyle struct {
	size, line     float32
	color          mygostyle.Color
	weight, lines  int
	italic, struck bool
	whole          bool
	features       string
}

var inlineMark = regexp.MustCompile("\\*\\*([^*\n]+)\\*\\*|__([^_\n]+)__|\\*([^*\n]+)\\*|`([^`\n]+)`|~~([^~\n]+)~~|\\[([^\\]\n]+)\\]\\(((?:[^()\\s]|\\([^()\\s]*\\))+)\\)")

func (s textStyle) attr() mygostyle.Attr {
	attrs := []mygostyle.Attr{
		mygostyle.Font(portrait.FontSans),
		mygostyle.FontSize(s.size),
		mygostyle.TextColor(s.color),
	}
	if s.weight > 0 {
		attrs = append(attrs, mygostyle.FontWeight(mygostyle.Weight(s.weight)))
	}
	if s.italic {
		attrs = append(attrs, mygostyle.Italic(true))
	}
	if s.struck {
		attrs = append(attrs, mygostyle.Strikethrough(true))
	}
	if s.features != "" {
		attrs = append(attrs, mygostyle.FontFeatures(s.features))
	}
	return mygostyle.Of(attrs...)
}

func (s textStyle) apply(text ui.Element) ui.Element {
	return text.Style(s.attr())
}

func (r *Reading) prose(content string, st textStyle, pressable int) {
	marks := inlineMark.FindAllStringSubmatchIndex(content, -1)
	block := func(text ui.Element) {
		attrs := []mygostyle.Attr{mygostyle.LineHeight(st.line)}
		if st.whole {
			attrs = append(attrs, mygostyle.NoWrap(true))
		} else {
			attrs = append(attrs, mygostyle.MinWidth(0), mygostyle.Wrap(true))
		}
		if st.lines > 0 {
			attrs = append(attrs, mygostyle.MaxLines(st.lines))
		}
		text.Style(attrs...)
		r.selectable(text, pressable)
	}
	if len(marks) == 0 {
		block(st.apply(ui.Text(content)))
		return
	}
	paragraph := st.apply(ui.RichText(func() {}))
	block(paragraph)
	paragraph.Children(func() {
		at := 0
		for i, m := range marks {
			if m[0] > at {
				st.apply(ui.Text(content[at:m[0]]).Key("t" + strconv.Itoa(i)))
			}
			at = m[1]
			part := func(group int) (string, bool) {
				if m[2*group] < 0 {
					return "", false
				}
				return content[m[2*group]:m[2*group+1]], true
			}
			key := "m" + strconv.Itoa(i)
			if text, ok := part(1); ok {
				st.apply(ui.Text(text).Key(key)).Style(mygostyle.FontWeight(600))
			} else if text, ok := part(2); ok {
				st.apply(ui.Text(text).Key(key)).Style(mygostyle.FontWeight(600))
			} else if text, ok := part(3); ok {
				st.apply(ui.Text(text).Key(key)).Style(mygostyle.Italic(true))
			} else if text, ok := part(4); ok {
				st.apply(ui.Text(text).Key(key)).Style(mygostyle.Font(portrait.FontMono), mygostyle.FontSize(st.size-r.fonts.Scale), mygostyle.TextBackground(mygostyle.Palette.Text.Alpha(0.06)))
			} else if text, ok := part(5); ok {
				st.apply(ui.Text(text).Key(key)).Style(mygostyle.Strikethrough(true))
			} else if text, ok := part(6); ok {
				address, _ := part(7)
				if parsed, err := url.Parse(address); err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https" || parsed.Scheme == "mailto") {
					ui.Link(text, address).Key(key).Style(mygostyle.FontSize(st.size))
				} else {
					st.apply(ui.Text(text).Key(key))
				}
			}
		}
		if at < len(content) {
			st.apply(ui.Text(content[at:]).Key("tail"))
		}
	})
}

const (
	widestMarkerColumn = 72
	markerFeatures     = "tnum"
)

func breaksLine(r rune) bool {
	switch r {
	case '\u00a0', '\u2007', '\u202f':
		return false
	}
	return unicode.IsSpace(r)
}

func (r *Reading) list(p props, items []any, path string, depth int, at place) {
	markerMeasureStyle := mygostyle.Of(mygostyle.Font(portrait.FontSans), mygostyle.FontSize(r.fonts.Label), mygostyle.FontFeatures(markerFeatures))

	timeline, numbered, bare := p.on("timeline"), p.text("marker") == "number", p.text("marker") == "none"
	widestMarker, longestMarkerWord := float32(0), float32(0)
	for _, item := range items {
		if kind(item) != "ListItem" {
			continue
		}
		label := (props{item.(*openuilang.Element).Props}).text("marker")
		if label == "" {
			continue
		}
		measured := func(text string) float32 {
			width := ui.ShapeText(text, markerMeasureStyle, 0).Width
			return float32(math.Ceil(float64(width)))
		}
		whole := measured(label)
		widestMarker = max(widestMarker, whole)
		if whole <= widestMarkerColumn {
			continue
		}
		for _, word := range strings.FieldsFunc(label, breaksLine) {
			longestMarkerWord = max(longestMarkerWord, measured(word))
		}
	}
	markerColumn := max(min(widestMarker, widestMarkerColumn), longestMarkerWord)
	labelled := markerColumn > 0
	gap := float32(10)
	if timeline {
		gap = 0
	}
	ui.Column().Key(path).Style(mygostyle.Gap(gap), mygostyle.MinWidth(0)).Role(ui.RoleList).Children(func() {
		for i, item := range items {
			last := i == len(items)-1
			itemPath := path + "/" + strconv.Itoa(i)
			label := ""
			if kind(item) == "ListItem" {
				label = (props{item.(*openuilang.Element).Props}).text("marker")
			}
			ui.Row().Key(itemPath+"#row").Style(mygostyle.MinWidth(0), mygostyle.Align(mygostyle.Stretch)).Role(ui.RoleListItem).Children(func() {
				if labelled {
					ui.Column().Key("label").Style(mygostyle.Width(markerColumn), mygostyle.NoShrink(true)).Children(func() {
						ui.Text(label).Style(mygostyle.Font(portrait.FontSans), mygostyle.FontSize(r.fonts.Label), mygostyle.FixedLineHeight(r.fonts.MarkerHeight), mygostyle.TextColor(mygostyle.Palette.TextMuted), mygostyle.FontFeatures(markerFeatures))
					})
					ui.Column().Key("labelgap").Style(mygostyle.Width(12), mygostyle.NoShrink(true))
				}
				switch {
				case timeline:
					ui.Column().Key("rail").Style(mygostyle.Width(9), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center)).AccessHidden(true).Children(func() {
						ui.Column().Key("lead").Style(mygostyle.Height(8), mygostyle.NoShrink(true))
						ui.Column().Key("dot").Style(mygostyle.Width(9), mygostyle.Height(9), mygostyle.NoShrink(true), mygostyle.Radius(5), mygostyle.BorderWidth(2), mygostyle.BorderColor(mygostyle.Palette.Text))
						if !last {
							ui.Column().Key("line").Style(mygostyle.Width(1), mygostyle.Grow(1), mygostyle.Margin(4, 0, 2, 0), mygostyle.Background(mygostyle.Palette.Text.Alpha(0.10)))
						}
					})
					ui.Column().Key("gap").Style(mygostyle.Width(14), mygostyle.NoShrink(true))
				case numbered:
					ui.Column().Key("number").Style(mygostyle.Width(24), mygostyle.Height(24), mygostyle.MinWidth(r.fonts.MarkerHeight), mygostyle.MinHeight(r.fonts.MarkerHeight), mygostyle.NoShrink(true), mygostyle.Radius(12), mygostyle.Background(mygostyle.Palette.Text), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).AccessHidden(true).Children(func() {
						ui.Text(strconv.Itoa(i+1)).Style(mygostyle.FontSize(r.fonts.Label), mygostyle.FontWeight(500), mygostyle.TextColor(mygostyle.Palette.Background), mygostyle.FontFeatures("tnum"))
					})
					ui.Column().Key("gap").Style(mygostyle.Width(12), mygostyle.NoShrink(true))
				case !bare && !labelled:
					ui.Column().Key("bullet").Style(mygostyle.Width(14), mygostyle.Height(24), mygostyle.MinHeight(r.fonts.MarkerHeight), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).AccessHidden(true).Children(func() {
						ui.Column().Style(mygostyle.Width(5), mygostyle.Height(5), mygostyle.Radius(3), mygostyle.Background(mygostyle.Palette.TextMuted))
					})
					ui.Column().Key("gap").Style(mygostyle.Width(8), mygostyle.NoShrink(true))
				}
				body := ui.Column().Key("body").Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0))
				if timeline && !last {
					body.Style(mygostyle.Padding(0, 0, 18, 0))
				}
				body.Children(func() {
					inner := at.inner()
					inner.compact, inner.nested = true, true
					if kind(item) == "ListItem" {
						r.listItem(item.(*openuilang.Element), itemPath, depth, inner)
						return
					}
					r.piece(item, itemPath, depth, inner, treatment{})
				})
			})
		}
	})
}

func (r *Reading) listItem(e *openuilang.Element, path string, depth int, at place) {
	p := props{e.Props}
	description, children := p.text("description"), flatten(p.value("children"), nil)
	weight := 400
	if description != "" || len(children) > 0 {
		weight = 500
	}
	ui.Column().Key(path).Style(mygostyle.Gap(2), mygostyle.MinWidth(0)).Children(func() {
		r.prose(p.text("title"), textStyle{size: r.fonts.Body, line: 1.6, color: mygostyle.Palette.Text, weight: weight}, at.pressable)
		if description != "" {
			r.prose(description, textStyle{size: r.fonts.Field, line: 1.55, color: mygostyle.Palette.TextMuted}, at.pressable)
		}
		if len(children) > 0 {
			ui.Column().Key("children").Style(mygostyle.Padding(6, 0, 0, 0), mygostyle.MinWidth(0)).Children(func() {
				inner := at.inner()
				inner.compact, inner.nested = true, true
				r.stack(children, path, depth, inner, innerGap, false)
			})
		}
	})
}

func gridFrame(grid ui.Element, propsOf func() props, extra ...mygostyle.Attr) func() int {
	gridSize := grid.Size()
	colsMemo := ui.NewMemo(func() int {
		p := propsOf()
		gap := p.space("gap", groupGap)
		columns := 2
		if n, ok := p.number("columns"); ok {
			columns = min(12, max(1, int(n+0.5)))
		}
		least, _ := p.number("minChildWidth")
		least = max(least, 132)
		if width := gridSize.Get().Width; width > 0 {
			columns = max(1, min(columns, int((width+gap)/(least+gap))))
		}
		return columns
	})
	grid.Style(mygostyle.Dynamic(func() mygostyle.Attr {
		gap := propsOf().space("gap", groupGap)
		attrs := []mygostyle.Attr{mygostyle.MinWidth(0), mygostyle.Gap(gap), mygostyle.Columns(mygostyle.Repeat(colsMemo.Get(), mygostyle.Fr(1)))}
		return mygostyle.Of(append(attrs, extra...)...)
	}))
	return colsMemo.Get
}

func gridOrphan(i, n, columns int, item any) bool {
	return columns > 1 && n%columns == 1 && i == n-1 && grouping(item)
}
