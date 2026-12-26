package genui

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

type SourceAnchor struct {
	Quote           string
	Table, Row, Col int
	invalid         bool
}

func (a SourceAnchor) Present() bool { return a != (SourceAnchor{}) }

func (a SourceAnchor) MarshalJSON() ([]byte, error) {
	if a.Quote != "" {
		return json.Marshal(a.Quote)
	}
	if a.Table == 0 {
		return []byte("null"), nil
	}
	return json.Marshal(map[string]int{"table": a.Table, "row": a.Row, "col": a.Col})
}

func (a *SourceAnchor) UnmarshalJSON(data []byte) error {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(&value) != nil {
		*a = SourceAnchor{invalid: true}
		return nil
	}
	*a = readSourceAnchor(value)
	return nil
}

func readSourceAnchor(value any) SourceAnchor {
	if quote, ok := value.(string); ok && strings.TrimSpace(quote) != "" {
		return SourceAnchor{Quote: quote}
	}
	cell, ok := value.(map[string]any)
	if ok && len(cell) == 3 {
		index := func(key string) int {
			value, _ := cell[key].(json.Number)
			n, err := strconv.Atoi(value.String())
			if err == nil && n > 0 {
				return n
			}
			return 0
		}
		a := SourceAnchor{Table: index("table"), Row: index("row"), Col: index("col")}
		if a.Table > 0 && a.Row > 0 && a.Col > 0 {
			return a
		}
	}
	return SourceAnchor{invalid: true}
}
