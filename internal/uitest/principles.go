package uitest

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
)

type RepeatAllow struct {
	Role          ui.AccessRole
	Label         string
	ContainerRole ui.AccessRole
	Containers    []string
}

var containerRoles = []ui.AccessRole{
	ui.RoleGroup, ui.RoleRow, ui.RoleListItem, ui.RoleTabList, ui.RoleRadioGroup,
	ui.RoleToolbar, ui.RoleNavigation, ui.RoleRegion, ui.RoleMain, ui.RoleAlert,
	ui.RoleDialog, ui.RoleAlertDialog,
}

func NoVisibleStrings(t testing.TB, app *ui.Tester, within ui.Rect, forbidden ...string) {
	t.Helper()
	needles := nonEmptyStrings(forbidden)
	if len(needles) == 0 {
		return
	}
	for _, info := range app.AccessAll() {
		if within.W > 0 && within.H > 0 && !withinRect(info.Bounds, within) {
			continue
		}
		for _, field := range []struct {
			kind, value string
		}{
			{"name", info.Name},
			{"value", info.Value},
			{"description", info.Description},
		} {
			if field.value == "" {
				continue
			}
			for _, needle := range needles {
				if strings.Contains(field.value, needle) {
					t.Errorf("foreground leaks %q in role %d %s %q at %+v", needle, info.Role, field.kind, field.value, info.Bounds)
				}
			}
		}
	}
	if within.W <= 0 || within.H <= 0 {
		for _, text := range app.Texts() {
			for _, needle := range needles {
				if strings.Contains(text, needle) {
					t.Errorf("foreground text leaks %q in %q (all texts: %q)", needle, text, app.Texts())
				}
			}
		}
	}
}

func NoSearchDirsWhenReady(t testing.TB, app *ui.Tester, within ui.Rect, expandDelay time.Duration, searchDirs ...string) {
	t.Helper()
	NoVisibleStrings(t, app, within, searchDirs...)
	var collapsed []string
	seen := map[string]bool{}
	for _, info := range app.AccessAll() {
		if info.Role != ui.RoleDisclosure || info.Name == "" || info.Expanded || !visibleInfo(info, within) {
			continue
		}
		if !seen[info.Name] {
			seen[info.Name] = true
			collapsed = append(collapsed, info.Name)
		}
	}
	for _, name := range collapsed {
		trigger, ok := app.AccessByRole(ui.RoleDisclosure, name)
		if !ok || !visibleInfo(trigger, within) || trigger.Expanded {
			continue
		}
		app.ClickAt(ui.Point{X: trigger.Bounds.X + trigger.Bounds.W/2, Y: trigger.Bounds.Y + trigger.Bounds.H/2})
		if expandDelay > 0 {
			app.Advance(expandDelay)
		}
		app.Frame()
		NoVisibleStrings(t, app, within, searchDirs...)
	}
}

func HiddenBehindDisclosure(t testing.TB, app *ui.Tester, within ui.Rect, disclosureName string, expandDelay time.Duration, hiddenStrings ...string) {
	t.Helper()
	needles := nonEmptyStrings(hiddenStrings)
	if len(needles) == 0 {
		t.Fatalf("HiddenBehindDisclosure requires at least one diagnostic string")
		return
	}
	trigger, ok := findVisibleWithin(app, within, ui.RoleDisclosure, disclosureName)
	if !ok {
		t.Fatalf("visible disclosure %q is missing within %+v; the tree names %v", disclosureName, within, Names(app))
		return
	}
	if trigger.Expanded {
		t.Errorf("disclosure %q starts expanded; diagnostics must stay collapsed by default", disclosureName)
		return
	}
	NoVisibleStrings(t, app, within, needles...)
	app.ClickAt(ui.Point{X: trigger.Bounds.X + trigger.Bounds.W/2, Y: trigger.Bounds.Y + trigger.Bounds.H/2})
	if expandDelay > 0 {
		app.Advance(expandDelay)
	}
	app.Frame()
	expanded, ok := findVisibleWithin(app, within, ui.RoleDisclosure, disclosureName)
	if !ok || !expanded.Expanded {
		t.Errorf("clicking disclosure %q did not expand it", disclosureName)
		return
	}
	for _, needle := range needles {
		if !hasStringInFrame(app, within, needle) {
			t.Errorf("expanded disclosure %q did not reveal %q (texts: %q)", disclosureName, needle, app.Texts())
		}
	}
}

