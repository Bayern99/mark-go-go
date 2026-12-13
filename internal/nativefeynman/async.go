package nativefeynman

import (
	"fmt"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/usererror"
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

var (
	errFeynmanBusy        = usererror.New("Feynman is busy with another action")
	errFeynmanUnavailable = usererror.New("Feynman is not available in this window")
	errNoResearchFolder   = usererror.New("Open a folder to use Feynman")
	errAlreadyConnecting  = usererror.New("Feynman is already connecting")
)

func finishDone(done []func(error), err error) {
	if len(done) > 0 && done[0] != nil {
		done[0](err)
	}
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
	p.state.bumpAsync()
}
