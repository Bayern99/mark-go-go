package nativefeynman

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func statusTone(status connectionStatus) portrait.Tone {
	switch status {
	case statusReady:
		return portrait.Tones.Success
	case statusWorking, statusConnecting:
		return portrait.Tones.Warning
	default:
		return portrait.Tones.Neutral
	}
}

func text(c *ui.Context, step portrait.TypeStyle, value string) ui.Element {
	return step.Apply(ui.Text(c, value))
}

func option(c *ui.Context, key, title, description string, look portrait.Look, small, selected bool) ui.Element {
	size := portrait.Sizes.Regular
	if small {
		size = portrait.Sizes.Compact
	}
	return portrait.ButtonWith(c.Key(key), title, description, portrait.ButtonSpec{
		Look: look, Size: size, Selected: selected,
	}).MinWidth(0)
}

func controlButton(c *ui.Context, label, description string) ui.Element {
	return option(c, "research-control-"+label, label, description, portrait.ActionSecondary, false, false)
}

func panelButton(c *ui.Context, label, description string) ui.Element {
	return option(c, "research-control-"+label, label, description, portrait.ActionSecondary, false, false)
}

func smallButton(c *ui.Context, label, description string) ui.Element {
	return option(c, "research-small-"+label, label, description, portrait.ActionSecondary, true, false)
}

func toolButton(c *ui.Context, label, description string, small, selected bool) ui.Element {
	return option(c, "research-tool-"+label, label, description, portrait.ActionSecondary, small, selected)
}

func choiceButton(c *ui.Context, key, label, description string, selected, small bool) ui.Element {
	return option(c, key, label, description, portrait.ActionSecondary, small, selected).Checked(selected)
}

func discreteButton(c *ui.Context, label, description string, mark portrait.Icon, selected bool) ui.Element {
	return portrait.Tooltip(c, portrait.ListRow(c.Key("research-option-"+label), portrait.ListRowSpec{Icon: mark, Title: label, Label: description, IconColumn: true, Glass: true, Selected: selected}), description)
}

func chip(c *ui.Context, key string, icon portrait.Icon, label, description string, compact bool) ui.Element {
	chip := portrait.Chip(c.Key(key), icon, label, nil).Label(description).MinHeight(portrait.Sizes.Compact)
	chip.Children(func() {
		portrait.Glyph(c, portrait.IconX, portrait.IconSizes.XS, portrait.Colors.Accent).AccessHidden(true)
	})
	if compact {
		chip.Height(portrait.Sizes.Compact)
	}
	return portrait.Tooltip(c, chip, description)
}

func field(c *ui.Context, key string, size float32, build func() ui.Element, configure ...func(ui.Element)) ui.Element {
	frame := portrait.InputFrame(c.Key(key)).Height(size).FillWidth().MinWidth(0)
	frame.Children(func() {
		entry := portrait.Type.UI.Apply(build()).FocusRing(false).Grow(1).MinWidth(0)
		for _, fn := range configure {
			fn(entry)
		}
	})
	return frame
}

func input(c *ui.Context, key, label string, value *string, placeholder string, configure ...func(ui.Element)) ui.Element {
	return sizedInput(c, key, label, value, placeholder, portrait.Form.Field, configure...)
}

func filterInput(c *ui.Context, key, label string, value *string, placeholder string, configure ...func(ui.Element)) ui.Element {
	field := portrait.SearchField(c.Key(key), value, portrait.SearchSpec{Label: label, Placeholder: placeholder, Size: portrait.Form.FieldCompact})
	field.Frame().FillWidth().MinWidth(0)
	for _, fn := range configure {
		fn(field.Input())
	}
	return field.Frame()
}

func sizedInput(c *ui.Context, key, label string, value *string, placeholder string, size float32, configure ...func(ui.Element)) ui.Element {
	field := portrait.TextField(c.Key(key), value, portrait.FieldSpec{Label: label, Placeholder: placeholder, Size: size})
	field.Frame().FillWidth().MinWidth(0)
	for _, fn := range configure {
		fn(field.Input())
	}
	return field.Frame()
}

func area(c *ui.Context, key, label string, value *string, placeholder string, rows float32, configure ...func(ui.Element)) ui.Element {
	return framedArea(c, key, label, value, placeholder, rows, false, configure...)
}

func bareArea(c *ui.Context, key, label string, value *string, placeholder string, rows float32, configure ...func(ui.Element)) ui.Element {
	return framedArea(c, key, label, value, placeholder, rows, true, configure...)
}

func framedArea(c *ui.Context, key, label string, value *string, placeholder string, rows float32, bare bool, configure ...func(ui.Element)) ui.Element {
	lineCount := max(1, int(rows/portrait.Type.UI.Leading))
	minHeight := portrait.Form.AreaMin
	if rows <= portrait.Form.AreaCompact {
		lineCount, minHeight = 1, rows
	}
	entry := portrait.TextArea(c.Key(key), value, portrait.AreaSpec{Label: label, Placeholder: placeholder, Rows: lineCount, MinHeight: minHeight, Bare: bare})
	for _, fn := range configure {
		fn(entry)
	}
	return entry
}

