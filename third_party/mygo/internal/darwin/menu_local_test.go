//go:build darwin && !ios

package darwin

import "testing"

func TestNativeRoleSelRoutesQuitThroughGo(t *testing.T) {
	if sel, ok := nativeRoleSel["quit"]; ok {
		t.Fatalf("nativeRoleSel[\"quit\"] = %q, want absent so RoleQuit routes through Go with keyboard source", sel)
	}
	for role, want := range map[string]string{
		"about":      "orderFrontStandardAboutPanel:",
		"hide":       "hide:",
		"hideOthers": "hideOtherApplications:",
		"unhide":     "unhideAllApplications:",
	} {
		if got := nativeRoleSel[role]; got != want {
			t.Errorf("nativeRoleSel[%q] = %q, want %q", role, got, want)
		}
	}
}
