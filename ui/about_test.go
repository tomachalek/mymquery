package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func runAbout(m *aboutModel, frames int) {
	for range frames {
		m.Update(aboutTickMsg{gen: m.gen})
	}
}

func TestAboutAnimation(t *testing.T) {
	for _, size := range [][2]int{{100, 30}, {76, 20}, {30, 8}, {5, 2}} {
		m := &aboutModel{}
		m.SetSize(size[0], size[1])
		m.Start()
		for f := 0; f <= m.waveEnd()+200; f++ {
			view := m.View()
			assert.Equal(t, size[1], lipgloss.Height(view), "frame %d", f)
			for _, l := range strings.Split(view, "\n") {
				assert.Equal(t, size[0], ansi.StringWidth(l), "frame %d", f)
			}
			runAbout(m, 1)
		}
	}
}

func TestAboutSettles(t *testing.T) {
	m := &aboutModel{serverVersion: "1.2.3"}
	m.SetSize(100, 30)
	m.Start()
	runAbout(m, m.waveEnd()+200)
	out := ansi.Strip(m.View())
	assert.Contains(t, out, "████")
	assert.Contains(t, out, "MQuery server v1.2.3")
	assert.Contains(t, out, "github.com/tomachalek/mymquery")
	assert.Contains(t, out, "developed by Tomas & Claude")

	// stale ticks (of a previous run) are ignored
	m.Start()
	assert.Nil(t, m.Update(aboutTickMsg{gen: m.gen - 1}))
	assert.Equal(t, 0, m.frame)
}

func TestAppAboutScreen(t *testing.T) {
	app := NewApp(newTestEnv(t))
	app.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	app.Update(cmd())
	assert.Equal(t, scrAbout, app.screen)
	assert.Contains(t, ansi.Strip(app.View()), "About")

	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app.Update(cmd())
	assert.Equal(t, scrMenu, app.screen)
	// the animation stops when the screen is left
	_, cmd = app.Update(aboutTickMsg{gen: app.about.gen})
	assert.Nil(t, cmd)
}
