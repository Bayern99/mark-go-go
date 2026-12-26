package nativefeynman

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/readiness"
)

var composerReadinessBenchSink composerReadiness

func BenchmarkResearchComposerReadiness(b *testing.B) {
	states := []readiness.State{readiness.Ready, readiness.NotInstalled, readiness.NeedsLogin, readiness.Outdated, readiness.Broken}
	statuses := []connectionStatus{statusOffline, statusQueued, statusConnecting, statusReady, statusWorking}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		st := states[i%len(states)]
		status := statuses[(i/len(states))%len(statuses)]
		composerReadinessBenchSink = researchComposerReadiness(st, status, i%3 == 0)
	}
}
