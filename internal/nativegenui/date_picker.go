package nativegenui

import (
	"time"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const datePlaceholder = "Choose date"

type dateSlotSnapshot struct {
	raw         string
	low         string
	high        string
	resetSeq    uint64
	validateSeq uint64
}

func parseISODate(v string) (time.Time, bool) {
	parsed, err := time.Parse(dateLayout, v)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

func canonicalISODate(v string) (string, time.Time, bool) {
	parsed, ok := parseISODate(v)
	if !ok {
		return "", time.Time{}, false
	}
	return parsed.Format(dateLayout), parsed, true
}

func normalizedCalendarDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func calendarStartDate(selected time.Time, hasSelected bool, low, high string, now time.Time) time.Time {
	if hasSelected {
		return selected
	}
	start := normalizedCalendarDay(now)
	lowDate, hasLow := parseISODate(low)
	highDate, hasHigh := parseISODate(high)
	if hasLow && hasHigh && lowDate.After(highDate) {
		return start
	}
	if hasLow && start.Before(lowDate) {
		return lowDate
	}
	if hasHigh && start.After(highDate) {
		return highDate
	}
	return start
}

func dateRangeProblem(picked time.Time, low, high string) string {
	day := normalizedCalendarDay(picked)
	if lowDate, ok := parseISODate(low); ok && day.Before(lowDate) {
		return "Choose " + spoken(low) + " or later"
	}
	if highDate, ok := parseISODate(high); ok && day.After(highDate) {
		return "Choose " + spoken(high) + " or earlier"
	}
	return ""
}

func emptyDateValue(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case *openuilang.Object:
		if v == nil {
			return true
		}
		if inner, ok := v.Get("value"); ok {
			return emptyDateValue(inner)
		}
		return len(v.Keys) == 0
	}
	return false
}

func validateDateField(value any, low, high string, rules any) string {
	if emptyDateValue(value) {
		return openuilang.ValidateField("", rules)
	}
	raw, isText := value.(string)
	if !isText {
		return "Choose a valid date"
	}
	iso, parsed, ok := canonicalISODate(raw)
	if !ok {
		return "Choose a valid date"
	}
	if problem := dateRangeProblem(parsed, low, high); problem != "" {
		return problem
	}
	if rules != nil {
		return openuilang.ValidateField(iso, rules)
	}
	return ""
}

func dateFormatLocale(c *ui.Context) string {
	sys := c.Region().Get()
	lang := c.Locale()
	if lang == "" {
		lang = "en"
	}
	region := sys
	if region.HourCycle != 12 && region.HourCycle != 24 {
		region = i18n.RegionFor(lang)
		region.Locale = ""
	}
	return region.FormatLocale(lang)
}

func formatLocalizedDate(c *ui.Context, day time.Time) string {
	return i18n.FormatDate(dateFormatLocale(c), day, i18n.DateOptions{Skeleton: "yMd"})
}

func dateTriggerIcon(scale float32) {
	if scale <= 0 {
		scale = 1
	}
	size := portrait.IconSizes.S * scale
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).AccessHidden(true).Draw(func(p *ui.Painter, box ui.Rect) {
		if box.W <= 0 || box.H <= 0 {
			return
		}
		ink := portrait.TokensIn(p).Colors.Ink3
		unit := box.W / portrait.IconSizes.S
		stroke := 1.2 * unit
		p.Border(ui.Rect{X: box.X + unit, Y: box.Y + 2*unit, W: box.W - 2*unit, H: box.H - 3*unit}, ink, stroke, 2*unit)
		p.Fill(ui.Rect{X: box.X + unit, Y: box.Y + 5*unit, W: box.W - 2*unit, H: stroke}, ink, 0)
	})
}

func (r *Reading) dateTrigger(c *ui.Context, daySig *ui.Signal[string], open *ui.Signal[bool], problemFn func() string) ui.Element {
	formattedDate := ui.NewMemo(func() string {
		parsed, ok := parseISODate(daySig.Get())
		if !ok {
			return ""
		}
		return formatLocalizedDate(c, parsed)
	})
	fonts := r.fonts
	if fonts.Scale <= 0 {
		fonts = portrait.ReaderFor(0)
	}
	trigger := ui.Row().
		Focusable().
		FocusRing(false).
		Role(ui.RolePopUpButton).
		Value(formattedDate).
		Style(
			s.Width(s.Fill), s.MinWidth(0), s.Height(portrait.Form.Field*fonts.Scale),
			s.Padding(0, portrait.Form.PadX), s.Gap(portrait.Form.Gap), s.Radius(portrait.Form.Radius),
			s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
			fonts.Style(portrait.Type.UI).Attr(),
			portrait.DynamicStyle(func(tok *portrait.Tokens) s.Attr {
				if problemFn() != "" {
					return portrait.Surface{From: tok.Colors.Paper, To: tok.Colors.Paper, Shadows: tok.Rings.Invalid}.Attr()
				}
				rest := portrait.Surface{
					From:    tok.Colors.Paper,
					To:      tok.Colors.Paper,
					Shadows: portrait.Shadows{{Inset: true, Spread: portrait.Hairline, Color: tok.Colors.Line}},
				}.Attr()
				focus := portrait.Surface{From: tok.Colors.Paper, To: tok.Colors.Paper, Shadows: tok.Rings.Field}.Attr()
				return s.Of(rest, s.FocusWithin(focus))
			}),
		)
	trigger.Children(func() {
		ui.Text(func() string {
			if formatted := formattedDate.Get(); formatted != "" {
				return formatted
			}
			return datePlaceholder
		}).Style(
			s.SingleLine(true), s.MinWidth(0), s.Grow(1), s.Ellipsis("…"),
			s.TextColor(func() s.Color {
				if formattedDate.Get() == "" {
					return s.Palette.TextMuted
				}
				return s.Palette.Text
			}),
		)
		dateTriggerIcon(fonts.Scale)
	})
	trigger.OnClick(func() { open.Set(!open.Peek()) })
	trigger.OnKey(func(k ui.KeyEvent) bool {
		if k.Mods == 0 && (k.Key == ui.KeyEnter || k.Key == ui.KeySpace || k.Key == ui.KeyDown) {
			open.Set(true)
			return true
		}
		return false
	})
	return trigger
}
