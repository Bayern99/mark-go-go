package nativeeditor

import (
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"
)

type paraSpan struct {
	start, end         int
	startLine, endLine int
}

func (p *previewLayout) ensureDocument() {
	if !p.documentStale || p.owner == nil {
		return
	}
	p.documentStale = false
	if p.document == nil {
		p.document = parser.New(parser.Default | parser.ExtDollarMath)
	}
	p.document.Set(p.owner.state.Buffer.Snapshot().String())
}

func (p *previewLayout) ensureDisplay() {
	if !p.displayDirty || p.owner == nil {
		return
	}
	p.displayDirty = false
	p.indexDisplay(p.owner.state.Buffer.Snapshot().String())
}

func (p *previewLayout) diffSnapshots(oldSnap, newSnap editor.Snapshot) (oldStart, oldEnd, newStart, newEnd int, ok bool) {
	oldLen, newLen := oldSnap.Len(), newSnap.Len()
	p.oldChunks = p.oldChunks[:0]
	oldSnap.Chunks(0, oldLen, func(s string) bool {
		if len(s) > 0 {
			p.oldChunks = append(p.oldChunks, s)
		}
		return true
	})
	p.newChunks = p.newChunks[:0]
	newSnap.Chunks(0, newLen, func(s string) bool {
		if len(s) > 0 {
			p.newChunks = append(p.newChunks, s)
		}
		return true
	})

	prefix := 0
	oi, oo := 0, 0
	ni, no := 0, 0
	for oi < len(p.oldChunks) && ni < len(p.newChunks) {
		a := p.oldChunks[oi][oo:]
		b := p.newChunks[ni][no:]
		n := min(len(a), len(b))
		if a[:n] == b[:n] {
			prefix += n
			oo += n
			if oo == len(p.oldChunks[oi]) {
				oi++
				oo = 0
			}
			no += n
			if no == len(p.newChunks[ni]) {
				ni++
				no = 0
			}
			continue
		}
		for k := range n {
			if a[k] != b[k] {
				prefix += k
				goto foundPrefix
			}
		}
	}
foundPrefix:
	if prefix == oldLen && prefix == newLen {
		return prefix, prefix, prefix, prefix, true
	}

	maxSuffix := min(oldLen, newLen) - prefix
	suffix := 0
	oi = len(p.oldChunks) - 1
	oo = 0
	if oi >= 0 {
		oo = len(p.oldChunks[oi])
	}
	ni = len(p.newChunks) - 1
	no = 0
	if ni >= 0 {
		no = len(p.newChunks[ni])
	}
	for suffix < maxSuffix && oi >= 0 && ni >= 0 {
		n := min(oo, no, maxSuffix-suffix)
		a := p.oldChunks[oi][oo-n : oo]
		b := p.newChunks[ni][no-n : no]
		if a == b {
			suffix += n
			oo -= n
			if oo == 0 {
				oi--
				if oi >= 0 {
					oo = len(p.oldChunks[oi])
				}
			}
			no -= n
			if no == 0 {
				ni--
				if ni >= 0 {
					no = len(p.newChunks[ni])
				}
			}
			continue
		}
		for k := n - 1; k >= 0; k-- {
			if a[k] != b[k] {
				suffix += n - 1 - k
				goto foundSuffix
			}
		}
	}
foundSuffix:
	return prefix, oldLen - suffix, prefix, newLen - suffix, true
}

func lineStartsBlockSyntax(line string) bool {
	if strings.TrimSpace(line) == "" {
		return true
	}
	spaces := 0
	i := 0
	for i < len(line) && line[i] == ' ' {
		spaces++
		i++
	}
	if spaces >= 4 || (i < len(line) && line[i] == '\t') {
		return true
	}
	if i >= len(line) {
		return true
	}
	switch line[i] {
	case '#', '>', '-', '*', '+', '`', '~', '|', '=', '$', '<', '[':
		return true
	}
	if line[i] >= '0' && line[i] <= '9' {
		return true
	}
	return false
}

func hasSensitiveInlineChars(s string) bool {
	for i := range len(s) {
		switch s[i] {
		case '[', ']', '(', ')', '<', '>', '$', '!', '\\', '&', '|', ':':
			return true
		}
	}
	return false
}

func inlinesHaveComplexKind(inlines []parser.Inline) bool {
	for _, in := range inlines {
		switch in.Kind {
		case parser.Image, parser.Link, parser.FootnoteRef, parser.Math:
			return true
		}
	}
	return false
}

