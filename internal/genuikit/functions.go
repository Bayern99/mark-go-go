package genuikit

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/go-text/typesetting/segmenter"
	"golang.org/x/text/cases"
	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

type function func(a arguments) (any, error)

func (env Environment) register(library *openuilang.Library) {
	add := func(table map[string]function, register func(string, openuilang.Function)) {
		for name, fn := range table {
			register(name, func(args *openuilang.Object) (any, error) { return fn(arguments{args}) })
		}
	}
	add(listFunctions, library.RegisterFunction)
	add(numberFunctions, library.RegisterFunction)
	add(textFunctions, library.RegisterFunction)
	add(dataFunctions, library.RegisterFunction)
	add(env.dateFunctions(), library.RegisterFunction)
	add(env.randomFunctions(), library.RegisterActionFunction)
}

func whole(value float64) int {
	if math.IsNaN(value) {
		return 0
	}
	return int(math.Trunc(max(min(value, 1e9), -1e9)))
}

func span(length int, start float64, end any) (int, int) {
	bound := func(value float64) int {
		at := whole(value)
		if at < 0 {
			at += length
		}
		return max(0, min(at, length))
	}
	from, to := bound(start), length
	if value, ok := end.(float64); ok {
		to = bound(value)
	}
	return from, max(from, to)
}

func tooMany(count int) error {
	if count > maxItems {
		return fmt.Errorf("more than %d items", maxItems)
	}
	return nil
}

