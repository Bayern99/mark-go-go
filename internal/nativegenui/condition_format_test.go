package nativegenui

import (
	"encoding/json"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func TestFormatConditionValue(t *testing.T) {
	obj := openuilang.NewObject()
	obj.Set("k", "v")
	nested := openuilang.NewObject()
	nested.Set("inner", obj)
	for _, tc := range []struct {
		name  string
		value any
		want  string
	}{
		{name: "nil", value: nil, want: "null"},
		{name: "string", value: "17000", want: "17000"},
		{name: "true", value: true, want: "true"},
		{name: "false", value: false, want: "false"},
		{name: "float", value: 12.5, want: "12.5"},
		{name: "number", value: json.Number("17"), want: "17"},
		{name: "object", value: obj, want: "{k=v}"},
		{name: "nil object", value: (*openuilang.Object)(nil), want: "null"},
		{name: "nested object", value: nested, want: "{inner={k=v}}"},
		{name: "list", value: []any{"a", true, 2.0}, want: "[a, true, 2]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatConditionValue(tc.value); got != tc.want {
				t.Fatalf("formatConditionValue(%v) = %q, want %q", tc.value, got, tc.want)
			}
		})
	}
}
