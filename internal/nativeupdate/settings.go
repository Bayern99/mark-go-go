package nativeupdate

import (
	"fmt"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	PageID              = "updates"
	PageLabel           = "Updates"
	AutoCheckPreference = "mgo.updates.autoCheck"
)

type Phase string

const (
	PhaseIdle        Phase = "idle"
	PhaseUnsupported Phase = "unsupported"
	PhaseChecking    Phase = "checking"
	PhaseUpToDate    Phase = "up_to_date"
	PhaseAvailable   Phase = "available"
	PhaseDownloading Phase = "downloading"
	PhaseReady       Phase = "ready"
	PhaseError       Phase = "error"
)

const (
	groupTitle         = "Software update"
	autoCheckTitle     = "Check automatically"
	autoCheckDesc      = "Look for new releases in the background after launch. Updates download only when you choose."
	installedFallback  = "Installed version"
	defaultErrorNotice = "Could not check for updates."
)

type State struct {
	Phase             Phase
	CurrentVersion    string
	Version           string
	Notes             string
	Downloaded        int64
	Total             int64
	CheckedAt         time.Time
	RepeatUpToDate    bool
	RolledBackVersion string
	ErrorSummary      string
	ErrorDetail       string
	ReleasesURL       string
	HasCandidate      bool
	DownloadFailed    bool
}

type Controller struct {
	State        func() State
	Subscribe    func(func(State)) func()
	Check        func()
	Download     func()
	Cancel       func()
	Restart      func()
	OpenReleases func()
}

type panel struct {
	ctrl         Controller
	stateSig     *ui.Signal[State]
	autoCheckSig *ui.Signal[bool]
	notesOpen    *ui.Signal[bool]
	diagOpen     *ui.Signal[bool]
	notesVersion string
	externalAuto bool
	persistAuto  func(bool)
	readExternal func() bool
}

func Install(ctrl Controller) func(*nativeui.Window) nativeui.Panels {
	return func(win *nativeui.Window) nativeui.Panels {
		initial := State{}
		if ctrl.State != nil {
			initial = ctrl.State()
		}
		autoCheck := win.Preference(AutoCheckPreference) != "off"
		p := newPanel(initial, ctrl, autoCheck, nil)
		p.persistAuto = func(v bool) {
			if v {
				win.SetPreference(AutoCheckPreference, "")
				return
			}
			win.SetPreference(AutoCheckPreference, "off")
		}
		p.readExternal = func() bool {
			return win.Preference(AutoCheckPreference) != "off"
		}

		var unsubscribe func()
		if ctrl.Subscribe != nil {
			unsubscribe = ctrl.Subscribe(func(next State) {
				apply := func() { p.stateSig.Set(next) }
				if mygo.App.IsReady() {
					mygo.RunOnMain(apply)
				} else {
					apply()
				}
			})
		}

		panels := nativeui.Panels{
			Settings: []nativeui.SettingsPage{p.settingsPage()},
			Changed: func() {
				p.syncAutoCheck(p.readExternal())
			},
		}
		if win.Native() != nil {
			panels.Closed = func() {
				if unsubscribe != nil {
					unsubscribe()
				}
			}
		}
		return panels
	}
}

func SceneSettings(state State, ctrl Controller, autoCheck bool, setAutoCheck func(bool)) nativeui.SettingsPage {
	p := newPanel(state, ctrl, autoCheck, setAutoCheck)
	return p.settingsPage()
}

func newPanel(state State, ctrl Controller, autoCheck bool, setAutoCheck func(bool)) *panel {
	notesVersion := ""
	if notesRelevant(state) {
		notesVersion = state.Version
	}
	return &panel{
		ctrl:         ctrl,
		stateSig:     ui.NewSignal(state),
		autoCheckSig: ui.NewSignal(autoCheck),
		notesOpen:    ui.NewSignal(notesRelevant(state)),
		diagOpen:     ui.NewSignal(false),
		notesVersion: notesVersion,
		externalAuto: autoCheck,
		persistAuto:  setAutoCheck,
	}
}

