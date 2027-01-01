package genuikit

import (
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/go-text/typesetting/segmenter"
)

func callFn(t *testing.T, table map[string]function, name string, pairs ...any) any {
	t.Helper()
	got, err := table[name](arguments{object(pairs...)})
	if err != nil {
		t.Fatalf("%s returned unexpected error: %v", name, err)
	}
	return got
}

func callFnErr(t *testing.T, table map[string]function, name string, pairs ...any) error {
	t.Helper()
	got, err := table[name](arguments{object(pairs...)})
	if err == nil {
		t.Fatalf("%s expected error, got %#v", name, got)
	}
	return err
}

func graphemesOf(s string) []string {
	if s == "" {
		return nil
	}
	var seg segmenter.Segmenter
	if err := seg.InitWithString(s); err != nil {
		s = string([]rune(s))
		_ = seg.InitWithString(s)
	}
	var out []string
	iter := seg.GraphemeIterator()
	for iter.Next() {
		g := iter.Grapheme()
		out = append(out, s[g.OffsetInBytes:g.OffsetInBytes+g.LengthInBytes])
	}
	return out
}

func assertSliceCutPoints(t *testing.T, s string) {
	t.Helper()
	total := openuilang.UTF16Len(s)
	wantGraphemes := graphemesOf(s)
	for k := -total - 2; k <= total+2; k++ {
		left := callFn(t, listFunctions, "Slice", "list", s, "start", 0.0, "end", float64(k)).(string)
		right := callFn(t, listFunctions, "Slice", "list", s, "start", float64(k)).(string)
		if left+right != s {
			t.Errorf("Slice(%q, 0, %d) + Slice(%q, %d) = %q + %q != %q", s, k, s, k, left, right, s)
		}
		if !utf8.ValidString(left) || !utf8.ValidString(right) {
			t.Errorf("Slice(%q, %d) produced invalid UTF-8: %q | %q", s, k, left, right)
		}
		lg, rg := graphemesOf(left), graphemesOf(right)
		if !slices.Equal(append(lg, rg...), wantGraphemes) {
			t.Errorf("Slice(%q, %d) altered graphemes: %q + %q != %q", s, k, lg, rg, wantGraphemes)
		}
		if k >= 0 && openuilang.UTF16Len(left) > min(k, total) {
			t.Errorf("Slice(%q, 0, %d) exceeded UTF-16 budget: got %d", s, k, openuilang.UTF16Len(left))
		}
		if empty := callFn(t, listFunctions, "Slice", "list", s, "start", float64(k), "end", float64(k)).(string); empty != "" {
			t.Errorf("Slice(%q, %d, %d) = %q, want empty", s, k, k, empty)
		}
		if k >= 0 {
			if inverted := callFn(t, listFunctions, "Slice", "list", s, "start", float64(k+1), "end", float64(k)).(string); inverted != "" {
				t.Errorf("Slice(%q, %d, %d) = %q, want empty", s, k+1, k, inverted)
			}
		}
	}
	for a := 0; a <= total; a++ {
		for b := a; b <= total; b++ {
			for c := b; c <= total; c++ {
				ab := callFn(t, listFunctions, "Slice", "list", s, "start", float64(a), "end", float64(b)).(string)
				bc := callFn(t, listFunctions, "Slice", "list", s, "start", float64(b), "end", float64(c)).(string)
				ac := callFn(t, listFunctions, "Slice", "list", s, "start", float64(a), "end", float64(c)).(string)
				if ab+bc != ac {
					t.Errorf("Slice(%q, %d,%d)+Slice(%d,%d) = %q+%q != %q", s, a, b, b, c, ab, bc, ac)
				}
			}
		}
	}
}

