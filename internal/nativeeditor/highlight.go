package nativeeditor

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui/editor"
)

const (
	quoteInk              = editor.TokenRegexp
	maxParagraphCodeLines = 64
	tokenCacheSize        = 64
)

type codeSpan struct {
	start int32
	end   int32
}

type mdLineFlags uint16

const (
	mdFlagInFence mdLineFlags = 1 << iota
	mdFlagQuote
	mdFlagCompleted
	mdFlagList
	mdFlagPara
	mdFlagMultiCode
	mdFlagUnmatchedTick
	mdFlagParaTickBefore
	mdFlagHasCommentToken
)

const mdCarryMask = mdFlagQuote | mdFlagCompleted | mdFlagList | mdFlagPara | mdFlagUnmatchedTick | mdFlagParaTickBefore

type mdLineState struct {
	fenceChar      byte
	fenceLen       uint8
	codeCount      uint8
	flags          mdLineFlags
	rev            uint32
	quoteStart     int32
	completedStart int32
	inlineCodes    [2]codeSpan
	extraCodes     []codeSpan
}

func (s *mdLineState) numCodes() int {
	return int(s.codeCount) + len(s.extraCodes)
}

func (s *mdLineState) codeAt(i int) codeSpan {
	if i < len(s.inlineCodes) {
		return s.inlineCodes[i]
	}
	return s.extraCodes[i-len(s.inlineCodes)]
}

func (s *mdLineState) clearCodes() {
	s.codeCount = 0
	s.extraCodes = s.extraCodes[:0]
}

func (s *mdLineState) addCode(start, end int) {
	sp := codeSpan{start: int32(start), end: int32(end)}
	if int(s.codeCount) < len(s.inlineCodes) {
		s.inlineCodes[s.codeCount] = sp
		s.codeCount++
		return
	}
	s.extraCodes = append(s.extraCodes, sp)
}

func carryEqual(a, b mdLineState) bool {
	return a.fenceChar == b.fenceChar && a.fenceLen == b.fenceLen && (a.flags&mdCarryMask) == (b.flags&mdCarryMask)
}

type dirtySpan struct {
	start          int
	end            int
	oldEndCarry    mdLineState
	hadInlineCross bool
	deletedBreak   bool
}

type cachedTokens struct {
	epoch  uint64
	line   int
	rev    uint32
	text   string
	tokens []editor.Token
}

type markdownHighlighter struct {
	editor.Highlighter
	text       editor.Snapshot
	lines      []mdLineState
	scratch    []editor.Token
	paraBuf    []byte
	cache      [tokenCacheSize]cachedTokens
	cacheEpoch uint64
	dirtyAfter int
}

func newMarkdownHighlighter(text editor.Snapshot, _ func()) editor.Highlighter {
	h := &markdownHighlighter{
		Highlighter: editor.NewTokenHighlighter(editor.LanguageNamed("Markdown").Tokenizer, text),
		cacheEpoch:  1,
		dirtyAfter:  1,
	}
	h.rebuild(text)
	return h
}

func (h *markdownHighlighter) rebuild(text editor.Snapshot) {
	h.text = text
	h.cacheEpoch++
	h.dirtyAfter = 1
	n := text.LineCount()
	if cap(h.lines) < n {
		h.lines = make([]mdLineState, n)
	} else {
		h.lines = h.lines[:n]
	}
	var prev mdLineState
	for i := 0; i < n; i++ {
		next := scanMarkdownLine(prev, text.Line(i), h.lines[i].extraCodes[:0], h.lines[i].rev+1)
		h.lines[i] = next
		prev = next
	}
	for i := 0; i < n; i++ {
		if h.lines[i].flags&mdFlagPara == 0 || h.lines[i].flags&mdFlagUnmatchedTick == 0 {
			continue
		}
		pStart, pEnd := h.paragraphBounds(i)
		if pEnd > pStart && h.paragraphNeedsCrossScan(pStart, pEnd) {
			h.rescanParagraphCode(pStart, pEnd)
		}
		i = pEnd
	}
}

func (h *markdownHighlighter) Unwrap() editor.Highlighter {
	return h.Highlighter
}

func (h *markdownHighlighter) Highlight(last int, budget time.Duration) bool {
	ok := h.Highlighter.Highlight(last, budget)
	if ok && last+1 > h.dirtyAfter {
		h.dirtyAfter = last + 1
	}
	return ok
}

