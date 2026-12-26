package portrait_test

import (
	"os"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestMain(m *testing.M) {
	if err := portrait.RegisterFonts(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func registeredFamilies() map[string]bool {
	registered := map[string]bool{}
	for _, f := range ui.FontFamilies() {
		if f.Registered {
			registered[f.Name] = true
		}
	}
	return registered
}

func TestPortraitHasOfflineTypefaces(t *testing.T) {
	registered := registeredFamilies()
	for _, name := range []string{"Inter", "Inter Display", "IBM Plex Mono", "Phosphor", portrait.FontWelcome} {
		if !registered[name] {
			t.Errorf("typeface absent from native text system: %s", name)
		}
	}
}
