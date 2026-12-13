package nativeui

import (
	"runtime"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var shortcutPlatform = runtime.GOOS

type shortcutCacheKey struct {
	platform string
	mods     ui.Modifiers
	key      string
}

var (
	shortcutKeysCache = map[shortcutCacheKey][]string{}
	shortcutTextCache = map[shortcutCacheKey]string{}
	kbdGroupStyle     = s.Of(s.Gap(2), s.Align(s.Center), s.NoShrink(true))
	kbdCapBaseStyle   = s.Of(s.Height(18), s.MinWidth(18), s.Padding(0, 4), s.Radius(portrait.Radii.S), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center))
	kbdTextBaseStyle  = s.Of(portrait.Type.Meta.Attr(), s.FontWeight(500), s.SingleLine(true))
)

func shortcutKeys(mods ui.Modifiers, keys ...string) []string {
	if len(keys) == 1 {
		ck := shortcutCacheKey{platform: shortcutPlatform, mods: mods, key: keys[0]}
		if cached, ok := shortcutKeysCache[ck]; ok {
			return cached
		}
		res := buildShortcutKeys(mods, keys)
		if len(shortcutKeysCache) < 256 {
			shortcutKeysCache[ck] = res
		}
		return res
	}
	return buildShortcutKeys(mods, keys)
}

func buildShortcutKeys(mods ui.Modifiers, keys []string) []string {
	if shortcutPlatform == "darwin" {
		parts := make([]string, 0, len(keys)+4)
		if mods&ui.Ctrl != 0 {
			parts = append(parts, "⌃")
		}
		if mods&ui.Alt != 0 {
			parts = append(parts, "⌥")
		}
		if mods&ui.Shift != 0 {
			parts = append(parts, "⇧")
		}
		if mods&ui.Super != 0 {
			parts = append(parts, "⌘")
		}
		return append(parts, keys...)
	}
	var joined strings.Builder
	if mods&ui.Cmd != 0 || mods&ui.Ctrl != 0 {
		joined.WriteString("Ctrl+")
	}
	if mods&ui.Alt != 0 {
		joined.WriteString("Alt+")
	}
	if mods&ui.Shift != 0 {
		joined.WriteString("Shift+")
	}
	joined.WriteString(strings.Join(keys, "+"))
	return []string{joined.String()}
}

func shortcutText(mods ui.Modifiers, keys ...string) string {
	if len(keys) == 1 {
		ck := shortcutCacheKey{platform: shortcutPlatform, mods: mods, key: keys[0]}
		if cached, ok := shortcutTextCache[ck]; ok {
			return cached
		}
		parts := shortcutKeys(mods, keys[0])
		var text string
		if shortcutPlatform == "darwin" {
			text = strings.Join(parts, "")
		} else {
			text = strings.Join(parts, " ")
		}
		if len(shortcutTextCache) < 256 {
			shortcutTextCache[ck] = text
		}
		return text
	}
	parts := shortcutKeys(mods, keys...)
	if shortcutPlatform == "darwin" {
		return strings.Join(parts, "")
	}
	return strings.Join(parts, " ")
}

func reactiveKbd(filled bool, keys ...string) ui.Element {
	c := ui.Current()
	group := ui.Row().Style(kbdGroupStyle).Role(ui.RoleText).Label(strings.Join(keys, " "))
	capStyle := s.Dynamic(func() s.Attr {
		tok := portrait.TokensOf(c)
		ink := tok.Colors.Ink2
		fill := portrait.Clear
		if filled {
			fill = tok.Colors.Fill
		}
		base := s.Of(s.Background(fill), s.BorderColor(ink.Alpha(0.35)))
		if filled && !c.Preferences().HighContrast {
			return s.Of(base, s.Shadow(s.BoxShadow{Y: -1, Color: ink.Alpha(0.15), Inset: true}))
		}
		return base
	})
	textColor := portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink2 })
	group.Children(func() {
		for _, key := range keys {
			cap := ui.Row().Style(kbdCapBaseStyle, capStyle).Role(ui.RoleNone)
			cap.Children(func() {
				ui.Text(key).Style(kbdTextBaseStyle, textColor)
			})
		}
	})
	return group
}

func shortcutKbd(mods ui.Modifiers, keys ...string) ui.Element {
	return reactiveKbd(true, shortcutKeys(mods, keys...)...)
}
