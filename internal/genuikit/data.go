package genuikit

import (
	"fmt"
	"math"
	"sort"
	"strconv"
)

type aggSpec struct {
	how   string
	field compiledPath
}

func parseAggSpec(a arguments, issues *issueCollector) aggSpec {
	how := a.text("agg", "")
	if how == "" {
		if a.text("field", "") != "" {
			how = "sum"
		} else {
			how = "count"
		}
	}
	switch how {
	case "sum", "avg", "count", "min", "max":
	default:
		issues.add("agg", "unsupported aggregation", -1, "")
	}
	var field compiledPath
	if how != "count" {
		field = compilePath(a.text("field", ""))
	}
	return aggSpec{how: how, field: field}
}

func finalizeAggIssues(rows []any, agg aggSpec, issues *issueCollector) error {
	if agg.how != "count" && len(rows) > 0 {
		aggregateRows(indexAllRows(rows), agg, issues)
	}
	return issues.err()
}

type indexedRow struct {
	index int
	row   any
}

func indexAllRows(rows []any) []indexedRow {
	out := make([]indexedRow, len(rows))
	for i, row := range rows {
		out[i] = indexedRow{index: i, row: row}
	}
	return out
}

func aggregateRows(rows []indexedRow, agg aggSpec, issues *issueCollector) (float64, bool) {
	if agg.how == "count" {
		return float64(len(rows)), true
	}
	if len(rows) == 0 {
		return 0, true
	}
	var acc scaledSum
	valid := true
	for _, entry := range rows {
		raw, exists, reason := agg.field.read(entry.row)
		if reason != "" {
			issues.add(agg.field.raw, reason, entry.index, valueKind(entry.row))
			valid = false
			continue
		}
		if !exists {
			issues.add(agg.field.raw, "missing field", entry.index, "")
			valid = false
			continue
		}
		number, status := parseNumber(raw)
		if status != numOK {
			recordNumberIssue(issues, agg.field.raw, entry.index, raw, status)
			valid = false
			continue
		}
		acc.add(number)
	}
	if !valid || acc.count == 0 {
		return 0, false
	}
	switch agg.how {
	case "avg":
		mean, ok := acc.mean()
		if !ok {
			issues.add(agg.field.raw, "mean overflowed finite range", -1, "")
			return 0, false
		}
		return mean, true
	case "min":
		return normalizeZero(acc.min), true
	case "max":
		return normalizeZero(acc.max), true
	default:
		total, ok := acc.sumFloat()
		if !ok {
			issues.add(agg.field.raw, "sum overflowed finite range", -1, "")
			return 0, false
		}
		return total, true
	}
}

type group struct {
	key  any
	rows []indexedRow
}

type groupKeyResult struct {
	id              string
	key             any
	literalUnknown  bool
	fallbackUnknown bool
	ok              bool
}

func extractGroupKey(row any, rowIndex int, field compiledPath, issues *issueCollector) groupKeyResult {
	raw, exists, reason := field.read(row)
	if reason != "" {
		issues.add(field.raw, reason, rowIndex, valueKind(row))
		return groupKeyResult{}
	}
	if !exists {
		issues.add(field.raw, "missing group key", rowIndex, "")
		return groupKeyResult{}
	}
	switch v := raw.(type) {
	case nil:
		return groupKeyResult{id: "string:Unknown", key: "Unknown", fallbackUnknown: true, ok: true}
	case string:
		if v == "" {
			return groupKeyResult{id: "string:Unknown", key: "Unknown", fallbackUnknown: true, ok: true}
		}
		return groupKeyResult{id: "string:" + v, key: v, literalUnknown: v == "Unknown", ok: true}
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			issues.add(field.raw, "non-finite group key", rowIndex, "non-finite number")
			return groupKeyResult{}
		}
		clean := normalizeZero(v)
		return groupKeyResult{id: "float64:" + strconv.FormatUint(math.Float64bits(clean), 16), key: clean, ok: true}
	case bool:
		return groupKeyResult{id: "bool:" + strconv.FormatBool(v), key: v, ok: true}
	default:
		issues.add(field.raw, "non-scalar group key", rowIndex, valueKind(raw))
		return groupKeyResult{}
	}
}