type repeatOccurrence struct {
	info       ui.AccessInfo
	containers []ui.AccessInfo
}

func NoRepeatedActions(t testing.TB, app *ui.Tester, within ui.Rect, allow ...RepeatAllow) {
	t.Helper()
	if !validateAllowlist(t, allow) {
		return
	}
	all := app.AccessAll()
	byAccessName := map[string][]repeatOccurrence{}
	for _, info := range all {
		if info.Name == "" || !isAction(info.Role) || !visibleInfo(info, within) {
			continue
		}
		byAccessName[info.Name] = append(byAccessName[info.Name], repeatOccurrence{
			info:       info,
			containers: enclosingContainers(all, info),
		})
	}
	for _, label := range sortedKeys(byAccessName) {
		entries := byAccessName[label]
		if len(entries) <= 1 {
			continue
		}
		checkAllowedRepeats(t, "action", label, entries[0].info.Role, entries, allow)
	}

	captions := buttonCaptions(app, all)
	byCaption := map[string][]repeatOccurrence{}
	for i, info := range all {
		if info.Role != ui.RoleButton || !visibleInfo(info, within) {
			continue
		}
		caption := captions[i]
		if caption == "" {
			continue
		}
		byCaption[caption] = append(byCaption[caption], repeatOccurrence{
			info:       info,
			containers: enclosingContainers(all, info),
		})
	}
	for _, caption := range sortedKeys(byCaption) {
		entries := byCaption[caption]
		if len(entries) <= 1 {
			continue
		}
		if sameNameGroup(entries, caption) {
			continue
		}
		checkAllowedRepeats(t, "button caption", caption, ui.RoleButton, entries, allow)
	}
}

func sameNameGroup(entries []repeatOccurrence, caption string) bool {
	for _, entry := range entries {
		if entry.info.Name != caption {
			return false
		}
	}
	return true
}

func NoRepeatedText(t testing.TB, app *ui.Tester, within ui.Rect, allow ...RepeatAllow) {
	t.Helper()
	if !validateAllowlist(t, allow) {
		return
	}
	all := app.AccessAll()
	byText := map[string][]repeatOccurrence{}
	for _, info := range all {
		if (info.Role != ui.RoleText && info.Role != ui.RoleHeading) || !visibleInfo(info, within) {
			continue
		}
		normalized := normalizeStatement(info.Name)
		if normalized == "" {
			continue
		}
		byText[normalized] = append(byText[normalized], repeatOccurrence{
			info:       info,
			containers: enclosingContainers(all, info),
		})
	}
	for _, text := range sortedKeys(byText) {
		entries := byText[text]
		if len(entries) <= 1 {
			continue
		}
		checkAllowedRepeats(t, "text", text, ui.RoleText, entries, allow)
	}
}

func NoRepeatedReasonGroups(t testing.TB, app *ui.Tester, within ui.Rect, groups ...[]string) {
	t.Helper()
	all := app.AccessAll()
	for _, group := range groups {
		phrases := nonEmptyStrings(group)
		if len(phrases) == 0 {
			continue
		}
		var hits []ui.AccessInfo
		for _, info := range all {
			if (info.Role != ui.RoleText && info.Role != ui.RoleHeading) || !visibleInfo(info, within) {
				continue
			}
			lower := strings.ToLower(info.Name)
			for _, phrase := range phrases {
				if strings.Contains(lower, strings.ToLower(phrase)) {
					hits = append(hits, info)
					break
				}
			}
		}
		if len(hits) > 1 {
			var parts []string
			for _, hit := range hits {
				parts = append(parts, fmt.Sprintf("%q@%+v", hit.Name, hit.Bounds))
			}
			t.Errorf("reason or empty state %q appeared %d times on one screen: %s", phrases, len(hits), strings.Join(parts, ", "))
		}
	}
}

