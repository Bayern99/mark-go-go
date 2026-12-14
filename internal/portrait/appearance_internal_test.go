package portrait

import (
	"sync"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestTokenCacheResolvesLazilyPerSlot(t *testing.T) {
	var cache tokenCache
	countBuilt := func() int {
		n := 0
		for i := range cache.slots {
			for j := range cache.slots[i] {
				if cache.slots[i][j].tok != nil {
					n++
				}
			}
		}
		return n
	}
	if got := countBuilt(); got != 0 {
		t.Fatalf("fresh cache built %d slots, want 0", got)
	}
	target := Spaces[3]
	const workers = 8
	results := make([]*Tokens, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		go func(idx int) {
			defer wg.Done()
			results[idx] = cache.resolve(target, true)
		}(i)
	}
	wg.Wait()
	if got := countBuilt(); got != 1 {
		t.Fatalf("built %d slots after resolving one look, want 1", got)
	}
	want := results[0]
	for i, got := range results {
		if got != want {
			t.Fatalf("worker %d returned different *Tokens pointer", i)
		}
	}
	if got, ok := cache.lookup(want.Theme); !ok || got != want {
		t.Fatalf("lookup(Theme) = (%v, %v), want (%v, true)", got, ok, want)
	}
	if got, ok := cache.lookup(want.QuietTheme); !ok || got != want {
		t.Fatalf("lookup(QuietTheme) = (%v, %v), want (%v, true)", got, ok, want)
	}
	if got, ok := cache.lookup(ui.DarkTheme()); ok || got != nil {
		t.Fatalf("lookup(unknown dark) = (%v, %v), want (nil, false)", got, ok)
	}
}

func TestCodeThemeCacheEvictsLeastRecentlyUsedSingleEntry(t *testing.T) {
	tok := buildTokens(DefaultSpace, false)
	themes := make([]*ui.Theme, maxExtraCodeThemes+2)
	results := make([]any, len(themes))
	for i := range themes {
		th := *tok.Theme
		th.Selection = s.RGBA(uint8(10+i), uint8(20+i), uint8(30+i), 0.3)
		themes[i] = &th
		results[i] = tok.codeThemeForSelection(th.Selection)
	}
	if len(tok.extraCodeThemes) != maxExtraCodeThemes {
		t.Fatalf("extraCodeThemes len = %d, want %d", len(tok.extraCodeThemes), maxExtraCodeThemes)
	}
	for i := 2; i < len(themes); i++ {
		if got := tok.codeThemeForSelection(themes[i].Selection); got != results[i] {
			t.Fatalf("entry %d was evicted instead of retained in LRU cache", i)
		}
	}
	if got := tok.codeThemeForSelection(themes[0].Selection); got == results[0] {
		t.Fatalf("oldest entry 0 was not evicted after %d insertions", len(themes))
	}
}
