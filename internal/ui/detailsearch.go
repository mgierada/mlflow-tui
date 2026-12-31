package ui

import (
	"fmt"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// detailSearch is a live fuzzy search over the lines of the details view.
type detailSearch struct {
	input   textinput.Model
	active  bool // input has focus
	query   string
	matches []int // line indices
	current int   // index into matches
}

func newDetailSearch() detailSearch {
	in := textinput.New()
	in.Prompt = "/ "
	in.Placeholder = "fuzzy search details — enter to keep, esc to clear"
	return detailSearch{input: in}
}

// fuzzyMatch reports whether every non-space rune of query appears in s in
// order, ignoring case.
func fuzzyMatch(query, s string) bool {
	s = strings.ToLower(s)
	for _, q := range strings.ToLower(query) {
		if unicode.IsSpace(q) {
			continue
		}
		i := strings.IndexRune(s, q)
		if i < 0 {
			return false
		}
		s = s[i+len(string(q)):]
	}
	return true
}

// setDetail renders the details document for the current run and reapplies
// the search highlight.
func (a *App) setDetail() {
	a.detailRaw = a.detailContent()
	a.refreshDetail()
}

// refreshDetail highlights matching lines and loads them into the viewport.
func (a *App) refreshDetail() {
	s := &a.search
	lines := strings.Split(a.detailRaw, "\n")
	s.matches = s.matches[:0]
	if strings.TrimSpace(s.query) != "" {
		for i, line := range lines {
			if fuzzyMatch(s.query, ansi.Strip(line)) {
				s.matches = append(s.matches, i)
			}
		}
	}
	s.current = min(s.current, max(0, len(s.matches)-1))
	for n, i := range s.matches {
		style := styleMatch
		if n == s.current {
			style = styleMatchCurrent
		}
		lines[i] = style.Render(ansi.Strip(lines[i]))
	}
	a.viewport.SetContent(strings.Join(lines, "\n"))
}

// jumpToMatch scrolls the current match into view.
func (a *App) jumpToMatch() {
	if len(a.search.matches) == 0 {
		return
	}
	line := a.search.matches[a.search.current]
	a.viewport.SetYOffset(max(0, line-a.viewport.Height()/3))
}

func (a *App) stepMatch(delta int) {
	n := len(a.search.matches)
	if n == 0 {
		return
	}
	a.search.current = (a.search.current + delta + n) % n
	a.refreshDetail()
	a.jumpToMatch()
}

func (a *App) startSearch() tea.Cmd {
	a.search.active = true
	a.search.input.SetValue(a.search.query)
	return a.search.input.Focus()
}

func (a *App) clearSearch() {
	a.search.query = ""
	a.search.current = 0
	a.search.input.SetValue("")
	a.refreshDetail()
}

// updateSearch handles keys while the search input is active.
func (a *App) updateSearch(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "enter":
		a.search.active = false
		a.search.input.Blur()
		return nil
	case "esc":
		a.search.active = false
		a.search.input.Blur()
		a.clearSearch()
		return nil
	}
	return a.feedSearch(msg)
}

// feedSearch passes a key or paste to the search input and updates matches.
func (a *App) feedSearch(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	a.search.input, cmd = a.search.input.Update(msg)
	if v := a.search.input.Value(); v != a.search.query {
		a.search.query, a.search.current = v, 0
		a.refreshDetail()
		a.jumpToMatch()
	}
	return cmd
}

// searchLine is the line shown above the details viewport.
func (a *App) searchLine() string {
	s := a.search
	if s.active {
		return s.input.View()
	}
	if s.query == "" {
		return styleMuted.Render("Run details · " + a.detail.Info.RunName)
	}
	pos := 0
	if len(s.matches) > 0 {
		pos = s.current + 1
	}
	return styleWarn.Render(fmt.Sprintf("search: %s  ·  %d/%d matches", s.query, pos, len(s.matches))) +
		styleMuted.Render("  ·  n/N next/prev · esc clear")
}
