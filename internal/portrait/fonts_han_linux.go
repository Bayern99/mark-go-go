//go:build linux

package portrait

import "github.com/Bayern99/mark-go-go/internal/portrait/hanfonts"

func registerHanFonts() error { return hanfonts.Register() }