var listFunctions = map[string]function{
	"Append": func(a arguments) (any, error) {
		list := a.list("list")
		return append(append(make([]any, 0, len(list)+1), list...), a.any("item")), tooMany(len(list) + 1)
	},
	"Prepend": func(a arguments) (any, error) {
		list := a.list("list")
		return append([]any{a.any("item")}, list...), tooMany(len(list) + 1)
	},
	"Concat": func(a arguments) (any, error) {
		list, more := a.list("list"), a.list("more")
		return append(append(make([]any, 0, len(list)+len(more)), list...), more...), tooMany(len(list) + len(more))
	},
	"Remove": func(a arguments) (any, error) {
		matchPath := compilePath(a.text("field", ""))
		want := a.any("value")
		out := []any{}
		for _, item := range a.list("list") {
			current, exists, reason := matchPath.read(item)
			if !(reason == "" && exists && same(current, want)) {
				out = append(out, item)
			}
		}
		return out, nil
	},
	"RemoveAt": func(a arguments) (any, error) {
		list := a.list("list")
		at := whole(a.number("index"))
		if at < 0 {
			at += len(list)
		}
		out := []any{}
		for i, item := range list {
			if i != at {
				out = append(out, item)
			}
		}
		return out, nil
	},
	"Update": func(a arguments) (any, error) {
		list := a.list("list")
		matchPath := compilePath(a.text("field", ""))
		targetPath := compilePath(a.text("setField", ""))
		want := a.any("value")
		setValue := a.any("setValue")
		issues := newIssues("Update")
		out := make([]any, 0, len(list))
		for i, item := range list {
			if obj, ok := item.(*openuilang.Object); ok && obj != nil {
				current, exists, reason := matchPath.read(obj)
				if reason == "" && exists && same(current, want) {
					updated, setReason := setObjectField(obj, targetPath, setValue)
					if setReason != "" {
						issues.add(targetPath.raw, setReason, i, valueKind(obj))
						continue
					}
					item = updated
				}
			}
			out = append(out, item)
		}
		if err := issues.err(); err != nil {
			return nil, err
		}
		return out, nil
	},
	"Toggle": func(a arguments) (any, error) {
		out, found := []any{}, false
		for _, item := range a.list("list") {
			if same(item, a.any("item")) {
				found = true
				continue
			}
			out = append(out, item)
		}
		if !found {
			out = append(out, a.any("item"))
		}
		return out, nil
	},
	"Includes": func(a arguments) (any, error) {
		if whole, ok := a.any("list").(string); ok {
			return a.has("item") && strings.Contains(whole, text(a.any("item"))), nil
		}
		for _, item := range a.list("list") {
			if same(item, a.any("item")) {
				return true, nil
			}
		}
		return false, nil
	},
	"Find": func(a arguments) (any, error) {
		matchPath := compilePath(a.text("field", ""))
		want := a.any("value")
		for _, item := range a.list("list") {
			current, exists, reason := matchPath.read(item)
			if reason == "" && exists && same(current, want) {
				return item, nil
			}
		}
		return nil, nil
	},
	"IndexOf": func(a arguments) (any, error) {
		for i, item := range a.list("list") {
			if same(item, a.any("item")) {
				return float64(i), nil
			}
		}
		return float64(-1), nil
	},
	"Take": func(a arguments) (any, error) {
		list := a.list("list")
		count := whole(a.number("n"))
		if count >= 0 {
			return append([]any{}, list[:min(count, len(list))]...), nil
		}
		return append([]any{}, list[max(0, len(list)+count):]...), nil
	},
	"Slice": func(a arguments) (any, error) {
		if whole, ok := a.any("list").(string); ok {
			return sliceText(whole, a.number("start"), a.any("end")), nil
		}
		list := a.list("list")
		from, to := span(len(list), a.number("start"), a.any("end"))
		return append([]any{}, list[from:to]...), nil
	},
	"Unique": func(a arguments) (any, error) {
		out := []any{}
		seen := map[string]bool{}
		var kept []any
	items:
		for _, item := range a.list("list") {
			switch item.(type) {
			case []any, *openuilang.Object, *openuilang.Element:
				for _, other := range kept {
					if same(other, item) {
						continue items
					}
				}
				kept = append(kept, item)
			default:
				if seen[text(item)] {
					continue
				}
				seen[text(item)] = true
			}
			out = append(out, item)
		}
		return out, nil
	},
	"Reverse": func(a arguments) (any, error) {
		list := a.list("list")
		out := make([]any, len(list))
		for i, item := range list {
			out[len(list)-1-i] = item
		}
		return out, nil
	},
	"Range": func(a arguments) (any, error) {
		start, end, step := a.number("start"), a.number("end"), 1.0
		if a.has("step") {
			step = a.number("step")
		}
		if step == 0 || math.IsNaN(step) || math.IsInf(step, 0) {
			return nil, errors.New("step must be a non-zero number")
		}
		steps, _ := strconv.ParseFloat(strconv.FormatFloat((end-start)/step, 'g', 12, 64), 64)
		count := max(0, math.Ceil(steps))
		if math.IsNaN(count) || count > maxItems {
			return nil, tooMany(maxItems + 1)
		}
		exact := start == math.Trunc(start) && step == math.Trunc(step)
		out := make([]any, int(count))
		for i := range out {
			value := start + float64(i)*step
			if !exact {
				value, _ = strconv.ParseFloat(strconv.FormatFloat(value, 'g', 12, 64), 64)
			}
			out[i] = value
		}
		return out, nil
	},
	"Flatten": func(a arguments) (any, error) {
		out := []any{}
		for _, item := range a.list("list") {
			if inner, ok := item.([]any); ok {
				out = append(out, inner...)
			} else {
				out = append(out, item)
			}
		}
		return out, tooMany(len(out))
	},
	"Chunk": func(a arguments) (any, error) {
		list := a.list("list")
		size := whole(a.number("size"))
		if size < 1 {
			return nil, errors.New("size must be 1 or more")
		}
		out := []any{}
		for i := 0; i < len(list); i += size {
			out = append(out, append([]any{}, list[i:min(i+size, len(list))]...))
		}
		return out, nil
	},
}

