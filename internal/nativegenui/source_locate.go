package nativegenui

import (
	"cmp"
	"encoding/json"
	"slices"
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

const (
	sourceCandidateLimit = 80
	sourceNeedleLimit    = 256
	sourceWalkLimit      = 4096
	sourceNeedleDepth    = 64
)

type sourceHit struct {
	start, end int
	text       string
	section    workspace.Section
}

type sourceLocate struct {
	kind    int
	section workspace.Section
	hits    []sourceHit
}

type liveSource struct {
	ref     Reference
	section workspace.Section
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
			return excerptAround(raw, hitSection(loc, loc.hits[0]), loc.hits[0])
		}
	case sourceLocateMultiple:
		if choice >= 0 && choice < len(loc.hits) {
			return excerptAround(raw, hitSection(loc, loc.hits[choice]), loc.hits[choice])
		}
	}
	return sourceExcerpt(raw, loc.section)
}

func hitSection(loc sourceLocate, hit sourceHit) workspace.Section {
	if hit.section.End > hit.section.Start || hit.section.Heading != "" {
		return hit.section
	}
	return loc.section
}

func locateSource(raw string, ref Reference, section workspace.Section, found bool, needles []string, notes []workspace.Note) sourceLocate {
	return locatePreviewSource("", raw, ref, section, found, needles, notes)
}

func locatePreviewSource(path, raw string, ref Reference, section workspace.Section, found bool, needles []string, notes []workspace.Note) sourceLocate {
	if !found {
		return sourceLocate{kind: sourceLocateMissing, section: section}
	}
	if ref.Hash != "" && !section.UnchangedSince(ref.Hash) {
		return sourceLocate{kind: sourceLocateStale, section: section}
	}
	if strings.Contains(path, "/content/") {
		if notes == nil {
			notes = workspace.ExtractNotes(raw)
		}
		if hits, handled := popoverEvidence(raw, section, needles, notes); handled {
			return locatedHits(section, hits)
		}
	}
	return locateSources(raw, []liveSource{{ref: ref, section: section}}, section, section, true, false, needles, nil, notes, true)
}

func locateSources(raw string, live []liveSource, fallback, staleSection workspace.Section, found, stale bool, needles, context []string, notes []workspace.Note, disambiguate bool) sourceLocate {
	loc := sourceLocate{section: fallback}
	if loc.section.Heading == "" && len(live) > 0 {
		loc.section = live[0].section
	}
	if !found && !stale {
		loc.kind = sourceLocateMissing
		return loc
	}
	if len(live) == 0 {
		if stale {
			loc.kind = sourceLocateStale
			if staleSection.Heading != "" || staleSection.End > staleSection.Start {
				loc.section = staleSection
			}
			return loc
		}
		loc.kind = sourceLocateMissing
		return loc
	}
	hits := locateNeedles(raw, live, needles, context, notes, disambiguate)
	switch len(hits) {
	case 0:
		if stale {
			loc.kind = sourceLocateStale
			if staleSection.Heading != "" || staleSection.End > staleSection.Start {
				loc.section = staleSection
			} else {
				loc.section = fallback
			}
			return loc
		}
		loc.kind = sourceLocateSection
		if fallback.Heading != "" || fallback.End > fallback.Start {
			loc.section = fallback
		}
	default:
		return locatedHits(loc.section, hits)
	}
	return loc
}

func locatedHits(section workspace.Section, hits []sourceHit) sourceLocate {
	loc := sourceLocate{section: section, kind: sourceLocateSection, hits: hits}
	if len(hits) > 0 {
		loc.section = hitSection(loc, hits[0])
		loc.kind = sourceLocateUnique
		if len(hits) > 1 {
			loc.kind = sourceLocateMultiple
		}
	}
	return loc
}

