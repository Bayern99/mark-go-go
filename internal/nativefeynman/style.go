package nativefeynman

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/syntax"
)

func statusTone(tok *portrait.Tokens, status connectionStatus) portrait.Tone {
	switch status {
	case statusReady:
		return tok.Tones.Success
	case statusWorking, statusConnecting:
		return tok.Tones.Warning
	default:
		return tok.Tones.Neutral
	}
}

func text(step portrait.TypeStyle, value string) ui.Element {
	return step.Apply(ui.Text(value))
}

func option(key, title, description string, look portrait.Look, small, selected bool) ui.Element {
	size := portrait.Sizes.Regular
	if small {
		size = portrait.Sizes.Compact
	}
	return portrait.ButtonWith(title, description, portrait.ButtonSpec{
		Look: look, Size: size, Selected: selected,
	}).Key(key).Style(s.MinWidth(0))
}

func controlButton(label, description string) ui.Element {
	return option("research-control-"+label, label, description, portrait.ActionSecondary, false, false)
}

func panelButton(label, description string) ui.Element {
	return option("research-control-"+label, label, description, portrait.ActionSecondary, false, false)
}

func smallButton(label, description string) ui.Element {
	return option("research-small-"+label, label, description, portrait.ActionSecondary, true, false)
}

func toolButton(label, description string, small, selected bool) ui.Element {
	return option("research-tool-"+label, label, description, portrait.ActionSecondary, small, selected)
}

func discreteButton(label, description string, mark portrait.Icon, selected bool) ui.Element {
	return portrait.Tooltip(portrait.ListRow(portrait.ListRowSpec{
		Icon: mark, Title: label, Label: description, IconColumn: true, Glass: true, Selected: selected,
	}).Key("research-option-"+label), description)
}

func chip(key string, icon portrait.Icon, label, description string, compact bool) ui.Element {
	el := portrait.Chip(icon, label, nil).Key(key).Label(description).Style(s.MinHeight(portrait.Sizes.Compact))
	el.Children(func() {
		portrait.Glyph(portrait.IconX, portrait.IconSizes.XS, s.Palette.Accent).AccessHidden(true)
	})
	if compact {
		el.Style(s.Height(portrait.Sizes.Compact))
	}
	return portrait.Tooltip(el, description)
}

func input(key, label string, value *ui.Signal[string], placeholder string, configure ...func(*ui.TextInputElement)) ui.Element {
	return sizedInput(key, label, value, placeholder, portrait.Form.Field, configure...)
}

func filterInput(key, label string, value *ui.Signal[string], placeholder string, configure ...func(*ui.TextInputElement)) ui.Element {
	field := portrait.SearchField(value, portrait.SearchSpec{Label: label, Placeholder: placeholder, Size: portrait.Form.FieldCompact})
	field.Frame().Key(key).Style(s.Width(s.Fill), s.MinWidth(0))
	for _, fn := range configure {
		fn(field.Input())
	}
	return field.Frame()
}

func sizedInput(key, label string, value *ui.Signal[string], placeholder string, size float32, configure ...func(*ui.TextInputElement)) ui.Element {
	field := portrait.TextField(value, portrait.FieldSpec{Label: label, Placeholder: placeholder, Size: size})
	field.Frame().Key(key).Style(s.Width(s.Fill), s.MinWidth(0))
	for _, fn := range configure {
		fn(field.Input())
	}
	return field.Frame()
}

func area(key, label string, value *ui.Signal[string], placeholder string, rows float32, configure ...func(*ui.TextAreaElement)) *ui.TextAreaElement {
	return framedArea(key, label, value, placeholder, rows, false, configure...)
}

func bareArea(key, label string, value *ui.Signal[string], placeholder string, rows float32, configure ...func(*ui.TextAreaElement)) *ui.TextAreaElement {
	return framedArea(key, label, value, placeholder, rows, true, configure...)
}

func framedArea(key, label string, value *ui.Signal[string], placeholder string, rows float32, bare bool, configure ...func(*ui.TextAreaElement)) *ui.TextAreaElement {
	lineCount := max(1, int(rows/portrait.Type.UI.Leading))
	minHeight := portrait.Form.AreaMin
	if rows <= portrait.Form.AreaCompact {
		lineCount, minHeight = 1, rows
	}
	entry := portrait.TextArea(value, portrait.AreaSpec{Label: label, Placeholder: placeholder, Rows: lineCount, MinHeight: minHeight, Bare: bare})
	entry.Key(key)
	for _, fn := range configure {
		fn(entry)
	}
	return entry
}

func settingsSection(group, title, description string, build func()) {
	portrait.SettingsCardGroup(group, func(rows *portrait.Rows) {
		rows.Row(portrait.RowSpec{Title: title, Description: description, Stacked: true}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(portrait.Form.Gap)).Children(build)
		})
	})
}

func card() ui.Element {
	return portrait.RaisedCard()
}

func sectionTitle(title string) ui.Element {
	return portrait.PanelTitle(title)
}

func mutedText(value string) {
	text(portrait.Type.Meta, value).Style(s.TextColor(s.Palette.TextMuted))
}

func resultText(label, command, value string, errText string) {
	if errText == "" {
		if value != "" {
			portrait.OutputBlock(label, value).Key("result-" + label)
		}
		return
	}
	c := ui.Current()
	open := ui.NewSignal(false)
	ui.Column().Key("result-"+label).Style(s.Width(s.Fill), s.Gap(portrait.Form.Gap)).Children(func() {
		ui.Dynamic(func() {
			portrait.Alert(portrait.TokensOf(c).Tones.Danger, label+" did not finish. Run it in Terminal to see what it says.", "")
		})
		portrait.Disclosure(label+" details", open, portrait.DisclosureSpec{}, func() {
			if command != "" {
				portrait.OutputBlock("Command", command)
			}
			if value != "" {
				portrait.OutputBlock("Output", value)
			}
			portrait.OutputBlock("Error", errText)
		}).Key("result-details-" + label)
	})
}

