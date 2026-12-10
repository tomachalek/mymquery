package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestWrapHelp(t *testing.T) {
	help := "enter search • ctrl+o change corpus • esc back • ctrl+c quit"

	assert.Equal(t, []string{help}, wrapHelp(help, 100, 2), "fits on one line")

	lines := wrapHelp(help, 40, 2)
	assert.Equal(t, []string{"enter search • ctrl+o change corpus", "esc back • ctrl+c quit"}, lines,
		"wrapped between segments")

	lines = wrapHelp(help, 20, 2)
	assert.Len(t, lines, 2)
	assert.Equal(t, "enter search", lines[0])
	assert.True(t, strings.HasSuffix(lines[1], "…"), "the rest is truncated")
	for _, l := range lines {
		assert.LessOrEqual(t, ansi.StringWidth(l), 20)
	}

	assert.Equal(t, []string{"enter s…"}, wrapHelp("enter search", 8, 2), "oversized segment")
	assert.Equal(t, []string{""}, wrapHelp("", 80, 2))
}
