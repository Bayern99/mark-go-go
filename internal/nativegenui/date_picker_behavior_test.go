package nativegenui_test

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

const testDateLayout = "2006-01-02"

func datePickerAccess(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RolePopUpButton, name)
	if !ok {
		t.Fatalf("missing date picker %q in accessibility tree", name)
	}
	return info
}

func testerTodayFormatted(locale string) string {
	today := time.Unix(1_000_000, 0)
	return i18n.FormatDate(locale, today, i18n.DateOptions{Skeleton: "yMd"})
}

func testerTodayISO() string {
	return time.Unix(1_000_000, 0).Format(testDateLayout)
}

func testerTodayMonthTitle(locale string) string {
	today := time.Unix(1_000_000, 0)
	return i18n.FormatDate(locale, today, i18n.DateOptions{Skeleton: "yMMMM"})
}

func TestDatePickerEmptyOrUnusableDoesNotShowTodayAndOpensUsefully(t *testing.T) {
	todayText := testerTodayFormatted("en")
	todayISO := testerTodayISO()
	todayMonth := testerTodayMonthTitle("en")

	t.Run("empty_string", func(t *testing.T) {
		view := statementView(t,
			`$date = ""`,
			`root = Col([DatePicker($date, "Due date"), Text("bound:" + $date)])`,
		)
		tt, _ := shown(t, view, 480, nil)
		if tt.HasExactText(todayText) {
			t.Fatalf("empty DatePicker displayed today %q in texts %q", todayText, tt.Texts())
		}
		info := datePickerAccess(t, tt, "Due date")
		if info.Value != "" {
			t.Fatalf("empty DatePicker accessible value = %q, want empty", info.Value)
		}

		if err := tt.Click("Due date"); err != nil {
			t.Fatalf("open calendar: %v", err)
		}
		if !tt.HasExactText(todayMonth) {
			t.Fatalf("open calendar texts %q do not show starting month %q", texts(tt), todayMonth)
		}
		tt.Key(0, ui.KeyEnter)
		if !tt.HasExactText("bound:" + todayISO) {
			t.Fatalf("picking starting day did not bind %q; texts = %q", todayISO, texts(tt))
		}
		info = datePickerAccess(t, tt, "Due date")
		if info.Value != todayText {
			t.Fatalf("selected DatePicker accessible value = %q, want %q", info.Value, todayText)
		}
	})

	t.Run("null_and_escape", func(t *testing.T) {
		view := statementView(t,
			`$date = null`,
			`root = Col([DatePicker($date, "Due date"), Text("bound:" + ($date ?? ""))])`,
		)
		tt, _ := shown(t, view, 480, nil)
		if tt.HasExactText(todayText) {
			t.Fatalf("null DatePicker displayed today %q in texts %q", todayText, tt.Texts())
		}
		if info := datePickerAccess(t, tt, "Due date"); info.Value != "" {
			t.Fatalf("null DatePicker accessible value = %q, want empty", info.Value)
		}
		if err := tt.Click("Due date"); err != nil {
			t.Fatalf("open calendar: %v", err)
		}
		if !tt.HasExactText(todayMonth) {
			t.Fatalf("null DatePicker calendar texts %q missing starting month %q", texts(tt), todayMonth)
		}
		tt.Key(0, ui.KeyEscape)
		if info := datePickerAccess(t, tt, "Due date"); info.Value != "" || info.Expanded {
			t.Fatalf("after Escape value=%q expanded=%v, want empty and closed", info.Value, info.Expanded)
		}
		if !tt.HasExactText("bound:") {
			t.Fatalf("Escape changed bound value; texts = %q", texts(tt))
		}
	})

	t.Run("unparseable_values", func(t *testing.T) {
		for _, raw := range []string{`"not-a-date"`, `"2026-02-30"`, `123`} {
			view := statementView(t,
				`$date = `+raw,
				`root = Col([DatePicker($date, "Due date"), Text("bound:" + $date)])`,
			)
			tt, _ := shown(t, view, 480, nil)
			if tt.HasExactText(todayText) {
				t.Fatalf("unusable %s displayed today %q in texts %q", raw, todayText, tt.Texts())
			}
			if info := datePickerAccess(t, tt, "Due date"); info.Value != "" {
				t.Fatalf("unusable %s accessible value = %q, want empty", raw, info.Value)
			}
			if err := tt.Click("Due date"); err != nil {
				t.Fatalf("open calendar for %s: %v", raw, err)
			}
			if !tt.HasExactText(todayMonth) {
				t.Fatalf("calendar for %s missing starting month %q; texts = %q", raw, todayMonth, texts(tt))
			}
			tt.Key(0, ui.KeyRight)
			tt.Key(0, ui.KeyEnter)
			nextISO := time.Unix(1_000_000, 0).AddDate(0, 0, 1).Format(testDateLayout)
			if !tt.HasExactText("bound:" + nextISO) {
				t.Fatalf("selecting from unusable %s did not bind %q; texts = %q", raw, nextISO, texts(tt))
			}
		}
	})

	t.Run("empty_with_range_starts_inside_bounds", func(t *testing.T) {
		view := statementView(t,
			`$date = ""`,
			`root = Col([DatePicker($date, "Departure", "2026-06-10", "2026-06-20"), Text("bound:" + $date)])`,
		)
		tt, _ := shown(t, view, 480, nil)
		if tt.HasExactText(todayText) || tt.HasExactText("6/10/2026") {
			t.Fatalf("empty ranged DatePicker showed date before selection: %q", tt.Texts())
		}
		if info := datePickerAccess(t, tt, "Departure"); info.Value != "" {
			t.Fatalf("empty ranged DatePicker value = %q, want empty", info.Value)
		}
		if err := tt.Click("Departure"); err != nil {
			t.Fatalf("open ranged calendar: %v", err)
		}
		if !tt.HasExactText("June 2026") {
			t.Fatalf("empty ranged calendar did not start in June 2026; texts = %q", texts(tt))
		}
		if err := tt.Click("June 15, 2026"); err != nil {
			t.Fatalf("pick June 15, 2026: %v", err)
		}
		if !tt.HasExactText("bound:2026-06-15") {
			t.Fatalf("bound value not updated to 2026-06-15; texts = %q", texts(tt))
		}
		if info := datePickerAccess(t, tt, "Departure"); info.Value != "6/15/2026" {
			t.Fatalf("value after pick = %q, want 6/15/2026", info.Value)
		}
	})

	t.Run("empty_with_max_before_today_starts_at_max", func(t *testing.T) {
		view := statementView(t,
			`$date = ""`,
			`root = Col([DatePicker($date, "Archive", null, "1969-11-20"), Text("bound:" + $date)])`,
		)
		tt, _ := shown(t, view, 480, nil)
		if tt.HasExactText(todayText) || tt.HasExactText("11/20/1969") {
			t.Fatalf("empty max-bounded DatePicker showed date before selection: %q", tt.Texts())
		}
		if err := tt.Click("Archive"); err != nil {
			t.Fatalf("open archive calendar: %v", err)
		}
		if !tt.HasExactText("November 1969") {
			t.Fatalf("calendar did not clamp start to November 1969; texts = %q", texts(tt))
		}
	})

	t.Run("empty_with_inverted_range_falls_back_to_today", func(t *testing.T) {
		view := statementView(t,
			`$date = ""`,
			`root = Col([DatePicker($date, "Inverted", "2026-06-20", "2026-06-10"), Text("bound:" + $date)])`,
		)
		tt, _ := shown(t, view, 480, nil)
		if tt.HasExactText(todayText) {
			t.Fatalf("empty inverted DatePicker showed today %q in %q", todayText, tt.Texts())
		}
		if err := tt.Click("Inverted"); err != nil {
			t.Fatalf("open inverted calendar: %v", err)
		}
		if !tt.HasExactText(todayMonth) {
			t.Fatalf("inverted calendar did not fall back to %q; texts = %q", todayMonth, texts(tt))
		}
		tt.Key(0, ui.KeyEnter)
		if !tt.HasExactText("bound:") {
			t.Fatalf("inverted range allowed binding; texts = %q", texts(tt))
		}
		if info := datePickerAccess(t, tt, "Inverted"); info.Value != "" || !info.Invalid {
			t.Fatalf("after inverted pick value=%q invalid=%v, want empty invalid", info.Value, info.Invalid)
		}
	})
}

