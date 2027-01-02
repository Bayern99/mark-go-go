package appupdate

import (
	"context"

	"github.com/Bayern99/mark-go-go/internal/appversion"
	"github.com/egoist/mygo"
)

type mygoBackend struct{}

type mygoCandidate struct {
	update *mygo.Update
}

func NewDefaultBackend() Backend {
	return mygoBackend{}
}

func (mygoBackend) CurrentVersion() string {
	return appversion.Version
}

func (mygoBackend) Enabled() bool {
	return mygo.Updater.Enabled()
}

func (mygoBackend) Check(ctx context.Context) (Candidate, error) {
	update, err := mygo.Updater.Check(ctx)
	if err != nil {
		return nil, err
	}
	if update == nil {
		return nil, nil
	}
	return mygoCandidate{update: update}, nil
}

func (mygoBackend) RolledBack() string {
	return mygo.Updater.RolledBack()
}

func (mygoBackend) Relaunch() {
	mygo.App.Relaunch()
}

func (c mygoCandidate) Info() ReleaseInfo {
	return ReleaseInfo{
		Version: c.update.Version,
		Notes:   c.update.Notes,
		Date:    c.update.Date,
	}
}

func (c mygoCandidate) Install(ctx context.Context, progress func(downloaded, total int64)) error {
	return c.update.Install(ctx, progress)
}
