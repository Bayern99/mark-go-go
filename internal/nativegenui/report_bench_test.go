package nativegenui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func logisticsReport(cards int) []string {
	names := []string{"heading"}
	statements := []string{`heading = Title("Regional logistics review", "xl")`}
	for i := range cards {
		name := fmt.Sprintf("region%d", i+1)
		names = append(names, name)
		var table, chart strings.Builder
		for j := range 14 {
			if j > 0 {
				table.WriteByte(',')
			}
			fmt.Fprintf(&table, "[%q, %d, %d, %d, %q]", fmt.Sprintf("Depot %02d-%02d", i+1, j+1), 410+i*11+j*37, 56+i*3+j*5, 14+i%3+j*2, "Inspected")
		}
		for j, month := range []string{"January", "February", "March", "April", "May", "June"} {
			if j > 0 {
				chart.WriteByte(',')
			}
			fmt.Fprintf(&chart, "{month: %q, Received: %d, Delivered: %d}", month, 1800+i*221+j*189, 1600+i*212+j*193)
		}
		statements = append(statements, fmt.Sprintf(
			`%s = Card([Title("Region %02d", "md"), Text("Inbound freight and depot activity. Figures are reconciled against the monthly shipping ledger."), Chart("line", [%s], "month"), Table(["Depot", "Parcels", "Returns", "Staff", "State"], [%s])])`,
			name, i+1, chart.String(), table.String()))
	}
	return append([]string{"root = Col([" + strings.Join(names, ", ") + "])"}, statements...)
}

func BenchmarkGenUILongReport(b *testing.B) {
	statements := logisticsReport(16)
	preview := genui.StatementPreview{Statements: statements}
	b.Run("Scroll", func(b *testing.B) {
		var v documentView
		v.progressed(genui.GenerateProgress{Preview: &preview})
		if v.preview == nil {
			b.Fatal("the report did not load")
		}
		app := ui.NewTesterWith(func() {
			portrait.SetTheme(portrait.DefaultSpace, false)
			v.preview.View()
		}, 896, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
		app.Scroll(ui.Point{X: 460, Y: 400}, 0, 1200)
		before := v.preview.scrollState().Y()
		app.Scroll(ui.Point{X: 460, Y: 400}, 0, 160)
		if before <= 0 || v.preview.scrollState().Y() == before {
			b.Fatal("the report did not scroll")
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := range b.N {
			delta := float32(160)
			if i%2 != 0 {
				delta = -delta
			}
			app.Scroll(ui.Point{X: 460, Y: 400}, 0, delta)
		}
	})
	b.Run("PreviewUpdate", func(b *testing.B) {
		update := genui.StatementPreview{
			Statements: append(append([]string(nil), statements...), `heading = Title("Regional logistics, final review", "xl")`),
		}
		b.ReportAllocs()
		for range b.N {
			b.StopTimer()
			var v documentView
			v.progressed(genui.GenerateProgress{Preview: &preview})
			if v.preview == nil {
				b.Fatal("the report did not load")
			}
			b.StartTimer()
			v.progressed(genui.GenerateProgress{Preview: &update})
		}
	})
}