func (env Environment) randomFunctions() map[string]function {
	return map[string]function{
		"Random": func(a arguments) (any, error) {
			low, high := min(a.number("min"), a.number("max")), max(a.number("min"), a.number("max"))
			if math.IsNaN(low) || math.IsInf(low, 0) || math.IsInf(high, 0) {
				return nil, errors.New("min and max must be numbers")
			}
			if !a.flag("integer") {
				return low + env.Random()*(high-low), nil
			}
			from, to := math.Ceil(low), math.Floor(high)
			if from > to {
				return nil, errors.New("no whole number between min and max")
			}
			return from + math.Floor(env.Random()*(to-from+1)), nil
		},
		"Pick": func(a arguments) (any, error) {
			list := a.list("list")
			if len(list) == 0 {
				return nil, nil
			}
			return list[min(int(env.Random()*float64(len(list))), len(list)-1)], nil
		},
		"Shuffle": func(a arguments) (any, error) {
			out := append([]any{}, a.list("list")...)
			for i := len(out) - 1; i > 0; i-- {
				j := min(int(env.Random()*float64(i+1)), i)
				out[i], out[j] = out[j], out[i]
			}
			return out, nil
		},
	}
}

var units = map[string]struct {
	kind   string
	factor float64
}{
	"mm": {"length", 0.001}, "cm": {"length", 0.01}, "m": {"length", 1}, "km": {"length", 1000},
	"in": {"length", 0.0254}, "ft": {"length", 0.3048}, "yd": {"length", 0.9144}, "mi": {"length", 1609.344},
	"mg": {"mass", 1e-6}, "g": {"mass", 0.001}, "kg": {"mass", 1}, "oz": {"mass", 0.028349523125},
	"lb": {"mass", 0.45359237}, "st": {"mass", 6.35029318},
	"ml": {"volume", 0.001}, "l": {"volume", 1}, "tsp": {"volume", 0.00492892159375}, "tbsp": {"volume", 0.0147867647812},
	"floz": {"volume", 0.0295735295625}, "cup": {"volume", 0.2365882365}, "pt": {"volume", 0.473176473},
	"qt": {"volume", 0.946352946}, "gal": {"volume", 3.785411784},
	"m/s": {"speed", 1}, "km/h": {"speed", 1 / 3.6}, "mph": {"speed", 0.44704}, "kn": {"speed", 0.514444},
	"m2": {"area", 1}, "km2": {"area", 1e6}, "ft2": {"area", 0.09290304}, "ha": {"area", 10000}, "acre": {"area", 4046.8564224},
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func finiteNumber(value float64) (any, error) {
	if !isFinite(value) {
		return nil, errors.New("result is not a finite number")
	}
	if value == 0 {
		return 0.0, nil
	}
	return value, nil
}

func allocateBig(total float64, weights []float64) ([]any, error) {
	const prec = 256
	bigSum := new(big.Float).SetPrec(prec)
	bigWeights := make([]*big.Float, len(weights))
	for i, w := range weights {
		bw := new(big.Float).SetPrec(prec).SetFloat64(w)
		bigWeights[i] = bw
		bigSum.Add(bigSum, bw)
	}
	bigTotal := new(big.Float).SetPrec(prec).SetFloat64(math.Abs(total))
	out := make([]any, len(weights))
	for i, bw := range bigWeights {
		part := new(big.Float).SetPrec(prec).Mul(bigTotal, bw)
		part.Quo(part, bigSum)
		v, _ := part.Float64()
		if !isFinite(v) {
			return nil, errors.New("result is not a finite number")
		}
		if total < 0 {
			v = -v
		}
		if v == 0 {
			v = 0
		}
		out[i] = v
	}
	return out, nil
}

var numberFunctions = map[string]function{
	"Pow": func(a arguments) (any, error) {
		return finiteNumber(math.Pow(a.number("base"), a.number("exponent")))
	},
	"Sqrt": func(a arguments) (any, error) {
		if a.number("number") < 0 {
			return nil, nil
		}
		return finiteNumber(math.Sqrt(a.number("number")))
	},
	"Clamp": func(a arguments) (any, error) {
		low, high := min(a.number("min"), a.number("max")), max(a.number("min"), a.number("max"))
		return finiteNumber(min(max(a.number("number"), low), high))
	},
	"Percent": func(a arguments) (any, error) {
		part, total := a.number("part"), a.number("total")
		if !isFinite(part) || !isFinite(total) {
			return nil, errors.New("result is not a finite number")
		}
		if total == 0 {
			return 0.0, nil
		}
		ratio := part / total
		result := ratio * 100
		if !isFinite(result) || (part != 0 && math.Abs(ratio) < 1e-300) {
			const prec = 256
			bp := new(big.Float).SetPrec(prec).SetFloat64(part)
			bt := new(big.Float).SetPrec(prec).SetFloat64(total)
			bh := new(big.Float).SetPrec(prec).SetFloat64(100)
			result, _ = new(big.Float).SetPrec(prec).Quo(new(big.Float).SetPrec(prec).Mul(bp, bh), bt).Float64()
		}
		return finiteNumber(result)
	},
	"Lerp": func(a arguments) (any, error) {
		x, y, t := a.number("a"), a.number("b"), a.number("t")
		if !isFinite(x) || !isFinite(y) || !isFinite(t) {
			return nil, errors.New("result is not a finite number")
		}
		if t == 0 || x == y {
			return finiteNumber(x)
		}
		if t == 1 {
			return finiteNumber(y)
		}
		result := x + (y-x)*t
		if !isFinite(result) {
			const prec = 256
			bx := new(big.Float).SetPrec(prec).SetFloat64(x)
			by := new(big.Float).SetPrec(prec).SetFloat64(y)
			bt := new(big.Float).SetPrec(prec).SetFloat64(t)
			diff := new(big.Float).SetPrec(prec).Sub(by, bx)
			prod := new(big.Float).SetPrec(prec).Mul(diff, bt)
			result, _ = new(big.Float).SetPrec(prec).Add(bx, prod).Float64()
		}
		return finiteNumber(result)
	},
	"Allocate": func(a arguments) (any, error) {
		weights := a.list("weights")
		if len(weights) == 0 {
			return nil, errors.New("weights must be zero or more")
		}
		if err := tooMany(len(weights)); err != nil {
			return nil, err
		}
		total := a.number("total")
		if !isFinite(total) {
			return nil, errors.New("total is not a finite number")
		}
		nums := make([]float64, len(weights))
		rawSum := 0.0
		maxWeight := 0.0
		for i, weight := range weights {
			value, numeric := weight.(float64)
			if !numeric || value < 0 || !isFinite(value) {
				return nil, errors.New("weights must be zero or more")
			}
			nums[i] = value
			rawSum += value
			if value > maxWeight {
				maxWeight = value
			}
		}
		out := make([]any, len(weights))
		if maxWeight == 0 || total == 0 {
			for i := range out {
				out[i] = 0.0
			}
			return out, nil
		}
		places := 2
		if a.has("decimals") {
			rawPlaces := a.number("decimals")
			if math.IsNaN(rawPlaces) {
				places = 0
			} else {
				places = min(6, max(0, whole(math.Round(rawPlaces))))
			}
		}
		scale := math.Pow(10, float64(places))
		absTotal := math.Abs(total)
		scaled := absTotal * scale
		if !isFinite(scaled) || scaled > 1<<52 {
			return allocateBig(total, nums)
		}
		sum := rawSum
		scaledWeights := nums
		normalized := !isFinite(rawSum) || rawSum == 0 || maxWeight > 1e150 || maxWeight < 1e-150
		if normalized {
			scaledWeights = make([]float64, len(nums))
			sum = 0
			for i, w := range nums {
				sw := w / maxWeight
				scaledWeights[i] = sw
				sum += sw
			}
		}
		all := math.Round(scaled)
		parts := make([]int64, len(nums))
		rest := make([]float64, len(nums))
		order := make([]int, len(nums))
		left := int64(all)
		for i, w := range scaledWeights {
			var exact float64
			if !normalized && all*w <= math.MaxFloat64/2 {
				exact = all * w / sum
			} else {
				exact = all * (w / sum)
			}
			fl := math.Floor(exact)
			parts[i] = int64(fl)
			rest[i] = exact - fl
			order[i] = i
			left -= parts[i]
		}
		if left > 0 {
			sort.SliceStable(order, func(i, j int) bool { return rest[order[i]] > rest[order[j]] })
			for _, i := range order {
				if left <= 0 {
					break
				}
				parts[i]++
				left--
			}
		} else if left < 0 {
			sort.SliceStable(order, func(i, j int) bool { return rest[order[i]] < rest[order[j]] })
			for _, i := range order {
				if left >= 0 {
					break
				}
				if parts[i] > 0 {
					parts[i]--
					left++
				}
			}
		}
		for i, part := range parts {
			v := float64(part) / scale
			if total < 0 {
				v = -v
			}
			if v == 0 {
				v = 0
			}
			out[i] = v
		}
		return out, nil
	},
	"Payment": func(a arguments) (any, error) {
		principal, periods, rawRate := a.number("principal"), a.number("periods"), a.number("rate")
		if !isFinite(periods) || !(periods > 0) {
			return nil, errors.New("periods must be positive")
		}
		if !isFinite(principal) || !isFinite(rawRate) {
			return nil, errors.New("result is not a finite number")
		}
		rate := rawRate / 100
		if rate == 0 {
			return finiteNumber(principal / periods)
		}
		if rate > -1 {
			x := periods * math.Log1p(rate)
			if x == 0 {
				return finiteNumber(principal / periods)
			}
			denom := -math.Expm1(-x)
			if denom == 0 {
				return finiteNumber(principal / periods)
			}
			result := principal * (rate / denom)
			if !isFinite(result) && isFinite(denom) {
				const prec = 256
				bp := new(big.Float).SetPrec(prec).SetFloat64(principal)
				br := new(big.Float).SetPrec(prec).SetFloat64(rate)
				bd := new(big.Float).SetPrec(prec).SetFloat64(denom)
				result, _ = new(big.Float).SetPrec(prec).Quo(new(big.Float).SetPrec(prec).Mul(bp, br), bd).Float64()
			}
			return finiteNumber(result)
		}
		return finiteNumber(principal * (rate / (1 - math.Pow(1+rate, -periods))))
	},
	"Convert": func(a arguments) (any, error) {
		fromRaw, toRaw := strings.TrimSpace(a.text("from", "")), strings.TrimSpace(a.text("to", ""))
		if len(fromRaw) > 16 || len(toRaw) > 16 {
			return nil, errors.New("cannot convert between these units")
		}
		from, to := strings.ToLower(fromRaw), strings.ToLower(toRaw)
		value := a.number("value")
		if (from == "c" || from == "f" || from == "k") && (to == "c" || to == "f" || to == "k") {
			if !isFinite(value) {
				return nil, errors.New("result is not a finite number")
			}
			if from == to {
				return finiteNumber(value)
			}
			switch from {
			case "f":
				if math.Abs(value) > 1e307 {
					value = (value - 32) / 9 * 5
				} else {
					value = (value - 32) * 5 / 9
				}
			case "k":
				value -= 273.15
			}
			switch to {
			case "f":
				if math.Abs(value) > 1e307 {
					value = value/5*9 + 32
				} else {
					value = value*9/5 + 32
				}
			case "k":
				value += 273.15
			}
			return finiteNumber(value)
		}
		source, known := units[from]
		target, also := units[to]
		if !known || !also || source.kind != target.kind {
			return nil, errors.New("cannot convert between these units")
		}
		if !isFinite(value) {
			return nil, errors.New("result is not a finite number")
		}
		if from == to {
			return finiteNumber(value)
		}
		scaled := value * source.factor
		if !isFinite(scaled) || (value != 0 && math.Abs(scaled) < 1e-300) {
			return finiteNumber(value * (source.factor / target.factor))
		}
		return finiteNumber(scaled / target.factor)
	},
}

func digits(value float64, least, most int) string {
	out := halfUp(strconv.FormatFloat(math.Abs(value), 'f', -1, 64), most)
	if most > least {
		out = strings.TrimRight(out, "0")
		whole, fraction, _ := strings.Cut(out, ".")
		if len(fraction) < least {
			fraction += strings.Repeat("0", least-len(fraction))
		}
		out = whole
		if fraction != "" {
			out += "." + fraction
		}
	}
	whole, fraction, cut := strings.Cut(out, ".")
	if len(whole) <= 3 {
		return out
	}
	var b strings.Builder
	b.Grow(len(out) + (len(whole)-1)/3)
	lead := len(whole) % 3
	if lead == 0 {
		lead = 3
	}
	b.WriteString(whole[:lead])
	for i := lead; i < len(whole); i += 3 {
		b.WriteByte(',')
		b.WriteString(whole[i : i+3])
	}
	if cut {
		b.WriteByte('.')
		b.WriteString(fraction)
	}
	return b.String()
}

func formatSigned(value float64, prefix, num, suffix string) string {
	if value < 0 && strings.Trim(num, "0.,") != "" {
		return "-" + prefix + num + suffix
	}
	return prefix + num + suffix
}

type currencyMeta struct {
	prefix string
	scale  int
}

var currencyCache sync.Map

func normalizeCurrencyCode(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if len(s) != 3 {
		return "", false
	}
	var buf [3]byte
	for i := range 3 {
		b := s[i]
		if b >= 'a' && b <= 'z' {
			b -= 'a' - 'A'
		}
		if b < 'A' || b > 'Z' {
			return "", false
		}
		buf[i] = b
	}
	return string(buf[:]), true
}

func resolveCurrency(raw string) currencyMeta {
	code, ok := normalizeCurrencyCode(raw)
	if !ok {
		code = "USD"
	}
	if cached, hit := currencyCache.Load(code); hit {
		return cached.(currencyMeta)
	}
	unit, err := currency.ParseISO(code)
	if err != nil || unit == currency.XXX {
		return currencyMeta{prefix: code + "\u00a0", scale: 2}
	}
	sym := message.NewPrinter(language.AmericanEnglish).Sprintf("%v", currency.Symbol(unit))
	if code == "PHP" && sym == "PHP" {
		sym = "₱"
	}
	if r, _ := utf8.DecodeLastRuneInString(sym); unicode.IsLetter(r) {
		sym += "\u00a0"
	}
	scale, _ := currency.Standard.Rounding(unit)
	meta := currencyMeta{prefix: sym, scale: min(max(scale, 0), 10)}
	currencyCache.Store(code, meta)
	return meta
}

func utf16RuneLen(r rune) int {
	if r >= 0x10000 {
		return 2
	}
	return 1
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16RuneLen(r)
	}
	return n
}