func locateNeedles(raw string, live []liveSource, needles, context []string, notes []workspace.Note, disambiguate bool) []sourceHit {
	needles = rankedNeedles(needles)
	if len(context) > 0 {
		context = rankedNeedles(context)
	}
	if notes == nil {
		notes = workspace.ExtractNotes(raw)
	}
	for _, needle := range needles {
		var hits []sourceHit
		for _, src := range live {
			hits = append(hits, hitsInSection(raw, src.section, needle, notes)...)
		}
		if len(hits) == 0 {
			continue
		}
		if len(hits) == 1 || !disambiguate {
			return hits
		}
		return filterHits(raw, hits, append(append([]string{}, needles...), context...), needle, notes)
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
	type ranked struct {
		text  string
		runes int
	}
	items := make([]ranked, len(out))
	for i, needle := range out {
		items[i] = ranked{text: needle, runes: utf8.RuneCountInString(needle)}
	}
	slices.SortStableFunc(items, func(a, b ranked) int {
		return cmp.Compare(b.runes, a.runes)
	})
	for i, item := range items {
		out[i] = item.text
	}
	return out
}

func usefulNeedle(needle string) bool {
	needle = strings.TrimSpace(needle)
	runes := []rune(needle)
	if len(runes) < 2 {
		return false
	}
	ascii := true
	alnum := 0
	for _, r := range runes {
		if r > unicode.MaxASCII {
			ascii = false
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			alnum++
		}
	}
	if alnum == 0 {
		return false
	}
	if ascii && alnum < 3 {
		return alnum >= 2 && (unitNeedle(needle) || mixedASCIINeedle(runes))
	}
	return true
}

func unitNeedle(needle string) bool {
	for _, r := range needle {
		switch r {
		case '%', '$', '¥', '€', '£', '￥':
			return true
		}
	}
	return false
}

func mixedASCIINeedle(runes []rune) bool {
	letter, digit := false, false
	for _, r := range runes {
		if unicode.IsLetter(r) {
			letter = true
		}
		if unicode.IsDigit(r) {
			digit = true
		}
	}
	return letter && digit
}

func hitsInSection(raw string, section workspace.Section, needle string, notes []workspace.Note) []sourceHit {
	body, bodyByte, ok := sectionMatchBody(raw, section)
	if !ok || needle == "" || len(body) < len(needle) {
		return nil
	}
	var hits []sourceHit
	for start := 0; start <= len(body)-len(needle); {
		i := strings.Index(body[start:], needle)
		if i < 0 {
			break
		}
		at := start + i
		end := at + len(needle)
		if boundedHit(body, needle, at) && !hitInNotes(bodyByte+at, bodyByte+end, notes) {
			hits = append(hits, hitAt(raw, section, bodyByte, at, end, needle))
		}
		start = at + len(needle)
	}
	return hits
}

func sectionMatchBody(raw string, section workspace.Section) (string, int, bool) {
	a, b := byteAt(raw, section.Start), byteAt(raw, section.End)
	if a >= b || a > len(raw) {
		return "", 0, false
	}
	if b > len(raw) {
		b = len(raw)
	}
	body := raw[a:b]
	if i := strings.IndexByte(body, '\n'); i >= 0 {
		a += i + 1
		if a >= b {
			return "", a, false
		}
		rest := raw[a:b]
		if j := strings.IndexByte(rest, '\n'); j >= 0 {
			if setextUnderline(strings.TrimRight(rest[:j], "\r")) {
				a += j + 1
				if a >= b {
					return "", a, false
				}
			}
		} else if setextUnderline(strings.TrimRight(rest, "\r")) {
			return "", b, false
		}
		return raw[a:b], a, true
	}
	return "", a, false
}

func setextUnderline(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" {
		return false
	}
	mark := line[0]
	if mark != '=' && mark != '-' {
		return false
	}
	for i := 1; i < len(line); i++ {
		if line[i] != mark {
			return false
		}
	}
	return true
}

func hitInNotes(startByte, endByte int, notes []workspace.Note) bool {
	for _, note := range notes {
		ns, ne := note.ByteRange()
		if startByte < ne && endByte > ns {
			return true
		}
	}
	return false
}

