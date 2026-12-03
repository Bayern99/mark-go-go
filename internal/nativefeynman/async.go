package nativefeynman

import (
	"fmt"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
)

const (
	asyncReconnect          = "reconnect"
	asyncFilesRefresh       = "files-refresh"
	asyncDiagnosticsRefresh = "diagnostics-refresh"
	asyncRunDoctor          = "run-doctor"
	asyncVerifyPreview      = "verify-preview"
	asyncAlphaXivList       = "alphaxiv-list"
)

func (p *panel) asyncOperation(id string) *portrait.AsyncOperation {
	if p.state.operations == nil {
		p.state.operations = make(map[string]*portrait.AsyncOperation)
	}
	if p.state.operations[id] == nil {
		p.state.operations[id] = &portrait.AsyncOperation{}
	}
	return p.state.operations[id]
}

func researchFilesResult(count int) string {
	if count == 0 {
		return "No research files"
	}
	return fmt.Sprintf("%d research files", count)
}

func alphaAnnotationsResult(count int) string {
	if count == 0 {
		return "No annotations"
	}
	return fmt.Sprintf("%d annotations", count)
}

func (p *panel) finishAsync(id, result string, err error) {
	now := time.Now
	if p.now != nil {
		now = p.now
	}
	p.asyncOperation(id).Finish(result, err, now())
}
