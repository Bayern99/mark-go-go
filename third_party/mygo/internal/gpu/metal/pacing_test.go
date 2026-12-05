//go:build darwin

package metal

import (
	"testing"
	"time"
)

func TestMinPresentDurationBounds(t *testing.T) {
	if got := minPresentDuration(time.Second/120, true); got != 0 {
		t.Fatalf("uncapped minPresentDuration = %v, want 0", got)
	}
	if got := minPresentDuration(0, false); got != 0 {
		t.Fatalf("zero refresh minPresentDuration = %v, want 0", got)
	}
	for _, hz := range []float64{30, 60, 90, 120, 144, 240} {
		refresh := time.Duration(float64(time.Second) / hz)
		got := time.Duration(minPresentDuration(refresh, false) * float64(time.Second))
		margin := refresh - got
		if got <= 0 || got >= refresh {
			t.Fatalf("%.0fHz: minPresentDuration = %v must be in (0, %v)", hz, got, refresh)
		}
		if margin < 950*time.Microsecond || margin > 3100*time.Microsecond {
			t.Fatalf("%.0fHz: margin = %v outside safe [1ms, 3ms] window", hz, margin)
		}
	}
}

func TestMetalCommandBufferSupportsAfterMinimumDuration(t *testing.T) {
	if err := load(); err != nil {
		t.Skipf("metal load unavailable: %v", err)
	}
	pool(func() {
		dev := createDevice()
		if dev == 0 {
			t.Skip("no Metal device")
		}
		defer send(dev, "release")
		q := send(dev, "newCommandQueue")
		if q == 0 {
			t.Skip("no Metal command queue")
		}
		defer send(q, "release")
		cb := send(q, "commandBuffer")
		if cb == 0 {
			t.Fatal("commandBuffer returned nil")
		}
		if byte(send(cb, "respondsToSelector:", uintptr(selPresentAfterMinDur))) == 0 {
			t.Fatal("MTLCommandBuffer does not respond to presentDrawable:afterMinimumDuration:")
		}
	})
}
