package nativeui

import (
	"slices"
	"sort"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

type SettingsPage struct {
	ID, Section, Label string
	Plugin             string
	DefaultSection     bool
	Icon               portrait.Icon
	Order              int
	Visible            func() bool
	Keywords           []string
	Draw               func(c *ui.Context, q SettingsQuery)
	Reset              func()
	Dirty              func() bool
}

type settingsSearchState struct {
	matches int
	page    string
	pages   map[string]int
}

// counting records a setting row that matched, so the pane knows whether a
// page it draws has anything to show under its heading.
func (s *settingsSearchState) counting() {
	if s == nil {
		return
	}
	s.matches++
	if s.page == "" {
		return
	}
	if s.pages == nil {
		s.pages = map[string]int{}
	}
	s.pages[s.page]++
}

// hits is how many of a page's settings matched the search.
func (s *settingsSearchState) hits(id string) int {
	if s == nil {
		return 0
	}
	return s.pages[id]
}

type SettingsQuery struct {
	Text  string
	state *settingsSearchState
}

func (q SettingsQuery) Active() bool { return strings.TrimSpace(q.Text) != "" }

func (q SettingsQuery) Matches(title, description string, keywords ...string) bool {
	if !q.Active() {
		return true
	}
	query := strings.ToLower(strings.TrimSpace(q.Text))
	fields := append([]string{title, description}, keywords...)
	for _, field := range fields {
		for _, word := range strings.Fields(query) {
			if strings.Contains(strings.ToLower(field), word) {
				return true
			}
		}
	}
	return false
}

func (q SettingsQuery) Match(title, description string, keywords ...string) bool {
	if !q.Active() {
		return true
	}
	if !q.Matches(title, description, keywords...) {
		return false
	}
	q.state.counting()
	return true
}

func (q SettingsQuery) PageMatch(page SettingsPage) bool {
	return q.Matches(page.Label, page.Section, page.Keywords...)
}

func (p SettingsPage) route() string {
	if p.Plugin != "" {
		return pluginSettingsRoute(p.Plugin) + "/" + p.ID
	}
	return p.ID
}

func (p SettingsPage) category() string {
	if p.Plugin != "" {
		return "plugins"
	}
	return p.ID
}

func pluginSettingsRoute(plugin string) string {
	return "plugins/" + plugin
}

type settingsCatalog struct {
	pages, categories []SettingsPage
	plugins           map[string]string
}

func (s *Shell) settingsCatalog(m Model, a Actions, slots Slots) settingsCatalog {
	catalog := settingsCatalog{plugins: map[string]string{}}
	for _, plugin := range pluginSettings(m, a) {
		if plugin.on {
			catalog.plugins[plugin.id()] = plugin.name
		}
	}
	for _, page := range mergeSettingsPages(append(s.nativeSettingsPages(m, a, slots), slots.Settings...)) {
		if page.Visible != nil && !page.Visible() || page.Plugin != "" && catalog.plugins[page.Plugin] == "" {
			continue
		}
		catalog.pages = append(catalog.pages, page)
	}
	sort.SliceStable(catalog.pages, func(i, j int) bool { return catalog.pages[i].Order < catalog.pages[j].Order })
	for _, page := range catalog.pages {
		if page.Plugin == "" {
			catalog.categories = append(catalog.categories, page)
		}
	}
	return catalog
}

func (s settingsCatalog) sections(plugin string) []SettingsPage {
	var sections []SettingsPage
	if plugin == "" {
		return sections
	}
	for _, page := range s.pages {
		if page.Plugin == plugin {
			sections = append(sections, page)
		}
	}
	return sections
}

func (s settingsCatalog) resolve(route string) (SettingsPage, string) {
	if page := settingsPageByID(s.pages, route); page.ID != "" {
		return page, ""
	}
	switch route {
	case "models", "search", "mcp", "packages":
		route = pluginSettingsRoute("feynman") + "/" + route
	case "genui":
		route = pluginSettingsRoute("genui")
	}
	if rest, ok := strings.CutPrefix(route, "plugins/"); ok {
		plugin, section, _ := strings.Cut(rest, "/")
		if section != "" {
			if page := settingsPageByID(s.pages, route); page.ID != "" {
				return page, ""
			}
		}
		sections := s.sections(plugin)
		if i := slices.IndexFunc(sections, func(p SettingsPage) bool { return p.DefaultSection }); i >= 0 {
			return sections[i], ""
		}
		if len(sections) > 0 {
			return sections[0], ""
		}
		return settingsPageByID(s.categories, "plugins"), plugin
	}
	return s.categories[0], ""
}

func (s settingsCatalog) path(page SettingsPage) string {
	if page.Plugin == "" {
		return page.Label
	}
	name := s.plugins[page.Plugin]
	if page.Label == name || len(s.sections(page.Plugin)) <= 1 {
		return name
	}
	return name + " / " + page.Label
}

func (s settingsCatalog) categoryHasHits(id string, search *settingsSearchState) bool {
	return slices.ContainsFunc(s.pages, func(p SettingsPage) bool {
		return p.category() == id && search.hits(p.route()) > 0
	})
}

func mergeSettingsPages(pages []SettingsPage) []SettingsPage {
	merged := make([]SettingsPage, 0, len(pages))
	for _, page := range pages {
		if page.ID == "" || page.Draw == nil {
			continue
		}
		found := -1
		for i := range merged {
			if merged[i].route() == page.route() {
				found = i
				break
			}
		}
		if found < 0 {
			merged = append(merged, page)
			continue
		}
		previous := merged[found]
		first, second := previous.Draw, page.Draw
		previous.Draw = func(c *ui.Context, q SettingsQuery) {
			first(c, q)
			second(c, q)
		}
		if previous.Reset == nil {
			previous.Reset = page.Reset
		}
		if previous.Dirty == nil {
			previous.Dirty = page.Dirty
		}
		if previous.Visible == nil {
			previous.Visible = page.Visible
		}
		previous.Keywords = append(previous.Keywords, page.Keywords...)
		merged[found] = previous
	}
	return merged
}