func (h *markdownHighlighter) Edit(old, next editor.Snapshot, changes []editor.Change) {
	h.Highlighter.Edit(old, next, changes)
	h.text = next
	if len(changes) == 0 {
		if len(h.lines) != next.LineCount() || old.Version() != next.Version() {
			h.rebuild(next)
		}
		return
	}
	var dirtyBuf [8]dirtySpan
	dirty := dirtyBuf[:0]
	lineCountChanged := false
	for _, c := range changes {
		oldLine, oldEndLine := old.LineOf(c.OldStart), old.LineOf(c.OldEnd)
		newLine, newEndLine := next.LineOf(c.NewStart), next.LineOf(c.NewEnd)
		removed, added := oldEndLine-oldLine, newEndLine-newLine

		span := dirtySpan{start: newLine, end: newEndLine}
		if newLine < len(h.lines) {
			oldLast := min(newLine+removed, len(h.lines)-1)
			span.oldEndCarry = h.lines[oldLast]
			for k := newLine; k <= oldLast; k++ {
				f := h.lines[k].flags
				if f&(mdFlagMultiCode|mdFlagUnmatchedTick|mdFlagParaTickBefore) != 0 {
					span.hadInlineCross = true
				}
				if f&(mdFlagInFence|mdFlagHasCommentToken) != 0 {
					h.cacheEpoch++
				}
				if removed > 0 && f&mdFlagPara == 0 {
					span.deletedBreak = true
				}
			}
		}
		if removed != 0 || added != 0 {
			lineCountChanged = true
			from := min(newLine+1, len(h.lines))
			rem := min(removed, len(h.lines)-from)
			h.lines = spliceLineStates(h.lines, from, rem, added)
		}
		if len(dirty) > 0 && span.start <= dirty[len(dirty)-1].end {
			prev := &dirty[len(dirty)-1]
			if span.end > prev.end || removed > 0 {
				prev.end = max(prev.end, span.end)
				prev.oldEndCarry = span.oldEndCarry
			}
			prev.hadInlineCross = prev.hadInlineCross || span.hadInlineCross
			prev.deletedBreak = prev.deletedBreak || span.deletedBreak
		} else {
			dirty = append(dirty, span)
		}
	}
	if len(h.lines) != next.LineCount() {
		h.rebuild(next)
		return
	}
	if lineCountChanged {
		h.cacheEpoch++
	}
	for _, sp := range dirty {
		h.dirtyAfter = min(h.dirtyAfter, sp.start+1)
		needPara := sp.hadInlineCross || sp.deletedBreak
		lastUpdated := sp.end
		for i := sp.start; i <= sp.end; i++ {
			var prev mdLineState
			if i > 0 {
				prev = h.lines[i-1]
			}
			oldSt := h.lines[i]
			newSt := scanMarkdownLine(prev, next.Line(i), oldSt.extraCodes[:0], oldSt.rev+1)
			if oldSt.flags&(mdFlagInFence|mdFlagHasCommentToken) != 0 || newSt.flags&(mdFlagInFence|mdFlagHasCommentToken) != 0 {
				h.cacheEpoch++
			}
			if oldSt.flags&(mdFlagMultiCode|mdFlagUnmatchedTick|mdFlagParaTickBefore) != 0 ||
				newSt.flags&(mdFlagUnmatchedTick|mdFlagParaTickBefore) != 0 {
				needPara = true
			}
			h.lines[i] = newSt
		}
		if sp.end+1 < len(h.lines) && !carryEqual(sp.oldEndCarry, h.lines[sp.end]) {
			for i := sp.end + 1; i < len(h.lines); i++ {
				oldSt := h.lines[i]
				newSt := scanMarkdownLine(h.lines[i-1], next.Line(i), oldSt.extraCodes[:0], oldSt.rev+1)
				if oldSt.flags&(mdFlagInFence|mdFlagHasCommentToken) != 0 || newSt.flags&(mdFlagInFence|mdFlagHasCommentToken) != 0 {
					h.cacheEpoch++
				}
				if oldSt.flags&(mdFlagMultiCode|mdFlagUnmatchedTick|mdFlagParaTickBefore) != 0 ||
					newSt.flags&(mdFlagUnmatchedTick|mdFlagParaTickBefore) != 0 {
					needPara = true
				}
				h.lines[i] = newSt
				lastUpdated = i
				if carryEqual(oldSt, newSt) {
					break
				}
			}
		}
		if needPara {
			h.refreshParagraphsInRange(max(0, sp.start-1), min(len(h.lines)-1, lastUpdated+1))
		}
	}
}