func boundedHit(body, needle string, at int) bool {
	if needle == "" || at < 0 || at+len(needle) > len(body) {
		return false
	}
	startRune, _ := utf8.DecodeRuneInString(needle)
	endRune, _ := utf8.DecodeLastRuneInString(needle)
	if at > 0 {
		prev, _ := utf8.DecodeLastRuneInString(body[:at])
		if (startRune == '-' || startRune == '−') && (asciiAlnum(prev) || unicode.IsDigit(prev) || strings.ContainsRune("-−+/", prev)) {
			return false
		}
		if unicode.IsDigit(startRune) && digitContinuesLeft(body[:at], prev) {
			return false
		}
		if asciiAlnum(startRune) && asciiAlnum(prev) {
			return false
		}
	}
	end := at + len(needle)
	if end < len(body) {
		next, _ := utf8.DecodeRuneInString(body[end:])
		if unicode.IsDigit(endRune) && digitContinuesRight(body[end:], next) {
			return false
		}
		if asciiAlnum(endRune) && asciiAlnum(next) {
			return false
		}
	}
	return true
}

func digitContinuesLeft(before string, prev rune) bool {
	if unicode.IsDigit(prev) {
		return true
	}
	if prev == '-' || prev == '−' {
		trimmed := before[:len(before)-utf8.RuneLen(prev)]
		if trimmed == "" {
			return true
		}
		earlier, _ := utf8.DecodeLastRuneInString(trimmed)
		return !unicode.IsDigit(earlier)
	}
	if prev != ',' && prev != '.' {
		return false
	}
	if before == "" {
		return false
	}
	trimmed := before[:len(before)-utf8.RuneLen(prev)]
	if trimmed == "" {
		return false
	}
	earlier, _ := utf8.DecodeLastRuneInString(trimmed)
	return unicode.IsDigit(earlier)
}

func digitContinuesRight(after string, next rune) bool {
	if unicode.IsSpace(next) {
		next, _ = utf8.DecodeRuneInString(strings.TrimLeftFunc(after, unicode.IsSpace))
		return next == '%' || next == '％'
	}
	if unicode.IsDigit(next) || next == '%' || next == '％' {
		return true
	}
	if next != ',' && next != '.' {
		return false
	}
	rest := after[utf8.RuneLen(next):]
	if rest == "" {
		return false
	}
	later, _ := utf8.DecodeRuneInString(rest)
	return unicode.IsDigit(later)
}

func asciiAlnum(r rune) bool {
	return r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

func hitAt(raw string, section workspace.Section, bodyByte, startByte, endByte int, text string) sourceHit {
	return sourceHit{
		start:   utf16Length(raw[:bodyByte+startByte]),
		end:     utf16Length(raw[:bodyByte+endByte]),
		text:    text,
		section: section,
	}
}

func filterHits(raw string, hits []sourceHit, needles []string, used string, notes []workspace.Note) []sourceHit {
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
		if hitHasContext(raw, hit, context, notes) {
			filtered = append(filtered, hit)
		}
	}
	if len(filtered) == 0 {
		return hits
	}
	return filtered
}

func hitHasContext(raw string, hit sourceHit, context []string, notes []workspace.Note) bool {
	body, bodyByte, ok := sectionMatchBody(raw, hit.section)
	if !ok {
		return false
	}
	startByte := byteAt(raw, hit.start)
	endByte := byteAt(raw, hit.end)
	windowStart := max(bodyByte, startByte-64)
	windowEnd := min(bodyByte+len(body), endByte+64)
	windowStart = alignRuneStart(raw, windowStart)
	windowEnd = alignRuneEnd(raw, windowEnd)
	window := raw[windowStart:windowEnd]
	for _, needle := range context {
		for start := 0; start <= len(window)-len(needle); {
			i := strings.Index(window[start:], needle)
			if i < 0 {
				break
			}
			at := start + i
			abs := windowStart + at
			if boundedHit(window, needle, at) && !hitInNotes(abs, abs+len(needle), notes) {
				return true
			}
			start = at + len(needle)
		}
	}
	return false
}

