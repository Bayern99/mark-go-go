package portrait

import (
	"math"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestAllPortraitSpringsAreCriticallyDampedWithZeroOvershoot(t *testing.T) {
	springs := []struct {
		name string
		opt  ui.SpringOptions
	}{
		{"capsuleSpring", capsuleSpring.Spring},
		{"switchSpring", switchSpring.Spring},
		{"disclosureSpring", disclosureSpring.Spring},
		{"drawerSpring", drawerSpring.Spring},
		{"Overlays.DrawerLeft", Overlays.DrawerLeft.Spring},
		{"Overlays.DrawerRight", Overlays.DrawerRight.Spring},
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
		on := ui.NewSignal(false)
		var samples []float32
		var anim *ui.Animated
		tt := ui.NewTester(func() {
			SetTheme(DefaultSpace, false)
			anim = ui.NewAnimated(flag(on.Peek()), switchSpring)
			ui.Watch(on.Get, func(v, _ bool) { anim.Set(flag(v)) })
			ui.Effect(func() { samples = append(samples, anim.Get()) })
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16)).Children(func() {
				Switch(on).Label("Toggle")
			})
		}, 200, 120)
		tt.Frame()
		samples = nil
		if err := tt.Click("Toggle"); err != nil {
			t.Fatal(err)
		}
		for range 2 {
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
		uitest.AssertReactiveClean(t, tt)
	})

	t.Run("rapid hover sweep settles without lag", func(t *testing.T) {
		tt := ui.NewTester(func() {
			SetTheme(DefaultSpace, false)
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Gap(4)).Children(func() {
				for _, name := range []string{"One", "Two", "Three", "Four"} {
					row := ui.ButtonBase().Key(BoxKey(name)).Label(name).Style(style.Width(style.Fill), style.Height(28), style.Radius(Radii.M))
					RowHover(row)
				}
			})
		}, 240, 200)
		tt.Frame()
		for _, name := range []string{"One", "Two", "Three", "Four"} {
			info, ok := tt.AccessNamed(name)
			if !ok {
				t.Fatalf("missing row %s", name)
			}
			tt.MoveTo(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
			tt.Advance(16 * time.Millisecond)
		}
		tt.MoveTo(ui.Point{})
		tt.Advance(Motion.Hover + 40*time.Millisecond)
		if tt.FrameRequested() {
			t.Fatal("hover sweep left animation pending after decay window")
		}
		uitest.AssertReactiveClean(t, tt)
	})
}

func TestSettingsRowSingleTreePreservesControlStateAcrossStacking(t *testing.T) {
	mounts := 0
	tt := ui.NewTester(func() {
		SetTheme(DefaultSpace, false)
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16)).Children(func() {
			SettingsCardGroup("Display", func(rows *Rows) {
				rows.Row(RowSpec{Title: "A long settings row title that stacks when narrow"}, func() {
					mounts++
					ui.Box().Key("probe-control").Style(style.Width(180), style.Height(28))
				})
			})
		})
	}, 720, 240)
	tt.Frame()
	tt.Frame()
	if mounts != 1 {
		t.Fatalf("initial mounts = %d, want 1", mounts)
	}
	tt.Resize(320, 240)
	tt.Frame()
	tt.Frame()
	if mounts != 1 {
		t.Fatalf("narrow stacked mounts = %d, want 1 (control remounted on stack)", mounts)
	}
	tt.Resize(720, 240)
	tt.Frame()
	tt.Frame()
	if mounts != 1 {
		t.Fatalf("restored wide mounts = %d, want 1 (control remounted on unstack)", mounts)
	}
	uitest.AssertReactiveClean(t, tt)
}