func TestUnicodeCaseFunctions(t *testing.T) {
	upperCases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"hello", "HELLO"},
		{"straße", "STRASSE"},
		{"ﬁle ﬂoor", "FILE FLOOR"},
		{"αθήνα", "ΑΘΉΝΑ"},
		{"москва", "МОСКВА"},
		{"e\u0301cole", "E\u0301COLE"},
		{"中文abc", "中文ABC"},
	}
	for _, tc := range upperCases {
		if got := callFn(t, textFunctions, "Upper", "text", tc.in); got != tc.want {
			t.Errorf("Upper(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	lowerCases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"HELLO", "hello"},
		{"ΟΔΥΣΣΕΥΣ", "οδυσσευς"},
		{"ΣΙΓΜΑ", "σιγμα"},
		{"ΟΣ.", "ος."},
		{"ẞ", "ß"},
		{"İ", "i\u0307"},
		{"МОСКВА", "москва"},
	}
	for _, tc := range lowerCases {
		if got := callFn(t, textFunctions, "Lower", "text", tc.in); got != tc.want {
			t.Errorf("Lower(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	capCases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"new york", "New York"},
		{"state-of-the-art", "State-Of-The-Art"},
		{"don't stop", "Don't Stop"},
		{"iPhone and macOS", "IPhone And MacOS"},
		{"camelCase NASA McDonald", "CamelCase NASA McDonald"},
		{"(hello) [world] {foo} \"bar\" 'baz' /qux", "(Hello) [World] {Foo} \"Bar\" 'Baz' /Qux"},
		{"«bonjour» “welt” （hi）", "«Bonjour» “Welt” （Hi）"},
		{"ǆ ǉubljana ﬁle ß straße", "ǅ ǈubljana File Ss Straße"},
		{"αθήνα москва երևան", "Αθήνα Москва Երևան"},
		{"e\u0301cole 中文hello", "E\u0301cole 中文Hello"},
	}
	for _, tc := range capCases {
		if got := callFn(t, textFunctions, "Capitalize", "text", tc.in); got != tc.want {
			t.Errorf("Capitalize(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSliceAndPadGraphemeSafety(t *testing.T) {
	propertySamples := []string{
		"",
		"hello",
		"中文a",
		"a😀b",
		"e\u0301x",
		"a\u0301\u0327b",
		"क\u094d\u0937a",
		"x👨\u200d👩\u200d👧\u200d👦y",
		"🇺🇸🇫🇷",
		"👍🏽👋🏻",
		"a\r\nb",
	}
	for _, sample := range propertySamples {
		assertSliceCutPoints(t, sample)
	}

	sliceCases := []struct {
		text  string
		start float64
		end   any
		want  string
	}{
		{"hello", 1, 4.0, "ell"},
		{"hello", -2, nil, "lo"},
		{"a😀b", 0, 1.0, "a"},
		{"a😀b", 1, 3.0, "😀"},
		{"a😀b", 3, 4.0, "b"},
		{"a😀b", 0, 2.0, "a"},
		{"a😀b", 2, 4.0, "😀b"},
		{"a😀b", 1, 2.0, ""},
		{"a😀b", 2, 3.0, "😀"},
		{"a😀", -1, nil, "😀"},
		{"e\u0301x", 0, 1.0, ""},
		{"e\u0301x", 1, 3.0, "e\u0301x"},
		{"e\u0301x", 0, 2.0, "e\u0301"},
		{"e\u0301x", 2, 3.0, "x"},
		{"🇺🇸🇫🇷", 0, 4.0, "🇺🇸"},
		{"🇺🇸🇫🇷", 4, 8.0, "🇫🇷"},
		{"a\r\nb", 0, 2.0, "a"},
		{"a\r\nb", 2, 4.0, "\r\nb"},
	}
	for _, tc := range sliceCases {
		got := callFn(t, listFunctions, "Slice", "list", tc.text, "start", tc.start, "end", tc.end)
		if got != tc.want {
			t.Errorf("Slice(%q, %v, %v) = %q, want %q", tc.text, tc.start, tc.end, got, tc.want)
		}
	}

	padCases := []struct {
		value  any
		length float64
		char   string
		want   string
	}{
		{7.0, 2, "0", "07"},
		{"x", 4, "ab", "abax"},
		{"x", 4, "😀", "😀x"},
		{"x", 5, "😀", "😀😀x"},
		{"x", 4, "e\u0301", "e\u0301x"},
		{"x", 5, "a😀", "a😀ax"},
		{"x", 6, "a😀", "a😀ax"},
		{"x", 4, "👨\u200d👩\u200d👧\u200d👦", "x"},
		{"😀", 4, "0", "00😀"},
		{"x", -5, "0", "x"},
		{"x", math.NaN(), "0", "x"},
	}
	for _, tc := range padCases {
		got := callFn(t, textFunctions, "Pad", "value", tc.value, "length", tc.length, "char", tc.char).(string)
		if got != tc.want {
			t.Errorf("Pad(%v, %v, %q) = %q, want %q", tc.value, tc.length, tc.char, got, tc.want)
		}
		if !utf8.ValidString(got) {
			t.Errorf("Pad(%v, %v, %q) produced invalid UTF-8", tc.value, tc.length, tc.char)
		}
		if tc.length > 0 && !math.IsNaN(tc.length) && openuilang.UTF16Len(got) > max(openuilang.UTF16Len(text(tc.value)), int(tc.length)) {
			t.Errorf("Pad(%v, %v, %q) exceeded budget: %d", tc.value, tc.length, tc.char, openuilang.UTF16Len(got))
		}
	}

	padded := callFn(t, textFunctions, "Pad", "value", "x", "length", 5000.0, "char", "0").(string)
	if len(padded) != 1000 {
		t.Errorf("Pad cap length = %d, want 1000", len(padded))
	}
}

func TestFormatCurrencyDecimalsAndNegativeZero(t *testing.T) {
	cases := []struct {
		value    float64
		kind     string
		decimals any
		currency any
		want     string
	}{
		{12345.678, "number", nil, nil, "12,345.68"},
		{12345.6, "number", nil, nil, "12,345.6"},
		{12345.678, "currency", nil, nil, "$12,345.68"},
		{12345.678, "currency", nil, "USD", "$12,345.68"},
		{12345.6, "currency", nil, " eur ", "€12,345.60"},
		{12345.6, "currency", nil, "JPY", "¥12,346"},
		{12345.6, "currency", 2.0, "JPY", "¥12,345.60"},
		{5000, "currency", nil, "KRW", "₩5,000"},
		{5000, "currency", nil, "VND", "₫5,000"},
		{12.5, "currency", nil, "KWD", "KWD\u00a012.500"},
		{12.5, "currency", 2.0, "KWD", "KWD\u00a012.50"},
		{12.5, "currency", nil, "CHF", "CHF\u00a012.50"},
		{12.5, "currency", nil, "PHP", "₱12.50"},
		{12.5, "currency", nil, "XCD", "EC$12.50"},
		{100, "currency", nil, "XOF", "CFA\u00a0100"},
		{12.5, "currency", nil, "BTC", "BTC\u00a012.50"},
		{12.5, "currency", nil, "ZZZ", "ZZZ\u00a012.50"},
		{12.5, "currency", nil, "XXX", "XXX\u00a012.50"},
		{12.5, "currency", nil, "", "$12.50"},
		{12.5, "currency", nil, "   ", "$12.50"},
		{-0.001, "currency", nil, "USD", "$0.00"},
		{-0.001, "currency", nil, "CHF", "CHF\u00a00.00"},
		{-0.4, "currency", nil, "JPY", "¥0"},
		{-0.001, "compact", nil, "USD", "$0"},
		{-0.001, "percent", nil, nil, "0%"},
		{-0.001, "number", nil, nil, "0"},
		{math.Copysign(0, -1), "currency", nil, "USD", "$0.00"},
		{-12.5, "currency", nil, "USD", "-$12.50"},
		{-12.5, "currency", nil, "CHF", "-CHF\u00a012.50"},
		{1200000, "compact", nil, nil, "1.2M"},
		{1200000, "compact", nil, "", "1.2M"},
		{1200000, "compact", nil, "BTC", "BTC\u00a01.2M"},
		{999.99, "compact", nil, nil, "1K"},
	}
	for _, tc := range cases {
		pairs := []any{"value", tc.value, "kind", tc.kind}
		if tc.decimals != nil {
			pairs = append(pairs, "decimals", tc.decimals)
		}
		if tc.currency != nil {
			pairs = append(pairs, "currency", tc.currency)
		}
		got := callFn(t, textFunctions, "Format", pairs...)
		if got != tc.want {
			t.Errorf("Format(%v, %q, %v, %v) = %q, want %q", tc.value, tc.kind, tc.decimals, tc.currency, got, tc.want)
		}
	}

	invalidCurrencies := []any{"invalid", "USDT", "US", "123", "$$$", "SECRET_CODE", 123.0}
	for _, bad := range invalidCurrencies {
		for _, kind := range []string{"currency", "compact"} {
			err := callFnErr(t, textFunctions, "Format", "value", 12.5, "kind", kind, "currency", bad)
			if strings.Contains(err.Error(), "SECRET_CODE") {
				t.Errorf("Format(%s, %v) error leaked input: %v", kind, bad, err)
			}
		}
	}

	maxFormatted := callFn(t, textFunctions, "Format", "value", math.MaxFloat64, "kind", "number").(string)
	if !strings.Contains(maxFormatted, ",") {
		t.Errorf("Format(MaxFloat64) missing grouping: %q", maxFormatted)
	}

	if got := callFn(t, textFunctions, "Duration", "seconds", -0.2, "style", "short"); got != "0s" {
		t.Errorf("Duration(-0.2, short) = %q, want 0s", got)
	}
	if got := callFn(t, textFunctions, "Duration", "seconds", -0.2, "style", "clock"); got != "0:00" {
		t.Errorf("Duration(-0.2, clock) = %q, want 0:00", got)
	}
	if got := callFn(t, textFunctions, "Plural", "n", -0.001, "word", "item"); got != "0 items" {
		t.Errorf("Plural(-0.001) = %q, want 0 items", got)
	}
	callFnErr(t, textFunctions, "Plural", "n", math.NaN(), "word", "item")
	callFnErr(t, textFunctions, "Plural", "n", math.Inf(1), "word", "item")
}

func TestExtremeNumericsFinanceUnitsAndErrors(t *testing.T) {
	if got := callFn(t, numberFunctions, "Lerp", "a", -1e308, "b", 1e308, "t", 0.5).(float64); got != 0 {
		t.Errorf("Lerp(-1e308, 1e308, 0.5) = %v, want 0", got)
	}
	if got := callFn(t, numberFunctions, "Lerp", "a", -1e308, "b", 1e308, "t", 0.0).(float64); got != -1e308 {
		t.Errorf("Lerp(-1e308, 1e308, 0) = %v, want -1e308", got)
	}
	if got := callFn(t, numberFunctions, "Lerp", "a", 1e308, "b", 1e307, "t", 3.0).(float64); math.Abs(got-(-1.7e308)) > 1e294 {
		t.Errorf("Lerp(1e308, 1e307, 3) = %v, want -1.7e308", got)
	}

	if got := callFn(t, numberFunctions, "Percent", "part", 1e-308, "total", 1e3).(float64); math.Abs(got-1e-309)/1e-309 > 1e-12 {
		t.Errorf("Percent(1e-308, 1e3) = %v, want 1e-309", got)
	}
	callFnErr(t, numberFunctions, "Percent", "part", math.NaN(), "total", 0.0)

	allocNormal := callFn(t, numberFunctions, "Allocate", "total", 100.0, "weights", []any{1.0, 1.0, 1.0}).([]any)
	if allocNormal[0] != 33.34 || allocNormal[1] != 33.33 || allocNormal[2] != 33.33 {
		t.Errorf("Allocate(100, [1,1,1]) = %v", allocNormal)
	}
	allocMidpoint := callFn(t, numberFunctions, "Allocate", "total", 1.005, "weights", []any{1.0, 1.0}, "decimals", 2.0).([]any)
	if allocMidpoint[0] != 0.51 || allocMidpoint[1] != 0.50 {
		t.Errorf("Allocate(1.005, [1,1], 2) = %v, want [0.51 0.5]", allocMidpoint)
	}
	allocMidpoint2 := callFn(t, numberFunctions, "Allocate", "total", 35.855, "weights", []any{1.0, 1.0}, "decimals", 2.0).([]any)
	if allocMidpoint2[0] != 17.93 || allocMidpoint2[1] != 17.93 {
		t.Errorf("Allocate(35.855, [1,1], 2) = %v, want [17.93 17.93]", allocMidpoint2)
	}
	allocZeroWeights := callFn(t, numberFunctions, "Allocate", "total", 1e308, "weights", []any{0.0, 0.0}).([]any)
	if allocZeroWeights[0] != 0.0 || allocZeroWeights[1] != 0.0 {
		t.Errorf("Allocate(1e308, [0,0]) = %v, want [0 0]", allocZeroWeights)
	}
	allocSparseZero := callFn(t, numberFunctions, "Allocate", "total", 1.0, "weights", []any{0.0, 1.0, 1.0, 1.0}, "decimals", 2.0).([]any)
	if allocSparseZero[0] != 0.0 || allocSparseZero[1] != 0.34 || allocSparseZero[2] != 0.33 || allocSparseZero[3] != 0.33 {
		t.Errorf("Allocate(1, [0,1,1,1]) = %v", allocSparseZero)
	}
	allocHugeWeights := callFn(t, numberFunctions, "Allocate", "total", 100.0, "weights", []any{1e308, 1e308}).([]any)
	if allocHugeWeights[0] != 50.0 || allocHugeWeights[1] != 50.0 {
		t.Errorf("Allocate(100, [1e308,1e308]) = %v, want [50 50]", allocHugeWeights)
	}
	allocTinyWeights := callFn(t, numberFunctions, "Allocate", "total", 100.0, "weights", []any{1e-320, 1e-320}).([]any)
	if allocTinyWeights[0] != 50.0 || allocTinyWeights[1] != 50.0 {
		t.Errorf("Allocate(100, [1e-320,1e-320]) = %v, want [50 50]", allocTinyWeights)
	}
	allocMixedWeights := callFn(t, numberFunctions, "Allocate", "total", 100.0, "weights", []any{1e308, 1e-320}, "decimals", 2.0).([]any)
	if allocMixedWeights[0] != 100.0 || allocMixedWeights[1] != 0.0 {
		t.Errorf("Allocate(100, [1e308,1e-320]) = %v, want [100 0]", allocMixedWeights)
	}
	allocNegZero := callFn(t, numberFunctions, "Allocate", "total", math.Copysign(0, -1), "weights", []any{1.0, 1.0}).([]any)
	if math.Signbit(allocNegZero[0].(float64)) {
		t.Errorf("Allocate(-0, [1,1]) produced negative zero")
	}
	callFnErr(t, numberFunctions, "Allocate", "total", 1e16, "weights", []any{1.0, 1.0}, "decimals", 2.0)
	callFnErr(t, numberFunctions, "Allocate", "total", 1e307, "weights", []any{1.0, 1.0}, "decimals", 2.0)
	callFnErr(t, numberFunctions, "Allocate", "total", math.NaN(), "weights", []any{1.0, 1.0})
	callFnErr(t, numberFunctions, "Allocate", "total", math.Inf(1), "weights", []any{1.0, 1.0})

	payTiny := callFn(t, numberFunctions, "Payment", "principal", 300000.0, "rate", 1e-15, "periods", 360.0).(float64)
	if math.Abs(payTiny-300000.0/360.0) > 1e-6 {
		t.Errorf("Payment tiny rate = %v, want ~833.333333", payTiny)
	}
	payHugePeriods := callFn(t, numberFunctions, "Payment", "principal", 300000.0, "rate", 5.0, "periods", 1e6).(float64)
	if math.Abs(payHugePeriods-15000.0) > 1e-9 {
		t.Errorf("Payment huge periods = %v, want 15000", payHugePeriods)
	}
	payNormal := callFn(t, numberFunctions, "Payment", "principal", 300000.0, "rate", 0.5, "periods", 360.0).(float64)
	if math.Abs(payNormal-1798.6515754582707) > 1e-9 {
		t.Errorf("Payment normal = %v", payNormal)
	}
	payDenomOverflow := callFn(t, numberFunctions, "Payment", "principal", 1e300, "rate", -50.0, "periods", 1030.0).(float64)
	wantDenomOverflow := math.Ldexp(0.5*1e300, -1030)
	if payDenomOverflow == 0 || math.Abs(payDenomOverflow-wantDenomOverflow)/wantDenomOverflow > 1e-12 {
		t.Errorf("Payment denom overflow = %v, want %v", payDenomOverflow, wantDenomOverflow)
	}
	payDenomOverflowNeg := callFn(t, numberFunctions, "Payment", "principal", -1e300, "rate", -50.0, "periods", 1030.0).(float64)
	if math.Abs(payDenomOverflowNeg+wantDenomOverflow)/wantDenomOverflow > 1e-12 {
		t.Errorf("Payment denom overflow negative principal = %v, want %v", payDenomOverflowNeg, -wantDenomOverflow)
	}
	payTrueUnderflow := callFn(t, numberFunctions, "Payment", "principal", 1000.0, "rate", -50.0, "periods", 2000.0).(float64)
	if payTrueUnderflow != 0.0 || math.Signbit(payTrueUnderflow) {
		t.Errorf("Payment true underflow = %v, want +0", payTrueUnderflow)
	}
	callFnErr(t, numberFunctions, "Payment", "principal", 1000.0, "rate", -100.0, "periods", 12.0)
	callFnErr(t, numberFunctions, "Payment", "principal", 1000.0, "rate", -150.0, "periods", 2.0)
	callFnErr(t, numberFunctions, "Payment", "principal", 1000.0, "rate", -200.0, "periods", 3.0)
	callFnErr(t, numberFunctions, "Payment", "principal", 300000.0, "rate", 5.0, "periods", math.Inf(1))

	if got := callFn(t, numberFunctions, "Convert", "value", 1e308, "from", "km", "to", "km").(float64); got != 1e308 {
		t.Errorf("Convert identity km = %v, want 1e308", got)
	}
	if got := callFn(t, numberFunctions, "Convert", "value", 1e305, "from", "km2", "to", "ha").(float64); math.Abs(got-1e307)/1e307 > 1e-12 {
		t.Errorf("Convert(1e305, km2, ha) = %v, want 1e307", got)
	}
	if got := callFn(t, numberFunctions, "Convert", "value", 5e307, "from", "c", "to", "f").(float64); math.Abs(got-9e307)/9e307 > 1e-12 {
		t.Errorf("Convert(5e307, c, f) = %v, want 9e307", got)
	}
	if got := callFn(t, numberFunctions, "Convert", "value", 5e307, "from", "f", "to", "c").(float64); !isFinite(got) {
		t.Errorf("Convert(5e307, f, c) not finite: %v", got)
	}
	if got := callFn(t, numberFunctions, "Convert", "value", math.Copysign(0, -1), "from", "m", "to", "km").(float64); math.Signbit(got) {
		t.Errorf("Convert(-0) produced negative zero")
	}

	convErr := callFnErr(t, numberFunctions, "Convert", "value", 1.0, "from", "SECRET_UNIT_A", "to", "SECRET_UNIT_B")
	if strings.Contains(convErr.Error(), "SECRET_UNIT") {
		t.Errorf("Convert error leaked raw input: %v", convErr)
	}

	colorErr := callFnErr(t, textFunctions, "MixColor", "from", "SECRET_COLOR_TOKEN", "to", "#ffffff", "t", 0.5)
	if strings.Contains(colorErr.Error(), "SECRET_COLOR_TOKEN") {
		t.Errorf("MixColor error leaked raw input: %v", colorErr)
	}
	callFnErr(t, textFunctions, "MixColor", "from", "#000000", "to", "#ffffff", "t", math.NaN())
	callFnErr(t, textFunctions, "MixColor", "from", "#000000", "to", "#ffffff", "t", math.Inf(1))
}

func TestConcurrencySafety(t *testing.T) {
	calls := []struct {
		table map[string]function
		name  string
		pairs []any
	}{
		{textFunctions, "Upper", []any{"text", "straße"}},
		{textFunctions, "Lower", []any{"text", "ΟΔΥΣΣΕΥΣ"}},
		{textFunctions, "Capitalize", []any{"text", "iPhone new york"}},
		{textFunctions, "Format", []any{"value", 1234.5, "kind", "currency", "currency", "JPY"}},
		{listFunctions, "Slice", []any{"list", "a😀e\u0301b", "start", 1.0, "end", 4.0}},
		{textFunctions, "Pad", []any{"value", "x", "length", 5.0, "char", "😀"}},
	}
	errCh := make(chan error, 16*50*len(calls))
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				for _, c := range calls {
					if _, err := c.table[c.name](arguments{object(c.pairs...)}); err != nil {
						errCh <- err
					}
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Errorf("concurrent function call failed: %v", err)
	}
}