func checkAllowedRepeats(t testing.TB, kind, label string, fallbackRole ui.AccessRole, items []repeatOccurrence, allow []RepeatAllow) {
	t.Helper()
	rule, ok := findRepeatAllow(allow, items[0].info.Role, fallbackRole, label)
	if !ok {
		t.Errorf("%s %q is repeated %d times on one screen: %s", kind, label, len(items), describeOccurrences(items))
		return
	}
	usedContainers := map[string]ui.Rect{}
	for _, item := range items {
		if item.info.Role != rule.Role && !(rule.Role == ui.RoleText && (item.info.Role == ui.RoleText || item.info.Role == ui.RoleHeading)) {
			t.Errorf("%s %q has role %d, but allowlist only permits role %d (%s)", kind, label, item.info.Role, rule.Role, describeOccurrences(items))
			return
		}
		matched := ""
		for _, container := range item.containers {
			if container.Role == rule.ContainerRole && slices.Contains(rule.Containers, container.Name) {
				matched = container.Name
				break
			}
		}
		if matched == "" {
			t.Errorf("%s %q at %+v is outside allowed containers %q (role %d); enclosing containers: %v", kind, label, item.info.Bounds, rule.Containers, rule.ContainerRole, containerNames(item.containers))
			return
		}
		if prev, dup := usedContainers[matched]; dup {
			t.Errorf("%s %q is repeated within container %q at %+v and %+v", kind, label, matched, prev, item.info.Bounds)
			return
		}
		usedContainers[matched] = item.info.Bounds
	}
}

func findRepeatAllow(allow []RepeatAllow, role, fallbackRole ui.AccessRole, label string) (RepeatAllow, bool) {
	for _, rule := range allow {
		if rule.Label != label {
			continue
		}
		if rule.Role == role || rule.Role == fallbackRole {
			return rule, true
		}
	}
	return RepeatAllow{}, false
}

func validateAllowlist(t testing.TB, allow []RepeatAllow) bool {
	t.Helper()
	for _, rule := range allow {
		if rule.Label == "" {
			t.Errorf("RepeatAllow requires a non-empty Label")
			return false
		}
		if rule.Role == ui.RoleNone || (!isAction(rule.Role) && rule.Role != ui.RoleText && rule.Role != ui.RoleHeading) {
			t.Errorf("RepeatAllow for %q must name a specific control Role", rule.Label)
			return false
		}
		if rule.ContainerRole == ui.RoleNone || !isContainerRole(rule.ContainerRole) || len(rule.Containers) < 2 {
			t.Errorf("RepeatAllow for %q must distinguish occurrences by ContainerRole and at least two named Containers", rule.Label)
			return false
		}
	}
	return true
}

func buttonCaptions(app *ui.Tester, all []ui.AccessInfo) map[int]string {
	texts := app.Texts()
	positions := alignAccessToTexts(all, texts)
	captions := map[int]string{}
	for i, info := range all {
		if info.Role != ui.RoleButton {
			continue
		}
		start := positions[i]
		if start < 0 {
			continue
		}
		end := len(texts)
		for j := i + 1; j < len(all); j++ {
			if positions[j] > start {
				end = positions[j]
				break
			}
		}
		between := filterGlyphTexts(texts[start+1 : end])
		if len(between) == 1 && between[0] != "" {
			captions[i] = between[0]
		}
	}
	return captions
}

func filterGlyphTexts(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || isIconGlyph(value) {
			continue
		}
		out = append(out, value)
	}
	return out
}