func settingsSection(c *ui.Context, group, title, description string, build func()) {
	portrait.SettingsCardGroup(c, group, func(rows *portrait.Rows) {
		rows.Row(portrait.RowSpec{Title: title, Description: description, Stacked: true}, func() {
			ui.Column(c).FillWidth().Gap(portrait.Form.Gap).Children(build)
		})
	})
}

func card(c *ui.Context) ui.Element {
	return portrait.RaisedCard(c)
}

func sectionTitle(c *ui.Context, title string) ui.Element {
	return portrait.PanelTitle(c, title)
}

func mutedText(c *ui.Context, value string) {
	text(c, portrait.Type.Meta, value).TextColor(portrait.Colors.Ink3)
}

func resultText(c *ui.Context, label, command, value string, errText string) {
	if errText == "" {
		if value != "" {
			portrait.OutputBlock(c.Key("result-"+label), label, value)
		}
		return
	}
	box := ui.Column(c.Key("result-" + label))
	open := ui.Local(box, "result-details", func() bool { return false })
	box.FillWidth().Gap(portrait.Form.Gap).Children(func() {
		portrait.Alert(c, portrait.Tones.Danger, label+" did not finish. Run it in Terminal to see what it says.", "")
		portrait.Disclosure(c.Key("result-details-"+label), label+" details", open, portrait.DisclosureSpec{}, func() {
			if command != "" {
				portrait.OutputBlock(c, "Command", command)
			}
			if value != "" {
				portrait.OutputBlock(c, "Output", value)
			}
			portrait.OutputBlock(c, "Error", errText)
		})
	})
}

type markdownCacheKey struct {
	theme     *ui.Theme
	dark      bool
	ink       ui.Color
	ink2      ui.Color
	ink3      ui.Color
	accent    ui.Color
	fill      ui.Color
	line      ui.Color
	uiSize    float32
	codeSize  float32
	metaSize  float32
	readSize  float32
	smallSize float32
}

func currentMarkdownCacheKey(c *ui.Context) (markdownCacheKey, *ui.Theme) {
	theme := ui.LightTheme()
	if c != nil {
		theme = c.Theme()
	}
	return markdownCacheKey{
		theme:     theme,
		dark:      theme != nil && theme.Dark,
		ink:       portrait.Colors.Ink,
		ink2:      portrait.Colors.Ink2,
		ink3:      portrait.Colors.Ink3,
		accent:    portrait.Colors.Accent,
		fill:      portrait.Colors.Fill,
		line:      portrait.Colors.Line,
		uiSize:    portrait.Type.UI.Size,
		codeSize:  portrait.Type.Code.Size,
		metaSize:  portrait.Type.Meta.Size,
		readSize:  portrait.Type.Reading.Size,
		smallSize: portrait.Type.Small.Size,
	}, theme
}

func buildMarkdownTheme(theme *ui.Theme) *markdown.Theme {
	base := portrait.Type.UI.Size
	return &markdown.Theme{
		FontSize: base, Font: portrait.FontSans, CodeFont: portrait.FontMono, CodeSize: portrait.Type.Code.Size / base,
		CodeLabelSize: portrait.Type.Meta.Size / base, ListNumberSize: portrait.Type.Meta.Size / base, ImagePlaceholderSize: portrait.Type.Meta.Size / base,
		Text: portrait.Colors.Ink, Muted: portrait.Colors.Ink3, Link: portrait.Colors.Accent, Code: portrait.Colors.Ink, CodeBackground: portrait.Colors.Fill,
		QuoteBar: portrait.Colors.Accent, QuoteText: portrait.Colors.Ink2, Rule: portrait.Colors.Line,
		Alerts:              [5]markdown.Color{portrait.Colors.Note, portrait.Colors.Tip, portrait.Colors.Important, portrait.Colors.Warning, portrait.Colors.Caution},
		CodeBlockBackground: portrait.Colors.Fill, CodeBlockBorder: portrait.Colors.Line, CodeBlockRadius: portrait.Radii.M,
		CodeColors:  portrait.CodeTheme(theme),
		TableBorder: portrait.Colors.Line, TableHeader: portrait.Colors.Fill, Checkbox: portrait.Colors.Accent,
		Headings: [6]markdown.HeadingStyle{
			{Size: portrait.Type.Reading.Size / base}, {Size: portrait.Type.Small.Size / base}, {Size: portrait.Type.UI.Size / base}, {Size: portrait.Type.UI.Size / base}, {Size: portrait.Type.UI.Size / base}, {Size: portrait.Type.UI.Size / base, Color: portrait.Colors.Ink2},
		},
	}
}

func (p *panel) ensureMarkdownCache(c *ui.Context) {
	key, theme := currentMarkdownCacheKey(c)
	if p.assistantMDOptions != nil && p.mdCacheKey == key {
		return
	}
	mdTheme := buildMarkdownTheme(theme)
	p.mdCacheKey = key
	p.assistantMDOptions = &markdown.Options{
		WrapCode:  true,
		Theme:     mdTheme,
		LoadImage: p.loadMarkdownImage,
		OnLink:    p.followLink,
	}
	p.thoughtMDOptions = &markdown.Options{
		WrapCode: true,
		Theme:    mdTheme,
	}
}

func markdownOptions(c *ui.Context, o *markdown.Options) *markdown.Options {
	theme := ui.LightTheme()
	if c != nil {
		theme = c.Theme()
	}
	o.Theme = buildMarkdownTheme(theme)
	return o
}