func alignRuneStart(raw string, at int) int {
	if at <= 0 {
		return 0
	}
	if at >= len(raw) {
		return len(raw)
	}
	for at > 0 && !utf8.RuneStart(raw[at]) {
		at--
	}
	return at
}

func alignRuneEnd(raw string, at int) int {
	if at <= 0 {
		return 0
	}
	if at >= len(raw) {
		return len(raw)
	}
	for at < len(raw) && !utf8.RuneStart(raw[at]) {
		at++
	}
	return at
}

func excerptAround(raw string, section workspace.Section, hit sourceHit) string {
	body, hitStart, hitEnd, ok := clampedHitBody(raw, section, hit)
	if !ok {
		return ""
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
	body, hitStart, hitEnd, ok := clampedHitBody(raw, section, hit)
	if !ok {
		if hit.text != "" {
			return hit.text
		}
		return ""
	}
	runes := []rune(body)
	startRune := utf8.RuneCountInString(body[:hitStart])
	endRune := utf8.RuneCountInString(body[:hitEnd])
	lineFrom, lineTo := lineBounds(runes, startRune, endRune)
	span := endRune - startRune
	var from, to int
	if span >= sourceCandidateLimit {
		from = max(lineFrom, startRune-8)
		to = min(lineTo, from+sourceCandidateLimit)
		if to-from < sourceCandidateLimit {
			from = max(lineFrom, to-sourceCandidateLimit)
		}
	} else {
		pad := min(16, (sourceCandidateLimit-span)/2)
		from = max(lineFrom, startRune-pad)
		to = min(lineTo, endRune+pad)
	}
	if to < from {
		from, to = lineFrom, min(lineTo, lineFrom+sourceCandidateLimit)
	}
	if to-from > sourceCandidateLimit {
		to = from + sourceCandidateLimit
	}
	snippet := strings.Join(strings.Fields(string(runes[from:to])), " ")
	if from > lineFrom || from > 0 {
		snippet = "…" + snippet
	}
	if to < lineTo || to < endRune || to < len(runes) {
		snippet += "…"
	}
	if snippet == "" || snippet == "…" || snippet == "……" {
		text := hit.text
		if utf8.RuneCountInString(text) > sourceCandidateLimit {
			text = string([]rune(text)[:sourceCandidateLimit]) + "…"
		}
		return text
	}
	return snippet
}

func distinguishCandidateSnippets(raw string, loc sourceLocate, labels []string) []string {
	counts := map[string]int{}
	for _, label := range labels {
		counts[label]++
	}
	out := append([]string{}, labels...)
	for i, label := range out {
		if counts[label] < 2 || i >= len(loc.hits) {
			continue
		}
		out[i] = label + " · " + strconv.Itoa(hitLine(raw, loc.hits[i]))
	}
	return out
}

func hitLine(raw string, hit sourceHit) int {
	at := byteAt(raw, hit.start)
	if at > len(raw) {
		at = len(raw)
	}
	return strings.Count(raw[:at], "\n") + 1
}

func lineBounds(runes []rune, start, end int) (int, int) {
	from := start
	for from > 0 && runes[from-1] != '\n' {
		from--
	}
	to := end
	for to < len(runes) && runes[to] != '\n' {
		to++
	}
	return from, to
}

func clampedHitBody(raw string, section workspace.Section, hit sourceHit) (string, int, int, bool) {
	a, b := byteAt(raw, section.Start), byteAt(raw, section.End)
	if a >= b || a > len(raw) {
		return "", 0, 0, false
	}
	if b > len(raw) {
		b = len(raw)
	}
	body := raw[a:b]
	hitStart := byteAt(raw, hit.start) - a
	hitEnd := byteAt(raw, hit.end) - a
	if hitStart < 0 {
		hitStart = 0
	}
	if hitEnd < 0 {
		hitEnd = 0
	}
	if hitStart > len(body) {
		hitStart = len(body)
	}
	if hitEnd > len(body) {
		hitEnd = len(body)
	}
	if hitStart > hitEnd {
		hitStart, hitEnd = hitEnd, hitStart
	}
	return body, hitStart, hitEnd, true
}

func (v *documentView) locateNode(n Node, extra string) sourceLocate {
	extra = strings.TrimSpace(extra)
	needles := v.sourceNeedles(n)
	disambiguate := true
	if extra != "" {
		needles = []string{extra}
		disambiguate = false
	}
	live, section, staleSection, found, stale := v.liveSources(n.Sources)
	loc := locateSources(v.sourceText, live, section, staleSection, found, stale, needles, nil, v.notes, disambiguate)
	if loc.section.Heading == "" && loc.section.Start == 0 && loc.section.End == 0 {
		loc.section = section
	}
	return loc
}

func (v *documentView) liveSources(ids []string) ([]liveSource, workspace.Section, workspace.Section, bool, bool) {
	var live []liveSource
	var fallback, staleSection workspace.Section
	found := false
	stale := false
	for _, id := range ids {
		ref, section, ok := v.source(id)
		if !ok {
			continue
		}
		if !found {
			fallback = section
			found = true
		}
		if ref.Hash != "" && !section.UnchangedSince(ref.Hash) {
			if !stale {
				staleSection = section
			}
			stale = true
			continue
		}
		live = append(live, liveSource{ref: ref, section: section})
	}
	return live, fallback, staleSection, found, stale
}

func (v *documentView) sourceNeedles(n Node) []string {
	var needles []string
	budget := sourceWalkLimit
	v.collectNodeNeedles(n, map[string]bool{}, 0, &needles, &budget)
	if len(needles) > sourceNeedleLimit {
		needles = needles[:sourceNeedleLimit]
	}
	return needles
}

func (v *documentView) collectNodeNeedles(n Node, visited map[string]bool, depth int, needles *[]string, budget *int) {
	if depth > sourceNeedleDepth || *budget <= 0 || len(*needles) >= sourceNeedleLimit {
		return
	}
	*budget--
	if n.ID != "" {
		if visited[n.ID] {
			return
		}
		visited[n.ID] = true
	}
	addNeedle(needles, n.Title)
	addNeedle(needles, n.Text.value)
	for _, item := range n.Items {
		addNeedle(needles, itemText(item))
	}
	for _, metric := range n.Metrics {
		addNeedle(needles, metric.Label)
		addNeedle(needles, metric.Value)
		addNeedle(needles, metric.Change)
		if metric.Value != "" && metric.Unit != "" {
			addNeedle(needles, metric.Value+metric.Unit)
			addNeedle(needles, metric.Value+" "+metric.Unit)
		}
	}
	for _, column := range n.Columns {
		addNeedle(needles, column)
	}
	for _, row := range n.Rows {
		addNeedle(needles, strings.Join(row, " "))
		for _, cell := range row {
			addNeedle(needles, cell)
		}
	}
	for _, event := range n.Events {
		addNeedle(needles, event.When)
		addNeedle(needles, event.Title)
		addNeedle(needles, event.Detail)
	}
	if surface := v.reader(); surface != nil && surface.surface != nil {
		if el := v.sourceElement(n); el != nil {
			collectElementNeedles(el, needles, map[*openuilang.Element]bool{}, budget)
		} else if n.ID != "" {
			if node, ok := surface.surface.Nodes[n.ID]; ok {
				addNeedle(needles, node.Title)
				addNeedle(needles, node.Text.value)
			}
		}
		for _, child := range n.Children.IDs {
			if node, ok := surface.surface.Nodes[child]; ok {
				v.collectNodeNeedles(node, visited, depth+1, needles, budget)
			}
		}
		if n.Child != "" {
			if node, ok := surface.surface.Nodes[n.Child]; ok {
				v.collectNodeNeedles(node, visited, depth+1, needles, budget)
			}
		}
	}
}

func exactFloatText(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func groupedExactFloat(text string) string {
	sign := ""
	if strings.HasPrefix(text, "-") {
		sign, text = "-", text[1:]
	}
	whole, fraction, dotted := strings.Cut(text, ".")
	if len(whole) < 4 {
		if dotted {
			return sign + whole + "." + fraction
		}
		return sign + whole
	}
	var b strings.Builder
	lead := len(whole) % 3
	if lead == 0 {
		lead = 3
	}
	b.WriteString(whole[:lead])
	for i := lead; i < len(whole); i += 3 {
		b.WriteByte(',')
		b.WriteString(whole[i : i+3])
	}
	grouped := b.String()
	if dotted {
		grouped += "." + fraction
	}
	return sign + grouped
}

func addFloatNeedles(needles *[]string, v float64) {
	exact := exactFloatText(v)
	addNeedle(needles, exact)
	grouped := groupedExactFloat(exact)
	if grouped != exact {
		addNeedle(needles, grouped)
	}
	if strings.HasPrefix(exact, "-") {
		addNeedle(needles, "−"+exact[1:])
		if grouped != exact {
			addNeedle(needles, "−"+grouped[1:])
		}
	}
}

func addNeedle(needles *[]string, text string) {
	if len(*needles) >= sourceNeedleLimit {
		return
	}
	text = strings.TrimSpace(text)
	if text != "" {
		*needles = append(*needles, text)
	}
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
	seen := map[*openuilang.Element]bool{}
	budget := sourceWalkLimit
	var walk func(any)
	walk = func(value any) {
		if found != nil || budget <= 0 {
			return
		}
		budget--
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
			if item == nil || seen[item] {
				return
			}
			seen[item] = true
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
	if path == "root" {
		return tree
	}
	if !strings.HasPrefix(path, "root/") {
		return nil
	}
	current := any(tree)
	for _, part := range strings.Split(strings.TrimPrefix(path, "root/"), "/") {
		current = childAtPath(current, part)
		if current == nil {
			return nil
		}
	}
	el, _ := current.(*openuilang.Element)
	return el
}

type tableRow []any

func childAtPath(value any, part string) any {
	switch v := value.(type) {
	case []any:
		return indexedChild(flatten(v, nil), part)
	case tableRow:
		return indexedChild([]any(v), part)
	case *openuilang.Element:
		if v == nil || v.Props == nil {
			return nil
		}
		switch v.Type {
		case "Col", "Grid", "Card", "Form", "Pressable", "Carousel", "Source", "Row", "Box", "ListItem":
			return indexedChild(flatten(v.Props.Values["children"], nil), part)
		case "List":
			return indexedChild(flatten(v.Props.Values["items"], nil), part)
		case "Flashcard":
			if part == "front" || part == "back" {
				return flatten(v.Props.Values[part], nil)
			}
		case "Popover":
			if part == "trigger" || part == "content" {
				return flatten(v.Props.Values[part], nil)
			}
		case "Table":
			rows, _ := v.Props.Values["rows"].([]any)
			row := indexedChild(rows, part)
			if cells, ok := row.([]any); ok {
				return tableRow(cells)
			}
			return row
		}
	}
	return nil
}

func indexedChild(items []any, part string) any {
	i, err := strconv.Atoi(part)
	if err != nil || i < 0 || i >= len(items) {
		return nil
	}
	return items[i]
}

func collectElementNeedles(value any, needles *[]string, seen map[*openuilang.Element]bool, budget *int) {
	if *budget <= 0 || len(*needles) >= sourceNeedleLimit {
		return
	}
	*budget--
	switch v := value.(type) {
	case string:
		addNeedle(needles, v)
	case float64:
		addFloatNeedles(needles, v)
	case []any:
		var cells []string
		for i, item := range v {
			if text, ok := item.(string); ok {
				cells = append(cells, text)
			} else if n, ok := item.(float64); ok {
				exact := exactFloatText(n)
				cells = append(cells, exact)
				if i+1 < len(v) {
					if unit, ok := v[i+1].(string); ok && strings.TrimSpace(unit) == "%" {
						addNeedle(needles, exact+"%")
						if grouped := groupedExactFloat(exact); grouped != exact {
							addNeedle(needles, grouped+"%")
						}
					}
				}
			}
			collectElementNeedles(item, needles, seen, budget)
		}
		if joined := strings.TrimSpace(strings.Join(cells, " ")); joined != "" && len(cells) > 1 {
			addNeedle(needles, joined)
		}
	case *openuilang.Object:
		collectObjectNeedles(v, needles, seen, budget)
	case *openuilang.Element:
		if v == nil || seen[v] {
			return
		}
		seen[v] = true
		if v.Props == nil {
			return
		}
		if v.Type == "Source" {
			collectElementNeedles(v.Props.Values["children"], needles, seen, budget)
			return
		}
		if v.Type == "Chart" {
			collectChartNeedles(v, needles)
			return
		}
		for _, key := range contentNeedleProps(v.Type) {
			collectElementNeedles(v.Props.Values[key], needles, seen, budget)
		}
		collectElementNeedles(v.Props.Values["children"], needles, seen, budget)
		collectElementNeedles(v.Props.Values["items"], needles, seen, budget)
		collectElementNeedles(v.Props.Values["front"], needles, seen, budget)
		collectElementNeedles(v.Props.Values["back"], needles, seen, budget)
		collectElementNeedles(v.Props.Values["trigger"], needles, seen, budget)
		collectElementNeedles(v.Props.Values["content"], needles, seen, budget)
		collectElementNeedles(v.Props.Values["options"], needles, seen, budget)
	}
}

func collectObjectNeedles(v *openuilang.Object, needles *[]string, seen map[*openuilang.Element]bool, budget *int) {
	if v == nil {
		return
	}
	for _, key := range []string{"label", "title", "text", "description", "name", "cite", "hint", "alt", "code"} {
		if value, ok := v.Values[key]; ok {
			collectElementNeedles(value, needles, seen, budget)
		}
	}
}

func contentNeedleProps(kind string) []string {
	switch kind {
	case "Title", "Text", "Caption", "Label", "Badge", "Markdown", "SvgText":
		return []string{"text"}
	case "Quote":
		return []string{"text", "cite"}
	case "Link":
		return []string{"text"}
	case "ListItem":
		return []string{"title", "description", "marker"}
	case "Code":
		return []string{"code"}
	case "Table":
		return []string{"columns", "rows"}
	case "Button", "IconButton", "Checkbox", "DatePicker", "Input", "RadioGroup", "Select", "TextArea", "Timer":
		return []string{"label"}
	case "Slider":
		return []string{"label"}
	case "Flashcard":
		return []string{"hint"}
	case "Image":
		return []string{"alt"}
	case "Svg":
		return []string{"label"}
	}
	return nil
}

func collectChartNeedles(v *openuilang.Element, needles *[]string) {
	if v == nil || v.Props == nil {
		return
	}
	p := props{v.Props}
	var rows []*openuilang.Object
	for _, row := range flatten(p.value("data"), nil) {
		if object, ok := row.(*openuilang.Object); ok && object != nil {
			rows = append(rows, object)
		}
	}
	if len(rows) == 0 {
		return
	}
	category := p.text("x")
	if category == "" {
		for _, key := range rows[0].Keys {
			if _, ok := rows[0].Values[key].(string); ok {
				category = key
				break
			}
		}
		if category == "" && len(rows[0].Keys) > 0 {
			category = rows[0].Keys[0]
		}
	}
	for _, row := range rows {
		if category != "" {
			if n, ok := row.Values[category].(float64); ok {
				addFloatNeedles(needles, n)
			} else {
				addNeedle(needles, p.show(row.Values[category]))
			}
		}
	}
	var names []string
	for _, name := range flatten(p.value("series"), nil) {
		if text, ok := name.(string); ok {
			names = append(names, text)
		}
	}
	if len(names) == 0 {
		for _, key := range rows[0].Keys {
			if _, ok := rows[0].Values[key].(float64); ok && key != category {
				names = append(names, key)
			}
		}
	}
	named, _ := p.value("seriesLabels").(*openuilang.Object)
	for _, name := range names {
		label := name
		if named != nil {
			if text := strings.TrimSpace(words(named.Values[name])); text != "" {
				label = text
			}
		}
		addNeedle(needles, label)
	}
}
