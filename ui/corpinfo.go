package ui

import (
	"context"
	"strings"

	"github.com/tomachalek/mymquery/api"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// corpusDetailMsg delivers corpus info (incl. its MQuery configuration)
type corpusDetailMsg struct {
	corpusID string
	detail   *api.CorpusDetail
	err      error
}

func fetchCorpusDetail(env *Env, corpusID string) tea.Cmd {
	client, lang := env.Client, env.Lang
	return func() tea.Msg {
		d, err := client.CorpusDetail(context.Background(), corpusID, lang)
		return corpusDetailMsg{corpusID: corpusID, detail: d, err: err}
	}
}

// corpusBrowserModel is the "Corpora" screen: a filterable list
// of corpora (shared with the corpus selection) where enter opens
// a modal with the corpus info
type corpusBrowserModel struct {
	env *Env
	sel corpSelModel
	// info is the open corpus info modal (nil = closed)
	info   *modal
	corpus api.CorpusItem
	// err is a failure to load the info of `corpus`
	err    error
	width  int
	height int
}

func newCorpusBrowser(env *Env) corpusBrowserModel {
	sel := newCorpSel(env)
	sel.title = "Corpora"
	sel.enterHelp = "enter corpus info"
	return corpusBrowserModel{env: env, sel: sel}
}

// Init starts the spinner only; the list of corpora itself is loaded
// by the corpus selection (the app delivers the response to both)
func (m corpusBrowserModel) Init() tea.Cmd {
	return m.sel.spinner.Tick
}

func (m *corpusBrowserModel) SetSize(w, h int) {
	m.width, m.height = w, h
	m.sel.SetSize(w, h)
	if m.info != nil {
		m.info.SetSize(w, h)
	}
}

func (m *corpusBrowserModel) open(c api.CorpusItem) tea.Cmd {
	m.corpus, m.err = c, nil
	m.info = newModal("", func(int) string { return "" })
	m.info.SetSize(m.width, m.height)
	m.refreshInfo()
	if _, ok := m.env.corpusDetails[c.ID]; ok {
		return nil
	}
	return fetchCorpusDetail(m.env, c.ID)
}

func (m *corpusBrowserModel) refreshInfo() {
	if m.info == nil {
		return
	}
	// (values are captured: the model itself is copied by Update)
	c, env, loadErr := m.corpus, m.env, m.err
	title := c.ID
	if c.FullName != "" && c.FullName != c.ID {
		title = c.FullName
	}
	m.info.SetContent(title, c.ID, func(width int) string {
		if loadErr != nil {
			return errorStyle.Render(ansi.Wordwrap("Failed to load the corpus info: "+loadErr.Error(), width, " "))
		}
		d, ok := env.corpusDetails[c.ID]
		if !ok {
			return mutedStyle.Render("loading …")
		}
		return corpusInfoContent(c, d, width)
	})
}

func (m corpusBrowserModel) Update(msg tea.Msg) (corpusBrowserModel, tea.Cmd) {
	switch msg := msg.(type) {
	case corpusDetailMsg:
		if msg.err == nil {
			m.env.corpusDetails[msg.corpusID] = msg.detail
			m.env.storeCorpusInfo(corpusAttrsMsg{
				corpusID: msg.corpusID,
				attrs:    msg.detail.Info.AttrList,
				structs:  msg.detail.Info.StructList,
			})
		}
		if m.info != nil && msg.corpusID == m.corpus.ID {
			m.err = msg.err
			m.refreshInfo()
		}
		return m, nil

	case tea.KeyMsg:
		if m.info != nil {
			switch msg.String() {
			case "esc", "enter", "q":
				m.info = nil
				return m, nil
			}
			return m, m.info.Update(msg)
		}
		if msg.String() == "enter" {
			if c, ok := m.sel.SelectedCorpus(); ok {
				return m, m.open(c)
			}
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.sel, cmd = m.sel.Update(msg)
	return m, cmd
}

func (m corpusBrowserModel) View() string {
	bg := m.sel.View()
	if m.info == nil {
		return bg
	}
	return m.info.View(bg)
}

func (m corpusBrowserModel) Help() string {
	if m.info != nil {
		return m.info.Help() + " • esc close"
	}
	return m.sel.Help()
}

// corpusInfoContent renders the corpus info for the given max. width
func corpusInfoContent(c api.CorpusItem, d *api.CorpusDetail, width int) string {
	var b strings.Builder
	section := func(title string) {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString(titleStyle.Render(title) + "\n")
	}
	field := func(label, value string) {
		if value == "" {
			return
		}
		const labelW = 13
		lines := strings.Split(ansi.Wordwrap(value, max(10, width-labelW), " "), "\n")
		for i, ln := range lines {
			lbl := ""
			if i == 0 {
				lbl = label
			}
			b.WriteString(mutedStyle.Render(padRight(lbl, labelW)) + ln + "\n")
		}
	}
	name := c.FullName
	if name == "" {
		name = c.ID
	}
	field("Name", name)
	field("ID", c.ID)
	field("Language", c.Language)
	desc := c.Description
	if desc == "" {
		desc = d.Info.Description
	}
	field("Description", desc)
	field("Size", formatInt(int(d.Info.Size))+" tokens")

	section("Positional attributes")
	attrTable(&b, d.Info.AttrList)

	section("Default attributes " + mutedStyle.Render("(shown in concordances)"))
	b.WriteString("  " + strings.Join(append([]string{"word"}, d.DefaultAttrs...), ", ") + "\n")

	section("Structures")
	attrTable(&b, d.Info.StructList)

	section("Text types")
	if len(d.TextProperties) == 0 {
		b.WriteString(mutedStyle.Render("  not configured") + "\n")
	} else {
		w := 0
		for _, p := range d.TextProperties {
			w = max(w, ansi.StringWidth(p.ID))
		}
		for _, p := range d.TextProperties {
			b.WriteString("  " + padRight(p.ID, w) + mutedStyle.Render(" → ") + p.Attr + "\n")
		}
	}
	return b.String()
}

// attrTable writes attributes as rows: name, size (right aligned), description
func attrTable(b *strings.Builder, attrs []corpusAttr) {
	if len(attrs) == 0 {
		b.WriteString(mutedStyle.Render("  none") + "\n")
		return
	}
	nameW, sizeW := 0, 0
	for _, a := range attrs {
		nameW = max(nameW, ansi.StringWidth(a.Name))
		sizeW = max(sizeW, len(formatInt(a.Size)))
	}
	for _, a := range attrs {
		size := formatInt(a.Size)
		line := "  " + padRight(a.Name, nameW) + "  " +
			mutedStyle.Render(strings.Repeat(" ", sizeW-len(size))+size)
		if a.Description != "" {
			line += "  " + a.Description
		}
		b.WriteString(line + "\n")
	}
}
