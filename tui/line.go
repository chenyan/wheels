package tui

import (
	lipgloss "charm.land/lipgloss/v2"
)

func Divider(width int) string {
	return lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), false, false, true, false). // 仅底部边框
		BorderForeground(lipgloss.Color("241")).
		Width(width).
		Render("")
}
