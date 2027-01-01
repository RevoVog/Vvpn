package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorGreen  = lipgloss.Color("42")
	colorYellow = lipgloss.Color("214")
	colorRed    = lipgloss.Color("196")
	colorGrey   = lipgloss.Color("244")
	colorCyan   = lipgloss.Color("81")
	colorFocus  = lipgloss.Color("63")
	colorMuted  = lipgloss.Color("241")

	styleTitle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("255"))

	stylePane = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("238")).
			Padding(0, 1)

	stylePaneFocused = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorFocus).
				Padding(0, 1)

	styleBadgeOn       = lipgloss.NewStyle().Bold(true).Foreground(colorGreen)
	styleBadgeStarting = lipgloss.NewStyle().Bold(true).Foreground(colorYellow)
	styleBadgeFailed   = lipgloss.NewStyle().Bold(true).Foreground(colorRed)
	styleBadgeOff      = lipgloss.NewStyle().Bold(true).Foreground(colorGrey)

	styleSelected = lipgloss.NewStyle().Bold(true).Foreground(colorCyan)
	styleMuted    = lipgloss.NewStyle().Foreground(colorMuted)
	styleError    = lipgloss.NewStyle().Foreground(colorRed)
	styleWarn     = lipgloss.NewStyle().Foreground(colorYellow)
	styleInfo     = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	styleHelpBar  = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
)
