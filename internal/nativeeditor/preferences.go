package nativeeditor

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/egoist/mygo/ui/markdown/parser"
)

type foldEntry struct {
	Base      string `json:"base"`
	Index     int    `json:"idx"`
	Signature string `json:"sig"`
}
type readingPreferences struct {
	pending []foldEntry
	widths  map[string][]float32
	save    func(string, string)
}

func (d *Document) SetReadingPreferences(folds, widths string, save func(string, string)) {
	var entries struct {
		Entries []foldEntry `json:"entries"`
	}
	var stored map[string][]float32
	json.Unmarshal([]byte(folds), &entries)
	json.Unmarshal([]byte(widths), &stored)
	d.preferences = readingPreferences{pending: entries.Entries, widths: stored, save: save}
	d.folded = nil
	d.tables = nil
	d.preview.dirty = true
	d.bump()
}

func inlineText(d *parser.Document, i int) string {
	var s strings.Builder
	for _, in := range d.Inlines(i) {
		switch in.Kind {
		case parser.Text, parser.Code, parser.Mention, parser.Reference, parser.Math:
			s.WriteString(in.Text)
		case parser.SoftBreak, parser.LineBreak:
			s.WriteByte('\n')
		case parser.HTML:
			if isHTMLLineBreak(in.Text) {
				s.WriteByte('\n')
			}
		case parser.FootnoteRef:
			s.WriteString("[^" + in.Text + "]")
		}
	}
	return s.String()
}

func isHTMLLineBreak(tag string) bool {
	t := strings.ToLower(strings.Join(strings.Fields(tag), ""))
	return t == "<br>" || t == "<br/>"
}

func (p *previewLayout) foldEntries() map[string]foldEntry {
	p.ensureDocument()
	result := map[string]foldEntry{}
	for _, section := range p.sections {
		b := p.document.Block(section.block)
		label := inlineText(p.document, section.block)
		var body []string
		for j := b.Next; j < section.next; j++ {
			n := p.document.Block(j)
			switch n.Kind {
			case parser.Heading, parser.Paragraph, parser.TableCell:
				body = append(body, inlineText(p.document, j))
			case parser.CodeBlock:
				if len(strings.Fields(n.Info())) <= 1 && n.Language() != "mermaid" {
					body = append(body, strings.TrimSuffix(p.document.Lines(j), "\n"))
				}
			case parser.FootnoteDefinition, parser.MathBlock, parser.HTMLBlock:
				j = n.Next - 1
			case parser.Quote:
				if n.Alert != parser.NoAlert {
					j = n.Next - 1
				}
			}
		}
		level := strconv.Itoa(b.Level)
		h := uint32(5381)
		for _, u := range utf16.Encode([]rune("heading|" + level + "|" + label + "|" + strings.Join(body, " "))) {
			h = h*33 + uint32(u)
		}
		result[section.key] = foldEntry{Base: "h" + level + ":" + strings.ToLower(strings.Join(strings.Fields(label), " ")), Index: section.order, Signature: strconv.FormatUint(uint64(h), 10)}
	}
	return result
}

func headingKey(level int, title string, i int) string {
	return strconv.Itoa(level) + ":" + title + ":" + strconv.Itoa(i)
}

func (p *previewLayout) restoreFolds() {
	prefs := &p.owner.preferences
	if len(prefs.pending) == 0 {
		return
	}
	bySig := map[string][]string{}
	entries := p.foldEntries()
	for key, entry := range entries {
		bySig[entry.Signature] = append(bySig[entry.Signature], key)
	}
	p.owner.folded = map[string]bool{}
	for _, entry := range prefs.pending {
		keys := bySig[entry.Signature]
		if len(keys) == 1 {
			p.owner.folded[keys[0]] = true
			continue
		}
		for _, key := range keys {
			if entries[key] == entry {
				p.owner.folded[key] = true
			}
		}
	}
	prefs.pending = nil
}
func (p *previewLayout) saveFolds() {
	if p.owner.preferences.save == nil {
		return
	}
	entries := []foldEntry{}
	for key, e := range p.foldEntries() {
		if p.owner.folded[key] {
			entries = append(entries, e)
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Base == entries[j].Base {
			return entries[i].Index < entries[j].Index
		}
		return entries[i].Base < entries[j].Base
	})
	data, _ := json.Marshal(struct {
		Entries []foldEntry `json:"entries"`
	}{entries})
	p.owner.preferences.save("folds", string(data))
}

func tableSignature(n int, rows [][]string) string {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.Encode([]any{n, rows})
	hash := uint32(5381)
	for _, r := range strings.TrimSuffix(out.String(), "\n") {
		hash = hash*33 ^ uint32(r)
	}
	return strconv.Itoa(n) + ":" + strconv.FormatUint(uint64(hash), 36)
}
func firstTableRow(rows [][]string) []string {
	if len(rows) == 0 {
		return nil
	}
	return rows[0]
}