func spliceLineStates(lines []mdLineState, from, removed, added int) []mdLineState {
	oldLen := len(lines)
	newLen := oldLen - removed + added
	if newLen > cap(lines) {
		grow := max(newLen, cap(lines)*2)
		next := make([]mdLineState, newLen, grow)
		copy(next, lines[:from])
		copy(next[from+added:], lines[from+removed:])
		return next
	}
	if newLen > oldLen {
		lines = lines[:newLen]
		copy(lines[from+added:], lines[from+removed:oldLen])
	} else {
		copy(lines[from+added:], lines[from+removed:])
		clear(lines[newLen:oldLen])
		lines = lines[:newLen]
	}
	clear(lines[from : from+added])
	return lines
}

func (h *markdownHighlighter) refreshParagraphsInRange(from, to int) {
	for i := from; i <= to; i++ {
		if h.lines[i].flags&mdFlagPara == 0 {
			continue
		}
		pStart, pEnd := h.paragraphBounds(i)
		if pStart == pEnd {
			if h.lines[pStart].flags&mdFlagMultiCode != 0 {
				var prev mdLineState
				if pStart > 0 {
					prev = h.lines[pStart-1]
				}
				h.lines[pStart] = scanMarkdownLine(prev, h.text.Line(pStart), h.lines[pStart].extraCodes[:0], h.lines[pStart].rev+1)
			}
			continue
		}
		if h.paragraphNeedsCrossScan(pStart, pEnd) {
			h.rescanParagraphCode(pStart, pEnd)
		}
		i = pEnd
	}
}

func (h *markdownHighlighter) paragraphBounds(line int) (int, int) {
	pStart := line
	for pStart > 0 && line-pStart < maxParagraphCodeLines/2 && h.lines[pStart-1].flags&mdFlagPara != 0 {
		pStart--
	}
	pEnd := line
	for pEnd+1 < len(h.lines) && pEnd-pStart+1 < maxParagraphCodeLines && h.lines[pEnd+1].flags&mdFlagPara != 0 {
		pEnd++
	}
	return pStart, pEnd
}

func (h *markdownHighlighter) paragraphNeedsCrossScan(pStart, pEnd int) bool {
	for i := pStart; i <= pEnd; i++ {
		f := h.lines[i].flags
		if f&mdFlagMultiCode != 0 {
			return true
		}
		if i < pEnd && f&mdFlagUnmatchedTick != 0 {
			return true
		}
	}
	return false
}