func (p *panel) applyAutoCheck(v bool) {
	p.externalAuto = v
	if p.persistAuto != nil {
		p.persistAuto(v)
	}
	p.autoCheckSig.Set(v)
}

func (p *panel) syncAutoCheck(v bool) {
	p.externalAuto = v
	p.autoCheckSig.Set(v)
}

func (p *panel) settingsPage() nativeui.SettingsPage {
	return nativeui.SettingsPage{
		ID:       PageID,
		Section:  "Workspace",
		Label:    PageLabel,
		Icon:     portrait.IconCube,
		Order:    230,
		Keywords: []string{"updates software update upgrade version release changelog download restart automatic check"},
		Dirty:    func() bool { return !p.autoCheckSig.Get() },
		Reset:    func() { p.setAutoCheck(true) },
		Draw:     p.drawSettings,
	}
}

func (p *panel) setAutoCheck(v bool) {
	p.applyAutoCheck(v)
}

func (p *panel) drawSettings(q nativeui.SettingsQuery) {
	c := ui.Current()

	ui.Watch(p.autoCheckSig.Get, func(v, _ bool) {
		current := p.externalAuto
		if p.readExternal != nil {
			current = p.readExternal()
		}
		if v != current {
			p.applyAutoCheck(v)
		}
	})
	ui.Watch(func() string {
		st := p.stateSig.Get()
		if notesRelevant(st) {
			return st.Version
		}
		return ""
	}, func(version, _ string) {
		if version != "" && version != p.notesVersion {
			p.notesVersion = version
			p.notesOpen.Set(true)
		}
	})

	st := p.stateSig.Peek()
	rowTitle := titleForVersion(st.CurrentVersion)
	showVersion := q.Match("Installed version", rowTitle, "check for updates download restart release notes changelog", st.Version)
	showAuto := q.Match("Check automatically", "Look for new releases in the background after launch. Updates download only when you choose.", "automatic check background startup")
	if !showVersion && !showAuto {
		return
	}

	portrait.SettingsCardGroup(groupTitle, func(rows *portrait.Rows) {
		if showVersion {
			rows.Row(portrait.RowSpec{Title: rowTitle, Stacked: true}, func() {
				ui.Dynamic(func() {
					current := p.stateSig.Get()
					tok := portrait.TokensOf(c)
					p.drawVersionBody(current, tok.Tones)
				})
			})
		}
		if showAuto {
			rows.Row(portrait.RowSpec{Title: autoCheckTitle, Description: autoCheckDesc}, func() {
				portrait.Switch(p.autoCheckSig).Key("settings-updates-auto-check").Label(autoCheckTitle)
			})
		}
	})
}

func (p *panel) drawVersionBody(st State, tones portrait.ToneScale) {
	statusText, statusTone := statusFor(st, tones)
	ui.Row().Style(s.Width(s.Fill), s.Gap(portrait.Form.Gap), s.Align(s.Center), s.Wrap(true)).Children(func() {
		ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			portrait.SettingsStatus(statusText, statusTone)
		})
		ui.Row().Style(s.Gap(portrait.Form.Gap), s.Align(s.Center)).Children(func() {
			p.drawActions(st)
		})
	})

	if st.RolledBackVersion != "" {
		portrait.Caption("Update "+st.RolledBackVersion+" failed to start and was rolled back automatically.").Style(s.Width(s.Fill), s.Wrap(true))
	}

	notes := strings.TrimSpace(st.Notes)
	if notes != "" && notesRelevant(st) {
		version := st.Version
		portrait.Disclosure("What's new in "+version, p.notesOpen, portrait.DisclosureSpec{}, func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(portrait.Form.ListMax)).Children(func() {
				ui.Text(notes).Style(portrait.Type.UI.Attr(), s.Wrap(true)).Selectable()
			})
		}).Key("updates-release-notes")
	}

	if st.Phase == PhaseError && strings.TrimSpace(st.ErrorDetail) != "" {
		detail := st.ErrorDetail
		portrait.Disclosure("Update diagnostics", p.diagOpen, portrait.DisclosureSpec{}, func() {
			portrait.OutputBlock("Error details", detail)
		}).Key("updates-error-diagnostics")
	}
}