func isIconGlyph(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if !unicode.Is(unicode.Co, r) {
			return false
		}
	}
	return true
}

func alignAccessToTexts(all []ui.AccessInfo, texts []string) []int {
	positions := make([]int, len(all))
	for i := range positions {
		positions[i] = -1
	}
	cursor := 0
	for i, info := range all {
		if info.Name == "" {
			continue
		}
		for pos := cursor; pos < len(texts); pos++ {
			if texts[pos] == info.Name {
				positions[i] = pos
				cursor = pos + 1
				if info.Role == ui.RoleButton {
					for cursor < len(texts) && isIconGlyph(texts[cursor]) {
						cursor++
					}
					if cursor < len(texts) {
						nextName, need := consecutiveNextAccessName(all, i+1)
						if nextName == "" || texts[cursor] != nextName {
							cursor++
						} else if countLeading(texts[cursor:], nextName) > need {
							cursor++
						}
					}
				}
				break
			}
		}
	}
	return positions
}

func consecutiveNextAccessName(all []ui.AccessInfo, from int) (string, int) {
	name := ""
	count := 0
	for i := from; i < len(all); i++ {
		if all[i].Name == "" {
			continue
		}
		if name == "" {
			name = all[i].Name
			count = 1
			continue
		}
		if all[i].Name == name {
			count++
			continue
		}
		break
	}
	return name, count
}

func countLeading(values []string, target string) int {
	count := 0
	for _, value := range values {
		if value != target {
			break
		}
		count++
	}
	return count
}

func visibleInfo(info ui.AccessInfo, within ui.Rect) bool {
	return !info.Offscreen && info.Bounds.W > 0 && info.Bounds.H > 0 && withinRect(info.Bounds, within)
}

func findVisibleWithin(app *ui.Tester, within ui.Rect, role ui.AccessRole, name string) (ui.AccessInfo, bool) {
	for _, info := range app.AccessAll() {
		if info.Role == role && info.Name == name && visibleInfo(info, within) {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}

func hasStringInFrame(app *ui.Tester, within ui.Rect, needle string) bool {
	for _, info := range app.AccessAll() {
		if within.W > 0 && within.H > 0 && !withinRect(info.Bounds, within) {
			continue
		}
		if strings.Contains(info.Name, needle) || strings.Contains(info.Value, needle) || strings.Contains(info.Description, needle) {
			return true
		}
	}
	if within.W <= 0 || within.H <= 0 {
		return app.HasText(needle)
	}
	return false
}

func enclosingContainers(all []ui.AccessInfo, target ui.AccessInfo) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, info := range all {
		if info.Name == "" || !isContainerRole(info.Role) {
			continue
		}
		if info.Role == target.Role && info.Name == target.Name && info.Bounds == target.Bounds {
			continue
		}
		if info.Bounds.W <= 0 || info.Bounds.H <= 0 {
			continue
		}
		if withinRect(target.Bounds, info.Bounds) {
			out = append(out, info)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Bounds.W*out[i].Bounds.H < out[j].Bounds.W*out[j].Bounds.H
	})
	return out
}

func isContainerRole(role ui.AccessRole) bool {
	for _, candidate := range containerRoles {
		if role == candidate {
			return true
		}
	}
	return false
}

func nonEmptyStrings(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func normalizeStatement(text string) string {
	trimmed := strings.TrimSpace(text)
	trimmed = strings.TrimRight(trimmed, ".")
	return strings.TrimSpace(trimmed)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func describeOccurrences(items []repeatOccurrence) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, fmt.Sprintf("role=%d name=%q bounds=%+v containers=%v", item.info.Role, item.info.Name, item.info.Bounds, containerNames(item.containers)))
	}
	return strings.Join(parts, "; ")
}

func containerNames(containers []ui.AccessInfo) []string {
	out := make([]string, 0, len(containers))
	for _, c := range containers {
		out = append(out, fmt.Sprintf("%d:%s", c.Role, c.Name))
	}
	return out
}
