package nativegenui

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/workspace"
)

const (
	sourceLocateMissing = iota
	sourceLocateStale
	sourceLocateUnique
	sourceLocateMultiple
	sourceLocateSection
)

const sourceCandidateLimit = 80

type sourceHit struct {
	start, end int
	text       string
}

type sourceLocate struct {
	kind    int
	section workspace.Section
	hits    []sourceHit
}

func (loc sourceLocate) jump(choice int) (int, int) {
	switch loc.kind {
	case sourceLocateUnique:
		if len(loc.hits) == 1 {
			return loc.hits[0].start, loc.hits[0].end
		}
	case sourceLocateMultiple:
		if choice >= 0 && choice < len(loc.hits) {
			return loc.hits[choice].start, loc.hits[choice].end
		}
	}
	return loc.section.Start, loc.section.End
}

func (loc sourceLocate) excerpt(raw string, choice int) string {
	switch loc.kind {
	case sourceLocateUnique:
		if len(loc.hits) == 1 {
			return excerptAround(raw, loc.section, loc.hits[0])
		}
	case sourceLocateMultiple:
		if choice >= 0 && choice < len(loc.hits) {
			return excerptAround(raw, loc.section, loc.hits[choice])
		}
	}
	return sourceExcerpt(raw, loc.section)
}

func locateSource(raw string, ref Reference, section workspace.Section, found bool, needles []string) sourceLocate {
	loc := sourceLocate{section: section}
	if !found {
		loc.kind = sourceLocateMissing
		return loc
	}
	if ref.Hash != "" && !section.UnchangedSince(ref.Hash) {
		loc.kind = sourceLocateStale
		return loc
	}
	hits := locateNeedles(raw, section, needles)
	switch len(hits) {
	case 0:
		loc.kind = sourceLocateSection
	case 1:
		loc.kind = sourceLocateUnique
		loc.hits = hits
	default:
		loc.kind = sourceLocateMultiple
		loc.hits = hits
	}
	return loc
}

func locateNeedles(raw string, section workspace.Section, needles []string) []sourceHit {
	a, b := byteAt(raw, section.Start), byteAt(raw, section.End)
	if a > b || a > len(raw) {
		return nil
	}
	body := raw[a:b]
	needles = rankedNeedles(needles)
	for _, needle := range needles {
		hits := hitsOf(raw, section, body, a, needle)
		if len(hits) == 0 {
			continue
		}
		if len(hits) == 1 {
			return hits
		}
		filtered := filterHits(raw, section, body, a, hits, needles, needle)
		if len(filtered) == 1 {
			return filtered
		}
		if len(filtered) > 1 {
			return filtered
		}
		return hits
	}
	return nil
}

