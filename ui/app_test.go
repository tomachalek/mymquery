package ui

import (
	"context"
	"testing"

	"github.com/tomachalek/mymquery/api"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

// the footer help wraps to two lines on narrow screens; the body
// shrinks so the whole view still fits the terminal height
func TestAppFooterWraps(t *testing.T) {
	app := NewApp(newTestEnv(t))
	app.Update(tea.WindowSizeMsg{Width: 200, Height: 30})
	app.pushResult(newTestConcView(t))
	app.screen = scrResult
	app.Update(nil)
	assert.Equal(t, 1, app.footerLines)
	assert.Equal(t, 30, lipgloss.Height(app.View()))

	app.Update(tea.WindowSizeMsg{Width: 50, Height: 30})
	assert.Equal(t, 2, app.footerLines)
	assert.Equal(t, 26, app.bodyHeight())
	assert.Equal(t, 30, lipgloss.Height(app.View()))
}

func TestAppCorporaScreen(t *testing.T) {
	app := NewApp(newTestEnv(t))
	app.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	idx := -1
	for i, f := range app.features {
		if f.ID == "corpora" {
			idx = i
		}
	}
	require.GreaterOrEqual(t, idx, 0)

	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{rune('1' + idx)}})
	app.Update(cmd())
	assert.Equal(t, scrCorpora, app.screen)
	assert.Nil(t, app.corpus, "the session corpus is not affected")

	app.Update(corplistLoadedMsg{corpora: []api.CorpusItem{{ID: "syn2020"}}})
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	assert.NotNil(t, app.corpora.info)
	assert.Contains(t, app.currentHelp(), "esc close")
	assert.Equal(t, 30, lipgloss.Height(app.View()))

	app.Update(tea.KeyMsg{Type: tea.KeyEsc}) // closes the modal
	assert.Equal(t, scrCorpora, app.screen)
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app.Update(cmd())
	assert.Equal(t, scrMenu, app.screen)
}
