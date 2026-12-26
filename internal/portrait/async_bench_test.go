package portrait

import (
	"testing"
	"time"
)

var asyncLineSink string

func BenchmarkAsyncOperationCycle(b *testing.B) {
	var o AsyncOperation
	now := time.Date(2026, time.March, 8, 12, 0, 0, 0, time.UTC)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		o.Start()
		o.Finish("Installation found", nil, now)
		o.Reset()
	}
}

func BenchmarkAsyncOperationLine(b *testing.B) {
	var o AsyncOperation
	now := time.Date(2026, time.March, 8, 12, 0, 0, 0, time.UTC)
	o.Start()
	o.Finish("Installation found", nil, now)
	o.Start()
	o.Finish("Installation found", nil, now.Add(time.Minute))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		asyncLineSink = o.line()
	}
}