func (h *markdownHighlighter) rescanParagraphCode(pStart, pEnd int) {
	count := pEnd - pStart + 1
	var starts [maxParagraphCodeLines + 1]int
	var lens [maxParagraphCodeLines]int
	h.paraBuf = h.paraBuf[:0]
	for i := 0; i < count; i++ {
		lineIdx := pStart + i
		st := &h.lines[lineIdx]
		st.clearCodes()
		st.flags &^= mdFlagMultiCode | mdFlagUnmatchedTick | mdFlagParaTickBefore
		st.rev++
		if i > 0 {
			h.paraBuf = append(h.paraBuf, '\n')
		}
		starts[i] = len(h.paraBuf)
		text := h.text.Line(lineIdx)
		lens[i] = len(text)
		h.paraBuf = append(h.paraBuf, text...)
	}
	starts[count] = len(h.paraBuf) + 1

	buf := h.paraBuf
	n := len(buf)
	lineOfOffset := func(off int) (int, int) {
		lo, hi := 0, count-1
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if starts[mid] <= off {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		return lo, off - starts[lo]
	}

	unmatchedSeen := false
	firstUnmatchedLine := count
	for i := 0; i < n; {
		c := buf[i]
		if c == '\\' && i+1 < n && isASCIIPunct(buf[i+1]) {
			i += 2
			continue
		}
		if c != '`' {
			i++
			continue
		}
		j := i + 1
		for j < n && buf[j] == '`' {
			j++
		}
		run := j - i
		closeEnd := findClosingBackticksBytes(buf, j, run)
		if closeEnd > 0 {
			l0, c0 := lineOfOffset(i)
			l1, c1 := lineOfOffset(closeEnd - 1)
			c1++
			if l0 == l1 {
				h.lines[pStart+l0].addCode(c0, c1)
			} else {
				for l := l0; l <= l1; l++ {
					h.lines[pStart+l].flags |= mdFlagMultiCode
				}
				h.lines[pStart+l0].addCode(c0, lens[l0])
				for l := l0 + 1; l < l1; l++ {
					if lens[l] > 0 {
						h.lines[pStart+l].addCode(0, lens[l])
					}
				}
				h.lines[pStart+l1].addCode(0, c1)
			}
			i = closeEnd
			continue
		}
		l, _ := lineOfOffset(i)
		h.lines[pStart+l].flags |= mdFlagUnmatchedTick
		if !unmatchedSeen || l < firstUnmatchedLine {
			unmatchedSeen = true
			firstUnmatchedLine = l
		}
		i = j
	}
	if unmatchedSeen {
		for l := firstUnmatchedLine + 1; l < count; l++ {
			h.lines[pStart+l].flags |= mdFlagParaTickBefore
		}
	}
}

func scanMarkdownLine(prev mdLineState, line string, extraBuf []codeSpan, rev uint32) mdLineState {
	st := mdLineState{rev: rev, extraCodes: extraBuf[:0]}
	n := len(line)
	if hasHTMLCommentMarker(line) {
		st.flags |= mdFlagHasCommentToken
	}
	indent := 0
	for indent < n && line[indent] == ' ' {
		indent++
	}

	if prev.fenceChar != 0 {
		st.flags |= mdFlagInFence
		if indent < 4 && indent < n && line[indent] == prev.fenceChar {
			run := 0
			for indent+run < n && line[indent+run] == prev.fenceChar {
				run++
			}
			if run >= int(prev.fenceLen) && onlySpacesOrTabs(line[indent+run:]) {
				return st
			}
		}
		st.fenceChar = prev.fenceChar
		st.fenceLen = prev.fenceLen
		return st
	}

	if indent < 4 && indent+2 < n && (line[indent] == '`' || line[indent] == '~') {
		ch := line[indent]
		run := 0
		for indent+run < n && line[indent+run] == ch {
			run++
		}
		if run >= 3 && (ch == '~' || strings.IndexByte(line[indent+run:], '`') < 0) {
			st.fenceChar = ch
			st.fenceLen = uint8(min(run, 255))
			st.flags |= mdFlagInFence
			return st
		}
	}

	pos := indent
	hasQuoteMarker := false
	if indent < 4 && pos < n && line[pos] == '>' {
		hasQuoteMarker = true
		st.flags |= mdFlagQuote
		st.quoteStart = int32(pos)
		for pos < n && line[pos] == '>' {
			pos++
			if pos < n && (line[pos] == ' ' || line[pos] == '\t') {
				pos++
			}
			for pos < n && line[pos] == ' ' {
				pos++
			}
		}
	}

	if pos >= n || onlySpacesOrTabs(line[pos:]) {
		return st
	}

	if !hasQuoteMarker && (indent >= 4 || (indent == 0 && line[0] == '\t')) && prev.flags&(mdFlagPara|mdFlagList) == 0 {
		return st
	}

	rest := line[pos:]
	isHeading := !hasQuoteMarker && atxHeadingMarkerEnd(line) > 0
	if !isHeading && hasQuoteMarker {
		isHeading = atxHeadingMarkerEnd(rest) > 0
	}
	isBreak := isThematicBreak(rest)
	isSetext := !hasQuoteMarker && prev.flags&mdFlagPara != 0 && isSetextUnderline(rest)

	listMarkerEnd, isList := parseListMarker(rest)
	if isList && !isBreak {
		st.flags |= mdFlagList
		if isCheckedTaskAfterMarker(rest[listMarkerEnd:]) {
			st.flags |= mdFlagCompleted
			st.completedStart = int32(pos)
		}
	}

	if !hasQuoteMarker && !isHeading && !isBreak && !isSetext && !isList {
		if prev.flags&mdFlagQuote != 0 && prev.flags&mdFlagPara != 0 {
			st.flags |= mdFlagQuote
			st.quoteStart = 0
		}
		if prev.flags&mdFlagCompleted != 0 && prev.flags&mdFlagPara != 0 {
			st.flags |= mdFlagCompleted
			st.completedStart = 0
		}
	}

	isTableRow := rest[0] == '|'
	if !isHeading && !isBreak && !isSetext && !isTableRow {
		st.flags |= mdFlagPara
		if prev.flags&mdFlagPara != 0 && prev.flags&(mdFlagUnmatchedTick|mdFlagParaTickBefore) != 0 {
			st.flags |= mdFlagParaTickBefore
		}
	}

	if strings.IndexByte(line, '`') >= 0 {
		scanLineInlineCode(&st, line)
	}
	return st
}

func hasHTMLCommentMarker(line string) bool {
	if strings.IndexByte(line, '-') < 0 {
		return false
	}
	return strings.Contains(line, "<!--") || strings.Contains(line, "-->")
}

func scanLineInlineCode(st *mdLineState, s string) {
	n := len(s)
	for i := 0; i < n; {
		c := s[i]
		if c == '\\' && i+1 < n && isASCIIPunct(s[i+1]) {
			i += 2
			continue
		}
		if c != '`' {
			i++
			continue
		}
		j := i + 1
		for j < n && s[j] == '`' {
			j++
		}
		run := j - i
		closeEnd := findClosingBackticksString(s, j, run)
		if closeEnd > 0 {
			st.addCode(i, closeEnd)
			i = closeEnd
			continue
		}
		st.flags |= mdFlagUnmatchedTick
		i = j
	}
}

func findClosingBackticksString(s string, from, run int) int {
	n := len(s)
	for i := from; i < n; {
		k := strings.IndexByte(s[i:], '`')
		if k < 0 {
			return 0
		}
		i += k
		j := i + 1
		for j < n && s[j] == '`' {
			j++
		}
		if j-i == run {
			return j
		}
		i = j
	}
	return 0
}

func findClosingBackticksBytes(s []byte, from, run int) int {
	n := len(s)
	for i := from; i < n; {
		k := -1
		for p := i; p < n; p++ {
			if s[p] == '`' {
				k = p - i
				break
			}
		}
		if k < 0 {
			return 0
		}
		i += k
		j := i + 1
		for j < n && s[j] == '`' {
			j++
		}
		if j-i == run {
			return j
		}
		i = j
	}
	return 0
}

func isASCIIPunct(c byte) bool {
	return (c >= '!' && c <= '/') || (c >= ':' && c <= '@') || (c >= '[' && c <= '`') || (c >= '{' && c <= '~')
}

func onlySpacesOrTabs(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' {
			return false
		}
	}
	return true
}