var (
	dynamicTooltipShadows = portrait.Shadows{{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.2)}}
	dynamicTooltipStyle   = s.Of(
		s.MaxWidth(portrait.Form.MenuMax),
		s.Padding(portrait.Form.LabelGap, portrait.Form.PadX),
		s.Radius(portrait.Radii.S),
		portrait.Type.Meta.Attr(),
		dynamicTooltipShadows.Attr(),
	)
)

func dynamicTooltip(anchor ui.Element, text func() string) ui.Element {
	ui.TooltipBase(anchor, text, func(tip ui.Element) {
		tip.Label(text).Style(dynamicTooltipStyle, portrait.DynamicStyle(func(tok *portrait.Tokens) s.Attr {
			fill, ink := tok.Theme.Inverse, tok.Theme.InverseText
			if !fill.IsSet() || fill == s.Transparent {
				fill = tok.Colors.Ink
			}
			if !ink.IsSet() || ink == s.Transparent {
				ink = tok.Colors.Paper
			}
			return s.Of(s.Background(fill), s.TextColor(ink))
		}), portrait.Overlays.Tooltip.AttrFunc(anchor.FocusVisible))
		tip.Children(func() {
			ui.Text(text)
		})
	})
	return anchor
}

type markdownCacheKey struct {
	theme     *ui.Theme
	dark      bool
	ink       s.Color
	ink2      s.Color
	ink3      s.Color
	accent    s.Color
	fill      s.Color
	line      s.Color
	uiSize    float32
	codeSize  float32
	metaSize  float32
	readSize  float32
	smallSize float32
}

func currentMarkdownCacheKey() (markdownCacheKey, *portrait.Tokens) {
	c := ui.Current()
	tok := ui.Untrack(func() *portrait.Tokens { return portrait.TokensOf(c) })
	return markdownCacheKey{
		theme:     tok.Theme,
		dark:      tok.Dark,
		ink:       tok.Colors.Ink,
		ink2:      tok.Colors.Ink2,
		ink3:      tok.Colors.Ink3,
		accent:    tok.Colors.Accent,
		fill:      tok.Colors.Fill,
		line:      tok.Colors.Line,
		uiSize:    portrait.Type.UI.Size,
		codeSize:  portrait.Type.Code.Size,
		metaSize:  portrait.Type.Meta.Size,
		readSize:  portrait.Type.Reading.Size,
		smallSize: portrait.Type.Small.Size,
	}, tok
}

func buildMarkdownCodeColors(tok *portrait.Tokens) *markdown.CodeColors {
	eth := portrait.CodeTheme(tok.Theme)
	cc := &markdown.CodeColors{Text: eth.Text}
	for i := 0; i < int(syntax.TokenKinds) && i < len(eth.Tokens); i++ {
		t := eth.Tokens[i]
		cc.Tokens[i] = markdown.TokenStyle{Color: t.Color, Italic: t.Italic, Bold: t.Bold}
	}
	return cc
}

func buildMarkdownTheme(tok *portrait.Tokens) *markdown.Theme {
	base := portrait.Type.UI.Size
	return &markdown.Theme{
		FontSize: base, Font: portrait.FontSans, CodeFont: portrait.FontMono, CodeSize: portrait.Type.Code.Size / base,
		CodeLabelSize: portrait.Type.Meta.Size / base, ListNumberSize: portrait.Type.Meta.Size / base, ImagePlaceholderSize: portrait.Type.Meta.Size / base,
		Text: s.Palette.Text, Muted: s.Palette.TextMuted, Link: s.Palette.Accent, Code: s.Palette.Text, CodeBackground: tok.Colors.Fill,
		QuoteBar: s.Palette.Accent, QuoteText: tok.Colors.Ink2, Rule: tok.Colors.Line,
		Alerts:              [5]markdown.Color{tok.Colors.Note, tok.Colors.Tip, tok.Colors.Important, tok.Colors.Warning, tok.Colors.Caution},
		CodeBlockBackground: tok.Colors.Fill, CodeBlockBorder: tok.Colors.Line, CodeBlockRadius: portrait.Radii.M,
		CodeColors:  buildMarkdownCodeColors(tok),
		TableBorder: tok.Colors.Line, TableHeader: tok.Colors.Fill, Checkbox: s.Palette.Accent,
		Headings: [6]markdown.HeadingStyle{
			{Size: portrait.Type.Reading.Size / base}, {Size: portrait.Type.Small.Size / base}, {Size: portrait.Type.UI.Size / base}, {Size: portrait.Type.UI.Size / base}, {Size: portrait.Type.UI.Size / base}, {Size: portrait.Type.UI.Size / base, Color: tok.Colors.Ink2},
		},
	}
}

func (p *panel) ensureMarkdownCache() {
	key, tok := currentMarkdownCacheKey()
	if p.assistantMDOptions != nil && p.mdCacheKey == key {
		return
	}
	mdTheme := buildMarkdownTheme(tok)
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

func markdownOptions(o *markdown.Options) *markdown.Options {
	tok := ui.Untrack(portrait.CurrentTokens)
	o.Theme = buildMarkdownTheme(tok)
	return o
}
