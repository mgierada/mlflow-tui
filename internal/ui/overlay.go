package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// tabSpan is the horizontal extent of a rendered tab.
type tabSpan struct {
	idx, x0, x1 int
	label       string
}

// tabLayout lays out the tabs that fit, scrolled so the active one is visible.
// It is shared by rendering and click hit-testing.
func (a *App) tabLayout() []tabSpan {
	labels := make([]string, len(a.tabs))
	widths := make([]int, len(a.tabs))
	for i, t := range a.tabs {
		labels[i] = styleTab.Render(fit(t.exp.Name, min(30, lipgloss.Width(t.exp.Name)), false))
		widths[i] = lipgloss.Width(labels[i])
	}
	// Find the first tab so that [first..active] fits in the width.
	first, used := a.active, 0
	for i := a.active; i >= 0; i-- {
		if used+widths[i] > a.width-4 {
			break
		}
		used += widths[i]
		first = i
	}
	var spans []tabSpan
	x := 0
	if first > 0 {
		x = 2 // room for the "‹ " marker
	}
	for i := first; i < len(a.tabs); i++ {
		if x+widths[i] > a.width-2 {
			break
		}
		spans = append(spans, tabSpan{idx: i, x0: x, x1: x + widths[i], label: a.tabs[i].exp.Name})
		x += widths[i]
	}
	return spans
}

func (a *App) tabBar() string {
	spans := a.tabLayout()
	if len(spans) == 0 {
		return ""
	}
	var b strings.Builder
	if spans[0].idx > 0 {
		b.WriteString(styleMuted.Render("‹ "))
	}
	for _, s := range spans {
		name := fit(s.label, min(30, lipgloss.Width(s.label)), false)
		if s.idx == a.active {
			b.WriteString(styleTabActive.Render(name))
		} else {
			b.WriteString(styleTab.Render(name))
		}
	}
	if spans[len(spans)-1].idx < len(a.tabs)-1 {
		b.WriteString(styleMuted.Render(" ›"))
	}
	return b.String()
}

func (a *App) tabAt(x int) int {
	for _, s := range a.tabLayout() {
		if x >= s.x0 && x < s.x1 {
			return s.idx
		}
	}
	return -1
}

// helpBox renders the keymap grouped in two columns.
func helpBox() string {
	groups := helpGroups()
	render := func(g helpGroup) string {
		var b strings.Builder
		b.WriteString(styleSection.UnsetMarginTop().Render(g.title) + "\n")
		for _, k := range g.bindings {
			h := k.Help()
			b.WriteString(styleKey.Render(fit(h.Key, 14, false)) + " " + h.Desc + "\n")
		}
		return b.String()
	}
	half := (len(groups) + 1) / 2
	var left, right []string
	for i, g := range groups {
		if i < half {
			left = append(left, render(g))
		} else {
			right = append(right, render(g))
		}
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top,
		strings.Join(left, "\n"), "    ", strings.Join(right, "\n"))
	title := styleTitle.Render("Keybindings") + styleMuted.Render("   ? or esc to close")
	return styleHelpBox.Render(title + "\n\n" + body)
}

// overlayHelp floats the help box over the current screen.
func (a *App) overlayHelp(screen string) string {
	box := helpBox()
	x := max(0, (a.width-lipgloss.Width(box))/2)
	y := max(0, (a.height-lipgloss.Height(box))/2)
	canvas := lipgloss.NewCanvas(a.width, a.height)
	canvas.Compose(lipgloss.NewCompositor(
		lipgloss.NewLayer(screen),
		lipgloss.NewLayer(box).X(x).Y(y).Z(1),
	))
	return canvas.Render()
}