func (p *previewLayout) tryIncrementalBuild(buffer *editor.Buffer) (ok bool, replsChanged bool) {
	if p.dirty || p.document == nil || !p.applied || p.owner == nil || p.owner.inlineOnly || p.owner.draft != nil {
		return false, false
	}
	if p.lastSnap.Len() == 0 || len(p.paraSpans) == 0 {
		return false, false
	}
	nextSnap := buffer.Snapshot()
	if nextSnap.LineCount() != p.lastSnap.LineCount() {
		return false, false
	}
	oldStart, oldEnd, newStart, newEnd, diffOK := p.diffSnapshots(p.lastSnap, nextSnap)
	if !diffOK {
		return false, false
	}
	if oldStart == oldEnd && newStart == newEnd {
		p.version = nextSnap.Version()
		p.lastSnap = nextSnap
		p.syncTableVersions(p.version)
		return true, false
	}
	editLine := p.lastSnap.LineOf(oldStart)
	if editLine != p.lastSnap.LineOf(oldEnd) || editLine != nextSnap.LineOf(newStart) || editLine != nextSnap.LineOf(newEnd) {
		return false, false
	}
	spanIdx := sort.Search(len(p.paraSpans), func(i int) bool { return p.paraSpans[i].endLine >= editLine })
	if spanIdx >= len(p.paraSpans) {
		return false, false
	}
	sp := p.paraSpans[spanIdx]
	if editLine < sp.startLine || oldStart < sp.start || oldEnd > sp.end {
		return false, false
	}
	if p.foldHidesOffset(sp.start) {
		return false, false
	}
	newLine := nextSnap.Line(editLine)
	if lineStartsBlockSyntax(newLine) {
		return false, false
	}
	if hasSensitiveInlineChars(p.lastSnap.Slice(oldStart, oldEnd)) || hasSensitiveInlineChars(nextSnap.Slice(newStart, newEnd)) {
		return false, false
	}

	delta := newEnd - oldEnd
	newParaEnd := sp.end + delta
	if newParaEnd < sp.start || newParaEnd > nextSnap.Len() {
		return false, false
	}
	newParaText := nextSnap.Slice(sp.start, newParaEnd)
	if p.scratchDoc == nil {
		p.scratchDoc = parser.New(parser.Default | parser.ExtDollarMath)
	}
	p.scratchDoc.Set(newParaText)
	if p.scratchDoc.Len() != 2 {
		return false, false
	}
	pb := p.scratchDoc.Block(1)
	if pb.Kind != parser.Paragraph || pb.Start != 0 || pb.End != len(newParaText) {
		return false, false
	}
	inlines := p.scratchDoc.Inlines(1)
	if imageOnlyParagraph(inlines) || inlinesHaveComplexKind(inlines) {
		return false, false
	}

	lo := sort.Search(len(p.replacements), func(i int) bool { return p.replacements[i].Start >= sp.start })
	hi := lo
	for hi < len(p.replacements) && p.replacements[hi].Start < sp.end {
		if p.replacements[hi].Content != nil {
			return false, false
		}
		hi++
	}

	savedRepls := p.replacements
	savedReadable := p.readable
	savedShift := p.shift

	p.scratchRepls = p.scratchRepls[:0]
	if p.scratchReadable == nil {
		p.scratchReadable = make(map[int]string, 8)
	} else {
		clear(p.scratchReadable)
	}
	p.replacements = p.scratchRepls
	p.readable = p.scratchReadable
	p.shift = sp.start
	p.inlineContent(newParaText, pb, inlines)
	localRepls := p.replacements
	slices.SortStableFunc(localRepls, func(a, b editor.Replacement) int { return a.Start - b.Start })

	p.replacements = savedRepls
	p.readable = savedReadable
	p.shift = savedShift
	p.scratchRepls = localRepls[:0]

	oldLocal := p.replacements[lo:hi]
	sameRepls := len(localRepls) == len(oldLocal)
	if sameRepls {
		for k := range localRepls {
			a, b := localRepls[k], oldLocal[k]
			if oldStart < b.End && oldEnd > b.Start {
				sameRepls = false
				break
			}
			bStart := shiftStart(b.Start, oldStart, oldEnd, delta)
			bEnd := shiftEnd(b.End, oldStart, oldEnd, delta)
			if a.Start != bStart || a.End != bEnd || a.Text != b.Text || a.Width != b.Width || a.Interactive != b.Interactive || a.Label != b.Label || (a.Content != nil) != (b.Content != nil) {
				sameRepls = false
				break
			}
		}
	}

	if !sameRepls {
		for k := lo; k < hi; k++ {
			delete(p.readable, p.replacements[k].Start)
		}
		if delta != 0 {
			p.shiftReadableAfter(sp.end, delta)
			for k := hi; k < len(p.replacements); k++ {
				p.replacements[k].Start += delta
				p.replacements[k].End += delta
			}
		}
		oldCount := hi - lo
		newCount := len(localRepls)
		diff := newCount - oldCount
		if diff > 0 {
			p.replacements = append(p.replacements, make([]editor.Replacement, diff)...)
			copy(p.replacements[hi+diff:], p.replacements[hi:])
		} else if diff < 0 {
			copy(p.replacements[lo+newCount:], p.replacements[hi:])
			clear(p.replacements[len(p.replacements)+diff:])
			p.replacements = p.replacements[:len(p.replacements)+diff]
		}
		copy(p.replacements[lo:lo+newCount], localRepls)
		for k, v := range p.scratchReadable {
			p.readable[k] = v
		}
	} else if delta != 0 {
		for k := lo; k < hi; k++ {
			delete(p.readable, p.replacements[k].Start)
		}
		p.shiftReadableAfter(sp.end, delta)
		for k := range localRepls {
			p.replacements[lo+k] = localRepls[k]
		}
		for k := hi; k < len(p.replacements); k++ {
			p.replacements[k].Start += delta
			p.replacements[k].End += delta
		}
		for k, v := range p.scratchReadable {
			p.readable[k] = v
		}
	} else {
		for k := lo; k < hi; k++ {
			delete(p.readable, p.replacements[k].Start)
		}
		for k, v := range p.scratchReadable {
			p.readable[k] = v
		}
	}

	if delta != 0 {
		p.shiftMetadataAfter(spanIdx, oldEnd, delta)
	}
	p.version = nextSnap.Version()
	p.lastSnap = nextSnap
	p.documentStale = true
	p.displayDirty = true
	p.syncTableVersions(p.version)
	return true, !sameRepls
}

