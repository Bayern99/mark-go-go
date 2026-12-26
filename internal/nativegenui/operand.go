package nativegenui

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/workspace"
)

func locatePreviewSource(node Node, raw string, ref Reference, sec workspace.Section, found bool, needles []string, notes []workspace.Note) sourceLocate {
	if !node.popoverContent || !found || ref.Hash != "" && !sec.UnchangedSince(ref.Hash) {
		return locateSource(raw, ref, sec, found, needles, notes)
	}
	if notes == nil {
		notes = workspace.ExtractNotes(raw)
	}
	hits, handled := popoverEvidence(raw, sec, needles, notes)
	if !handled {
		return locateSource(raw, ref, sec, found, needles, notes)
	}
	kind := sourceLocateSection
	if len(hits) == 1 {
		kind = sourceLocateUnique
	} else if len(hits) > 1 {
		kind = sourceLocateMultiple
	}
	return sourceLocate{kind: kind, section: sec, hits: hits}
}

type quantity struct{ value, unit string }

const decimalToken = `[-−]?(?:[0-9０-９]{1,3}(?:[,，][0-9０-９]{3})+|[0-9０-９]+)(?:[.．][0-9０-９]+)?`
const operandUnit = `(?:[%％]|秒|ms|s|元|个|格)`

var (
	quantityToken = regexp.MustCompile("(" + decimalToken + ")(" + `[ \t]*` + operandUnit + ")?")
	unitName      = regexp.MustCompile("^" + operandUnit + "$")
	operandLabel  = regexp.MustCompile(`^[\p{Han}A-Za-z （）()·：:]*$`)
	columnUnit    = regexp.MustCompile(`[（(]([^()（）]+)[）)]$`)
	formulaSplit  = regexp.MustCompile(`[ \t]+[+−-][ \t]+`)
)

func quantityAt(text string, m []int) quantity {
	value := strings.Map(func(r rune) rune {
		switch {
		case r >= '０' && r <= '９':
			return r - '０' + '0'
		case r == '−':
			return '-'
		case r == '．':
			return '.'
		case r == ',' || r == '，':
			return -1
		}
		return r
	}, text[m[2]:m[3]])
	if strings.Contains(value, ".") {
		value = strings.TrimSuffix(strings.TrimRight(value, "0"), ".")
	}
	unit := strings.TrimSpace(text[m[3]:m[1]])
	return quantity{value, strings.ReplaceAll(unit, "％", "%")}
}

func headerUnit(label string) string {
	label = strings.Trim(label, " *_～~\x60")
	if m := columnUnit.FindStringSubmatch(label); m != nil {
		return strings.ReplaceAll(m[1], "％", "%")
	}
	return ""
}

func operandQuery(needles []string) ([]quantity, bool) {
	var values []quantity
	numeric := false
	labelUnit := ""
	for _, text := range needles {
		if u := headerUnit(text); u != "" {
			if !unitName.MatchString(u) {
				return nil, true
			}
			if labelUnit != "" && labelUnit != u {
				return nil, true
			}
			numeric = numeric || quantityToken.MatchString(text)
			labelUnit = u
			continue
		}
		if !quantityToken.MatchString(text) {
			continue
		}
		numeric = true
		lhs, _, formula := strings.Cut(text, "=")
		if len(lhs) > 256 || !formula && utf8.RuneCountInString(lhs) > 40 {
			return nil, true
		}
		lhs = strings.TrimSpace(strings.TrimSuffix(lhs, "。"))
		if i := strings.Index(lhs, "，"); i > 0 && strings.HasPrefix(lhs[i:], "，来自") && strings.IndexFunc(lhs[i:], unicode.IsDigit) < 0 {
			lhs = lhs[:i]
		}
		terms := []string{lhs}
		if formula {
			terms = formulaSplit.Split(lhs, -1)
		}
		var parts []quantity
		for _, term := range terms {
			m := quantityToken.FindStringSubmatchIndex(term)
			if m == nil || m[1] != len(term) {
				return nil, true
			}
			label := term[:m[0]]
			if !operandLabel.MatchString(label) {
				return nil, true
			}
			if label != "" {
				last, _ := utf8.DecodeLastRuneInString(label)
				if !unicode.IsSpace(last) && !strings.ContainsRune("：:", last) && !unicode.Is(unicode.Han, last) {
					return nil, true
				}
			}
			parts = append(parts, quantityAt(term, m))
		}
		if len(values) > 0 && !slices.Equal(values, parts) {
			return nil, true
		}
		values = parts
	}
	if len(values) == 1 && labelUnit != "" {
		if values[0].unit != "" && values[0].unit != labelUnit {
			return nil, true
		}
		values[0].unit = labelUnit
	}
	return values, numeric
}