func sliceText(s string, start float64, end any) string {
	if s == "" {
		return ""
	}
	total := utf16Len(s)
	from, to := span(total, start, end)
	if from == to {
		return ""
	}
	if from == 0 && to == total {
		return s
	}
	var seg segmenter.Segmenter
	if err := seg.InitWithString(s); err != nil {
		s = string([]rune(s))
		_ = seg.InitWithString(s)
	}
	byteStart, byteEnd := -1, 0
	pos := 0
	iter := seg.GraphemeIterator()
	for iter.Next() {
		g := iter.Grapheme()
		width := 0
		for _, r := range g.Text {
			width += utf16RuneLen(r)
		}
		next := pos + width
		if next > from && pos < to {
			if byteStart < 0 {
				byteStart = g.OffsetInBytes
			}
			byteEnd = g.OffsetInBytes + g.LengthInBytes
		}
		pos = next
		if pos >= to {
			break
		}
	}
	if byteStart < 0 {
		return ""
	}
	return s[byteStart:byteEnd]
}

func padText(value, fill string, length int) string {
	if length <= 0 {
		return value
	}
	need := length - utf16Len(value)
	if need <= 0 {
		return value
	}
	if fill == "" {
		fill = "0"
	}
	var seg segmenter.Segmenter
	if err := seg.InitWithString(fill); err != nil {
		fill = string([]rune(fill))
		_ = seg.InitWithString(fill)
	}
	type cluster struct {
		text  string
		units int
	}
	var clusters []cluster
	fillUnits := 0
	truncated := false
	iter := seg.GraphemeIterator()
	for iter.Next() {
		g := iter.Grapheme()
		w := 0
		for _, r := range g.Text {
			w += utf16RuneLen(r)
		}
		clusters = append(clusters, cluster{
			text:  fill[g.OffsetInBytes : g.OffsetInBytes+g.LengthInBytes],
			units: w,
		})
		fillUnits += w
		if fillUnits > need {
			truncated = true
			break
		}
	}
	if fillUnits == 0 {
		return value
	}
	full, rem := 0, need
	if !truncated {
		full = need / fillUnits
		rem = need % fillUnits
	}
	var out strings.Builder
	out.Grow(full*len(fill) + min(rem*4, len(fill)) + len(value))
	for range full {
		out.WriteString(fill)
	}
	for _, c := range clusters {
		if c.units > rem {
			break
		}
		out.WriteString(c.text)
		rem -= c.units
	}
	out.WriteString(value)
	return out.String()
}