func collectGroups(rows []indexedRow, field compiledPath, issues *issueCollector) []*group {
	var out []*group
	index := map[string]*group{}
	hasLiteralUnknown := false
	hasFallbackUnknown := false
	fallbackRow := -1

	for _, entry := range rows {
		res := extractGroupKey(entry.row, entry.index, field, issues)
		if !res.ok {
			continue
		}
		if res.literalUnknown {
			hasLiteralUnknown = true
		}
		if res.fallbackUnknown && !hasFallbackUnknown {
			hasFallbackUnknown = true
			fallbackRow = entry.index
		}
		g := index[res.id]
		if g == nil {
			g = &group{key: res.key}
			index[res.id] = g
			out = append(out, g)
		}
		g.rows = append(g.rows, entry)
	}
	if hasLiteralUnknown && hasFallbackUnknown {
		issues.add(field.raw, "literal Unknown key conflicts with null or empty key", fallbackRow, "")
	}
	return out
}

func readNumericSeries(issues *issueCollector, rows []any, fieldName string) (compiledPath, []float64) {
	field := compilePath(fieldName)
	if len(rows) == 0 {
		return field, nil
	}
	values := make([]float64, len(rows))
	for i, row := range rows {
		raw, exists, reason := field.read(row)
		if reason != "" {
			issues.add(field.raw, reason, i, valueKind(row))
			continue
		}
		if !exists {
			issues.add(field.raw, "missing field", i, "")
			continue
		}
		num, status := parseNumber(raw)
		if status != numOK {
			recordNumberIssue(issues, field.raw, i, raw, status)
			continue
		}
		values[i] = num
	}
	return field, values
}

func readNumberList(issues *issueCollector, list []any, field string) []float64 {
	if len(list) == 0 {
		return nil
	}
	values := make([]float64, 0, len(list))
	for i, item := range list {
		num, status := parseNumber(item)
		if status != numOK {
			recordNumberIssue(issues, field, i, item, status)
			continue
		}
		values = append(values, num)
	}
	return values
}

func slidingWindowAvg(values []float64, window int) ([]float64, bool) {
	n := len(values)
	if n == 0 {
		return nil, true
	}
	if window > n {
		window = n
	}
	out := make([]float64, n)
	if window == 1 {
		for i, value := range values {
			out[i] = normalizeZero(value)
		}
		return out, true
	}
	prefix := make([]scaledSum, n)
	for i := 0; i < n; i++ {
		if i%window == 0 {
			prefix[i] = newScaledSum(values[i])
		} else {
			prefix[i] = prefix[i-1]
			prefix[i].add(values[i])
		}
	}
	suffix := make([]scaledSum, n)
	for i := n - 1; i >= 0; i-- {
		if i == n-1 || i%window == window-1 {
			suffix[i] = newScaledSum(values[i])
		} else {
			suffix[i] = suffix[i+1]
			suffix[i].add(values[i])
		}
	}
	for i := 0; i < n; i++ {
		from := max(0, i-window+1)
		var acc scaledSum
		if from == 0 || from%window == 0 {
			acc = prefix[i]
		} else {
			acc = mergeScaledSum(suffix[from], prefix[i])
		}
		avg, ok := acc.mean()
		if !ok {
			return nil, false
		}
		out[i] = avg
	}
	return out, true
}

func expandSingleton(anchor, dir float64) (float64, bool) {
	if next := anchor + dir; (dir > 0 && next > anchor || dir < 0 && next < anchor) && !math.IsInf(next, 0) {
		return next, true
	}
	if anchor == 0 {
		return dir, true
	}
	_, exp := math.Frexp(math.Abs(anchor))
	step := math.Ldexp(dir, exp-40)
	if next := anchor + step; (dir > 0 && next > anchor || dir < 0 && next < anchor) && !math.IsInf(next, 0) {
		return next, true
	}
	return 0, false
}