func isThematicBreak(s string) bool {
	if len(s) < 3 {
		return false
	}
	ch := s[0]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	count := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ch:
			count++
		case ' ', '\t':
		default:
			return false
		}
	}
	return count >= 3
}

func isSetextUnderline(s string) bool {
	if len(s) == 0 {
		return false
	}
	ch := s[0]
	if ch != '=' && ch != '-' {
		return false
	}
	i := 0
	for i < len(s) && s[i] == ch {
		i++
	}
	return onlySpacesOrTabs(s[i:])
}

func parseListMarker(s string) (int, bool) {
	n := len(s)
	if n < 2 {
		return 0, false
	}
	if (s[0] == '-' || s[0] == '*' || s[0] == '+') && (s[1] == ' ' || s[1] == '\t') {
		i := 1
		for i < n && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		return i, true
	}
	if s[0] >= '0' && s[0] <= '9' {
		j := 0
		for j < n && j < 9 && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j > 0 && j+1 < n && (s[j] == '.' || s[j] == ')') && (s[j+1] == ' ' || s[j+1] == '\t') {
			i := j + 1
			for i < n && (s[i] == ' ' || s[i] == '\t') {
				i++
			}
			return i, true
		}
	}
	return 0, false
}

func isCheckedTaskAfterMarker(s string) bool {
	if len(s) < 5 {
		return false
	}
	if s[0] != '[' || (s[1] != 'x' && s[1] != 'X') || s[2] != ']' || (s[3] != ' ' && s[3] != '\t') {
		return false
	}
	return !onlySpacesOrTabs(s[4:])
}

