package portrait_test

import (
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSkeletonShimmersAndHoldsStillUnderReducedMotion(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(map[bool]string{false: "motion", true: "reduced motion"}[reduced], func(t *testing.T) {
			tt := ui.NewTesterWith(onChrome(func() {
				portrait.SkeletonView("Loading content").Style(s.Width(120))
			}), 200, 120, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduced}})
			tt.Frame()
			info, ok := tt.AccessByRole(ui.RoleProgress, "Loading content")
			if !ok || info.Bounds.H != portrait.Sizes.Regular {
				t.Fatalf("skeleton accessibility or size: %+v, found %v", info, ok)
			}
			before := region(tt.Image(), info.Bounds)
			tt.Advance(400 * time.Millisecond)
			moved := differs(before, region(tt.Image(), info.Bounds)) != 0
			if moved == reduced || tt.FrameRequested() == reduced {
				t.Fatalf("reduced %v: skeleton moved %v, frames requested %v", reduced, moved, tt.FrameRequested())
			}
			uitest.AssertReactiveClean(t, tt)
		})
	}
}

func TestDefaultSkeletonKeepsGenUIShimmerValues(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	if tok.GenUI.Shimmer != tok.Skeleton {
		t.Fatalf("GenUI shimmer = %+v, want Skeleton %+v", tok.GenUI.Shimmer, tok.Skeleton)
	}
	if tok.Skeleton.Period != 1300*time.Millisecond || tok.Skeleton.Base != tok.Colors.Fill {
		t.Fatalf("default skeleton = %+v, want 1.3s over Fill", tok.Skeleton)
	}
}
