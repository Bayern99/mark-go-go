package nativefeynman

import (
	"errors"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func (p *panel) loadSettings(root string, done ...func(error)) {
	if p.settingsRoot != root {
		p.settingsRoot = root
		p.refreshReadiness()
	}
	switch {
	case feynmanDependencyReadiness(p.readiness.State).missingCLI:
		finishDone(done, errors.New(p.readiness.Detail))
		return
	case root == "":
		finishDone(done, errNoResearchFolder)
		return
	case p.state.cliBusy:
		finishDone(done, errFeynmanBusy)
		return
	case p.host == nil:
		finishDone(done, errFeynmanUnavailable)
		return
	}
	p.settingsRoot = root
	p.state.cliBusy = true
	p.state.cliError = ""
	p.spawn(func() {
		status, statusErr := p.host.CLIStatus(p.window.Context(), root)
		doctor, doctorErr := p.host.CLIDoctor(p.window.Context(), root)
		models, modelsErr := p.host.CLIModelList(p.window.Context(), root)
		alpha, alphaErr := p.host.CLIAlphaStatus(p.window.Context(), root)
		search, searchErr := p.host.CLISearchStatus(p.window.Context(), root)
		mcp, mcpErr := p.host.CLIMCPList(p.window.Context(), root)
		packages, packagesErr := p.host.CLIPackagesList(p.window.Context(), root)
		p.update(root, func() {
			p.state.cliBusy = false
			p.state.cliStatus = ptrIfOK(status, statusErr)
			p.state.doctorResult = ptrIfOK(doctor, doctorErr)
			p.state.cliModels = ptrIfOK(models, modelsErr)
			p.state.alphaStatus = ptrIfOK(alpha, alphaErr)
			p.state.searchStatus = ptrIfOK(search, searchErr)
			p.state.mcpServers = ptrIfOK(mcp, mcpErr)
			p.state.packages = ptrIfOK(packages, packagesErr)
			var resultErr error
			for _, err := range []error{statusErr, doctorErr, modelsErr, alphaErr, searchErr, mcpErr, packagesErr} {
				if err != nil {
					p.state.cliError = err.Error()
					resultErr = err
					break
				}
			}
			finishDone(done, resultErr)
		})
	})
}

func (p *panel) runSettingsFeedback(id string, run func() (string, func(), error)) {
	if p.state.cliBusy {
		p.finishAsync(id, "", errFeynmanBusy)
		return
	}
	message := ""
	p.runSettingsUpdate(func() (func(), error) {
		var apply func()
		var err error
		message, apply, err = run()
		return apply, err
	}, func(err error) { p.finishAsync(id, message, err) })
}

func (p *panel) runSettingsUpdate(run func() (func(), error), done ...func(error)) {
	if p.state.cliBusy {
		return
	}
	root := p.state.root
	p.state.cliBusy = true
	p.state.cliError = ""
	if win := p.window.Native(); win != nil {
		win.Invalidate()
	}
	p.spawn(func() {
		apply, err := run()
		p.update(root, func() {
			p.state.cliBusy = false
			if err != nil {
				p.state.cliError = err.Error()
			} else if apply != nil {
				apply()
			}
			finishDone(done, err)
		})
	})
}

func ptrIfOK[T any](value T, err error) *T {
	if err != nil {
		return nil
	}
	return &value
}

func (p *panel) drawSettingsHead(c *ui.Context, _ nativeui.SettingsQuery) {
	p.applyPending()
	if feynmanDependencyReadiness(p.readiness.State).setup {
		p.setupCard(c, false)
	}
}

func (p *panel) settingsPages() []nativeui.SettingsPage {
	return []nativeui.SettingsPage{
		{ID: "general", Plugin: "feynman", Label: "General", DrawHead: p.drawSettingsHead, Draw: func(*ui.Context, nativeui.SettingsQuery) {}},
		{ID: "models", Plugin: "feynman", DefaultSection: true, Label: "Models & Providers", Icon: portrait.IconCube, Order: 100, DrawHead: p.drawSettingsHead,
			Keywords: []string{"models providers authentication service tier default pin show picker sign in log out", "The service tier used for research requests."},
			Dirty: func() bool {
				return p.preference("feynman.models.pinned") != "" || p.preference("feynman.models.hidden") != ""
			},
			Reset: func() {
				p.setPreference("feynman.models.pinned", "")
				p.setPreference("feynman.models.hidden", "")
			},
			Draw: func(c *ui.Context, q nativeui.SettingsQuery) { p.drawSettingsPage(c, "models", q) }},
		{ID: "search", Plugin: "feynman", Label: "Search & Papers", Icon: portrait.IconMagnifyingGlass, Order: 110, DrawHead: p.drawSettingsHead,
			Keywords: []string{"web search provider api key exa brave tavily alphaxiv account papers"},
			Dirty:    func() bool { return p.searchProvider != "" && p.searchProvider != "auto" }, Reset: p.resetSearchSettings,
			Draw: func(c *ui.Context, q nativeui.SettingsQuery) { p.drawSettingsPage(c, "search", q) }},
		{ID: "mcp", Plugin: "feynman", Label: "MCP Servers", Icon: portrait.IconPlugs, Order: 120, DrawHead: p.drawSettingsHead,
			Keywords: []string{"mcp servers transport http stdio headers bearer command arguments environment exposure project local add remove", "Manage MCP servers and their tool exposure."},
			Draw:     func(c *ui.Context, q nativeui.SettingsQuery) { p.drawSettingsPage(c, "mcp", q) }},
		{ID: "packages", Plugin: "feynman", Label: "Packages", Icon: portrait.IconSparkle, Order: 130, DrawHead: p.drawSettingsHead,
			Keywords: []string{"packages workflows skills extensions install remove update target", "Install and update Feynman packages."},
			Draw:     func(c *ui.Context, q nativeui.SettingsQuery) { p.drawSettingsPage(c, "packages", q) }},
		{ID: "diagnostics", Plugin: "feynman", Label: "Diagnostics", Icon: portrait.IconWrench, Order: 900, DrawHead: p.drawSettingsHead,
			Keywords: []string{"diagnostics feynman cli doctor setup preview status refresh"},
			Draw:     func(c *ui.Context, q nativeui.SettingsQuery) { p.drawSettingsPage(c, "diagnostics", q) }},
	}
}

func feynmanSettingsTabMatches(tab string, q nativeui.SettingsQuery) bool {
	switch tab {
	case "search":
		return q.Matches("Web search", "Provider & API key routing and saved authentication.", "web search provider api key exa brave tavily") ||
			q.Matches("alphaXiv", "Paper search and annotation account.", "alphaxiv account papers")
	case "mcp":
		return q.Matches("MCP Servers", "Configured servers and tool exposure.", "mcp servers transport http stdio headers bearer command arguments environment exposure project local add remove", "Manage MCP servers and their tool exposure.")
	case "packages":
		return q.Matches("Packages", "Workflows, skills, and extensions.", "packages workflows skills extensions install remove update target", "Install and update Feynman packages.")
	case "diagnostics":
		return q.Matches("Diagnostics", "Feynman CLI doctor, setup, and preview status.", "diagnostics feynman cli doctor setup preview status refresh")
	default:
		return q.Matches("Models & Providers", "Authentication, service tier, default model, and picker visibility.", "models providers authentication service tier default pin show picker sign in log out", "The service tier used for research requests.")
	}
}

func (p *panel) firstMatchingFeynmanSettingsTab(q nativeui.SettingsQuery) string {
	for _, page := range p.settingsPages() {
		if page.ID != "general" && q.PageMatch(page) && feynmanSettingsTabMatches(page.ID, q) {
			return page.ID
		}
	}
	return ""
}

const feynmanCLIErrorNotice = "The Feynman CLI did not answer. Run it in Terminal, then choose Diagnostics to refresh."

func (p *panel) drawSettingsPage(c *ui.Context, tab string, q nativeui.SettingsQuery) {
	p.applyPending()
	p.syncConnection()
	s := p.state
	var drawWebSearch, drawAlpha, drawMCP, drawPackages, drawDiagnostics, drawModels bool
	switch tab {
	case "search":
		drawWebSearch = q.Matches("Web search", "Provider & API key routing and saved authentication.", "web search provider api key exa brave tavily")
		drawAlpha = q.Matches("alphaXiv", "Paper search and annotation account.", "alphaxiv account papers")
	case "mcp":
		drawMCP = q.Matches("MCP Servers", "Configured servers and tool exposure.", "mcp servers transport http stdio headers bearer command arguments environment exposure project local add remove", "Manage MCP servers and their tool exposure.")
	case "packages":
		drawPackages = q.Matches("Packages", "Workflows, skills, and extensions.", "packages workflows skills extensions install remove update target", "Install and update Feynman packages.")
	case "diagnostics":
		drawDiagnostics = q.Matches("Diagnostics", "Feynman CLI doctor, setup, and preview status.", "diagnostics feynman cli doctor setup preview status refresh")
	default:
		drawModels = q.Matches("Models & Providers", "Authentication, service tier, default model, and picker visibility.", "models providers authentication service tier default pin show picker sign in log out", "The service tier used for research requests.")
	}
	if q.Active() && !(drawWebSearch || drawAlpha || drawMCP || drawPackages || drawDiagnostics || drawModels) {
		return
	}
	if s.root == "" {
		if q.Active() {
			return
		}
		portrait.Empty(c, portrait.EmptySpec{Icon: portrait.IconFolderOpen, Title: "Open a workspace folder"})
		return
	}
	if p.settingsRoot != s.root && !s.cliBusy && !feynmanDependencyReadiness(p.readiness.State).missingCLI {
		p.loadSettings(s.root)
	}
	if s.cliError != "" && !feynmanDependencyReadiness(p.readiness.State).setup && (!q.Active() || tab == p.firstMatchingFeynmanSettingsTab(q)) {
		p.drawCLIError(c, s.cliError)
	}
	if s.cliResult != "" && !q.Active() {
		portrait.OutputBlock(c, "Command result", s.cliResult)
	}
	if drawWebSearch && q.Match("Web search", "Provider & API key routing and saved authentication.", "web search provider api key exa brave tavily") {
		p.searchSettings(c)
	}
	if drawAlpha && q.Match("alphaXiv", "Paper search and annotation account.", "alphaxiv account papers") {
		p.alphaSettings(c)
	}
	if drawMCP && q.Match("MCP Servers", "Configured servers and tool exposure.", "mcp servers transport http stdio headers bearer command arguments environment exposure project local add remove", "Manage MCP servers and their tool exposure.") {
		p.mcpSettings(c)
	}
	if drawPackages && q.Match("Packages", "Workflows, skills, and extensions.", "packages workflows skills extensions install remove update target", "Install and update Feynman packages.") {
		p.packageSettings(c)
	}
	if drawDiagnostics && q.Match("Diagnostics", "Feynman CLI doctor, setup, and preview status.", "diagnostics feynman cli doctor setup preview status refresh") {
		p.statusSettings(c)
	}
	if drawModels && q.Match("Models & Providers", "Authentication, service tier, default model, and picker visibility.", "models providers authentication service tier default pin show picker sign in log out", "The service tier used for research requests.") {
		p.modelSettings(c)
	}
	if !q.Active() || tab == p.firstMatchingFeynmanSettingsTab(q) {
		p.drawConfirmation(c)
	}
}

func (p *panel) drawCLIError(c *ui.Context, message string) {
	box := ui.Column(c.Key("research-cli-error"))
	open := p.collapsibleState("research-cli-error-details")
	box.FillWidth().Gap(portrait.Form.Gap).Children(func() {
		portrait.Alert(c, portrait.Tones.Danger, "Feynman CLI error", feynmanCLIErrorNotice)
		portrait.Disclosure(c.Key("research-cli-error-details"), "Feynman CLI details", open, portrait.DisclosureSpec{}, func() {
			portrait.OutputBlock(c, "Feynman CLI error", message)
		})
	})
}

func (p *panel) resetSearchSettings() {
	s := p.state
	if s.root == "" || s.cliBusy {
		return
	}
	p.runSettingsUpdate(func() (func(), error) {
		result, err := p.host.CLISearchAction(p.window.Context(), s.root, "clear", "", "")
		status, statusErr := p.host.CLISearchStatus(p.window.Context(), s.root)
		return func() {
			s.cliResult = firstNonEmpty(result.Summary, result.RawOutput)
			s.searchStatus = &status
			p.searchProvider = status.RequestRoute
		}, errorsJoin(err, statusErr)
	})
}

func (p *panel) launchWizard(wizard, target string) {
	root := p.state.root
	p.runSettingsUpdate(func() (func(), error) {
		result, err := p.host.LaunchTerminalWizard(p.window.Context(), root, wizard, target)
		message := result.Command
		if result.Launched {
			message = "Launched " + result.Command + " in Terminal. Status refreshes when this window regains focus."
		}
		return func() { p.state.cliResult = message }, err
	})
}

func (p *panel) clearSearchKey(provider string) {
	root := p.state.root
	p.runSettingsUpdate(func() (func(), error) {
		result, err := p.host.CLISearchAction(p.window.Context(), root, "clear-key", provider, "")
		status, statusErr := p.host.CLISearchStatus(p.window.Context(), root)
		return func() {
			p.state.cliResult = firstNonEmpty(result.Summary, result.RawOutput)
			p.state.searchStatus = &status
		}, errorsJoin(err, statusErr)
	})
}

func splitLines(value string) []string {
	var result []string
	for _, line := range strings.Split(strings.ReplaceAll(value, ",", "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			result = append(result, line)
		}
	}
	return result
}

func errorsJoin(first, second error) error {
	if first != nil && second != nil {
		return first
	}
	if first != nil {
		return first
	}
	return second
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