func (h *markdownHighlighter) Tokens(line int, text string, dst []editor.Token) ([]editor.Token, bool) {
	canCache := line >= 0 && line < len(h.lines) && line < h.dirtyAfter
	if canCache {
		st := &h.lines[line]
		slot := &h.cache[line&(tokenCacheSize-1)]
		if slot.epoch == h.cacheEpoch && slot.line == line && slot.rev == st.rev && slot.text == text {
			return append(dst, slot.tokens...), true
		}
	}
	start := len(dst)
	dst, final := h.Highlighter.Tokens(line, text, dst)
	if line < 0 || line >= len(h.lines) {
		return splitATXHeadingMarker(text, dst, start), final
	}
	st := &h.lines[line]
	codeTotal := st.numCodes()
	hasCode := codeTotal > 0
	hasQuote := st.flags&mdFlagQuote != 0
	hasCompleted := st.flags&mdFlagCompleted != 0
	if !hasCode && !hasQuote && !hasCompleted {
		dst = splitATXHeadingMarker(text, dst, start)
	} else {
		var stackBuf [64]editor.Token
		nBase := len(dst) - start
		var base []editor.Token
		if nBase <= len(stackBuf) {
			base = stackBuf[:nBase]
			copy(base, dst[start:])
		} else {
			h.scratch = append(h.scratch[:0], dst[start:]...)
			base = h.scratch
		}
		dst = dst[:start]
		codeIdx := 0
		quoteStart := int(st.quoteStart)
		completedStart := int(st.completedStart)
		pos := 0
		for _, token := range base {
			for pos < token.End {
				end, kind := token.End, token.Kind
				if hasCode {
					for codeIdx < codeTotal && int(st.codeAt(codeIdx).end) <= pos {
						codeIdx++
					}
					if codeIdx < codeTotal {
						sp := st.codeAt(codeIdx)
						if int(sp.start) > pos {
							end = min(end, int(sp.start))
						} else {
							kind = editor.TokenCode
							end = min(end, int(sp.end))
						}
					}
				}
				if hasQuote {
					if quoteStart > pos {
						end = min(end, quoteStart)
					} else {
						kind = quoteInk
					}
				}
				if hasCompleted {
					if completedStart > pos {
						end = min(end, completedStart)
					} else {
						kind = editor.TokenDeleted
					}
				}
				nextPos := max(pos+1, end)
				dst = append(dst, editor.Token{End: nextPos, Kind: kind})
				pos = nextPos
			}
		}
		dst = splitATXHeadingMarker(text, dst, start)
	}
	if final && canCache {
		slot := &h.cache[line&(tokenCacheSize-1)]
		slot.epoch = h.cacheEpoch
		slot.line = line
		slot.rev = st.rev
		slot.text = text
		slot.tokens = append(slot.tokens[:0], dst[start:]...)
	}
	return dst, final
}

func splitATXHeadingMarker(text string, dst []editor.Token, start int) []editor.Token {
	marker := atxHeadingMarkerEnd(text)
	if marker == 0 {
		return dst
	}
	tokenStart := 0
	for i := start; i < len(dst); i++ {
		token := dst[i]
		if token.End < marker {
			tokenStart = token.End
			continue
		}
		if token.Kind != editor.TokenHeading || tokenStart >= marker {
			return dst
		}
		if token.End == marker {
			dst[i].Kind = editor.TokenPunctuation
			return dst
		}
		dst = append(dst, editor.Token{})
		copy(dst[i+2:], dst[i+1:len(dst)-1])
		dst[i] = editor.Token{End: marker, Kind: editor.TokenPunctuation}
		dst[i+1] = editor.Token{End: token.End, Kind: editor.TokenHeading}
		return dst
	}
	return dst
}

func atxHeadingMarkerEnd(text string) int {
	indent := 0
	for indent < len(text) && text[indent] == ' ' {
		indent++
	}
	if indent > 3 {
		return 0
	}
	end := indent
	for end < len(text) && text[end] == '#' {
		end++
	}
	if end == indent || end-indent > 6 {
		return 0
	}
	if end < len(text) && text[end] != ' ' && text[end] != '\t' {
		return 0
	}
	return end
}
