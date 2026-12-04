package nativeeditor_test

import (
	"os"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/portrait/hanfonts"
)

func TestMain(m *testing.M) {
	if err := portrait.RegisterFonts(); err != nil {
		panic(err)
	}
	if err := hanfonts.Register(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