func TestDatePickerOutOfRangeSelectionKeepsDisplayConsistentWithBinding(t *testing.T) {
	t.Run("existing_valid_binding", func(t *testing.T) {
		view := statementView(t,
			`$date = "2026-06-15"`,
			`root = Col([DatePicker($date, "Window", "2026-06-10", "2026-06-20"), Text("bound:" + $date)])`,
		)
		tt, _ := shown(t, view, 480, nil)
		if !tt.HasExactText("6/15/2026") {
			t.Fatalf("initial valid DatePicker missing 6/15/2026 in %q", tt.Texts())
		}

		if err := tt.Click("Window"); err != nil {
			t.Fatalf("open calendar: %v", err)
		}
		if err := tt.Click("June 5, 2026"); err != nil {
			t.Fatalf("click below-min day: %v", err)
		}
		if !tt.HasExactText("Choose Jun 10, 2026 or later") {
			t.Fatalf("missing below-min error in %q", texts(tt))
		}
		if !tt.HasExactText("bound:2026-06-15") {
			t.Fatalf("below-min pick mutated binding; texts = %q", texts(tt))
		}
		if tt.HasExactText("6/5/2026") || !tt.HasExactText("6/15/2026") {
			t.Fatalf("below-min pick desynced display from binding; texts = %q", texts(tt))
		}
		info := datePickerAccess(t, tt, "Window")
		if info.Value != "6/15/2026" || !info.Invalid {
			t.Fatalf("after below-min pick value=%q invalid=%v, want 6/15/2026 and invalid", info.Value, info.Invalid)
		}

		if err := tt.Click("Window"); err != nil {
			t.Fatalf("reopen calendar: %v", err)
		}
		if err := tt.Click("June 25, 2026"); err != nil {
			t.Fatalf("click above-max day: %v", err)
		}
		if !tt.HasExactText("Choose Jun 20, 2026 or earlier") {
			t.Fatalf("missing above-max error in %q", texts(tt))
		}
		if tt.HasExactText("6/25/2026") || !tt.HasExactText("6/15/2026") {
			t.Fatalf("above-max pick desynced display from binding; texts = %q", texts(tt))
		}
		info = datePickerAccess(t, tt, "Window")
		if info.Value != "6/15/2026" || !info.Invalid {
			t.Fatalf("after above-max pick value=%q invalid=%v, want 6/15/2026 and invalid", info.Value, info.Invalid)
		}

		if err := tt.Click("Window"); err != nil {
			t.Fatalf("reopen calendar for same valid date: %v", err)
		}
		if err := tt.Click("June 15, 2026"); err != nil {
			t.Fatalf("re-pick existing valid day: %v", err)
		}
		if tt.HasExactText("Choose Jun 20, 2026 or earlier") {
			t.Fatalf("re-picking valid bound date did not clear range error; texts = %q", texts(tt))
		}
		if info := datePickerAccess(t, tt, "Window"); info.Value != "6/15/2026" || info.Invalid {
			t.Fatalf("after re-pick value=%q invalid=%v, want 6/15/2026 and valid", info.Value, info.Invalid)
		}

		if err := tt.Click("Window"); err != nil {
			t.Fatalf("reopen calendar for valid pick: %v", err)
		}
		if err := tt.Click("June 18, 2026"); err != nil {
			t.Fatalf("click valid day: %v", err)
		}
		if tt.HasExactText("Choose Jun 20, 2026 or earlier") || !tt.HasExactText("bound:2026-06-18") || !tt.HasExactText("6/18/2026") {
			t.Fatalf("valid pick did not update cleanly; texts = %q", texts(tt))
		}
		info = datePickerAccess(t, tt, "Window")
		if info.Value != "6/18/2026" || info.Invalid {
			t.Fatalf("after valid pick value=%q invalid=%v, want 6/18/2026 and valid", info.Value, info.Invalid)
		}
	})

	t.Run("empty_binding_stays_unselected_after_out_of_range_pick", func(t *testing.T) {
		todayText := testerTodayFormatted("en")
		view := statementView(t,
			`$date = ""`,
			`root = Col([DatePicker($date, "Window", "2026-06-10", "2026-06-20"), Text("bound:" + $date)])`,
		)
		tt, _ := shown(t, view, 480, nil)
		if err := tt.Click("Window"); err != nil {
			t.Fatalf("open calendar: %v", err)
		}
		if err := tt.Click("June 5, 2026"); err != nil {
			t.Fatalf("click below-min day: %v", err)
		}
		if !tt.HasExactText("Choose Jun 10, 2026 or later") {
			t.Fatalf("missing below-min error in %q", texts(tt))
		}
		if tt.HasExactText("6/5/2026") || tt.HasExactText(todayText) {
			t.Fatalf("out-of-range pick on empty binding showed a date in %q", texts(tt))
		}
		if !tt.HasExactText("bound:") {
			t.Fatalf("binding changed after out-of-range pick; texts = %q", texts(tt))
		}
		info := datePickerAccess(t, tt, "Window")
		if info.Value != "" || !info.Invalid {
			t.Fatalf("after out-of-range pick on empty binding value=%q invalid=%v, want empty and invalid", info.Value, info.Invalid)
		}
	})
}

