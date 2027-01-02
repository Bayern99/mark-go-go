package openuilang

import (
	"fmt"
	"strings"
)

var negativeStatePrefixes = []string{
	"muted",
	"hidden",
	"disabled",
	"closed",
	"collapsed",
	"excluded",
	"blocked",
	"archived",
	"dismissed",
	"ignored",
	"removed",
	"deleted",
	"inactive",
	"suppressed",
	"snoozed",
	"paused",
	"silenced",
	"unsubscribed",
}

var futureCounterPrefixes = []string{
	"next",
	"counter",
	"seq",
	"upcoming",
}

func SplitIdentifierWords(name string) []string {
	name = strings.TrimPrefix(name, "$")
	var words []string
	start := -1
	isLower := func(c byte) bool { return c >= 'a' && c <= 'z' }
	isUpper := func(c byte) bool { return c >= 'A' && c <= 'Z' }
	isLetter := func(c byte) bool { return isLower(c) || isUpper(c) }
	for i := 0; i <= len(name); i++ {
		if i == len(name) || !isLetter(name[i]) {
			if start >= 0 {
				words = append(words, strings.ToLower(name[start:i]))
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
			continue
		}
		if isUpper(name[i]) && (isLower(name[i-1]) || (i+1 < len(name) && isLower(name[i+1]))) {
			words = append(words, strings.ToLower(name[start:i]))
			start = i
		}
	}
	return words
}

func isNegativeSemanticsStateVar(name string) bool {
	for _, w := range SplitIdentifierWords(name) {
		if w == "off" {
			return true
		}
		for _, prefix := range negativeStatePrefixes {
			if strings.HasPrefix(w, prefix) {
				return true
			}
		}
	}
	return false
}

func isFutureCounterStateVar(name string) bool {
	for _, w := range SplitIdentifierWords(name) {
		for _, prefix := range futureCounterPrefixes {
			if strings.HasPrefix(w, prefix) {
				return true
			}
		}
	}
	return false
}

var negativeToggleWords = map[string]bool{
	"disabled":     true,
	"off":          true,
	"removed":      true,
	"untracked":    true,
	"unpinned":     true,
	"unliked":      true,
	"unsubscribed": true,
	"cleared":      true,
	"hidden":       true,
	"closed":       true,
}

var positiveToggleWords = map[string]bool{
	"enabled":    true,
	"on":         true,
	"added":      true,
	"tracked":    true,
	"pinned":     true,
	"liked":      true,
	"subscribed": true,
	"active":     true,
	"shown":      true,
	"opened":     true,
}

func extractWordsFromString(s string, into *[]string) {
	start := -1
	for i := 0; i <= len(s); i++ {
		isLetter := i < len(s) && ((s[i] >= 'a' && s[i] <= 'z') || (s[i] >= 'A' && s[i] <= 'Z'))
		if isLetter {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			*into = append(*into, strings.ToLower(s[start:i]))
			start = -1
		}
	}
}

func (a *wiringAnalyzer) extractStringWords(n *node, scoped map[string]bool, seen map[string]bool, depth int) []string {
	var words []string
	var walk func(*node, map[string]bool, int)
	walk = func(cur *node, curScoped map[string]bool, d int) {
		if cur == nil || d > maxASTMatchDepth || !a.step() {
			return
		}
		switch cur.k {
		case kNamedArg:
			walk(cur.a, curScoped, d+1)
		case kArgThunk:
			walk(cur.a, argThunkScope(cur, curScoped), d+1)
		case kStr:
			extractWordsFromString(cur.str, &words)
		case kBinOp:
			if cur.name == "+" {
				walk(cur.a, curScoped, d+1)
				walk(cur.b, curScoped, d+1)
			}
		case kRef:
			if curScoped[cur.name] || seen[cur.name] {
				return
			}
			stmt := a.stmts.byID[cur.name]
			if stmt == nil || stmt.kind != valueStatement {
				return
			}
			_, nextScoped := a.refScope(cur.name, curScoped)
			seen[cur.name] = true
			walk(a.stmtExprScoped(stmt, nextScoped), nextScoped, d+1)
		}
	}
	walk(n, scoped, depth)
	return words
}

func isInvertedTogglePolarity(trueWords, falseWords []string) bool {
	if len(trueWords) == 0 || len(falseWords) == 0 {
		return false
	}
	trueSet := make(map[string]bool, len(trueWords))
	for _, w := range trueWords {
		trueSet[w] = true
	}
	falseSet := make(map[string]bool, len(falseWords))
	for _, w := range falseWords {
		falseSet[w] = true
	}
	trueNeg, truePos := false, false
	for w := range trueSet {
		if falseSet[w] {
			continue
		}
		if negativeToggleWords[w] {
			trueNeg = true
		}
		if positiveToggleWords[w] {
			truePos = true
		}
	}
	falseNeg, falsePos := false, false
	for w := range falseSet {
		if trueSet[w] {
			continue
		}
		if negativeToggleWords[w] {
			falseNeg = true
		}
		if positiveToggleWords[w] {
			falsePos = true
		}
	}
	return trueNeg && !truePos && falsePos && !falseNeg
}

func sameExprAST(x, y *node, depth int) bool {
	if depth > maxASTMatchDepth {
		return false
	}
	x, y = unwrapNamedOrThunk(x), unwrapNamedOrThunk(y)
	if x == y {
		return true
	}
	if x == nil || y == nil || x.k != y.k {
		return false
	}
	switch x.k {
	case kStr:
		return x.str == y.str
	case kNum:
		return x.num == y.num
	case kBool:
		return x.boolean == y.boolean
	case kNull:
		return true
	case kStateRef, kRef, kRuntimeRef, kPh:
		return x.name == y.name
	case kUnaryOp, kMember, kAssign:
		return x.name == y.name && sameExprAST(x.a, y.a, depth+1)
	case kBinOp, kIndex:
		return x.name == y.name && sameExprAST(x.a, y.a, depth+1) && sameExprAST(x.b, y.b, depth+1)
	case kTernary:
		return sameExprAST(x.a, y.a, depth+1) && sameExprAST(x.b, y.b, depth+1) && sameExprAST(x.c, y.c, depth+1)
	case kArr:
		if len(x.args) != len(y.args) {
			return false
		}
		for i := range x.args {
			if !sameExprAST(x.args[i], y.args[i], depth+1) {
				return false
			}
		}
		return true
	case kObj:
		if len(x.entries) != len(y.entries) {
			return false
		}
		for i := range x.entries {
			if x.entries[i].key != y.entries[i].key || !sameExprAST(x.entries[i].value, y.entries[i].value, depth+1) {
				return false
			}
		}
		return true
	case kComp, kTemplateCall:
		if x.name != y.name || len(x.args) != len(y.args) {
			return false
		}
		for i := range x.args {
			if !sameExprAST(x.args[i], y.args[i], depth+1) {
				return false
			}
		}
		return true
	}
	return false
}

func (a *wiringAnalyzer) twoArgFnArgs(n *node) (*node, *node, bool) {
	if n == nil || n.k != kComp {
		return nil, nil, false
	}
	if def := a.callDefFor(n.name); def != nil && hasNamedArgs(n.args) {
		args, ok := resolveDefArgs(n, def)
		if !ok || len(args) < 2 {
			return nil, nil, false
		}
		return args[0], args[1], true
	}
	if len(n.args) < 2 {
		return nil, nil, false
	}
	return unwrapNamed(n.args[0]), unwrapNamed(n.args[1]), true
}

func (a *wiringAnalyzer) isCountCallOf(n *node, listVar string, scoped map[string]bool) bool {
	if n == nil {
		return false
	}
	n, scoped = unwrapNamedWithScope(n, scoped)
	if n == nil || n.k != kComp || n.name != "Count" {
		return false
	}
	args, ok := resolveDefArgs(n, a.callDefFor("Count"))
	if !ok || len(args) != 1 {
		return false
	}
	target := a.resolveActionTarget(args[0], scoped, a.step)
	return target != nil && target.k == kStateRef && target.name == listVar
}

func (a *wiringAnalyzer) isCountPlusOne(n *node, listVar string, scoped map[string]bool) bool {
	n, scoped = unwrapNamedWithScope(n, scoped)
	if n == nil || n.k != kBinOp || n.name != "+" {
		return false
	}
	left, leftScoped := unwrapNamedWithScope(n.a, scoped)
	right, rightScoped := unwrapNamedWithScope(n.b, scoped)
	if left == nil || right == nil {
		return false
	}
	if a.isCountCallOf(left, listVar, leftScoped) && right.k == kNum && right.num == 1 {
		return true
	}
	if a.isCountCallOf(right, listVar, rightScoped) && left.k == kNum && left.num == 1 {
		return true
	}
	return false
}

func (a *wiringAnalyzer) containsCountPlusOne(n *node, listVar string, scoped map[string]bool, seen map[string]bool, depth int) bool {
	if n == nil || depth > maxASTMatchDepth || !a.step() {
		return false
	}
	n, scoped = unwrapNamedWithScope(n, scoped)
	if n == nil {
		return false
	}
	if a.isCountPlusOne(n, listVar, scoped) {
		return true
	}
	switch n.k {
	case kRef:
		if scoped[n.name] || seen[n.name] {
			return false
		}
		stmt := a.stmts.byID[n.name]
		if stmt == nil || stmt.kind != valueStatement {
			return false
		}
		_, nextScoped := a.refScope(n.name, scoped)
		seen[n.name] = true
		return a.containsCountPlusOne(a.stmtExprScoped(stmt, nextScoped), listVar, nextScoped, seen, depth+1)
	case kArr, kTemplateCall:
		for _, item := range n.args {
			if a.containsCountPlusOne(item, listVar, scoped, seen, depth+1) {
				return true
			}
		}
	case kObj:
		for _, entry := range n.entries {
			if a.containsCountPlusOne(entry.value, listVar, scoped, seen, depth+1) {
				return true
			}
		}
	case kBinOp, kIndex:
		return a.containsCountPlusOne(n.a, listVar, scoped, seen, depth+1) ||
			a.containsCountPlusOne(n.b, listVar, scoped, seen, depth+1)
	case kUnaryOp, kMember, kAssign:
		return a.containsCountPlusOne(n.a, listVar, scoped, seen, depth+1)
	case kTernary:
		return a.containsCountPlusOne(n.a, listVar, scoped, seen, depth+1) ||
			a.containsCountPlusOne(n.b, listVar, scoped, seen, depth+1) ||
			a.containsCountPlusOne(n.c, listVar, scoped, seen, depth+1)
	case kComp:
		for _, arg := range n.args {
			if a.containsCountPlusOne(arg, listVar, scoped, seen, depth+1) {
				return true
			}
		}
	}
	return false
}

type actionStep struct {
	node   *node
	scoped map[string]bool
}

func (a *wiringAnalyzer) flattenActionSteps(n *node, scoped map[string]bool, seen map[string]bool, out *[]actionStep, depth int) {
	if n == nil || depth > maxASTMatchDepth || !a.step() {
		return
	}
	resolved, curScoped := a.resolveExprRef(n, scoped, seen)
	if resolved == nil {
		return
	}
	switch resolved.k {
	case kArr:
		for _, item := range resolved.args {
			*out = append(*out, actionStep{node: item, scoped: curScoped})
		}
	case kComp:
		if resolved.name == "Concat" && a.lib != nil && a.lib.calls["Concat"] != nil {
			args, _ := resolveDefArgs(resolved, a.lib.calls["Concat"])
			for _, arg := range args {
				a.flattenActionSteps(arg, curScoped, seen, out, depth+1)
			}
		}
	}
}

type toggledEntry struct {
	stepIdx int
	key     *node
}

type mutatedCountEntry struct {
	stepIdx int
	fn      string
}

func (a *wiringAnalyzer) inspectStepSets(n *node, scoped map[string]bool, seen map[string]bool, depth int, visit func(target string, rhs *node, rhsScoped map[string]bool)) {
	if n == nil || depth > maxASTMatchDepth || !a.step() {
		return
	}
	cur, curScoped := a.resolveExprRef(n, scoped, seen)
	if cur == nil {
		return
	}
	switch cur.k {
	case kBinOp:
		if cur.name == "&&" {
			a.inspectStepSets(cur.b, curScoped, seen, depth+1, visit)
		}
	case kTernary:
		a.inspectStepSets(cur.b, curScoped, seen, depth+1, visit)
		a.inspectStepSets(cur.c, curScoped, seen, depth+1, visit)
	case kComp:
		if cur.name == "Set" {
			args, _ := resolveDefArgs(cur, a.callDefFor("Set"))
			if len(args) >= 2 {
				if target := a.resolveActionTarget(args[0], curScoped, a.step); target != nil && target.k == kStateRef {
					visit(target.name, args[1], curScoped)
				}
			}
		}
	}
}

func (a *wiringAnalyzer) checkToggleInversionInExpr(
	n *node,
	scoped map[string]bool,
	seen map[string]bool,
	depth int,
	stmtID string,
	stepIdx int,
	otherVar string,
	toggled map[string][]toggledEntry,
) {
	if n == nil || depth > maxASTMatchDepth || !a.step() {
		return
	}
	cur, scoped := unwrapNamedWithScope(n, scoped)
	if cur == nil {
		return
	}
	switch cur.k {
	case kRef:
		if scoped[cur.name] || seen[cur.name] {
			return
		}
		stmt := a.stmts.byID[cur.name]
		if stmt == nil || stmt.kind != valueStatement {
			return
		}
		_, nextScoped := a.refScope(cur.name, scoped)
		seen[cur.name] = true
		a.checkToggleInversionInExpr(a.stmtExprScoped(stmt, nextScoped), nextScoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
	case kTernary:
		cond, condScoped := a.resolveExprRef(cur.a, scoped, map[string]bool{})
		if cond != nil && cond.k == kComp && cond.name == "Includes" {
			if listArg, keyArg, ok := a.twoArgFnArgs(cond); ok {
				if listTarget := a.resolveActionTarget(listArg, condScoped, a.step); listTarget != nil && listTarget.k == kStateRef && listTarget.name != otherVar && !isNegativeSemanticsStateVar(listTarget.name) {
					entries := toggled[listTarget.name]
					for _, entry := range entries {
						if sameExprAST(keyArg, entry.key, 0) {
							trueWords := a.extractStringWords(cur.b, scoped, map[string]bool{}, 0)
							falseWords := a.extractStringWords(cur.c, scoped, map[string]bool{}, 0)
							if isInvertedTogglePolarity(trueWords, falseWords) {
								a.addActionHazard(ActionHazard{
									Kind:        ActionHazardToggleNoticeInversion,
									StatementID: stmtID,
									StateVar:    listTarget.name,
									Message: fmt.Sprintf(
										"step %d writes %s using @Includes(%s, ...) after step %d already toggled %s; branches appear inverted because step %d reads %s after @Toggle has updated it",
										stepIdx+1, otherVar, listTarget.name, entry.stepIdx+1, listTarget.name, stepIdx+1, listTarget.name,
									),
								})
								break
							}
						}
					}
				}
			}
		}
		a.checkToggleInversionInExpr(cur.a, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
		a.checkToggleInversionInExpr(cur.b, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
		a.checkToggleInversionInExpr(cur.c, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
	case kBinOp, kIndex:
		a.checkToggleInversionInExpr(cur.a, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
		a.checkToggleInversionInExpr(cur.b, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
	case kUnaryOp, kMember, kAssign:
		a.checkToggleInversionInExpr(cur.a, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
	case kArr, kTemplateCall:
		for _, item := range cur.args {
			a.checkToggleInversionInExpr(item, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
		}
	case kObj:
		for _, entry := range cur.entries {
			a.checkToggleInversionInExpr(entry.value, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
		}
	case kComp:
		if cur.name == "Action" {
			return
		}
		for _, arg := range cur.args {
			a.checkToggleInversionInExpr(arg, scoped, seen, depth+1, stmtID, stepIdx, otherVar, toggled)
		}
	}
}

func (a *wiringAnalyzer) stepHasPostMutateCountPlusOne(n *node, listVar string, scoped map[string]bool, seen map[string]bool, depth int) bool {
	if n == nil || depth > maxASTMatchDepth || !a.step() {
		return false
	}
	cur, curScoped := a.resolveExprRef(n, scoped, seen)
	if cur == nil {
		return false
	}
	switch cur.k {
	case kBinOp:
		if cur.name == "&&" {
			return a.containsCountPlusOne(cur.a, listVar, curScoped, map[string]bool{}, 0) ||
				a.stepHasPostMutateCountPlusOne(cur.b, listVar, curScoped, seen, depth+1)
		}
	case kTernary:
		return a.containsCountPlusOne(cur.a, listVar, curScoped, map[string]bool{}, 0) ||
			a.stepHasPostMutateCountPlusOne(cur.b, listVar, curScoped, seen, depth+1) ||
			a.stepHasPostMutateCountPlusOne(cur.c, listVar, curScoped, seen, depth+1)
	case kComp:
		if cur.name == "Set" {
			args, _ := resolveDefArgs(cur, a.callDefFor("Set"))
			if len(args) >= 2 {
				if target := a.resolveActionTarget(args[0], curScoped, a.step); target != nil && target.k == kStateRef {
					if isFutureCounterStateVar(target.name) {
						return false
					}
					return a.containsCountPlusOne(args[1], listVar, curScoped, map[string]bool{}, 0)
				}
			}
		}
	}
	return a.containsCountPlusOne(cur, listVar, curScoped, map[string]bool{}, 0)
}

func (a *wiringAnalyzer) checkActionStepListHazards(stepsExpr *node, stmtID string, scoped map[string]bool) {
	resolved, resScoped := a.resolveExprRef(stepsExpr, scoped, map[string]bool{})
	if resolved == nil || a.checkedActionHazard[resolved] {
		return
	}
	a.checkedActionHazard[resolved] = true

	var steps []actionStep
	a.flattenActionSteps(resolved, resScoped, map[string]bool{}, &steps, 0)
	if len(steps) < 2 {
		return
	}

	toggled := map[string][]toggledEntry{}
	mutatedCount := map[string]mutatedCountEntry{}
	var mutatedOrder []string

	for stepIdx, rawStep := range steps {
		if !a.step() {
			return
		}
		step, stepScoped := a.resolveExprRef(rawStep.node, rawStep.scoped, map[string]bool{})
		if step == nil {
			continue
		}

		if len(toggled) > 0 {
			a.inspectStepSets(step, stepScoped, map[string]bool{}, 0, func(otherVar string, rhs *node, rhsScoped map[string]bool) {
				a.checkToggleInversionInExpr(rhs, rhsScoped, map[string]bool{}, 0, stmtID, stepIdx, otherVar, toggled)
			})
		}

		var selfMutateList string
		if step.k == kComp && step.name == "Set" {
			args, _ := resolveDefArgs(step, a.callDefFor("Set"))
			if len(args) >= 2 {
				if target := a.resolveActionTarget(args[0], stepScoped, a.step); target != nil && target.k == kStateRef {
					rhs, rhsScoped := a.resolveExprRef(args[1], stepScoped, map[string]bool{})
					if rhs != nil && rhs.k == kComp && (rhs.name == "Append" || rhs.name == "Prepend") {
						if listArg, _, ok := a.twoArgFnArgs(rhs); ok {
							if listTarget := a.resolveActionTarget(listArg, rhsScoped, a.step); listTarget != nil && listTarget.k == kStateRef && listTarget.name == target.name {
								selfMutateList = target.name
							}
						}
					}
				}
			}
		}

		if len(mutatedCount) > 0 {
			for _, listVar := range mutatedOrder {
				entry, active := mutatedCount[listVar]
				if !active || listVar == selfMutateList {
					continue
				}
				if a.stepHasPostMutateCountPlusOne(step, listVar, stepScoped, map[string]bool{}, 0) {
					a.addActionHazard(ActionHazard{
						Kind:        ActionHazardPostMutateCountPlusOne,
						StatementID: stmtID,
						StateVar:    listVar,
						Message: fmt.Sprintf(
							"step %d evaluates @Count(%s) + 1 after step %d already mutated %s via @%s; %s already grew by 1 so use @Count(%s) instead of @Count(%s) + 1",
							stepIdx+1, listVar, entry.stepIdx+1, listVar, entry.fn, listVar, listVar, listVar,
						),
					})
				}
			}
		}

		if step.k == kComp && step.name == "Set" {
			args, _ := resolveDefArgs(step, a.callDefFor("Set"))
			if len(args) >= 2 {
				if target := a.resolveActionTarget(args[0], stepScoped, a.step); target != nil && target.k == kStateRef {
					rhs, rhsScoped := a.resolveExprRef(args[1], stepScoped, map[string]bool{})
					handled := false
					if rhs != nil && rhs.k == kComp {
						switch rhs.name {
						case "Toggle":
							if listArg, keyArg, ok := a.twoArgFnArgs(rhs); ok {
								if listTarget := a.resolveActionTarget(listArg, rhsScoped, a.step); listTarget != nil && listTarget.k == kStateRef && listTarget.name == target.name {
									if len(toggled[target.name]) < 8 {
										toggled[target.name] = append(toggled[target.name], toggledEntry{stepIdx: stepIdx, key: keyArg})
									}
									delete(mutatedCount, target.name)
									handled = true
								}
							}
						case "Append", "Prepend":
							if listArg, elemArg, ok := a.twoArgFnArgs(rhs); ok {
								if listTarget := a.resolveActionTarget(listArg, rhsScoped, a.step); listTarget != nil && listTarget.k == kStateRef && listTarget.name == target.name {
									if a.containsCountPlusOne(elemArg, target.name, rhsScoped, map[string]bool{}, 0) {
										if _, exists := mutatedCount[target.name]; !exists {
											mutatedOrder = append(mutatedOrder, target.name)
										}
										mutatedCount[target.name] = mutatedCountEntry{stepIdx: stepIdx, fn: rhs.name}
									} else {
										delete(mutatedCount, target.name)
									}
									delete(toggled, target.name)
									handled = true
								}
							}
						}
					}
					if !handled {
						delete(toggled, target.name)
						delete(mutatedCount, target.name)
					}
				}
			}
		} else if step.k == kComp && step.name == "Reset" {
			args, _ := resolveDefArgs(step, a.callDefFor("Reset"))
			for _, arg := range args {
				if target := a.resolveActionTarget(arg, stepScoped, a.step); target != nil && target.k == kStateRef {
					delete(toggled, target.name)
					delete(mutatedCount, target.name)
				}
			}
		}
	}
}