func popoverEvidence(raw string, sec workspace.Section, needles []string, notes []workspace.Note) ([]sourceHit, bool) {
	values, numeric := operandQuery(needles)
	var quotes []string
	for _, text := range needles {
		if i := strings.IndexAny(text, "：:"); i > 0 {
			_, n := utf8.DecodeRuneInString(text[i:])
			tail := strings.TrimSpace(text[i+n:])
			if usefulNeedle(tail) && (strings.TrimSpace(text[:i]) == sec.Heading || len(values) == 1 && strings.HasPrefix(tail, quantityToken.FindString(text))) {
				quotes = append(quotes, tail)
			}
		}
		if numeric && len(needles) == 1 && (len(values) > 0 || strings.HasSuffix(text, "。") || strings.HasSuffix(text, ".")) {
			quotes = append(quotes, text)
		}
	}
	if !numeric && len(quotes) == 0 {
		return nil, false
	}
	body, base, ok := sectionMatchBody(raw, sec)
	if !ok {
		return nil, true
	}
	cursor, offset := base, utf16Length(raw[:base])
	hit := func(start, end int) sourceHit {
		offset += utf16Length(raw[cursor:start])
		cursor = start
		return sourceHit{section: sec, start: offset, end: offset + utf16Length(raw[start:end]), text: raw[start:end]}
	}
	var header []string
	var prose, table []sourceHit
	best := -1
	fence := ""
	for len(body) > 0 {
		line, rest, _ := strings.Cut(body, "\n")
		next, _, _ := strings.Cut(rest, "\n")
		start := base
		body = rest
		base += len(line) + 1
		trim := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trim, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			fence = trim[:3]
			header = nil
			continue
		}
		if strings.Contains(line, "|") && strings.Contains(next, "|") && strings.Contains(next, "-") && strings.Trim(next, "|:- \t\r") == "" {
			header = nil
			if !hitInNotes(start, start+len(line), notes) {
				header = tableFields(line)
			}
			continue
		}
		if !strings.Contains(line, "|") {
			header = nil
		}
		if len(line) == 0 || hitInNotes(start, start+len(line), notes) {
			continue
		}
		if len(header) == 0 {
			if strings.Contains(line, "|") {
				continue
			}
			spans := proseOperands(line, values, quotes)
			for _, span := range spans {
				a, b := span[0], span[1]
				prose = append(prose, hit(start+a, start+b))
			}
			continue
		}
		if len(values) == 0 || !strings.ContainsAny(line, "0123456789０１２３４５６７８９") {
			continue
		}
		cells := tableFields(line)
		if len(cells) != len(header) {
			continue
		}
		offsets := fieldOffsets(line, cells)
		for col := 1; col+len(values) <= len(cells); col++ {
			a, b, ok := tableOperands(cells, header, offsets, col, values)
			if !ok {
				continue
			}
			score := 0
			for _, label := range []string{cells[0], header[col]} {
				if label != "" && slices.Contains(needles, label) {
					score++
				}
			}
			if score < best {
				continue
			}
			if score > best {
				best = score
				table = nil
			}
			table = append(table, hit(start+a, start+b))
		}
	}
	hits := append(prose, table...)
	slices.SortFunc(hits, func(a, b sourceHit) int { return a.start - b.start })
	return hits, true
}

