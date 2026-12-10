package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/tomachalek/mymquery/api"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/czcorpus/mquery-common/corp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testCorpusDetail() *api.CorpusDetail {
	return &api.CorpusDetail{
		Info: corp.Overview{
			Size:       1234567,
			AttrList:   []corp.Attr{{Name: "word", Size: 1000}, {Name: "lemma", Size: 50, Description: "base form"}},
			StructList: []corp.Attr{{Name: "doc", Size: 12}, {Name: "s", Size: 34567}},
		},
		DefaultAttrs: []string{"lemma", "tag"},
		TextProperties: []api.TextProperty{
			{ID: "author", Attr: "doc.author"},
			{ID: "publication-year", Attr: "doc.pubyear"},
		},
	}
}

func TestCorpusInfoContent(t *testing.T) {
	c := api.CorpusItem{ID: "syn2020", FullName: "SYN2020", Language: "cs", Description: "a corpus"}
	out := ansi.Strip(corpusInfoContent(c, testCorpusDetail(), 80))
	for _, want := range []string{
		"Name         SYN2020",
		"Language     cs",
		"Size         1,234,567 tokens",
		"Positional attributes",
		"  lemma     50  base form",
		"Default attributes (shown in concordances)",
		"  word, lemma, tag",
		"Structures",
		"  s    34,567",
		"Text types",
		"  author           → doc.author",
		"  publication-year → doc.pubyear",
	} {
		assert.Contains(t, out, want)
	}

	d := testCorpusDetail()
	d.TextProperties = nil
	d.Info.StructList = nil
	out = ansi.Strip(corpusInfoContent(c, d, 80))
	assert.Contains(t, out, "not configured")
	assert.Contains(t, out, "none")
}

func newLoadedCorpusBrowser(t *testing.T) corpusBrowserModel {
	m := newCorpusBrowser(newTestEnv(t))
	m.SetSize(100, 30)
	m, _ = m.Update(corplistLoadedMsg{corpora: []api.CorpusItem{
		{ID: "syn2020", FullName: "SYN2020"}, {ID: "oral"}}})
	return m
}

func TestCorpusBrowserFlow(t *testing.T) {
	m := newLoadedCorpusBrowser(t)
	assert.Contains(t, ansi.Strip(m.View()), "Corpora")
	assert.Contains(t, m.Help(), "enter corpus info")

	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	require.NotNil(t, m.info)
	require.NotNil(t, cmd, "the info is requested")
	assert.Equal(t, "syn2020", m.corpus.ID)
	assert.Contains(t, ansi.Strip(m.View()), "loading")
	assert.Contains(t, m.Help(), "esc close")

	// a response for another corpus does not change the modal
	m, _ = m.Update(corpusDetailMsg{corpusID: "oral", err: errors.New("boom")})
	assert.NoError(t, m.err)

	m, _ = m.Update(corpusDetailMsg{corpusID: "syn2020", detail: testCorpusDetail()})
	view := ansi.Strip(m.View())
	assert.Contains(t, view, "1,234,567 tokens")
	assert.Equal(t, 30, lipgloss.Height(m.View()))
	assert.Equal(t, []string{"word", "lemma"}, attrNames(m.env.attrCache["syn2020"]), "attrs are shared")

	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	assert.Nil(t, m.info)
	assert.Nil(t, cmd)

	// cached => no request
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	require.NotNil(t, m.info)
	assert.Nil(t, cmd)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})

	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	require.NotNil(t, cmd)
	assert.Equal(t, backMsg{}, cmd())
}

func TestCorpusBrowserLoadError(t *testing.T) {
	m := newLoadedCorpusBrowser(t)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m, _ = m.Update(corpusDetailMsg{corpusID: "syn2020", err: errors.New("forbidden")})
	assert.Contains(t, ansi.Strip(m.View()), "forbidden")
	_, ok := m.env.corpusDetails["syn2020"]
	assert.False(t, ok, "errors are not cached")
}

func TestCorpusBrowserFilter(t *testing.T) {
	m := newLoadedCorpusBrowser(t)
	for _, r := range "oral" {
		m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	assert.Equal(t, "oral", m.corpus.ID)
	assert.True(t, strings.Contains(m.Help(), "esc close"))
}
