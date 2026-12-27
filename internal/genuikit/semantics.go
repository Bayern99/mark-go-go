package genuikit

import (
	"errors"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

const maxSafeUnits = int64(1) << 52

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func finiteZero(value float64) (any, error) {
	if value == 0 {
		value = 0
	}
	return finite(value)
}

func percentValue(part, total float64) (any, error) {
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
	return finiteZero(result)
}

func lerpValue(x, y, t float64) (any, error) {
	if !isFinite(x) || !isFinite(y) || !isFinite(t) {
		return nil, errors.New("result is not a finite number")
	}
	if t == 0 || x == y {
		return finiteZero(x)
	}
	if t == 1 {
		return finiteZero(y)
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
	return finiteZero(result)
}

func scaledUnits(absTotal float64, places int) (int64, bool) {
	scale := math.Pow(10, float64(places))
	if absTotal > float64(maxSafeUnits)/scale*1.01 {
		return 0, false
	}
	if absTotal < 0.5/scale*0.99 {
		return 0, true
	}
	rounded := halfUp(strconv.FormatFloat(absTotal, 'f', -1, 64), places)
	wholePart, fracPart, _ := strings.Cut(rounded, ".")
	combined := wholePart + fracPart
	if len(combined) > 16 {
		return 0, false
	}
	units, err := strconv.ParseInt(combined, 10, 64)
	if err != nil || units > maxSafeUnits {
		return 0, false
	}
	return units, true
}

func allocateValues(total float64, weights []any, hasDecimals bool, rawDecimals float64) (any, error) {
	if len(weights) == 0 {
		return nil, errors.New("weights must be zero or more")
	}
	if err := tooMany(len(weights)); err != nil {
		return nil, err
	}
	if !isFinite(total) {
		return nil, errors.New("total is not a finite number")
	}
	nums := make([]float64, len(weights))
	hasPositive := false
	for i, weight := range weights {
		value, numeric := weight.(float64)
		if !numeric || value < 0 || !isFinite(value) {
			return nil, errors.New("weights must be zero or more")
		}
		nums[i] = value
		if value > 0 {
			hasPositive = true
		}
	}
	out := make([]any, len(weights))
	if !hasPositive || total == 0 {
		for i := range out {
			out[i] = 0.0
		}
		return out, nil
	}
	places := 2
	if hasDecimals {
		if math.IsNaN(rawDecimals) {
			places = 0
		} else {
			places = min(6, max(0, whole(math.Round(rawDecimals))))
		}
	}
	totalUnits, ok := scaledUnits(math.Abs(total), places)
	if !ok {
		return nil, errors.New("allocation exceeds representable precision")
	}
	if totalUnits == 0 {
		for i := range out {
			out[i] = 0.0
		}
		return out, nil
	}
	minExp := math.MaxInt
	mantissas := make([]uint64, len(nums))
	exps := make([]int, len(nums))
	for i, w := range nums {
		if w == 0 {
			continue
		}
		frac, exp := math.Frexp(w)
		mantissas[i] = uint64(math.Ldexp(frac, 53))
		exps[i] = exp - 53
		if exps[i] < minExp {
			minExp = exps[i]
		}
	}
	bigTotal := big.NewInt(totalUnits)
	bigSum := new(big.Int)
	bigWeights := make([]*big.Int, len(nums))
	for i, m := range mantissas {
		if m == 0 {
			continue
		}
		bw := new(big.Int).SetUint64(m)
		if shift := exps[i] - minExp; shift > 0 {
			bw.Lsh(bw, uint(shift))
		}
		bigWeights[i] = bw
		bigSum.Add(bigSum, bw)
	}
	parts := make([]int64, len(nums))
	rems := make([]*big.Int, len(nums))
	order := make([]int, 0, len(nums))
	left := totalUnits
	prod := new(big.Int)
	quot := new(big.Int)
	for i, bw := range bigWeights {
		if bw == nil {
			continue
		}
		prod.Mul(bigTotal, bw)
		rem := new(big.Int)
		quot.QuoRem(prod, bigSum, rem)
		q := quot.Int64()
		parts[i] = q
		rems[i] = rem
		left -= q
		if rem.Sign() > 0 {
			order = append(order, i)
		}
	}
	if left < 0 || left > int64(len(order)) {
		return nil, errors.New("allocation remainder mismatch")
	}
	if left > 0 {
		sort.SliceStable(order, func(i, j int) bool {
			return rems[order[i]].Cmp(rems[order[j]]) > 0
		})
		for _, i := range order[:left] {
			parts[i]++
		}
	}
	scale := math.Pow(10, float64(places))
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
}

func paymentValue(principal, rawRate, periods float64) (any, error) {
	if !isFinite(periods) || !(periods > 0) {
		return nil, errors.New("periods must be positive")
	}
	if !isFinite(principal) || !isFinite(rawRate) {
		return nil, errors.New("result is not a finite number")
	}
	rate := rawRate / 100
	if rate <= -1 {
		return nil, errors.New("rate must be greater than -100")
	}
	if principal == 0 {
		return 0.0, nil
	}
	if rate == 0 {
		return finiteZero(principal / periods)
	}
	ln1p := math.Log1p(rate)
	x := periods * ln1p
	if x == 0 {
		return finiteZero(principal / periods)
	}
	if -x > 100 {
		log2Mag := math.Log2(math.Abs(principal)) + math.Log2(-rate) + periods*(ln1p/math.Ln2)
		if log2Mag < -1075 {
			return 0.0, nil
		}
		if log2Mag > 1024 {
			return nil, errors.New("result is not a finite number")
		}
		k := math.Round(log2Mag)
		mag := math.Ldexp(math.Exp2(log2Mag-k), int(k))
		if principal < 0 {
			mag = -mag
		}
		return finiteZero(mag)
	}
	denom := -math.Expm1(-x)
	if denom == 0 {
		return finiteZero(principal / periods)
	}
	result := principal * (rate / denom)
	if !isFinite(result) && isFinite(denom) {
		const prec = 256
		bp := new(big.Float).SetPrec(prec).SetFloat64(principal)
		br := new(big.Float).SetPrec(prec).SetFloat64(rate)
		bd := new(big.Float).SetPrec(prec).SetFloat64(denom)
		result, _ = new(big.Float).SetPrec(prec).Quo(new(big.Float).SetPrec(prec).Mul(bp, br), bd).Float64()
	}
	return finiteZero(result)
}

type currencyMeta struct {
	prefix string
	scale  int
}

var currencyCache sync.Map

func normalizeCurrencyCode(s string) (string, bool) {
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

func resolveKnownCurrency(code string) currencyMeta {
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

func resolveCurrencyArg(a arguments, required bool) (currencyMeta, error) {
	if !a.has("currency") {
		if required {
			return resolveKnownCurrency("USD"), nil
		}
		return currencyMeta{}, nil
	}
	raw, ok := a.any("currency").(string)
	if !ok {
		return currencyMeta{}, errors.New("invalid currency code")
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if required {
			return resolveKnownCurrency("USD"), nil
		}
		return currencyMeta{}, nil
	}
	code, valid := normalizeCurrencyCode(trimmed)
	if !valid {
		return currencyMeta{}, errors.New("invalid currency code")
	}
	return resolveKnownCurrency(code), nil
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
	bFrom, bTo := len(s), len(s)
	foundFrom := from == 0
	if foundFrom {
		bFrom = 0
	}
	foundTo := to == total
	pos := 0
	iter := seg.GraphemeIterator()
	for iter.Next() {
		g := iter.Grapheme()
		width := 0
		for _, r := range g.Text {
			width += utf16RuneLen(r)
		}
		next := pos + width
		if !foundFrom && from < next {
			bFrom = g.OffsetInBytes
			foundFrom = true
		}
		if !foundTo && to < next {
			bTo = g.OffsetInBytes
			foundTo = true
		}
		if foundFrom && foundTo {
			break
		}
		pos = next
	}
	return s[bFrom:bTo]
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