func tableFields(line string) []string {
	fields := strings.Split(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(line), "|"), "|"), "|")
	for i := range fields {
		fields[i] = strings.TrimSpace(fields[i])
	}
	return fields
}

func fieldOffsets(line string, cells []string) []int {
	offsets := make([]int, len(cells))
	pos := 0
	for i, cell := range cells {
		pos += strings.Index(line[pos:], cell)
		offsets[i] = pos
		pos += len(cell)
	}
	return offsets
}

func tableOperands(cells, header []string, offsets []int, col int, values []quantity) (int, int, bool) {
	var end int
	for i, want := range values {
		j := col + i
		cell := cells[j]
		m := quantityToken.FindStringSubmatchIndex(cell)
		if m == nil || m[0] != 0 || m[1] != len(cell) {
			return 0, 0, false
		}
		got := quantityAt(cell, m)
		if unit := headerUnit(header[j]); unit != "" {
			if !unitName.MatchString(unit) || got.unit != "" && got.unit != unit {
				return 0, 0, false
			}
			got.unit = unit
		}
		if got != want {
			return 0, 0, false
		}
		end = offsets[j] + m[3]
		if got.unit == "%" {
			end = offsets[j] + m[1]
		}
	}
	return offsets[col], end, true
}

func leftBoundary(before string) bool {
	if before == "" {
		return true
	}
	last, _ := utf8.DecodeLastRuneInString(strings.TrimRightFunc(before, unicode.IsSpace))
	if strings.TrimSpace(before) == "" || strings.ContainsRune("，。；：:（(、", last) || unicode.Is(unicode.Han, last) {
		return true
	}
	return strings.HasSuffix(before, " ") && asciiAlnum(last) && !unicode.IsDigit(last)
}

func rightBoundary(after string) bool {
	s := strings.TrimLeftFunc(after, unicode.IsSpace)
	if s == "" {
		return true
	}
	next, _ := utf8.DecodeRuneInString(s)
	if strings.ContainsRune("，。；、;（）()", next) {
		return true
	}
	for _, link := range []string{"降到", "与", "和", "至"} {
		if tail, ok := strings.CutPrefix(s, link); ok {
			r, _ := utf8.DecodeRuneInString(strings.TrimSpace(tail))
			return unicode.IsDigit(r)
		}
	}
	return false
}

func proseOperands(line string, values []quantity, quotes []string) [][]int {
	var hits [][]int
	for _, quote := range quotes {
		if m := quantityToken.FindStringIndex(quote); quote == "" || m != nil && m[0] == 0 {
			continue
		}
		for pos := 0; pos < len(line); {
			i := strings.Index(line[pos:], quote)
			if i < 0 {
				break
			}
			a := pos + i
			pos = a + len(quote)
			if boundedHit(line, quote, a) && (rightBoundary(line[pos:]) || strings.HasSuffix(quote, "。") || strings.HasSuffix(quote, ".") && pos < len(line) && line[pos] == ' ') {
				hits = append(hits, []int{a, pos})
			}
		}
		if len(hits) > 0 {
			return hits
		}
	}
	if len(values) == 0 {
		return nil
	}
	spans := quantityToken.FindAllStringSubmatchIndex(line, -1)
	for i := 0; i+len(values) <= len(spans); i++ {
		ok := true
		for k, want := range values {
			m := spans[i+k]
			if !leftBoundary(line[:m[0]]) || !rightBoundary(line[m[1]:]) || quantityAt(line, m) != want {
				ok = false
				break
			}
		}
		if ok {
			first, last := spans[i], spans[i+len(values)-1]
			a, b := first[0], last[3]
			if values[len(values)-1].unit == "%" || slices.Contains(quotes, line[a:last[1]]) {
				b = last[1]
			}
			hits = append(hits, []int{a, b})
		}
	}
	return hits
}