func shiftStart(off, oldStart, oldEnd, delta int) int {
	if off >= oldEnd {
		return off + delta
	}
	if off > oldStart {
		return oldEnd + delta
	}
	return off
}

func shiftEnd(off, oldStart, oldEnd, delta int) int {
	if off > oldEnd {
		return off + delta
	}
	if off > oldStart {
		return oldStart
	}
	return off
}

func (p *previewLayout) shiftReadableAfter(after, delta int) {
	if len(p.readable) == 0 || delta == 0 {
		return
	}
	var moved [][2]int
	var vals []string
	for k, v := range p.readable {
		if k >= after {
			moved = append(moved, [2]int{k, k + delta})
			vals = append(vals, v)
		}
	}
	for _, pair := range moved {
		delete(p.readable, pair[0])
	}
	for i, pair := range moved {
		p.readable[pair[1]] = vals[i]
	}
}

func (p *previewLayout) shiftMetadataAfter(spanIdx, oldEnd, delta int) {
	p.paraSpans[spanIdx].end += delta
	for i := spanIdx + 1; i < len(p.paraSpans); i++ {
		p.paraSpans[i].start += delta
		p.paraSpans[i].end += delta
	}
	for i := range p.sections {
		s := &p.sections[i]
		if s.start >= oldEnd {
			s.start += delta
		}
		if s.body >= oldEnd {
			s.body += delta
		}
		if s.end >= oldEnd {
			s.end += delta
		}
	}
	for i := range p.visibleSections {
		s := &p.visibleSections[i]
		if s.start >= oldEnd {
			s.start += delta
		}
		if s.body >= oldEnd {
			s.body += delta
		}
		if s.end >= oldEnd {
			s.end += delta
		}
	}
	for i := range p.hiddenRanges {
		if p.hiddenRanges[i][0] >= oldEnd {
			p.hiddenRanges[i][0] += delta
		}
		if p.hiddenRanges[i][1] >= oldEnd {
			p.hiddenRanges[i][1] += delta
		}
	}
	for label, offs := range p.refs {
		for i := range offs {
			if offs[i] >= oldEnd {
				offs[i] += delta
			}
		}
		p.refs[label] = offs
	}
	if len(p.owner.tables) > 0 {
		var keys []int
		for at := range p.owner.tables {
			if at >= oldEnd {
				keys = append(keys, at)
			}
		}
		if len(keys) > 0 {
			moved := make([]*readingTable, len(keys))
			for i, at := range keys {
				t := p.owner.tables[at]
				delete(p.owner.tables, at)
				moved[i] = t
			}
			for i, at := range keys {
				t := moved[i]
				t.rawStart += delta
				t.rawEnd += delta
				for r := range t.spans {
					for c := range t.spans[r] {
						t.spans[r][c].start += delta
						t.spans[r][c].end += delta
					}
				}
				p.owner.tables[at+delta] = t
			}
		}
	}
}

func (p *previewLayout) syncTableVersions(version uint64) {
	if p.owner == nil {
		return
	}
	for _, t := range p.owner.tables {
		t.version = version
		t.seen = version
	}
}