func TestDatePickerDynamicUpdatesAndReset(t *testing.T) {
	todayText := testerTodayFormatted("en")

	t.Run("from_empty_initial", func(t *testing.T) {
		view := statementView(t,
			`$date = ""`,
			`$min = "2026-06-10"`,
			`root = Col([
				DatePicker($date, "Event date", $min, "2026-06-20"),
				Text("bound:" + $date),
				Button("Set valid", @Set($date, "2026-06-15")),
				Button("Set second", @Set($date, "2026-06-19")),
				Button("Set invalid", @Set($date, "bad-date")),
				Button("Widen min", @Set($min, "2026-06-01")),
				Button("Reset", @Reset($date))
			])`,
		)
		tt, _ := shown(t, view, 480, nil)

		if err := tt.Click("Set valid"); err != nil {
			t.Fatalf("click Set valid: %v", err)
		}
		if info := datePickerAccess(t, tt, "Event date"); info.Value != "6/15/2026" {
			t.Fatalf("after Set valid value = %q, want 6/15/2026", info.Value)
		}

		if err := tt.Click("Event date"); err != nil {
			t.Fatalf("open calendar: %v", err)
		}
		if err := tt.Click("June 5, 2026"); err != nil {
			t.Fatalf("click June 5: %v", err)
		}
		if !tt.HasExactText("Choose Jun 10, 2026 or later") {
			t.Fatalf("expected range error; texts = %q", texts(tt))
		}

		if err := tt.Click("Set second"); err != nil {
			t.Fatalf("click Set second: %v", err)
		}
		if tt.HasExactText("Choose Jun 10, 2026 or later") {
			t.Fatalf("dynamic update did not clear stale range error: %q", texts(tt))
		}
		if info := datePickerAccess(t, tt, "Event date"); info.Value != "6/19/2026" || info.Invalid {
			t.Fatalf("after Set second value=%q invalid=%v, want 6/19/2026 valid", info.Value, info.Invalid)
		}

		if err := tt.Click("Event date"); err != nil {
			t.Fatalf("open calendar: %v", err)
		}
		if err := tt.Click("June 5, 2026"); err != nil {
			t.Fatalf("click June 5: %v", err)
		}
		if err := tt.Click("Widen min"); err != nil {
			t.Fatalf("click Widen min: %v", err)
		}
		if tt.HasExactText("Choose Jun 10, 2026 or later") {
			t.Fatalf("dynamic min update did not clear stale range error; texts = %q", texts(tt))
		}
		if err := tt.Click("Event date"); err != nil {
			t.Fatalf("open calendar after widen: %v", err)
		}
		if err := tt.Click("June 5, 2026"); err != nil {
			t.Fatalf("click June 5 after widen: %v", err)
		}
		if info := datePickerAccess(t, tt, "Event date"); info.Value != "6/5/2026" || info.Invalid {
			t.Fatalf("after widen pick value=%q invalid=%v, want 6/5/2026 valid", info.Value, info.Invalid)
		}

		if err := tt.Click("Set invalid"); err != nil {
			t.Fatalf("click Set invalid: %v", err)
		}
		if tt.HasExactText("6/5/2026") || tt.HasExactText(todayText) {
			t.Fatalf("dynamic invalid update showed stale or today date: %q", texts(tt))
		}
		if info := datePickerAccess(t, tt, "Event date"); info.Value != "" {
			t.Fatalf("after Set invalid value = %q, want empty", info.Value)
		}

		if err := tt.Click("Set valid"); err != nil {
			t.Fatalf("click Set valid before reset: %v", err)
		}
		if err := tt.Click("Reset"); err != nil {
			t.Fatalf("click Reset: %v", err)
		}
		if tt.HasExactText("6/15/2026") || tt.HasExactText(todayText) {
			t.Fatalf("reset to empty showed previous or today date: %q", texts(tt))
		}
		if info := datePickerAccess(t, tt, "Event date"); info.Value != "" {
			t.Fatalf("after Reset to empty value = %q, want empty", info.Value)
		}
	})

	t.Run("from_valid_initial", func(t *testing.T) {
		view := statementView(t,
			`$date = "2026-06-12"`,
			`root = Col([
				DatePicker($date, "Event date", "2026-06-10", "2026-06-20"),
				Text("bound:" + $date),
				Button("Reset", @Reset($date))
			])`,
		)
		tt, _ := shown(t, view, 480, nil)
		if err := tt.Click("Event date"); err != nil {
			t.Fatalf("open calendar: %v", err)
		}
		if err := tt.Click("June 18, 2026"); err != nil {
			t.Fatalf("pick June 18: %v", err)
		}
		if info := datePickerAccess(t, tt, "Event date"); info.Value != "6/18/2026" {
			t.Fatalf("after pick value = %q, want 6/18/2026", info.Value)
		}
		if err := tt.Click("Event date"); err != nil {
			t.Fatalf("reopen calendar: %v", err)
		}
		if err := tt.Click("June 5, 2026"); err != nil {
			t.Fatalf("pick out-of-range June 5: %v", err)
		}
		if err := tt.Click("Reset"); err != nil {
			t.Fatalf("click Reset: %v", err)
		}
		if tt.HasExactText("Choose Jun 10, 2026 or later") {
			t.Fatalf("Reset did not clear range error; texts = %q", texts(tt))
		}
		if info := datePickerAccess(t, tt, "Event date"); info.Value != "6/12/2026" || info.Invalid {
			t.Fatalf("after Reset value=%q invalid=%v, want 6/12/2026 valid", info.Value, info.Invalid)
		}
		if !tt.HasExactText("bound:2026-06-12") {
			t.Fatalf("bound value after Reset not restored; texts = %q", texts(tt))
		}
	})
}

