package nativegenui

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/workspace"
)

var operandPattern = regexp.MustCompile(`[-−]?[0-9]+(?:,[0-9]{3})*(?:\.[0-9]+)?(?:[%％])?`)

func operandKey(value string) string {
	value = strings.ReplaceAll(strings.ReplaceAll(value, ",", ""), "−", "-")
	value = strings.ReplaceAll(value, "％", "%")
	num, percent := strings.CutSuffix(value, "%")
	if strings.Contains(num, ".") {
		num = strings.TrimSuffix(strings.TrimRight(num, "0"), ".")
	}
	if percent {
		return num + "%"
	}
	return num
}

type quantity struct{ value, unit string }

var unitWord = regexp.MustCompile(`^[\pL℃°µ%％/]+(?:[²³])?`)
var columnUnit = regexp.MustCompile(`[（(]([^()（）]+)[）)]$`)

func unitAfter(s string) string {
	s = strings.TrimSpace(s)
	u := unitWord.FindString(s)
	if next, _ := utf8.DecodeRuneInString(strings.TrimSpace(s[len(u):])); unicode.IsDigit(next) {
		for _, join := range []string{"降到", "与", "和", "至"} {
			if trimmed, ok := strings.CutSuffix(u, join); ok {
				return trimmed
			}
		}
	}
	return u
}

func readQuantity(text string, span []int) quantity {
	token := text[span[0]:span[1]]
	q := quantity{operandKey(token), unitAfter(text[span[1]:])}
	if strings.HasSuffix(q.value, "%") {
		q.unit = "%"
	}
	if prev, _ := utf8.DecodeLastRuneInString(text[:span[0]]); unicode.Is(unicode.Sc, prev) {
		q.unit = string(prev)
	}
	return q
}

func operandQuery(needles []string) ([]quantity, bool) {
	var values []quantity
	numeric := false
	var labelUnit string
	for _, text := range needles {
		if m := columnUnit.FindStringSubmatch(text); m != nil {
			labelUnit = strings.ReplaceAll(m[1], "％", "%")
		}
		if !operandPattern.MatchString(text) {
			continue
		}
		numeric = true
		lhs, _, formula := strings.Cut(text, "=")
		if len(lhs) > 256 || !formula && utf8.RuneCountInString(lhs) > 40 {
			return nil, true
		}
		spans := operandPattern.FindAllStringIndex(lhs, 9)
		if len(spans) > 8 || len(spans) > 1 && !formula {
			return nil, true
		}
		var parts []quantity
		for _, span := range spans {
			if !boundedHit(lhs, lhs[span[0]:span[1]], span[0]) {
				return nil, true
			}
			parts = append(parts, readQuantity(lhs, span))
		}
		if len(parts) == 0 {
			continue
		}
		if len(parts) == 1 && columnUnit.MatchString(text) && !formula {
			continue
		}
		if len(values) > 0 && !slices.Equal(values, parts) {
			return nil, true
		}
		values = parts
	}
	if len(values) == 1 && values[0].unit == "" && labelUnit != "" {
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
			if tail := strings.TrimSpace(text[i+n:]); usefulNeedle(tail) && (strings.TrimSpace(text[:i]) == sec.Heading || len(values) == 1 && strings.HasPrefix(tail, operandPattern.FindString(text))) {
				quotes = append(quotes, tail)
			}
		}
		if numeric && len(needles) == 1 && usefulNeedle(text) {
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
	for len(body) > 0 {
		line, rest, _ := strings.Cut(body, "\n")
		next, _, _ := strings.Cut(rest, "\n")
		start := base
		body = rest
		base += len(line) + 1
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
		if len(values) == 0 || !strings.Contains(line, values[0].value[:1]) && values[0].value[0] != '-' {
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
	var a, b int
	for i, want := range values {
		j := col + i
		cell := cells[j]
		span := operandPattern.FindStringIndex(cell)
		if span == nil || span[0] != 0 {
			return 0, 0, false
		}
		got := readQuantity(cell, span)
		if tail := strings.TrimSpace(cell[span[1]:]); tail != "" && tail != got.unit {
			return 0, 0, false
		}
		if m := columnUnit.FindStringSubmatch(header[j]); m != nil {
			u := strings.ReplaceAll(m[1], "％", "%")
			if got.unit != "" && got.unit != u {
				return 0, 0, false
			}
			got.unit = u
		}
		if got.value != want.value || want.unit != "" && got.unit != want.unit || want.unit == "" && got.unit == "%" {
			return 0, 0, false
		}
		if i == 0 {
			a = offsets[j]
		}
		b = offsets[j] + span[1]
	}
	return a, b, true
}

func proseOperands(line string, values []quantity, quotes []string) [][]int {
	var hits [][]int
	for _, quote := range quotes {
		if token := operandPattern.FindString(quote); len(values) == 1 && token != "" && strings.HasPrefix(quote, token) {
			continue
		}
		for pos := 0; pos < len(line); {
			i := strings.Index(line[pos:], quote)
			if i < 0 {
				break
			}
			a := pos + i
			pos = a + len(quote)
			next, _ := utf8.DecodeRuneInString(line[pos:])
			last, _ := utf8.DecodeLastRuneInString(quote)
			if boundedHit(line, quote, a) && (unicode.IsPunct(last) || !unicode.IsLetter(next) && next != '/') {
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
	spans := operandPattern.FindAllStringIndex(line, -1)
	for i := 0; i+len(values) <= len(spans); i++ {
		ok := true
		for k, want := range values {
			span := spans[i+k]
			token := line[span[0]:span[1]]
			before, after := line[:span[0]], line[span[1]:]
			if !boundedHit(line, token, span[0]) || strings.HasSuffix(before, "/") || strings.HasPrefix(after, "-") || strings.HasPrefix(after, "/") || readQuantity(line, span) != want {
				ok = false
				break
			}
		}
		if ok {
			a, b := spans[i][0], spans[i+len(values)-1][1]
			if len(values) == 1 && values[0].unit != "" {
				for _, sep := range []string{" ", ""} {
					if q := line[a:b] + sep + values[0].unit; slices.Contains(quotes, q) && strings.HasPrefix(line[a:], q) {
						b = a + len(q)
						break
					}
				}
			}
			hits = append(hits, []int{a, b})
		}
	}
	return hits
}
