package ui

import (
	"context"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
)

// Bubble Tea renders the last frame after tea.Quit, so ctrl+c on a result
// screen must keep the result views (it used to panic with index -1)
func TestAppCtrlCOnResultScreen(t *testing.T) {
	app := NewApp(newTestEnv(t))
	app.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	v := newTestConcView(t)
	app.pushResult(v)
	app.screen = scrResult

	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	assert.Equal(t, tea.QuitMsg{}, cmd())
	assert.NotPanics(t, func() { app.View() })
	assert.ErrorIs(t, v.ctx.Err(), context.Canceled, "the views are closed")
}