func TestDatePickerKeyboardAccessibilityValidationAndLocalization(t *testing.T) {
	t.Run("keyboard_navigation_and_escape", func(t *testing.T) {
		view := statementView(t,
			`$date = "2026-06-15"`,
			`root = Col([DatePicker($date, "Schedule"), Text("bound:" + $date)])`,
		)
		tt, _ := shown(t, view, 480, nil)
		tt.Key(0, ui.KeyTab)
		if !tt.Focused("Schedule") {
			t.Fatalf("KeyTab did not focus Schedule")
		}
		tt.Key(0, ui.KeyDown)
		if info := datePickerAccess(t, tt, "Schedule"); !info.Expanded {
			t.Fatalf("KeyDown did not open calendar")
		}
		tt.Key(0, ui.KeyRight)
		tt.Key(0, ui.KeyEnter)
		if !tt.HasExactText("bound:2026-06-16") {
			t.Fatalf("keyboard selection did not bind 2026-06-16; texts = %q", texts(tt))
		}
		if !tt.Focused("Schedule") {
			t.Fatalf("focus did not return to Schedule after keyboard selection")
		}

		tt.Key(0, ui.KeySpace)
		if info := datePickerAccess(t, tt, "Schedule"); !info.Expanded {
			t.Fatalf("KeySpace did not open calendar")
		}
		tt.Key(0, ui.KeyRight)
		tt.Key(0, ui.KeyEscape)
		if info := datePickerAccess(t, tt, "Schedule"); info.Expanded || info.Value != "6/16/2026" {
			t.Fatalf("after Escape expanded=%v value=%q, want closed and 6/16/2026", info.Expanded, info.Value)
		}
		if !tt.Focused("Schedule") {
			t.Fatalf("focus did not return to Schedule after Escape")
		}

		tt.Key(0, ui.KeyEnter)
		tt.Key(0, ui.KeyPageDown)
		tt.Key(0, ui.KeyEnter)
		if !tt.HasExactText("bound:2026-07-16") {
			t.Fatalf("PageDown+Enter did not bind 2026-07-16; texts = %q", texts(tt))
		}
	})

	t.Run("accessible_names_and_required_form_validation", func(t *testing.T) {
		view := statementView(t,
			`$plain = ""`,
			`$req = ""`,
			`f = Form([
				DatePicker($plain),
				DatePicker($req, "Start date", null, null, {required: true}),
				Button("Submit", @ToAssistant("Submitted"))
			])`,
			`root = Col([f])`,
		)
		tt, _ := shown(t, view, 480, nil)
		if info := datePickerAccess(t, tt, "Date"); info.Value != "" {
			t.Fatalf("unlabelled DatePicker value = %q, want empty", info.Value)
		}
		reqInfo := datePickerAccess(t, tt, "Start date, required")
		if reqInfo.Value != "" || reqInfo.Invalid {
			t.Fatalf("initial required DatePicker value=%q invalid=%v, want empty valid", reqInfo.Value, reqInfo.Invalid)
		}

		if err := tt.Click("Submit"); err != nil {
			t.Fatalf("click Submit: %v", err)
		}
		if !tt.HasExactText("This field is required") {
			t.Fatalf("missing required alert after submit; texts = %q", texts(tt))
		}
		if info := datePickerAccess(t, tt, "Start date, required"); !info.Invalid {
			t.Fatalf("required DatePicker not marked invalid after submit")
		}

		if err := tt.Click("Start date, required"); err != nil {
			t.Fatalf("open required DatePicker: %v", err)
		}
		tt.Key(0, ui.KeyEnter)
		if tt.HasExactText("This field is required") {
			t.Fatalf("required alert persisted after selecting valid date; texts = %q", texts(tt))
		}
		if info := datePickerAccess(t, tt, "Start date, required"); info.Invalid || info.Value == "" {
			t.Fatalf("after picking date value=%q invalid=%v, want non-empty valid", info.Value, info.Invalid)
		}
	})

	t.Run("selected_date_localization", func(t *testing.T) {
		view := statementView(t,
			`$filled = "2026-06-15"`,
			`$empty = ""`,
			`root = Col([DatePicker($filled, "Filled"), DatePicker($empty, "Empty")])`,
		)
		tt, _ := shown(t, view, 480, nil)
		target := time.Date(2026, time.June, 15, 0, 0, 0, 0, time.UTC)

		for _, locale := range []string{"de-DE", "zh-Hans", "en-GB"} {
			tt.SetLocale(locale)
			want := i18n.FormatDate(locale, target, i18n.DateOptions{Skeleton: "yMd"})
			todayLoc := testerTodayFormatted(locale)
			info := datePickerAccess(t, tt, "Filled")
			if info.Value != want {
				t.Fatalf("locale %s Filled value = %q, want %q", locale, info.Value, want)
			}
			if !tt.HasExactText(want) {
				t.Fatalf("locale %s missing formatted date %q in texts %q", locale, want, texts(tt))
			}
			emptyInfo := datePickerAccess(t, tt, "Empty")
			if emptyInfo.Value != "" {
				t.Fatalf("locale %s Empty value = %q, want empty", locale, emptyInfo.Value)
			}
			if tt.HasExactText(todayLoc) {
				t.Fatalf("locale %s Empty displayed localized today %q in texts %q", locale, todayLoc, texts(tt))
			}
		}

		tt.SetLocale("en")
		region := i18n.Region{Locale: "en-GB", FirstWeekday: time.Monday, HourCycle: 24}
		tt.SetRegion(region)
		wantGB := i18n.FormatDate(region.FormatLocale("en"), target, i18n.DateOptions{Skeleton: "yMd"})
		if info := datePickerAccess(t, tt, "Filled"); info.Value != wantGB {
			t.Fatalf("region en-GB Filled value = %q, want %q", info.Value, wantGB)
		}
	})

	t.Run("unbound_literals_and_narrow_width", func(t *testing.T) {
		todayText := testerTodayFormatted("en")
		view := statementView(t,
			`root = Col([DatePicker("", "Empty literal", "2026-06-10", "2026-06-20"), DatePicker("bad", "Invalid literal")])`,
		)
		tt, _ := shown(t, view, 240, nil)
		if tt.HasExactText(todayText) {
			t.Fatalf("unbound DatePicker showed today %q in %q", todayText, tt.Texts())
		}
		if info := datePickerAccess(t, tt, "Empty literal"); info.Value != "" {
			t.Fatalf("unbound empty value = %q, want empty", info.Value)
		}
		if info := datePickerAccess(t, tt, "Invalid literal"); info.Value != "" {
			t.Fatalf("unbound invalid value = %q, want empty", info.Value)
		}
		if err := tt.Click("Empty literal"); err != nil {
			t.Fatalf("open narrow calendar: %v", err)
		}
		if err := tt.Click("June 5, 2026"); err != nil {
			t.Fatalf("pick out-of-range in unbound picker: %v", err)
		}
		if info := datePickerAccess(t, tt, "Empty literal"); info.Value != "" || !info.Invalid {
			t.Fatalf("unbound after invalid pick value=%q invalid=%v, want empty invalid", info.Value, info.Invalid)
		}
		if err := tt.Click("Empty literal"); err != nil {
			t.Fatalf("reopen narrow calendar: %v", err)
		}
		if err := tt.Click("June 15, 2026"); err != nil {
			t.Fatalf("pick valid in unbound picker: %v", err)
		}
		if info := datePickerAccess(t, tt, "Empty literal"); info.Value != "6/15/2026" || info.Invalid {
			t.Fatalf("unbound after valid pick value=%q invalid=%v, want 6/15/2026 valid", info.Value, info.Invalid)
		}
		for _, diag := range append(append(tt.Untracked(), tt.OwnedWrites()...), tt.StaticEffects()...) {
			if strings.Contains(diag, "date_picker.go") || strings.Contains(diag, "controls.go") {
				t.Fatalf("unexpected reactive diagnostic in date picker: %s", diag)
			}
		}
	})

	t.Run("range_error_replaced_by_required_submit_error", func(t *testing.T) {
		view := statementView(t,
			`$date = ""`,
			`f = Form([
				DatePicker($date, "Deadline", "2026-06-10", "2026-06-20", {required: true}),
				Button("Submit", @ToAssistant("Submitted"))
			])`,
			`root = Col([f])`,
		)
		tt, _ := shown(t, view, 480, nil)
		if err := tt.Click("Deadline, required"); err != nil {
			t.Fatalf("open Deadline: %v", err)
		}
		if err := tt.Click("June 5, 2026"); err != nil {
			t.Fatalf("click below-min: %v", err)
		}
		if !tt.HasExactText("Choose Jun 10, 2026 or later") {
			t.Fatalf("expected range error; texts = %q", texts(tt))
		}
		if err := tt.Click("Submit"); err != nil {
			t.Fatalf("click Submit: %v", err)
		}
		if !tt.HasExactText("This field is required") {
			t.Fatalf("Submit did not surface required error; texts = %q", texts(tt))
		}
		if err := tt.Click("Deadline, required"); err != nil {
			t.Fatalf("reopen Deadline: %v", err)
		}
		if err := tt.Click("June 15, 2026"); err != nil {
			t.Fatalf("click valid day: %v", err)
		}
		if tt.HasExactText("This field is required") {
			t.Fatalf("required error persisted after valid pick; texts = %q", texts(tt))
		}
		if info := datePickerAccess(t, tt, "Deadline, required"); info.Value != "6/15/2026" || info.Invalid {
			t.Fatalf("after valid pick value=%q invalid=%v, want 6/15/2026 valid", info.Value, info.Invalid)
		}
	})
}
