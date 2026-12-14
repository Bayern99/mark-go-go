package portrait

import s "github.com/egoist/mygo/style"

type ReaderScale struct {
	Tick, Caption, Label, Field, Body, Flip, Clock float32
}

var Reader = ReaderScale{
	Tick: 12, Caption: 12, Label: 13, Field: 14, Body: 15, Flip: 21, Clock: 32,
}

type ReaderTokens struct {
	Tick, Caption, Label, Field, Body, Flip, Clock float32
	Success, Purple, Pink                          s.Color
	TrackShade, RaisedShade                        s.Color
	Charts                                         [6]s.Color
}

var charts = [6]s.Color{s.Hex("#0285ff"), s.Hex("#00a67d"), s.Hex("#8b5cf6"), s.Hex("#f4a340"), s.Hex("#e46d91"), s.Hex("#4b9ca6")}

func readerFor(p Palette, dark bool) ReaderTokens {
	r := ReaderTokens{
		Tick: Reader.Tick, Caption: Reader.Caption, Label: Reader.Label, Field: Reader.Field,
		Body: Reader.Body, Flip: Reader.Flip, Clock: Reader.Clock,
		Success: p.Success, Purple: s.Hex("#2E317C"), Pink: s.Hex("#9E2F2F"),
		TrackShade: black(0.05), RaisedShade: black(0.10),
		Charts: charts,
	}
	if dark {
		r.Purple, r.Pink = s.Hex("#B8A5D2"), s.Hex("#F0ADA0")
		r.TrackShade, r.RaisedShade = black(0.30), black(0.40)
	}
	return r
}

func ViewColor(hex string) s.Color { return s.Hex(hex) }
