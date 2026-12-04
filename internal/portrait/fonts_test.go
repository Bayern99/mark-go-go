package portrait_test

import (
	"os"
	"strings"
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

func TestFontStacksPutTheBundledHanFamilyFirst(t *testing.T) {
	han := strings.Split(portrait.FontHan, ", ")
	if len(han) != 3 || han[0] != "IBM Plex Sans SC" || han[1] != "PingFang SC" || han[2] != "Microsoft YaHei UI" {
		t.Fatalf("Han order = %q, want IBM Plex Sans SC, PingFang SC, Microsoft YaHei UI", portrait.FontHan)
	}
	for _, stack := range []string{portrait.FontSans, portrait.FontDisplay, portrait.FontMono} {
		if !strings.HasSuffix(stack, portrait.FontHan) {
			t.Errorf("stack %q does not end with the Han order %q", stack, portrait.FontHan)
		}
	}
}
