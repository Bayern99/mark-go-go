package portrait

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAllPortraitSpringsAreCriticallyDampedWithZeroOvershoot(t *testing.T) {
	springs := []struct {
		name string
		opt  ui.SpringOptions
	}{
		{"pressReboundSpring", pressReboundSpring.Spring},
		{"capsuleSpring", capsuleSpring.Spring},
		{"switchSpring", switchSpring.Spring},
		{"disclosureSpring", disclosureSpring.Spring},
		{"drawerSpring", drawerSpring.Spring},
		{"Overlays.DrawerLeft", Overlays.DrawerLeft.Spring},
		{"Overlays.DrawerRight", Overlays.DrawerRight.Spring},
		{"Overlays.Popup", Overlays.Popup.Spring},
	}
	for _, s := range springs {
		t.Run(s.name, func(t *testing.T) {
			if s.opt.Bounce != 0 {
				t.Fatalf("%s Bounce = %v, want 0 (critical damping)", s.name, s.opt.Bounce)
			}
			if s.opt.Precision != 0.001 {
				t.Fatalf("%s Precision = %v, want 0.001", s.name, s.opt.Precision)
			}
			if s.opt.Duration <= 0 {
				t.Fatalf("%s Duration = %v, want > 0", s.name, s.opt.Duration)
			}
			settle := s.opt.SettleTime()
			prev := 0.0
			for ms := time.Millisecond; ms <= settle+20*time.Millisecond; ms += time.Millisecond {
				p := s.opt.Progress(ms)
				if p < prev-1e-9 {
					t.Fatalf("%s non-monotonic at %v: %v < %v", s.name, ms, p, prev)
				}
				if p > 1.0+1e-6 {
					t.Fatalf("%s overshot at %v: %v > 1.0", s.name, ms, p)
				}
				prev = p
			}
			if prev < 0.998 {
				t.Fatalf("%s did not converge by %v: %v", s.name, settle, prev)
			}
		})
	}
}

func TestMidFlightInterruptionRemainsContinuousWithoutOvershoot(t *testing.T) {
	t.Run("switch reversal", func(t *testing.T) {
		on := false
		var samples []float32
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Padding(16).Children(func() {
				ctrl := Switch(c, &on).Label("Toggle")
				samples = append(samples, ctrl.AnimateTo(switchThumbKey{}, flag(on), switchSpring))
			})
		}, 200, 120)
		tt.Frame()
		samples = nil
		if err := tt.Click("Toggle"); err != nil {
			t.Fatal(err)
		}
		for range 5 {
			tt.Advance(8 * time.Millisecond)
		}
		midOn := samples[len(samples)-1]
		if midOn <= 0.05 || midOn >= 0.95 {
			t.Fatalf("expected mid-flight switch position, got %v", midOn)
		}
		if err := tt.Click("Toggle"); err != nil {
			t.Fatal(err)
		}
		afterFlip := samples[len(samples)-1]
		if math.Abs(float64(afterFlip-midOn)) > 0.25 {
			t.Fatalf("mid-flight reversal jumped from %v to %v", midOn, afterFlip)
		}
		for range 45 {
			tt.Advance(8 * time.Millisecond)
		}
		for i, v := range samples {
			if v < -0.005 || v > 1.005 {
				t.Fatalf("sample[%d] = %v overshot [0, 1]", i, v)
			}
		}
		if end := samples[len(samples)-1]; end > 0.002 {
			t.Fatalf("reversed switch did not settle to 0: %v", end)
		}
	})

	t.Run("rapid hover sweep settles without lag", func(t *testing.T) {
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Padding(12).Gap(4).Children(func() {
				for _, name := range []string{"One", "Two", "Three", "Four"} {
					row := ui.ButtonBase(c.Key(BoxKey(name))).Label(name).FillWidth().Height(28).Radius(Radii.M)
					RowHover(row, row.Hovered())
				}
			})
		}, 240, 200)
		tt.Frame()
		for _, name := range []string{"One", "Two", "Three", "Four"} {
			info, ok := tt.Access(name)
			if !ok {
				t.Fatalf("missing row %s", name)
			}
			tt.Move(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
			tt.Advance(16 * time.Millisecond)
		}
		tt.Move(0, 0)
		tt.Advance(Motion.Hover + 40*time.Millisecond)
		if tt.FramePending() {
			t.Fatal("hover sweep left animation pending after decay window")
		}
	})
}

func TestSettingsRowSingleTreePreservesControlStateAcrossStacking(t *testing.T) {
	mounts := 0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(16).Children(func() {
			SettingsCardGroup(c, "Display", func(rows *Rows) {
				rows.Row(RowSpec{Title: "A long settings row title that stacks when narrow"}, func() {
					box := ui.Box(c.Key("probe-control")).Width(180).Height(28)
					ui.Local(box, "mount-check", func() int {
						mounts++
						return mounts
					})
				})
			})
		})
	}, 720, 240)
	tt.Frame()
	tt.Frame()
	if mounts != 1 {
		t.Fatalf("initial mounts = %d, want 1", mounts)
	}
	tt.SetSize(320, 240)
	tt.Frame()
	tt.Frame()
	if mounts != 1 {
		t.Fatalf("narrow stacked mounts = %d, want 1 (control remounted on stack)", mounts)
	}
	tt.SetSize(720, 240)
	tt.Frame()
	tt.Frame()
	if mounts != 1 {
		t.Fatalf("restored wide mounts = %d, want 1 (control remounted on unstack)", mounts)
	}
}
