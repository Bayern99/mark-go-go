package genui

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

type sourceUse struct {
	source  string
	written bool
}

func UpdateSourceRefs(path string, merged []byte, ids []string) ([]AgentSource, bool) {
	oldRefs, oldOK := sourceRefsFromPath(path, ids)
	if len(merged) == 0 {
		return oldRefs, oldOK
	}
	newRefs, newOK := sourceRefsFromText(string(merged), ids)
	if !oldOK || !newOK {
		return nil, false
	}
	return mergeSourceRefs(oldRefs, newRefs), true
}

func sourceRefsFromPath(path string, ids []string) ([]AgentSource, bool) {
	base, err := ReadBaseView(path, ids)
	if err != nil || base == nil {
		return nil, false
	}
	return sourceRefsFromBase(base, ids)
}

func sourceRefsFromText(text string, ids []string) ([]AgentSource, bool) {
	base, err := baseViewFromText(text, ids)
	if err != nil || base == nil {
		return nil, false
	}
	return sourceRefsFromBase(base, ids)
}

func mergeSourceRefs(groups ...[]AgentSource) []AgentSource {
	var refs []AgentSource
	seen := map[string]bool{}
	for _, group := range groups {
		for _, src := range group {
			key := NormalizeKey(src.Heading) + "\x00" + strconv.Itoa(max(1, src.Occurrence))
			if seen[key] {
				continue
			}
			seen[key] = true
			refs = append(refs, src)
		}
	}
	return refs
}

func sourceRefsFromBase(base *BaseView, ids []string) ([]AgentSource, bool) {
	used := map[string]bool{}
	reliable := true
	if base.statements {
		text := base.statementText()
		refs := openuilang.StatementRefs(text)
		reach := map[string]bool{}
		queue := append([]string(nil), ids...)
		for len(queue) > 0 {
			name := queue[0]
			queue = queue[1:]
			if reach[name] {
				continue
			}
			reach[name] = true
			for _, ident := range refs[name] {
				if base.existing[ident] && !reach[ident] {
					queue = append(queue, ident)
				}
			}
		}
		found := false
		for _, use := range openuilang.FirstArgumentStrings(text, "Source") {
			if !reach[use.Statement] {
				continue
			}
			found = true
			if !use.Literal {
				reliable = false
				continue
			}
			for _, source := range use.Strings {
				used[source] = true
			}
		}
		if !found {
			reliable = false
		}
	} else {
		components := map[string]sourcedComponent{}
		for _, raw := range base.messages {
			var message viewMessage[sourcedComponent]
			if json.Unmarshal(raw, &message) != nil {
				return nil, false
			}
			batch := message.batch()
			if batch == nil {
				continue
			}
			for _, component := range batch.Components {
				components[component.ID] = component
			}
		}
		reach := map[string]bool{}
		queue := append([]string(nil), ids...)
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			if reach[id] {
				continue
			}
			reach[id] = true
			component, ok := components[id]
			if !ok {
				continue
			}
			for _, source := range component.Sources {
				used[source] = true
			}
			children, ok := component.children()
			if !ok {
				return nil, false
			}
			queue = append(queue, children...)
		}
		if len(used) == 0 {
			reliable = false
		}
	}
	var refs []AgentSource
	seen := map[string]bool{}
	for id := range used {
		src, ok := base.sources[id]
		if !ok {
			continue
		}
		key := NormalizeKey(src.Heading) + "\x00" + strconv.Itoa(src.Occurrence)
		if seen[key] {
			continue
		}
		seen[key] = true
		refs = append(refs, src)
	}
	if len(refs) == 0 {
		reliable = false
	}
	return refs, reliable
}

func (b *BaseView) KeptHashes(merged json.RawMessage) map[string]string {
	if b == nil {
		return nil
	}
	var file struct {
		Sources map[string]struct{ Hash string }
	}
	_ = json.Unmarshal(b.raw, &file)
	var messages []json.RawMessage
	_ = json.Unmarshal(merged, &messages)
	sourceUses := componentSourceUses
	if b.statements {
		sourceUses = b.statementSourceUses
	}
	renewed := map[string]bool{}
	if uses, known := sourceUses(messages); known {
		for _, use := range uses {
			if use.written {
				renewed[use.source] = true
			}
		}
		for _, use := range uses {
			if !use.written {
				delete(renewed, use.source)
			}
		}
	}
	kept := map[string]string{}
	for id, source := range file.Sources {
		if !renewed[id] {
			kept[id] = source.Hash
		}
	}
	return kept
}

type sourcedComponent struct {
	ID       string
	Child    string
	Children json.RawMessage
	Tabs     []struct{ Child string }
	Sources  []string
}

func (c sourcedComponent) children() ([]string, bool) {
	var template struct{ ComponentID string }
	var ids []string
	if len(c.Children) > 0 && json.Unmarshal(c.Children, &ids) != nil && json.Unmarshal(c.Children, &template) != nil {
		return nil, false
	}
	ids = append(ids, c.Child, template.ComponentID)
	for _, tab := range c.Tabs {
		ids = append(ids, tab.Child)
	}
	return ids, true
}

func componentSourceUses(messages []json.RawMessage) ([]sourceUse, bool) {
	components := map[string]sourcedComponent{}
	var written map[string]bool
	for _, raw := range messages {
		var message viewMessage[sourcedComponent]
		if json.Unmarshal(raw, &message) != nil {
			return nil, false
		}
		batch := message.batch()
		written = map[string]bool{}
		if batch == nil {
			continue
		}
		for _, component := range batch.Components {
			components[component.ID] = component
			written[component.ID] = true
		}
	}
	var uses []sourceUse
	reached := map[string]bool{}
	queue := []string{"root"}
	for len(queue) > 0 {
		id := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		component, defined := components[id]
		if reached[id] || !defined {
			continue
		}
		reached[id] = true
		for _, source := range component.Sources {
			uses = append(uses, sourceUse{source, written[id]})
		}
		children, ok := component.children()
		if !ok {
			return nil, false
		}
		queue = append(queue, children...)
	}
	return uses, true
}

func (b *BaseView) statementSourceUses(messages []json.RawMessage) ([]sourceUse, bool) {
	var last statementMessage
	if len(messages) == 0 || json.Unmarshal(messages[len(messages)-1], &last) != nil || last.batch() == nil {
		return nil, false
	}
	earlier, update := b.statementText(), strings.Join(last.batch().Components, "\n")
	written := map[string]bool{}
	for _, name := range openuilang.Names(update) {
		written[name] = true
	}
	var uses []sourceUse
	for _, ids := range openuilang.FirstArgumentStrings(openuilang.Merge(earlier, update), "Source") {
		if !ids.Literal && !written[ids.Statement] {
			return nil, false
		}
		for _, source := range ids.Strings {
			uses = append(uses, sourceUse{source, written[ids.Statement]})
		}
	}
	return uses, true
}