func rankedNeedles(needles []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(needle string) {
		needle = strings.TrimSpace(needle)
		if needle == "" || seen[needle] || !usefulNeedle(needle) {
			return
		}
		seen[needle] = true
		out = append(out, needle)
	}
	for _, needle := range needles {
		add(needle)
		for _, part := range strings.FieldsFunc(needle, func(r rune) bool {
			return r == '。' || r == '；' || r == ';' || r == '\n' || r == '!' || r == '！' || r == '？' || r == '?'
		}) {
			add(part)
		}
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if utf8.RuneCountInString(out[j]) > utf8.RuneCountInString(out[i]) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func usefulNeedle(needle string) bool {
	runes := 0
	digits := false
	for _, r := range needle {
		runes++
		if unicode.IsDigit(r) {
			digits = true
		}
	}
	return runes >= 2 || digits
}

func hitsOf(raw string, section workspace.Section, body string, bodyByte int, needle string) []sourceHit {
	var hits []sourceHit
	for start := 0; start <= len(body)-len(needle); {
		i := strings.Index(body[start:], needle)
		if i < 0 {
			break
		}
		at := start + i
		if boundedHit(body, needle, at) {
			hits = append(hits, hitAt(raw, section, bodyByte, at, at+len(needle), needle))
		}
		start = at + len(needle)
	}
	return hits
}

func boundedHit(body, needle string, at int) bool {
	if !strings.ContainsFunc(needle, unicode.IsDigit) {
		return true
	}
	if at > 0 {
		prev, _ := utf8.DecodeLastRuneInString(body[:at])
		if unicode.IsDigit(prev) {
			return false
		}
	}
	end := at + len(needle)
	if end < len(body) {
		next, _ := utf8.DecodeRuneInString(body[end:])
		if unicode.IsDigit(next) {
			return false
		}
	}
	return true
}

func hitAt(raw string, section workspace.Section, bodyByte, startByte, endByte int, text string) sourceHit {
	return sourceHit{
		start: section.Start + utf16Length(raw[bodyByte:bodyByte+startByte]),
		end:   section.Start + utf16Length(raw[bodyByte:bodyByte+endByte]),
		text:  text,
	}
}

func filterHits(raw string, section workspace.Section, body string, bodyByte int, hits []sourceHit, needles []string, used string) []sourceHit {
	var context []string
	for _, needle := range needles {
		if needle != used {
			context = append(context, needle)
		}
	}
	if len(context) == 0 {
		return hits
	}
	var filtered []sourceHit
	for _, hit := range hits {
		if hitHasContext(raw, section, body, bodyByte, hit, context) {
			filtered = append(filtered, hit)
		}
	}
	if len(filtered) == 0 {
		return hits
	}
	return filtered
}

func hitHasContext(raw string, section workspace.Section, body string, bodyByte int, hit sourceHit, context []string) bool {
	startByte := byteAt(raw, hit.start)
	endByte := byteAt(raw, hit.end)
	windowStart := max(bodyByte, startByte-64)
	windowEnd := min(bodyByte+len(body), endByte+64)
	window := raw[windowStart:windowEnd]
	for _, needle := range context {
		if strings.Contains(window, needle) {
			return true
		}
	}
	return false
}

func excerptAround(raw string, section workspace.Section, hit sourceHit) string {
	a, b := byteAt(raw, section.Start), byteAt(raw, section.End)
	body := raw[a:b]
	hitStart := byteAt(raw, hit.start) - a
	hitEnd := byteAt(raw, hit.end) - a
	if hitStart < 0 {
		hitStart = 0
	}
	if hitEnd > len(body) {
		hitEnd = len(body)
	}
	runes := []rune(body)
	startRune := utf8.RuneCountInString(body[:hitStart])
	endRune := utf8.RuneCountInString(body[:hitEnd])
	span := endRune - startRune
	if span > sourceExcerptLimit {
		span = sourceExcerptLimit
	}
	pad := (sourceExcerptLimit - span) / 2
	from := max(0, startRune-pad)
	to := min(len(runes), from+sourceExcerptLimit)
	if to-from < sourceExcerptLimit {
		from = max(0, to-sourceExcerptLimit)
	}
	excerpt := strings.TrimSpace(string(runes[from:to]))
	if from > 0 {
		excerpt = "…" + excerpt
	}
	if to < len(runes) {
		excerpt += "…"
	}
	return excerpt
}

func candidateSnippet(raw string, section workspace.Section, hit sourceHit) string {
	a, b := byteAt(raw, section.Start), byteAt(raw, section.End)
	body := raw[a:b]
	hitStart := byteAt(raw, hit.start) - a
	hitEnd := byteAt(raw, hit.end) - a
	if hitStart < 0 {
		hitStart = 0
	}
	if hitEnd > len(body) {
		hitEnd = len(body)
	}
	runes := []rune(body)
	startRune := utf8.RuneCountInString(body[:hitStart])
	endRune := utf8.RuneCountInString(body[:hitEnd])
	pad := (sourceCandidateLimit - (endRune - startRune)) / 2
	from := max(0, startRune-pad)
	to := min(len(runes), from+sourceCandidateLimit)
	if to-from < sourceCandidateLimit {
		from = max(0, to-sourceCandidateLimit)
	}
	snippet := strings.Join(strings.Fields(string(runes[from:to])), " ")
	if from > 0 {
		snippet = "…" + snippet
	}
	if to < len(runes) {
		snippet += "…"
	}
	if snippet == "" {
		return hit.text
	}
	return snippet
}

func (v *documentView) locateNode(n Node, extra string) sourceLocate {
	needles := v.sourceNeedles(n)
	if extra = strings.TrimSpace(extra); extra != "" {
		needles = append([]string{extra}, needles...)
	}
	loc := sourceLocate{kind: sourceLocateMissing}
	for _, id := range n.Sources {
		ref, section, found := v.source(id)
		next := locateSource(v.sourceText, ref, section, found, needles)
		if next.kind == sourceLocateUnique {
			return next
		}
		if loc.kind == sourceLocateMissing || (loc.kind == sourceLocateStale && next.kind != sourceLocateMissing) || (loc.kind == sourceLocateSection && next.kind == sourceLocateMultiple) {
			loc = next
		}
	}
	return loc
}

func (v *documentView) sourceNeedles(n Node) []string {
	var needles []string
	add := func(text string) {
		text = strings.TrimSpace(text)
		if text != "" {
			needles = append(needles, text)
		}
	}
	add(n.Title)
	add(n.Text.value)
	for _, item := range n.Items {
		add(itemText(item))
	}
	for _, metric := range n.Metrics {
		add(metric.Label)
		add(metric.Value)
		add(metric.Unit)
		if metric.Value != "" && metric.Unit != "" {
			add(metric.Value + metric.Unit)
			add(metric.Value + " " + metric.Unit)
		}
	}
	for _, row := range n.Rows {
		add(strings.Join(row, " "))
		for _, cell := range row {
			add(cell)
		}
	}
	for _, event := range n.Events {
		add(event.When)
		add(event.Title)
		add(event.Detail)
	}
	if surface := v.reader(); surface != nil && surface.surface != nil {
		if el := v.sourceElement(n); el != nil {
			collectElementNeedles(el, &needles)
		} else if n.ID != "" {
			if node, ok := surface.surface.Nodes[n.ID]; ok {
				add(node.Title)
				add(node.Text.value)
			}
		}
		for _, child := range n.Children.IDs {
			if node, ok := surface.surface.Nodes[child]; ok {
				needles = append(needles, v.sourceNeedles(node)...)
			}
		}
	}
	return needles
}

func itemText(raw []byte) string {
	text := strings.TrimSpace(string(raw))
	if strings.HasPrefix(text, "{") {
		var item struct {
			Text  string
			Quote *string
		}
		if json.Unmarshal(raw, &item) == nil {
			if item.Quote != nil && strings.TrimSpace(*item.Quote) != "" {
				return strings.TrimSpace(*item.Quote)
			}
			return strings.TrimSpace(item.Text)
		}
	}
	return strings.Trim(text, `"`)
}

func (v *documentView) sourceElement(n Node) *openuilang.Element {
	reader := v.reader()
	if reader == nil {
		return nil
	}
	if reader.slots != nil && n.ID != "" {
		if slot := reader.slots[n.ID]; slot != nil {
			if el, _ := elemProps(slot.val.Peek()); el != nil && el.Type == "Source" {
				return el
			}
		}
	}
	if reader.surface == nil || reader.surface.tree == nil {
		return nil
	}
	if n.ID != "" {
		if el := elementAtPath(reader.surface.tree, n.ID); el != nil && el.Type == "Source" {
			return el
		}
	}
	var found *openuilang.Element
	var walk func(any)
	walk = func(value any) {
		if found != nil {
			return
		}
		switch item := value.(type) {
		case []any:
			for _, child := range item {
				walk(child)
			}
		case *openuilang.Object:
			for _, key := range item.Keys {
				walk(item.Values[key])
			}
		case *openuilang.Element:
			if item == nil {
				return
			}
			if item.Type == "Source" && sourceIDsEqual(item, n.Sources) {
				found = item
				return
			}
			if item.Props != nil {
				for _, key := range item.Props.Keys {
					walk(item.Props.Values[key])
				}
			}
		}
	}
	walk(reader.surface.tree)
	return found
}

func sourceIDsEqual(el *openuilang.Element, ids []string) bool {
	if el == nil || el.Props == nil {
		return false
	}
	var got []string
	for _, id := range flatten(el.Props.Values["sources"], nil) {
		if text, ok := id.(string); ok {
			got = append(got, text)
		}
	}
	if len(got) != len(ids) {
		return false
	}
	for i := range got {
		if got[i] != ids[i] {
			return false
		}
	}
	return true
}

func elementAtPath(tree *openuilang.Element, path string) *openuilang.Element {
	if tree == nil || path == "" {
		return nil
	}
	var found *openuilang.Element
	var visit func(value any, at string)
	visit = func(value any, at string) {
		if found != nil {
			return
		}
		if at == path {
			if el, ok := value.(*openuilang.Element); ok {
				found = el
			}
			return
		}
		switch v := value.(type) {
		case []any:
			for i, item := range flatten(v, nil) {
				visit(item, at+"/"+strconv.Itoa(i))
			}
		case *openuilang.Element:
			if v == nil || v.Props == nil {
				return
			}
			switch v.Type {
			case "Col", "Grid", "Card", "Form", "Pressable", "Carousel", "Source", "Row":
				for i, item := range flatten(v.Props.Values["children"], nil) {
					visit(item, at+"/"+strconv.Itoa(i))
				}
			}
		}
	}
	visit(tree, "root")
	return found
}

func collectElementNeedles(value any, needles *[]string) {
	switch v := value.(type) {
	case string:
		if text := strings.TrimSpace(v); text != "" {
			*needles = append(*needles, text)
		}
	case float64:
		*needles = append(*needles, strconv.FormatFloat(v, 'f', -1, 64))
	case []any:
		var cells []string
		for _, item := range v {
			if text, ok := item.(string); ok {
				cells = append(cells, text)
			}
			collectElementNeedles(item, needles)
		}
		if joined := strings.TrimSpace(strings.Join(cells, " ")); joined != "" && len(cells) > 1 {
			*needles = append(*needles, joined)
		}
	case *openuilang.Object:
		for _, key := range v.Keys {
			if skipNeedleProp(key) {
				continue
			}
			collectElementNeedles(v.Values[key], needles)
		}
	case *openuilang.Element:
		if v == nil {
			return
		}
		if v.Type == "Source" {
			if v.Props != nil {
				collectElementNeedles(v.Props.Values["children"], needles)
			}
			return
		}
		collectElementNeedles(v.Props, needles)
	}
}

func skipNeedleProp(name string) bool {
	switch name {
	case "sources", "size", "gap", "padding", "align", "justify", "variant", "look", "color", "format", "direction", "wrap", "weight":
		return true
	}
	return false
}
