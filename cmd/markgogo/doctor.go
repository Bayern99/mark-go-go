package main

import (
	"encoding/json"
	"path/filepath"

	"github.com/Bayern99/mark-go-go/internal/appversion"
	"github.com/Bayern99/mark-go-go/internal/diagnostics"
)

func (a *app) runDoctor(args []string) int {
	set := a.flags("doctor")
	set.Bool("json", true, "print the report as JSON")
	if _, err := parse(set, args); err != nil {
		a.fail(err)
		return exitUsage
	}
	if report, ok := a.appDiagnostics(); ok {
		return a.write(report)
	}
	dir := filepath.Dir(a.client.SocketPath)
	return a.write(diagnostics.Offline(diagnostics.OfflineInput{
		UserDataDir: dir,
		Socket:      a.client.SocketPath,
		AppVersion:  appversion.Version,
	}))
}

func (a *app) appDiagnostics() (diagnostics.Report, bool) {
	result, _, err := a.client.CallWithHello("server/doctor", nil)
	if err != nil {
		return diagnostics.Report{}, false
	}
	var report diagnostics.Report
	if json.Unmarshal(result, &report) != nil || report.Source == "" {
		return diagnostics.Report{}, false
	}
	return report, true
}