func (p *panel) drawActions(st State) {
	call := func(fn func()) func() {
		return func() {
			if fn != nil {
				fn()
			}
		}
	}
	switch st.Phase {
	case PhaseIdle, PhaseUpToDate:
		portrait.PrimaryButton("Check for Updates", "Check for updates").OnClick(call(p.ctrl.Check))
	case PhaseChecking:
		portrait.PrimaryButton("Check for Updates", "Check for updates").Disabled(true)
	case PhaseAvailable:
		portrait.SecondaryButton("Check Again", "Check for updates again").OnClick(call(p.ctrl.Check))
		portrait.PrimaryButton("Download Update", "Download update").OnClick(call(p.ctrl.Download))
	case PhaseDownloading:
		portrait.SecondaryButton("Cancel", "Cancel update download").OnClick(call(p.ctrl.Cancel))
	case PhaseReady:
		portrait.PrimaryButton("Restart to Update", "Restart to apply update").OnClick(call(p.ctrl.Restart))
	case PhaseUnsupported:
		portrait.SecondaryButton("Open Releases", "Open GitHub Releases").OnClick(call(p.ctrl.OpenReleases))
	case PhaseError:
		portrait.SecondaryButton("Open Releases", "Open GitHub Releases").OnClick(call(p.ctrl.OpenReleases))
		if st.DownloadFailed && st.HasCandidate {
			portrait.PrimaryButton("Retry Download", "Retry downloading update").OnClick(call(p.ctrl.Download))
		} else {
			portrait.PrimaryButton("Try Again", "Retry checking for updates").OnClick(call(p.ctrl.Check))
		}
	default:
		portrait.PrimaryButton("Check for Updates", "Check for updates").OnClick(call(p.ctrl.Check))
	}
}

func notesRelevant(st State) bool {
	switch st.Phase {
	case PhaseAvailable, PhaseDownloading, PhaseReady:
		return true
	case PhaseError:
		return st.HasCandidate
	default:
		return false
	}
}

func titleForVersion(currentVersion string) string {
	if currentVersion == "" {
		return installedFallback
	}
	return "Version " + currentVersion
}

func statusFor(st State, tones portrait.ToneScale) (string, portrait.Tone) {
	switch st.Phase {
	case PhaseChecking:
		return "Checking for updates…", tones.Neutral
	case PhaseUpToDate:
		if st.RepeatUpToDate && !st.CheckedAt.IsZero() {
			return "Up to date · Checked " + st.CheckedAt.Format("15:04"), tones.Success
		}
		return "Up to date", tones.Success
	case PhaseAvailable:
		return "Mark Go Go " + st.Version + " is available", tones.Accent
	case PhaseDownloading:
		if st.Total > 0 {
			return fmt.Sprintf("Downloading %s (%s of %s)", st.Version, formatBytes(st.Downloaded), formatBytes(st.Total)), tones.Accent
		}
		return "Downloading " + st.Version + "…", tones.Accent
	case PhaseReady:
		return "Mark Go Go " + st.Version + " is ready to install on restart", tones.Success
	case PhaseUnsupported:
		return "In-app updates are not available for this copy", tones.Neutral
	case PhaseError:
		return errorSummary(st), tones.Danger
	default:
		return "Not checked yet", tones.Neutral
	}
}

func errorSummary(st State) string {
	if text := strings.TrimSpace(st.ErrorSummary); text != "" {
		return text
	}
	return defaultErrorNotice
}

func formatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}
