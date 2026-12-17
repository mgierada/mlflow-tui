package ui

import "charm.land/bubbles/v2/key"

// keyMap holds every binding; the help overlay is generated from helpGroups.
type keyMap struct {
	Up, Down, HalfUp, HalfDown, Top, Bottom key.Binding
	NextTab, PrevTab                        key.Binding
	Filter, ClearFilter, Sort, SortDir      key.Binding
	Expand, NextMatch, PrevMatch            key.Binding
	Open, Artifacts, Back, ParentDir        key.Binding
	Copy, Refresh, Help, Quit               key.Binding
}

var keys = keyMap{
	Up:          key.NewBinding(key.WithKeys("k", "up"), key.WithHelp("k/↑", "up")),
	Down:        key.NewBinding(key.WithKeys("j", "down"), key.WithHelp("j/↓", "down")),
	HalfUp:      key.NewBinding(key.WithKeys("ctrl+u", "pgup"), key.WithHelp("ctrl+u", "half page up")),
	HalfDown:    key.NewBinding(key.WithKeys("ctrl+d", "pgdown"), key.WithHelp("ctrl+d", "half page down")),
	Top:         key.NewBinding(key.WithKeys("g", "home"), key.WithHelp("gg", "top")),
	Bottom:      key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G", "bottom (loads more)")),
	NextTab:     key.NewBinding(key.WithKeys("L", "tab", "]"), key.WithHelp("L/tab/]", "next experiment")),
	PrevTab:     key.NewBinding(key.WithKeys("H", "shift+tab", "["), key.WithHelp("H/S-tab/[", "prev experiment")),
	Filter:      key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter: fuzzy name, runs:/ uri, dates (7d, >2026-12-01)")),
	ClearFilter: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear filter / back")),
	Sort:        key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "cycle sort column")),
	SortDir:     key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "flip sort direction")),
	Expand:      key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "toggle wide run name")),
	NextMatch:   key.NewBinding(key.WithKeys("n"), key.WithHelp("n/N", "next/prev match")),
	PrevMatch:   key.NewBinding(key.WithKeys("N"), key.WithHelp("N", "prev match")),
	Open:        key.NewBinding(key.WithKeys("enter", "l"), key.WithHelp("enter/l/click", "open")),
	Artifacts:   key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "artifacts")),
	Back:        key.NewBinding(key.WithKeys("esc", "q", "-"), key.WithHelp("esc/q/-", "back")),
	ParentDir:   key.NewBinding(key.WithKeys("h", "backspace", "-"), key.WithHelp("h/-", "parent dir")),
	Copy:        key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy model uri")),
	Refresh:     key.NewBinding(key.WithKeys("r", "ctrl+r"), key.WithHelp("r", "refresh")),
	Help:        key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "toggle help")),
	Quit:        key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q/ctrl+c", "quit")),
}

type helpGroup struct {
	title    string
	bindings []key.Binding
}

func helpGroups() []helpGroup {
	return []helpGroup{
		{"Navigation", []key.Binding{
			keys.Up, keys.Down, keys.HalfUp, keys.HalfDown, keys.Top, keys.Bottom,
			keys.NextTab, keys.PrevTab,
		}},
		{"Runs", []key.Binding{
			keys.Filter, keys.ClearFilter, keys.Sort, keys.SortDir, keys.Expand, keys.Open, keys.Artifacts,
			keys.Copy, keys.Refresh,
		}},
		{"Details / Artifacts", []key.Binding{
			keys.Back, keys.Artifacts, keys.Copy,
			key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "fuzzy search in details")),
			keys.NextMatch, keys.Open, keys.ParentDir,
		}},
		{"General", []key.Binding{keys.Help, keys.Quit}},
	}
}