func compactNumber(value float64, least, most int) (string, string) {
	magnitude := math.Abs(value)
	steps := []struct {
		size   float64
		suffix string
	}{{1e12, "T"}, {1e9, "B"}, {1e6, "M"}, {1e3, "K"}}
	for i, step := range steps {
		if magnitude < step.size {
			continue
		}
		body := digits(magnitude/step.size, least, most)
		if i > 0 && strings.HasPrefix(body, "1,000") {
			return digits(magnitude/steps[i-1].size, least, most), steps[i-1].suffix
		}
		return body, step.suffix
	}
	body := digits(magnitude, least, most)
	if strings.HasPrefix(body, "1,000") {
		return digits(magnitude/1e3, least, most), "K"
	}
	return body, ""
}

var textFunctions = map[string]function{
	"Format": func(a arguments) (any, error) {
		value := a.number("value")
		if !isFinite(value) {
			return nil, errors.New("value is not a finite number")
		}
		places := -1
		if a.has("decimals") {
			places = min(max(whole(a.number("decimals")), 0), 10)
		}
		switch a.text("kind", "number") {
		case "currency":
			meta := resolveCurrency(a.text("currency", "USD"))
			scale := meta.scale
			if places >= 0 {
				scale = places
			}
			return formatSigned(value, meta.prefix, digits(value, scale, scale), ""), nil
		case "percent":
			most := 1
			if places >= 0 {
				most = places
			}
			return formatSigned(value, "", digits(value, 0, most), "%"), nil
		case "compact":
			most := 1
			if places >= 0 {
				most = places
			}
			num, suffix := compactNumber(value, 0, most)
			prefix := ""
			if raw := strings.TrimSpace(a.text("currency", "")); raw != "" {
				prefix = resolveCurrency(raw).prefix
			}
			return formatSigned(value, prefix, num, suffix), nil
		}
		most := 2
		if places >= 0 {
			most = places
		}
		return formatSigned(value, "", digits(value, 0, most), ""), nil
	},
	"Join": func(a arguments) (any, error) {
		var parts []string
		for _, item := range a.list("list") {
			switch value := read(item, a.text("field", "")).(type) {
			case nil:
			case []any, *openuilang.Object:
				parts = append(parts, encoded(value))
			default:
				parts = append(parts, text(value))
			}
		}
		return strings.Join(parts, a.text("sep", ", ")), nil
	},
	"Plural": func(a arguments) (any, error) {
		count, word := a.number("n"), a.text("word", "")
		if !isFinite(count) {
			return nil, errors.New("n is not a finite number")
		}
		if math.Abs(count) != 1 {
			word = a.text("plural", word+"s")
		}
		return formatSigned(count, "", digits(count, 0, 2), " "+word), nil
	},
	"Pad": func(a arguments) (any, error) {
		value := text(a.any("value"))
		length := min(whole(a.number("length")), 1000)
		return padText(value, a.text("char", "0"), length), nil
	},
	"Upper": func(a arguments) (any, error) {
		return cases.Upper(language.Und).String(a.text("text", "")), nil
	},
	"Lower": func(a arguments) (any, error) {
		return cases.Lower(language.Und).String(a.text("text", "")), nil
	},
	"Trim": func(a arguments) (any, error) { return strings.TrimFunc(a.text("text", ""), blank), nil },
	"Capitalize": func(a arguments) (any, error) {
		return cases.Title(language.Und, cases.NoLower).String(a.text("text", "")), nil
	},
	"Split": func(a arguments) (any, error) {
		out := []any{}
		for _, part := range strings.Split(a.text("text", ""), a.text("sep", ",")) {
			if part = strings.TrimFunc(part, blank); part != "" {
				out = append(out, part)
			}
		}
		return out, tooMany(len(out))
	},
	"Replace": func(a arguments) (any, error) {
		if a.text("find", "") == "" {
			return a.text("text", ""), nil
		}
		return strings.ReplaceAll(a.text("text", ""), a.text("find", ""), a.text("replacement", "")), nil
	},
	"Duration": func(a arguments) (any, error) {
		seconds := a.number("seconds")
		if !isFinite(seconds) || math.Abs(seconds) > 1e15 {
			return nil, errors.New("seconds is not a finite number")
		}
		total := int64(math.Round(math.Abs(seconds)))
		sign := ""
		if seconds < 0 && total > 0 {
			sign = "-"
		}
		h, m, s := total/3600, total%3600/60, total%60
		switch {
		case a.text("style", "short") == "clock" && h > 0:
			return fmt.Sprintf("%s%d:%02d:%02d", sign, h, m, s), nil
		case a.text("style", "short") == "clock":
			return fmt.Sprintf("%s%d:%02d", sign, m, s), nil
		case h > 0 && m > 0:
			return fmt.Sprintf("%s%dh %dm", sign, h, m), nil
		case h > 0:
			return fmt.Sprintf("%s%dh", sign, h), nil
		case m > 0 && s > 0:
			return fmt.Sprintf("%s%dm %02ds", sign, m, s), nil
		case m > 0:
			return fmt.Sprintf("%s%dm", sign, m), nil
		}
		return fmt.Sprintf("%s%ds", sign, s), nil
	},
	"Default": func(a arguments) (any, error) {
		value := a.any("value")
		if number, ok := value.(float64); value == nil || value == "" || ok && math.IsNaN(number) {
			return a.any("fallback"), nil
		}
		return value, nil
	},
	"MixColor": func(a arguments) (any, error) {
		from, err := channels(a.text("from", ""))
		if err != nil {
			return nil, err
		}
		to, err := channels(a.text("to", ""))
		if err != nil {
			return nil, err
		}
		t := a.number("t")
		if !isFinite(t) {
			return nil, errors.New("t is not a finite number")
		}
		share := min(1, max(0, t))
		out := "#"
		for i := range from {
			v := int(math.Floor(from[i] + (to[i]-from[i])*share + 0.5))
			out += fmt.Sprintf("%02x", min(255, max(0, v)))
		}
		return out, nil
	},
}

