package nativefeynman

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/readiness"
)

func TestResearchComposerReadinessGateTruthTable(t *testing.T) {
	states := []readiness.State{readiness.Checking, readiness.Ready, readiness.Unverified, readiness.NotInstalled, readiness.NeedsLogin, readiness.Outdated, readiness.Broken, ""}
	statuses := []connectionStatus{statusOffline, statusQueued, statusConnecting, statusReady, statusWorking, ""}
	for _, st := range states {
		for _, status := range statuses {
			for _, reconnecting := range []bool{false, true} {
				got := researchComposerReadiness(st, status, reconnecting)
				wantGate := composerAvailable
				wantFlags := [4]bool{}
				switch st {
				case readiness.NotInstalled:
					wantGate = composerMissingCLI
					wantFlags = [4]bool{true, true, false, false}
				case readiness.NeedsLogin, readiness.Outdated, readiness.Broken:
					wantGate = composerNeedsSetup
					wantFlags = [4]bool{true, false, false, false}
				default:
					if status.connecting() || reconnecting {
						if reconnecting {
							wantGate = composerReconnecting
							wantFlags = [4]bool{false, false, true, true}
						} else {
							wantGate = composerConnecting
							wantFlags = [4]bool{false, false, true, false}
						}
					} else if status != statusReady && status != statusWorking {
						wantGate = composerDisconnected
						wantFlags = [4]bool{false, false, false, true}
					}
				}
				if got.gate != wantGate {
					t.Fatalf("state=%q status=%q reconnecting=%v: gate=%v want %v", st, status, reconnecting, got.gate, wantGate)
				}
				gotFlags := [4]bool{got.needsSetup(), got.missingCLI(), got.connecting(), got.offersReconnect()}
				if gotFlags != wantFlags {
					t.Fatalf("state=%q status=%q reconnecting=%v: predicates=%v want %v", st, status, reconnecting, gotFlags, wantFlags)
				}
				if (got.reason != "") != (got.gate != composerAvailable) {
					t.Fatalf("state=%q status=%q reconnecting=%v: reason %q inconsistent with gate %v", st, status, reconnecting, got.reason, got.gate)
				}
			}
		}
	}
	var zero composerReadiness
	if zero.gate != composerAvailable || zero.needsSetup() || zero.missingCLI() || zero.connecting() || zero.offersReconnect() || zero.reason != "" {
		t.Fatal("zero composerReadiness is not the available gate")
	}
}
