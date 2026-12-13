package nativeeditor

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func renderFindBar(bar ui.Element, find *editor.FindBar) {
	bar.Role(ui.RoleToolbar).Style(
		s.Padding(portrait.Form.PopoverPad),
		s.Gap(portrait.Form.Gap),
		s.Radius(portrait.Radii.L),
		s.Overflow(s.Clip),
		portrait.SurfaceStyle(func(tok *portrait.Tokens) portrait.Surface { return tok.Materials.Pop }),
	)
	bar.Children(func() {
		ui.Column().Style(s.Gap(portrait.Form.Gap)).Children(func() {
			ui.Row().Style(s.Gap(portrait.Form.Gap), s.Align(s.Center)).Children(func() {
				field := portrait.TextField(find.Query(), portrait.FieldSpec{
					Label:       "Find",
					Placeholder: "Find",
					Leading:     portrait.IconMagnifyingGlass,
					InvalidFunc: find.Invalid().Get,
					Size:        portrait.Form.FieldCompact,
				})
				field.Frame().Style(s.Width(portrait.Form.PopupMenuMin), s.MinWidth(portrait.Form.MenuMin), s.MaxWidth(portrait.Form.SelectMax), s.Grow(1))
				find.QueryInput(field.Input())
				matchCounter(find)
				portrait.QuietIconButton(portrait.IconCaretUp, "Previous match").KeepFocus().OnClick(find.Previous)
				portrait.QuietIconButton(portrait.IconCaretDown, "Next match").KeepFocus().OnClick(find.Next)
				if find.CanReplace() {
					replacing := find.Replacing()
					ui.Dynamic(func() {
						selected := replacing.Get()
						portrait.ButtonWith("Replace", "Show replacement", portrait.ButtonSpec{
							Look:     portrait.ActionSecondary,
							Size:     portrait.Sizes.Compact,
							Selected: selected,
						}).OnClick(func() {
							replacing.Set(!replacing.Peek())
						})
					})
				}
				portrait.QuietIconButton(portrait.IconX, "Close find").KeepFocus().OnClick(find.Close)
			})
			ui.Row().Style(s.Gap(portrait.Form.PopoverGap), s.Wrap(true)).Children(func() {
				for _, option := range []struct {
					value        *ui.Signal[bool]
					title, label string
				}{
					{find.CaseSensitive(), "Aa", "Match case"},
					{find.WholeWord(), "ab", "Match whole word"},
					{find.Regexp(), ".*", "Use regular expression"},
					{find.InSelection(), "[ ]", "Find in selection"},
				} {
					option := option
					ui.Dynamic(func() {
						selected := option.value.Get()
						portrait.ButtonWith(option.title, option.label, portrait.ButtonSpec{
							Look:     portrait.ActionSecondary,
							Size:     portrait.Sizes.Compact,
							Selected: selected,
						}).OnClick(func() {
							option.value.Set(!option.value.Peek())
						})
					})
				}
			})
			ui.Show(find.Replacing(), func() {
				ui.Row().Style(s.Gap(portrait.Form.Gap), s.Align(s.Center)).Children(func() {
					field := portrait.TextField(find.Replacement(), portrait.FieldSpec{
						Label:       "Replace",
						Placeholder: "Replace",
						Size:        portrait.Form.FieldCompact,
					})
					field.Frame().Style(s.MinWidth(portrait.Form.MenuMin), s.Grow(1))
					find.ReplacementInput(field.Input())
					portrait.ButtonWith("Replace", "Replace current match", portrait.ButtonSpec{
						Look: portrait.ActionPrimary,
						Size: portrait.Sizes.Compact,
					}).OnClick(find.Replace)
					portrait.ButtonWith("Replace all", "Replace all matches", portrait.ButtonSpec{
						Look: portrait.ActionSecondary,
						Size: portrait.Sizes.Compact,
					}).OnClick(find.ReplaceAll)
				})
			})
		})
	})
}

func matchCounter(find *editor.FindBar) {
	status := find.Status()
	ui.Text(status).Role(ui.RoleStatus).Style(
		portrait.Type.Meta.Attr(),
		portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink3 }),
		s.FontFeatures("tnum"),
		s.MaxLines(1),
		s.TextAlign(s.End),
		s.MinWidth(func() float32 {
			st := status.Get()
			total, _ := find.Matches()
			return counterWidth(st, total)
		}),
	)
}

func counterWidth(status string, total int) float32 {
	return textAdvance(widestCount(status, total), portrait.Type.Meta.Size)
}

func widestCount(status string, total int) string {
	start := strings.IndexFunc(status, func(r rune) bool { return r >= '0' && r <= '9' })
	if start < 0 {
		return status
	}
	end := start
	for end < len(status) && status[end] >= '0' && status[end] <= '9' {
		end++
	}
	return status[:start] + strings.Repeat("0", len(strconv.Itoa(max(total, 1)))) + status[end:]
}

func renderGoToLine(bar ui.Element, goTo *editor.GoToLineBar) {
	bar.Style(
		s.Direction(s.Horizontal),
		s.Gap(portrait.Form.Gap),
		s.Align(s.Center),
		s.Padding(portrait.Form.PopoverPad),
		s.Radius(portrait.Radii.L),
		portrait.SurfaceStyle(func(tok *portrait.Tokens) portrait.Surface { return tok.Materials.Pop }),
	)
	bar.Children(func() {
		field := portrait.TextField(goTo.Text(), portrait.FieldSpec{
			Label:       "Go to line",
			Placeholder: fmt.Sprintf("Line 1–%d", goTo.LineCount()),
			Size:        portrait.Form.FieldCompact,
		})
		goTo.Input(field.Input())
		status := goTo.Status()
		ui.Text(func() string {
			_ = status.Get()
			cursor := goTo.Cursor()
			return fmt.Sprintf("%d:%d of %d", cursor.Line+1, cursor.Col+1, goTo.LineCount())
		}).Style(
			portrait.Type.Meta.Attr(),
			portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink3 }),
			s.FontFeatures("tnum"),
		)
	})
}

func renderHover(panel ui.Element, hover *editor.HoverCard) {
	editor.DefaultHover(panel, hover)
	panel.Style(
		s.Padding(portrait.Form.PopoverPad),
		s.Gap(portrait.Form.Gap),
		s.Radius(portrait.Radii.L),
		s.MaxWidth(portrait.Form.MenuMax),
	).Selectable()
	portrait.ApplyGlass(panel, func(tok *portrait.Tokens) portrait.Glass { return tok.Materials.GlassOverlay })
}
