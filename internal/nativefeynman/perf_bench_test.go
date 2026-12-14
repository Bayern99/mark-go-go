package nativefeynman

import (
	"context"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type mockSettingsHost struct {
	delay time.Duration
	calls atomic.Int64
	errs  [7]error
}

func (m *mockSettingsHost) sleep() {
	m.calls.Add(1)
	if m.delay > 0 {
		time.Sleep(m.delay)
	}
}

func (m *mockSettingsHost) CLIStatus(context.Context, string) (feynman.CLIStatusResult, error) {
	m.sleep()
	return feynman.CLIStatusResult{Parsed: true, ServiceTier: "priority"}, m.errs[0]
}

func (m *mockSettingsHost) CLIDoctor(context.Context, string) (feynman.CLIDoctorResult, error) {
	m.sleep()
	return feynman.CLIDoctorResult{Parsed: true, Healthy: true}, m.errs[1]
}

func (m *mockSettingsHost) CLIModelList(context.Context, string) (feynman.CLIModelListResult, error) {
	m.sleep()
	return feynman.CLIModelListResult{
		Parsed: true,
		Tier:   "priority",
		Models: []feynman.CLIModelEntry{{ID: "claude-sonnet-4-5", Provider: "anthropic", Name: "Claude Sonnet 4.5", Current: true}},
	}, m.errs[2]
}

func (m *mockSettingsHost) CLIAlphaStatus(context.Context, string) (feynman.CLIAlphaStatusResult, error) {
	m.sleep()
	return feynman.CLIAlphaStatusResult{Parsed: true, LoggedIn: true, Account: "researcher"}, m.errs[3]
}

func (m *mockSettingsHost) CLISearchStatus(context.Context, string) (feynman.CLISearchStatusResult, error) {
	m.sleep()
	return feynman.CLISearchStatusResult{Parsed: true, RequestRoute: "auto"}, m.errs[4]
}

func (m *mockSettingsHost) CLIMCPList(context.Context, string) (feynman.CLIMCPListResult, error) {
	m.sleep()
	return feynman.CLIMCPListResult{Parsed: true}, m.errs[5]
}

func (m *mockSettingsHost) CLIPackagesList(context.Context, string) (feynman.CLIPackageListResult, error) {
	m.sleep()
	return feynman.CLIPackageListResult{Parsed: true}, m.errs[6]
}

func benchSettingsPanel(root string, host settingsCLI) *panel {
	ready := readiness.Readiness{Dependency: "Feynman CLI", State: readiness.Ready}
	return &panel{
		window:      &nativeui.Window{},
		settingsCLI: host,
		state:       newPaneState(root),
		collapsed:   make(map[string]*ui.Signal[bool]),
		readiness:   ready,
		readinessFn: func() readiness.Readiness { return ready },
		spawnFn:     func(run func()) { run() },
	}
}

func BenchmarkFeynmanLoadSettings7CLI(b *testing.B) {
	const root = "/workspace/research"
	b.Run("cold", func(b *testing.B) {
		host := &mockSettingsHost{delay: 20 * time.Millisecond}
		p := benchSettingsPanel(root, host)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			p.settingsRoot = ""
			var gotErr error
			p.loadSettings(root, func(err error) { gotErr = err })
			p.applyPending()
			if gotErr != nil {
				b.Fatalf("loadSettings failed: %v", gotErr)
			}
		}
	})
	b.Run("warm", func(b *testing.B) {
		host := &mockSettingsHost{delay: 20 * time.Millisecond}
		p := benchSettingsPanel(root, host)
		p.loadSettings(root, func(error) {})
		p.applyPending()
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			var gotErr error
			p.loadSettings(root, func(err error) { gotErr = err })
			p.applyPending()
			if gotErr != nil {
				b.Fatalf("warm loadSettings failed: %v", gotErr)
			}
		}
	})
}

func benchModelPicker200() researchPicker {
	items := make([]researchPickerItem, 200)
	for i := range items {
		id := "model-" + strconv.Itoa(i)
		items[i] = researchPickerItem{
			value:       "openrouter/" + id,
			label:       "Research Model " + strconv.Itoa(i),
			provider:    "openrouter",
			description: "Use openrouter model " + id,
			current:     i == 0,
		}
	}
	return researchPicker{
		key:      "model",
		label:    "Model",
		current:  items[0].value,
		icon:     portrait.IconCube,
		items:    items,
		onSelect: func(string) {},
	}
}

func BenchmarkFeynmanModelPopoverOpen200Models(b *testing.B) {
	p := &panel{collapsed: make(map[string]*ui.Signal[bool])}
	picker := benchModelPicker200()
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End), s.Padding(20)).Children(func() {
			p.configPicker(picker)
		})
	}, 420, 500)
	app.Frame()
	if err := app.Click("Model"); err != nil {
		b.Fatalf("open Model picker: %v", err)
	}
	app.Frame()
	if _, ok := app.AccessByRole(ui.RolePopup, "Model options"); !ok {
		b.Fatal("Model picker did not open")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		app.Frame()
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Use openrouter model model-0"); !ok {
		b.Fatal("opened Model picker lost its current option")
	}
}

func BenchmarkFeynmanChatMessagesFrame(b *testing.B) {
	p := fixtureReadyPanel()
	msgs := make([]message, 0, 20)
	for i := range 10 {
		msgs = append(msgs,
			message{kind: "user", text: "Summarize paper " + strconv.Itoa(i) + " and compare baselines."},
			message{
				kind:      "assistant",
				messageID: "reply-" + strconv.Itoa(i),
				text:      "## Findings " + strconv.Itoa(i) + "\n\nThe model improves **latency** by `42%` across benchmarks.\n\n- Method A\n- Method B\n",
			},
		)
	}
	p.state.messages = msgs
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			p.chat()
		})
	}, 420, 720)
	app.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		app.Frame()
	}
}