func histogramEdges(low, high float64, bins int) ([]float64, []string, bool) {
	edges := make([]float64, bins)
	edges[0] = normalizeZero(low)
	lowScaled := toScaled(low)
	spanScaled, _ := addScaledFloat(toScaled(high), lowScaled.negate())
	stepScaled := makeScaled(spanScaled.frac/float64(bins), spanScaled.exp)
	for i := 1; i < bins; i++ {
		offset := mulScaledFloat(stepScaled, toScaled(float64(i)))
		edgeScaled, _ := addScaledFloat(lowScaled, offset)
		edge, ok := edgeScaled.toFloat64()
		if !ok || !(edge > edges[i-1]) {
			return nil, nil, false
		}
		edges[i] = edge
	}
	if !(high > edges[bins-1]) {
		return nil, nil, false
	}

	if bins > 1 {
		if width, ok := stepScaled.toFloat64(); ok && width > 0 {
			if places := 1 - int(math.Floor(math.Log10(width))); places >= 0 && places <= 15 {
				scale := math.Pow(10, float64(places))
				rounded := make([]float64, bins)
				labels := make([]string, bins)
				valid := true
				for i, edge := range edges {
					if math.Abs(edge) > float64(maxSafeInt)/scale {
						valid = false
						break
					}
					r := normalizeZero(math.Round(edge*scale) / scale)
					if math.IsNaN(r) || math.IsInf(r, 0) || (i > 0 && !(r > rounded[i-1])) {
						valid = false
						break
					}
					rounded[i] = r
					labels[i] = numeral(r)
					if i > 0 && labels[i] == labels[i-1] {
						valid = false
						break
					}
				}
				if valid {
					return edges, labels, true
				}
			}
		}
	}

	labels := make([]string, bins)
	for i, edge := range edges {
		labels[i] = numeral(edge)
		if i > 0 && labels[i] == labels[i-1] {
			return nil, nil, false
		}
	}
	return edges, labels, true
}

