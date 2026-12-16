package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Red theme. Status colours stay distinct (green/amber/red) so run state
// remains readable at a glance.
var (
	colAccent = lipgloss.Color("#C0392B") // crimson
	colDeep   = lipgloss.Color("#7B1E1E") // oxblood
	colSoft   = lipgloss.Color("#F1948A") // salmon
	colRose   = lipgloss.Color("#E6B0AA") // rose
	colMuted  = lipgloss.Color("#8E6A67") // dusty red-grey
	colText   = lipgloss.Color("#FDEDEC")
	colGreen  = lipgloss.Color("#82C99A")
	colYellow = lipgloss.Color("#F5B971")
	colRed    = lipgloss.Color("#FF5C5C")
	colSelBg  = lipgloss.Color("#4A1414")

	styleTitle        = lipgloss.NewStyle().Bold(true).Foreground(colText).Background(colAccent).Padding(0, 1)
	styleMuted        = lipgloss.NewStyle().Foreground(colMuted)
	styleTabActive    = lipgloss.NewStyle().Bold(true).Foreground(colText).Background(colAccent).Padding(0, 1)
	styleTab          = lipgloss.NewStyle().Foreground(colMuted).Padding(0, 1)
	styleHeader       = lipgloss.NewStyle().Bold(true).Foreground(colSoft)
	styleSelected     = lipgloss.NewStyle().Bold(true).Foreground(colText).Background(colSelBg)
	styleError        = lipgloss.NewStyle().Foreground(colRed)
	styleOK           = lipgloss.NewStyle().Foreground(colGreen)
	styleWarn         = lipgloss.NewStyle().Foreground(colYellow)
	styleSection      = lipgloss.NewStyle().Bold(true).Foreground(colAccent).MarginTop(1)
	styleKey          = lipgloss.NewStyle().Foreground(colRose).Bold(true)
	styleHelpBox      = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colAccent).Padding(1, 2)
	styleMatch        = lipgloss.NewStyle().Foreground(colText).Background(colDeep)
	styleMatchCurrent = lipgloss.NewStyle().Bold(true).Foreground(colText).Background(colAccent)
)

// statusGlyph renders a run status as a small coloured glyph.
func statusGlyph(status string) (string, lipgloss.Style) {
	switch status {
	case "FINISHED":
		return "●", styleOK
	case "RUNNING", "SCHEDULED":
		return "◐", styleWarn
	case "FAILED", "KILLED":
		return "✗", styleError
	default:
		return "·", styleMuted
	}
}

// fit truncates or right-pads s to exactly w cells.
func fit(s string, w int, right bool) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(s, w, "…")
	pad := strings.Repeat(" ", w-ansi.StringWidth(s))
	if right {
		return pad + s
	}
	return s + pad
}