func tablePreferenceKey(ordinal, columns int, header []string) string {
	return "v2:" + strconv.Itoa(ordinal) + ":" + tableSignature(columns, [][]string{header})
}

func tablePlacePrefix(key string) string {
	parts := strings.Split(key, ":")
	if len(parts) != 4 || parts[0] != "v2" {
		return ""
	}
	return strings.Join(parts[:3], ":") + ":"
}

func (p *readingPreferences) restoreTable(m *readingTable, minWidth float32) {
	if saved, ok := p.widths[m.preferenceKey]; ok && m.restoreWidths(saved, minWidth) {
		return
	} else if !ok {
		prefix := tablePlacePrefix(m.preferenceKey)
		var candidate []float32
		matches := 0
		for key, widths := range p.widths {
			if prefix != "" && strings.HasPrefix(key, prefix) {
				candidate = widths
				matches++
			}
		}
		if matches == 1 && m.restoreWidths(candidate, minWidth) {
			return
		}
	}
	var saved []float32
	count := 0
	for key, w := range p.widths {
		_, sig, _ := strings.Cut(key, ":")
		if sig == m.signature {
			saved = w
			count++
		}
	}
	if count == 1 {
		m.restoreWidths(saved, minWidth)
	}
}

func (m *readingTable) restoreWidths(saved []float32, minWidth float32) bool {
	if len(saved) != len(m.widths) {
		return false
	}
	for _, w := range saved {
		if w < minWidth {
			return false
		}
	}
	copy(m.widths, saved)
	m.manual = true
	return true
}

type tableWidthSnapshot struct {
	stateID uint64
	key     string
	widths  []float32
}

func (d *Document) recordTableWidths(stateID uint64, key string, widths []float32) {
	if key == "" || len(widths) == 0 {
		return
	}
	copied := append([]float32(nil), widths...)
	for i := len(d.tableHistory) - 1; i >= 0; i-- {
		if d.tableHistory[i].stateID == stateID && d.tableHistory[i].key == key {
			d.tableHistory[i].widths = copied
			return
		}
	}
	d.tableHistory = append(d.tableHistory, tableWidthSnapshot{stateID: stateID, key: key, widths: copied})
}

func (d *Document) restoreTableHistoryExact(stateID uint64, m *readingTable, minWidth float32) bool {
	for i := len(d.tableHistory) - 1; i >= 0; i-- {
		entry := d.tableHistory[i]
		if entry.stateID == stateID && entry.key == m.preferenceKey && len(entry.widths) == len(m.widths) {
			if m.restoreWidths(entry.widths, minWidth) {
				m.resave = true
				return true
			}
		}
	}
	return false
}

func (d *Document) restoreTableHistory(stateID uint64, m *readingTable, minWidth float32) bool {
	if d.restoreTableHistoryExact(stateID, m, minWidth) {
		return true
	}
	bestIdx := -1
	var bestID uint64
	for i, entry := range d.tableHistory {
		if entry.stateID <= stateID && entry.key == m.preferenceKey && len(entry.widths) == len(m.widths) {
			if bestIdx < 0 || entry.stateID >= bestID {
				bestID = entry.stateID
				bestIdx = i
			}
		}
	}
	if bestIdx >= 0 && m.restoreWidths(d.tableHistory[bestIdx].widths, minWidth) {
		m.resave = true
		return true
	}
	return false
}

func (d *Document) saveTables() {
	if d.preferences.save == nil {
		return
	}
	widths := map[string][]float32{}
	for at, t := range d.tables {
		if t.manual {
			key := t.preferenceKey
			if key == "" {
				key = strconv.Itoa(at) + ":" + t.signature
			}
			widths[key] = append([]float32(nil), t.widths...)
		}
	}
	p := &d.preview
	if p.document != nil && len(p.hiddenRanges) > 0 && len(d.preferences.widths) > 0 {
		p.ensureDocument()
		ordinal := 0
		for i := 1; i < p.document.Len(); i++ {
			block := p.document.Block(i)
			if block.Kind != parser.Table {
				continue
			}
			if p.foldHidesOffset(block.Start) {
				var labels [][]string
				for row := range p.document.Children(i) {
					var cells []string
					for cell := range p.document.Children(row) {
						cells = append(cells, inlineText(p.document, cell))
					}
					labels = append(labels, cells)
				}
				columns := len(block.Align)
				key := tablePreferenceKey(ordinal, columns, firstTableRow(labels))
				if _, ok := widths[key]; !ok {
					table := readingTable{preferenceKey: key, signature: tableSignature(columns, labels), widths: make([]float32, columns)}
					d.preferences.restoreTable(&table, d.editorTokensPeek().TableColumnResizeMin)
					if table.manual {
						widths[key] = table.widths
					}
				}
			}
			ordinal++
		}
	}
	d.preferences.widths = widths
	data, _ := json.Marshal(widths)
	d.preferences.save("table-widths", string(data))
}