var dataFunctions = map[string]function{
	"GroupBy": func(a arguments) (any, error) {
		issues := newIssues("GroupBy")
		rows := a.list("rows")
		keyPath := compilePath(a.text("key", ""))
		agg := parseAggSpec(a, issues)
		if issues.has() {
			return nil, issues.err()
		}
		if len(rows) == 0 {
			return []any{}, nil
		}

		indexed := indexAllRows(rows)
		grouped := collectGroups(indexed, keyPath, issues)
		if issues.has() {
			return nil, finalizeAggIssues(rows, agg, issues)
		}

		out := make([]any, 0, len(grouped))
		for _, g := range grouped {
			val, _ := aggregateRows(g.rows, agg, issues)
			out = append(out, object("key", g.key, "value", val))
		}
		if err := issues.err(); err != nil {
			return nil, err
		}
		return out, nil
	},
	"Pivot": func(a arguments) (any, error) {
		issues := newIssues("Pivot")
		rows := a.list("rows")
		rowKeyName := a.text("rowKey", "")
		colKeyName := a.text("colKey", "")
		rowPath := compilePath(rowKeyName)
		colPath := compilePath(colKeyName)
		agg := parseAggSpec(a, issues)
		if issues.has() {
			return nil, issues.err()
		}
		if len(rows) == 0 {
			return []any{}, nil
		}

		type pivotCellKey struct {
			row int
			col int
		}
		var rowKeys []any
		rowIndex := map[string]int{}
		var colNames []string
		colIndex := map[string]int{}
		colNameOwner := map[string]string{}
		cells := map[pivotCellKey][]indexedRow{}

		rowLitUnknown, rowFallUnknown, rowFallAt := false, false, -1
		colLitUnknown, colFallUnknown, colFallAt := false, false, -1

		for i, row := range rows {
			rk := extractGroupKey(row, i, rowPath, issues)
			ck := extractGroupKey(row, i, colPath, issues)
			if rk.ok {
				if rk.literalUnknown {
					rowLitUnknown = true
				}
				if rk.fallbackUnknown && !rowFallUnknown {
					rowFallUnknown = true
					rowFallAt = i
				}
			}
			if ck.ok {
				if ck.literalUnknown {
					colLitUnknown = true
				}
				if ck.fallbackUnknown && !colFallUnknown {
					colFallUnknown = true
					colFallAt = i
				}
			}
			if !rk.ok || !ck.ok {
				continue
			}

			rIdx, seenRow := rowIndex[rk.id]
			if !seenRow {
				rIdx = len(rowKeys)
				rowIndex[rk.id] = rIdx
				rowKeys = append(rowKeys, rk.key)
			}

			cIdx, seenCol := colIndex[ck.id]
			if !seenCol {
				colName := text(ck.key)
				if colName == "key" {
					issues.add(colKeyName, "dynamic column conflicts with row identifier \"key\"", i, valueKind(ck.key))
					continue
				}
				if ownerID, dup := colNameOwner[colName]; dup && ownerID != ck.id {
					issues.add(colKeyName, "ambiguous dynamic column name across distinct key types", i, valueKind(ck.key))
					continue
				}
				cIdx = len(colNames)
				colIndex[ck.id] = cIdx
				colNameOwner[colName] = ck.id
				colNames = append(colNames, colName)
			}

			cellKey := pivotCellKey{row: rIdx, col: cIdx}
			cells[cellKey] = append(cells[cellKey], indexedRow{index: i, row: row})
		}

		if rowLitUnknown && rowFallUnknown {
			issues.add(rowKeyName, "literal Unknown key conflicts with null or empty key", rowFallAt, "")
		}
		if colLitUnknown && colFallUnknown {
			issues.add(colKeyName, "literal Unknown key conflicts with null or empty key", colFallAt, "")
		}
		if issues.has() {
			return nil, finalizeAggIssues(rows, agg, issues)
		}

		if len(rowKeys) > maxItems {
			return nil, singleIssue("Pivot", rowKeyName, fmt.Sprintf("more than %d distinct rows", maxItems), "")
		}
		if len(colNames) > maxItems {
			return nil, singleIssue("Pivot", colKeyName, fmt.Sprintf("more than %d distinct columns", maxItems), "")
		}
		if len(colNames) > 0 && len(rowKeys) > maxPivotCells/len(colNames) {
			return nil, singleIssue("Pivot", "", fmt.Sprintf("pivot table (%d rows x %d columns) exceeds limit of %d cells", len(rowKeys), len(colNames), maxPivotCells), "")
		}

		var emptyCell any
		if agg.how == "sum" || agg.how == "count" {
			emptyCell = 0.0
		}

		out := make([]any, len(rowKeys))
		for rIdx, rk := range rowKeys {
			row := object("key", rk)
			for cIdx, colName := range colNames {
				members := cells[pivotCellKey{row: rIdx, col: cIdx}]
				if len(members) == 0 {
					row.Set(colName, emptyCell)
					continue
				}
				val, _ := aggregateRows(members, agg, issues)
				row.Set(colName, val)
			}
			out[rIdx] = row
		}
		if err := issues.err(); err != nil {
			return nil, err
		}
		return out, nil
	},
	"Top": func(a arguments) (any, error) {
		issues := newIssues("Top")
		rows := a.list("rows")
		fieldPath := compilePath(a.text("field", ""))
		direction := a.text("direction", "desc")
		if direction != "desc" && direction != "asc" {
			issues.add("direction", "unsupported sort direction", -1, "")
		}
		n, nReason := parseStrictInt(a.any("n"))
		if nReason != "" {
			issues.add("n", nReason, -1, valueKind(a.any("n")))
		} else if n < 0 {
			issues.add("n", "n must be zero or greater", -1, "number")
		}
		if issues.has() {
			return nil, issues.err()
		}
		if len(rows) == 0 {
			return []any{}, nil
		}

		type ranked struct {
			row   any
			value float64
			known bool
		}
		order := make([]ranked, len(rows))
		for i, row := range rows {
			raw, exists, reason := fieldPath.read(row)
			if reason != "" {
				issues.add(fieldPath.raw, reason, i, valueKind(row))
				continue
			}
			if !exists {
				issues.add(fieldPath.raw, "missing field", i, "")
				continue
			}
			if raw == nil {
				order[i] = ranked{row: row, known: false}
				continue
			}
			num, status := parseNumber(raw)
			if status != numOK {
				recordNumberIssue(issues, fieldPath.raw, i, raw, status)
				continue
			}
			order[i] = ranked{row: row, value: num, known: true}
		}
		if err := issues.err(); err != nil {
			return nil, err
		}

		ascending := direction == "asc"
		sort.SliceStable(order, func(i, j int) bool {
			if !order[i].known || !order[j].known {
				return order[i].known && !order[j].known
			}
			if ascending {
				return order[i].value < order[j].value
			}
			return order[i].value > order[j].value
		})
		limit := len(order)
		if n < int64(limit) {
			limit = int(n)
		}
		out := make([]any, limit)
		for i := 0; i < limit; i++ {
			out[i] = order[i].row
		}
		return out, nil
	},
	"Cumulative": func(a arguments) (any, error) {
		issues := newIssues("Cumulative")
		rows := a.list("rows")
		fieldPath, values := readNumericSeries(issues, rows, a.text("field", ""))
		if err := issues.err(); err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return []any{}, nil
		}
		out := make([]any, len(rows))
		var total scaledSum
		for i, row := range rows {
			total.add(values[i])
			next, ok := total.sumFloat()
			if !ok {
				issues.add(fieldPath.raw, "running total overflowed finite range", i, "")
				break
			}
			if fieldPath.raw == "" {
				out[i] = next
			} else {
				updated, reason := fieldPath.set(row, next, false)
				if reason != "" {
					issues.add(fieldPath.raw, reason, i, valueKind(row))
					continue
				}
				out[i] = updated
			}
		}
		if err := issues.err(); err != nil {
			return nil, err
		}
		return out, nil
	},
	"MovingAvg": func(a arguments) (any, error) {
		issues := newIssues("MovingAvg")
		rows := a.list("rows")
		fieldName := a.text("field", "")
		windowRaw, winReason := parseStrictInt(a.any("window"))
		if winReason != "" {
			issues.add("window", winReason, -1, valueKind(a.any("window")))
		} else if windowRaw < 1 {
			issues.add("window", "window must be at least 1", -1, "number")
		}
		fieldPath, values := readNumericSeries(issues, rows, fieldName)
		if err := issues.err(); err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return []any{}, nil
		}
		window := len(rows)
		if windowRaw < int64(window) {
			window = int(windowRaw)
		}
		avgs, ok := slidingWindowAvg(values, window)
		if !ok {
			return nil, singleIssue("MovingAvg", fieldPath.raw, "moving average overflowed finite range", "")
		}
		out := make([]any, len(rows))
		for i, row := range rows {
			if fieldPath.raw == "" {
				out[i] = avgs[i]
			} else {
				updated, reason := fieldPath.set(row, avgs[i], false)
				if reason != "" {
					issues.add(fieldPath.raw, reason, i, valueKind(row))
					continue
				}
				out[i] = updated
			}
		}
		if err := issues.err(); err != nil {
			return nil, err
		}
		return out, nil
	},
	"Change": func(a arguments) (any, error) {
		issues := newIssues("Change")
		current, curStatus := parseNumber(a.any("current"))
		if curStatus != numOK {
			recordNumberIssue(issues, "current", -1, a.any("current"), curStatus)
		}
		previous, prevStatus := parseNumber(a.any("previous"))
		if prevStatus != numOK {
			recordNumberIssue(issues, "previous", -1, a.any("previous"), prevStatus)
		}
		if err := issues.err(); err != nil {
			return nil, err
		}
		if previous == 0 {
			return nil, nil
		}
		absPrev := math.Abs(previous)
		diff := current - previous
		var ratio float64
		if math.IsInf(diff, 0) {
			ratio = current/absPrev - previous/absPrev
		} else {
			ratio = diff / absPrev
		}
		percent := ratio * 100
		if math.IsNaN(percent) || math.IsInf(percent, 0) {
			return nil, singleIssue("Change", "", "percent change overflowed finite range", "")
		}
		return normalizeZero(percent), nil
	},
	"Histogram": func(a arguments) (any, error) {
		issues := newIssues("Histogram")
		binsRaw, binsReason := parseStrictInt(a.any("bins"))
		if binsReason != "" {
			issues.add("bins", binsReason, -1, valueKind(a.any("bins")))
		} else if binsRaw < 1 || binsRaw > 500 {
			issues.add("bins", "bins must be from 1 to 500", -1, "number")
		}
		values := readNumberList(issues, a.list("values"), "values")
		hasMin := a.has("min")
		hasMax := a.has("max")
		var explicitMin, explicitMax float64
		if hasMin {
			num, status := parseNumber(a.any("min"))
			if status != numOK {
				recordNumberIssue(issues, "min", -1, a.any("min"), status)
			} else {
				explicitMin = num
			}
		}
		if hasMax {
			num, status := parseNumber(a.any("max"))
			if status != numOK {
				recordNumberIssue(issues, "max", -1, a.any("max"), status)
			} else {
				explicitMax = num
			}
		}
		if err := issues.err(); err != nil {
			return nil, err
		}

		bins := int(binsRaw)
		low, high := 0.0, 1.0
		if len(values) > 0 {
			low, high = values[0], values[0]
			for _, value := range values[1:] {
				low, high = min(low, value), max(high, value)
			}
		}
		switch {
		case hasMin && hasMax:
			if explicitMax <= explicitMin {
				return nil, singleIssue("Histogram", "min/max", "max must be greater than min", "")
			}
			low, high = explicitMin, explicitMax
		case hasMin:
			low = explicitMin
			if len(values) == 0 || low == high {
				var ok bool
				high, ok = expandSingleton(low, 1)
				if !ok {
					return nil, singleIssue("Histogram", "min", "cannot form non-empty range from min", "")
				}
			} else if low > high {
				return nil, singleIssue("Histogram", "min", "min exceeds maximum value in data", "")
			}
		case hasMax:
			high = explicitMax
			if len(values) == 0 || high == low {
				var ok bool
				low, ok = expandSingleton(high, -1)
				if !ok {
					return nil, singleIssue("Histogram", "max", "cannot form non-empty range from max", "")
				}
			} else if high < low {
				return nil, singleIssue("Histogram", "max", "max is less than minimum value in data", "")
			}
		default:
			if len(values) > 0 && high == low {
				var ok bool
				high, ok = expandSingleton(low, 1)
				if !ok {
					return nil, singleIssue("Histogram", "values", "cannot form non-empty range around value", "")
				}
			}
		}

		edges, labels, ok := histogramEdges(low, high, bins)
		if !ok {
			return nil, singleIssue("Histogram", "", "range cannot form distinct finite float64 bins", "")
		}
		counts := make([]float64, bins)
		for _, value := range values {
			if value < low || value > high {
				continue
			}
			idx := sort.Search(bins, func(i int) bool { return edges[i] > value }) - 1
			if idx < 0 {
				idx = 0
			} else if idx >= bins {
				idx = bins - 1
			}
			counts[idx]++
		}
		out := make([]any, bins)
		for i, count := range counts {
			out[i] = object("key", labels[i], "value", count)
		}
		return out, nil
	},
	"Stats": func(a arguments) (any, error) {
		issues := newIssues("Stats")
		values := readNumberList(issues, a.list("values"), "values")
		if err := issues.err(); err != nil {
			return nil, err
		}
		count := len(values)
		if count == 0 {
			return object("count", 0.0, "min", 0.0, "max", 0.0, "mean", 0.0, "median", 0.0, "stdev", 0.0), nil
		}
		minVal, maxVal, mean, median, stdev, ok := safeStats(values)
		if !ok {
			return nil, singleIssue("Stats", "values", "statistics overflowed finite range", "")
		}
		return object("count", float64(count), "min", minVal, "max", maxVal, "mean", mean, "median", median, "stdev", stdev), nil
	},
}
