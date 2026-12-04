//go:build !windows

package pandoc

import (
	"reflect"
	"testing"
)

func TestProbeSearchesHomebrewDirectories(t *testing.T) {
	want := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if got := defaultSearchDirs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("defaultSearchDirs() = %v, want %v", got, want)
	}
}
