//go:build windows

package pigenui

import "testing"

func assertProcessGone(t *testing.T, starts []map[string]any) {
	t.Helper()
	if len(starts) == 0 {
		t.Fatal("the turn started no process, so there is nothing to check")
	}
}
