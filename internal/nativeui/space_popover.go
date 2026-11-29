package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

var spacePopoverRows = [...]struct {
	label        string
	start, count int
}{
	{label: "Harmony", start: 0, count: 1},
	{label: "Yang stems", start: 1, count: 5},
	{label: "Yin stems", start: 6, count: 5},
	{label: "Generating cycle", start: 11, count: 5},
}

func (s *Shell) spacePopover(c *ui.Context, anchor ui.Element, active portrait.Space, a Actions) {
	width, _ := c.Size()
	popoverWidth := portrait.Form.PopoverWide
	if maxWidth := width - 2*portrait.Shell.PageInset; maxWidth > 0 {
		popoverWidth = min(popoverWidth, maxWidth)
	}
	columnGap := portrait.Form.Gap
	if popoverWidth < portrait.Form.PopoverWide {
		columnGap = portrait.Form.HelpGap
	}
	optionWidth := min(portrait.SpaceGrid.OptionWidth, max(0, (popoverWidth-2*portrait.Form.PopoverPad-2*portrait.Editor.Hairline-4*columnGap)/5))
	popover := portrait.PopoverWithSpec(c, anchor, &s.spaceOpen, portrait.PopoverSpec{
		Width: popoverWidth, Placement: ui.AnchorTopStart,
	}, func() {
		grid := ui.Column(c).FillWidth().Gap(portrait.Form.PopoverGap).Role(ui.RoleRadioGroup).Label("Spaces")
		grid.Children(func() {
			for rowIndex, row := range spacePopoverRows {
				rowIndex, row := rowIndex, row
				ui.Row(c.Key("space-popover-row-" + row.label)).FillWidth().Gap(columnGap).
					Justify(ui.Center).Role(ui.RoleRadioGroup).Label(row.label).Children(func() {
					for column := 0; column < row.count; column++ {
						index := row.start + column
						space := portrait.Spaces[index]
						option := portrait.SpaceGridOption(c, space, space.Name == active.Name)
						if rowIndex == 0 {
							option.FillWidth()
						} else {
							option.Width(optionWidth)
						}
						if option.Clicked() {
							s.spaceOpen = false
							s.spaceFocusPending = false
							anchor.Focus()
							if a.SetSpace != nil {
								s.noteSpaceTrigger(c, option.Shortcut(0, ui.KeyEnter) || option.Shortcut(0, ui.KeySpace))
								a.SetSpace(space.Name)
							}
						}
						switch {
						case option.Shortcut(0, ui.KeyLeft):
							s.moveSpaceFocus(index, ui.KeyLeft)
						case option.Shortcut(0, ui.KeyRight):
							s.moveSpaceFocus(index, ui.KeyRight)
						case option.Shortcut(0, ui.KeyUp):
							s.moveSpaceFocus(index, ui.KeyUp)
						case option.Shortcut(0, ui.KeyDown):
							s.moveSpaceFocus(index, ui.KeyDown)
						case option.Shortcut(0, ui.KeyHome):
							s.moveSpaceFocus(index, ui.KeyHome)
						case option.Shortcut(0, ui.KeyEnd):
							s.moveSpaceFocus(index, ui.KeyEnd)
						}
						if s.spaceFocusPending && s.spaceFocus == index {
							option.Focus()
							s.spaceFocusPending = false
						}
					}
				})
			}
		})
	})
	popover.Label("Space options")
	if popover.Dismissed() {
		s.spaceFocusPending = false
		if !popover.PressedOutside() {
			anchor.Focus()
		}
	}
}

func (s *Shell) openSpacePopover(active portrait.Space) {
	s.spaceFocus = 0
	for index, space := range portrait.Spaces {
		if space.Name == active.Name {
			s.spaceFocus = index
			break
		}
	}
	if row, column := spaceCoordinate(s.spaceFocus); row > 0 {
		s.spaceColumn = column
	}
	s.spaceFocusPending = true
}

func (s *Shell) moveSpaceFocus(from int, key ui.Key) {
	if key == ui.KeyHome {
		if row, column := spaceCoordinate(from); row > 0 {
			s.spaceColumn = column
		}
		s.spaceFocus = 0
		s.spaceFocusPending = true
		return
	}
	if key == ui.KeyEnd {
		s.spaceFocus = len(portrait.Spaces) - 1
		_, s.spaceColumn = spaceCoordinate(s.spaceFocus)
		s.spaceFocusPending = true
		return
	}

	row, column := spaceCoordinate(from)
	count := spacePopoverRows[row].count
	switch key {
	case ui.KeyLeft:
		column = max(0, column-1)
	case ui.KeyRight:
		column = min(count-1, column+1)
	case ui.KeyUp:
		if row == 1 {
			s.spaceColumn = column
			row, column = 0, 0
		} else if row > 1 {
			row--
		}
	case ui.KeyDown:
		if row == 0 {
			row, column = 1, s.spaceColumn
		} else if row < len(spacePopoverRows)-1 {
			row++
		}
	}
	if row > 0 {
		s.spaceColumn = column
	}
	s.spaceFocus = spacePopoverRows[row].start + column
	s.spaceFocusPending = true
}

func spaceCoordinate(index int) (row, column int) {
	if index == 0 {
		return 0, 0
	}
	return (index-1)/5 + 1, (index - 1) % 5
}