func blank(r rune) bool { return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r) }

var hexColor = regexp.MustCompile(`^#?([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

func channels(color string) ([3]float64, error) {
	trimmed := strings.TrimFunc(color, blank)
	if len(trimmed) > 7 {
		return [3]float64{}, errors.New("invalid hex color")
	}
	match := hexColor.FindStringSubmatch(trimmed)
	if match == nil {
		return [3]float64{}, errors.New("invalid hex color")
	}
	hex := match[1]
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	var out [3]float64
	for i := range out {
		value, _ := strconv.ParseUint(hex[2*i:2*i+2], 16, 8)
		out[i] = float64(value)
	}
	return out, nil
}

func halfUp(decimal string, places int) string {
	whole, fraction, _ := strings.Cut(decimal, ".")
	up := places < len(fraction) && fraction[places] >= '5'
	kept := make([]byte, len(whole)+places)
	copy(kept, whole)
	copied := copy(kept[len(whole):], fraction)
	for i := len(whole) + copied; i < len(kept); i++ {
		kept[i] = '0'
	}
	for i := len(kept) - 1; up && i >= 0; i-- {
		if up = kept[i] == '9'; up {
			kept[i] = '0'
		} else {
			kept[i]++
		}
	}
	if up {
		kept = append([]byte{'1'}, kept...)
	}
	if places == 0 {
		return string(kept)
	}
	split := len(kept) - places
	var b strings.Builder
	b.Grow(len(kept) + 1)
	b.Write(kept[:split])
	b.WriteByte('.')
	b.Write(kept[split:])
	return b.String()
}
