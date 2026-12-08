package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tomachalek/mymquery/api"
	"github.com/tomachalek/mymquery/cql"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Word list: values of a positional attribute matching a regexp along with
// their frequencies (GET /word-list). No concordance is calculated by the server.

const wordListSummaryHeight = 2 // summary line + empty line

var wlMaxFreqPresets = []int{1, 2, 3, 5, 10, 20, 50, 100, 1000}

var errWordListAlias = errors.New(
	"the word list supports only saved subcorpora, not the ones configured in MQuery " +
		"(esc and ctrl+s to choose another subcorpus)")

// wordListFreqTypes are the available frequency types (api.WordListArgs.SortBy)
var wordListFreqTypes = []selectItem{
	{Value: api.WordListFreq, Hint: "absolute frequency"},
	{Value: api.WordListARF, Hint: "average reduced frequency (needs precalculated data)"},
	{Value: api.WordListDocFreq, Hint: "document frequency (needs precalculated data)"},
}

type wordListLoadedMsg struct {
	viewID int
	reqID  int
	args   api.WordListArgs
	resp   *api.WordListResponse
	err    error
}

type wordListView struct {
	id     int
	env    *Env
	corpus searchTarget
	query  string
	width  int
	height int

	spinner spinner.Model
	loading bool
	err     error
	resp    *api.WordListResponse
	// respArgs are the arguments `resp` was calculated with
	respArgs api.WordListArgs
	reqID    int
	notice   string
	info     string

	// attrs are positional attributes of the corpus; nil until loaded
	attrs    []string
	attr     string
	sortBy   string
	minFreq  int
	maxFreq  int
	maxItems int

	picker    *selectList
	pickerFor pickerID
	saveDlg   *csvDialog

	// byValue sorts the items by value (otherwise the server order is kept,
	// i.e. by frequency, descending)
	byValue bool
	items   []api.WordListItem
	nav     listNav

	ctx    context.Context
	cancel context.CancelFunc
}

func newWordListView(env *Env, corpus searchTarget, query string) ResultView {
	ctx, cancel := context.WithCancel(context.Background())
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	return &wordListView{
		id:       nextViewID(),
		env:      env,
		corpus:   corpus,
		query:    query,
		spinner:  sp,
		attrs:    attrNames(env.attrCache[corpus.ID]),
		sortBy:   env.wlSortBy,
		minFreq:  env.wlMinFreq,
		maxFreq:  env.wlMaxFreq,
		maxItems: min(env.wlMaxItems, api.WordListMaxItems),
		ctx:      ctx,
		cancel:   cancel,
	}
}

func (v *wordListView) Init() tea.Cmd {
	v.loading = true
	if v.attrs == nil {
		return tea.Batch(v.spinner.Tick, fetchCorpusAttrs(v.env, v.ctx, v.corpus.ID, v.id))
	}
	v.chooseAttr()
	return v.fetch()
}

func (v *wordListView) Title() string { return "Word list" }

func (v *wordListView) Query() string { return v.query }

func (v *wordListView) Close() { v.cancel() }

func (v *wordListView) SetSize(w, h int) {
	v.width, v.height = w, h
	v.nav.fix(len(v.items), v.rowsHeight())
}

// rowsHeight is the number of visible table data rows
func (v *wordListView) rowsHeight() int {
	return max(1, v.height-wordListSummaryHeight-1)
}

// chooseAttr picks the last used attribute for the corpus, then `word`
// (= the server default), then the first one
func (v *wordListView) chooseAttr() {
	for _, a := range []string{v.attr, v.env.wlAttr[v.corpus.ID], "word"} {
		if a != "" && (len(v.attrs) == 0 || slices.Contains(v.attrs, a)) {
			v.attr = a
			return
		}
	}
	v.attr = v.attrs[0]
}

// aliasSubc tells whether the search target is a subcorpus configured
// in MQuery (which /word-list does not support)
func (v *wordListView) aliasSubc() bool {
	return v.corpus.Subc != "" && slices.ContainsFunc(v.corpus.Subcorpora, func(s api.Subcorpus) bool {
		return s.ID == v.corpus.Subc
	})
}

func (v *wordListView) fetch() tea.Cmd {
	v.reqID++
	v.err = nil
	if v.aliasSubc() {
		v.loading = false
		v.err = errWordListAlias
		return nil
	}
	v.loading = true
	reqID, viewID := v.reqID, v.id
	client, ctx, corpusID := v.env.Client, v.ctx, v.corpus.ID
	args := api.WordListArgs{
		Pattern:   v.query,
		Subcorpus: v.corpus.Subc,
		Attr:      v.attr,
		SortBy:    v.sortBy,
		MinFreq:   v.minFreq,
		MaxFreq:   v.maxFreq,
		MaxItems:  v.maxItems,
	}
	return tea.Batch(
		v.spinner.Tick,
		func() tea.Msg {
			resp, err := client.WordList(ctx, corpusID, args)
			return wordListLoadedMsg{viewID: viewID, reqID: reqID, args: args, resp: resp, err: err}
		},
	)
}

func (v *wordListView) Update(msg tea.Msg) (ResultView, tea.Cmd) {
	switch msg := msg.(type) {
	case corpusAttrsMsg:
		if msg.viewID != v.id {
			return v, nil
		}
		if msg.err == nil {
			v.env.storeCorpusInfo(msg)
			v.attrs = attrNames(msg.attrs)
		} else {
			v.attrs = []string{}
		}
		v.chooseAttr()
		return v, v.fetch()

	case wordListLoadedMsg:
		if msg.viewID != v.id || msg.reqID != v.reqID {
			return v, nil
		}
		v.loading = false
		if msg.err != nil {
			if !errors.Is(msg.err, context.Canceled) {
				v.err = msg.err
			}
			return v, nil
		}
		v.resp = msg.resp
		v.respArgs = msg.args
		v.env.wlAttr[v.corpus.ID] = msg.args.Attr
		v.env.wlSortBy = v.sortBy
		v.env.wlMinFreq = v.minFreq
		v.env.wlMaxFreq = v.maxFreq
		v.env.wlMaxItems = v.maxItems
		v.applySort()
		return v, nil

	case spinner.TickMsg:
		if !v.loading {
			return v, nil
		}
		var cmd tea.Cmd
		v.spinner, cmd = v.spinner.Update(msg)
		return v, cmd

	case tea.KeyMsg:
		return v.updateKeys(msg)
	}
	return v, nil
}

func (v *wordListView) applySort() {
	if v.resp == nil {
		v.items = nil
		return
	}
	v.items = slices.Clone(v.resp.Items)
	if v.byValue {
		slices.SortStableFunc(v.items, func(a, b api.WordListItem) int {
			return strings.Compare(a.Value, b.Value)
		})
	}
	v.nav.reset()
}

func (v *wordListView) updateKeys(msg tea.KeyMsg) (ResultView, tea.Cmd) {
	v.notice, v.info = "", ""
	if v.saveDlg != nil {
		return v.updateSaveDlg(msg)
	}
	if v.picker != nil {
		return v.updatePicker(msg)
	}
	key := msg.String()
	switch key {
	case "esc":
		return v, goBack
	case "q":
		return v, tea.Quit
	}
	if v.attr == "" {
		return v, nil // still loading corpus attributes
	}
	if v.nav.handleKey(key, len(v.items), v.rowsHeight()) {
		return v, nil
	}
	switch key {
	case "r":
		return v, v.fetch()
	case "a":
		if len(v.attrs) < 2 {
			v.notice = "no other attributes available"
			return v, nil
		}
		v.openPicker(pickAttr, newSelectList(
			"Attribute", attrSelectItems(v.attrs, v.env, v.corpus.ID), v.attr))
	case "t":
		v.openPicker(pickFreqType, newSelectList("Frequency type", wordListFreqTypes, v.sortBy))
	case "f":
		v.openPicker(pickFLimit, newFLimitPicker(v.minFreq))
	case "F":
		items := append([]selectItem{{Value: "0", Label: "no limit"}}, intSelectItems(wlMaxFreqPresets)...)
		v.openPicker(pickMaxFreq, newSelectList("Maximum frequency", items, fmt.Sprint(v.maxFreq)).
			withCustom("filter or type a number (0 = no limit)", parsePositiveInt(0, freqFLimitLimit)))
	case "m":
		v.openPicker(pickMaxItems, newMaxItemsPicker(v.maxItems, api.WordListMaxItems))
	case "+", "=", "-":
		dir := 1
		if key == "-" {
			dir = -1
		}
		if n, ok := stepMaxItems(v.maxItems, dir); ok && n <= api.WordListMaxItems {
			v.maxItems = n
			return v, v.fetch()
		}
	case "s":
		v.byValue = !v.byValue
		v.applySort()
	case "e":
		if v.resp == nil || v.err != nil {
			v.notice = "no result to save"
			return v, nil
		}
		v.saveDlg = newCSVDialog("Save word list as CSV",
			csvFileName("word-list", v.corpus.ID, v.respArgs), v.csvRows())
	case "enter":
		if it, ok := v.selected(); ok && !v.loading {
			return v, pushResult(v.concordanceFor(it))
		}
	}
	return v, nil
}

func (v *wordListView) selected() (api.WordListItem, bool) {
	if len(v.items) == 0 {
		return api.WordListItem{}, false
	}
	return v.items[v.nav.cursor], true
}

func (v *wordListView) updateSaveDlg(msg tea.KeyMsg) (ResultView, tea.Cmd) {
	res, path := v.saveDlg.Update(msg)
	switch res {
	case selectCancelled:
		v.saveDlg = nil
	case selectChosen:
		v.info = savedInfo(path, len(v.saveDlg.rows)-1)
		v.saveDlg = nil
	}
	return v, nil
}

func (v *wordListView) openPicker(p pickerID, s *selectList) {
	v.picker, v.pickerFor = s, p
}

func (v *wordListView) updatePicker(msg tea.KeyMsg) (ResultView, tea.Cmd) {
	res, val := v.picker.Update(msg)
	switch res {
	case selectCancelled:
		v.picker = nil
	case selectChosen:
		v.picker = nil
		changed := false
		setInt := func(dst *int) {
			n, _ := strconv.Atoi(val) // already validated by the select list
			changed = n != *dst
			*dst = n
		}
		switch v.pickerFor {
		case pickAttr:
			changed = val != v.attr
			v.attr = val
		case pickFreqType:
			changed = val != v.sortBy
			v.sortBy = val
		case pickFLimit:
			setInt(&v.minFreq)
		case pickMaxFreq:
			setInt(&v.maxFreq)
		case pickMaxItems:
			setInt(&v.maxItems)
		}
		if changed {
			return v, v.fetch()
		}
	}
	return v, nil
}

// concordanceFor creates a concordance view showing occurrences of the item
func (v *wordListView) concordanceFor(item api.WordListItem) ResultView {
	attr := v.respArgs.Attr
	q := "[" + cql.AttrCond(attr, item.Value, false) + "]"
	return newConcViewWithNote(v.env, v.corpus, q, fmt.Sprintf("%s = %q", attr, item.Value))
}

// freqType is the frequency type of the shown data
func (v *wordListView) freqType() string {
	if v.resp != nil && v.resp.SortBy != "" {
		return v.resp.SortBy
	}
	return v.respArgs.SortBy
}

// showPct tells whether the "% of total" column makes sense
// (totalFreq is an absolute frequency)
func (v *wordListView) showPct() bool {
	return v.freqType() == api.WordListFreq && v.resp != nil && v.resp.TotalFreq > 0
}

func (v *wordListView) pct(f float64) float64 {
	return f / float64(v.resp.TotalFreq) * 100
}

func (v *wordListView) csvRows() [][]string {
	hdr := []string{v.respArgs.Attr, v.freqType()}
	if v.showPct() {
		hdr = append(hdr, "pct_of_total")
	}
	rows := [][]string{hdr}
	for _, it := range v.items {
		row := []string{it.Value, fmtCSVFloat(it.Freq)}
		if v.showPct() {
			row = append(row, fmtCSVFloat(v.pct(it.Freq)))
		}
		rows = append(rows, row)
	}
	return rows
}

// formatFreq formats a frequency with thousands separators
// (with 2 decimal places for arf)
func formatFreq(f float64, freqType string) string {
	if freqType != api.WordListARF {
		return formatInt(int(f))
	}
	s := fmt.Sprintf("%.2f", f)
	intPart, frac, _ := strings.Cut(s, ".")
	n, err := strconv.Atoi(intPart)
	if err != nil {
		return s
	}
	return formatInt(n) + "." + frac
}

// ---------------------------------- rendering

func (v *wordListView) View() string {
	body := v.baseView()
	if v.saveDlg != nil {
		return placeOverlay(body, v.saveDlg.View(v.width), v.width, v.height)
	}
	if v.picker != nil {
		return placeOverlay(body, v.picker.View(v.width), v.width, v.height)
	}
	return body
}

func (v *wordListView) baseView() string {
	if v.err != nil {
		return errorStyle.Render(v.err.Error()) + "\n\n" +
			mutedStyle.Render("r retry • a attribute • t frequency type • esc edit pattern")
	}
	if v.resp == nil {
		return v.spinner.View() + " searching…"
	}
	return v.summary() + "\n\n" + v.tableView()
}

func (v *wordListView) summary() string {
	r := v.resp
	maxFreq := "–"
	if v.respArgs.MaxFreq > 0 {
		maxFreq = fmt.Sprint(v.respArgs.MaxFreq)
	}
	values := boldStyle.Render(formatInt(int(r.TotalTypes))) + " values"
	if int64(len(r.Items)) < r.TotalTypes {
		values += fmt.Sprintf(", showing %d", len(r.Items))
		if v.respArgs.MaxItems < api.WordListMaxItems {
			values += " (+ for more)"
		}
	}
	sortInfo := v.freqType()
	if v.byValue {
		sortInfo = "value"
	}
	parts := []string{
		values,
		"total freq: " + boldStyle.Render(formatInt(int(r.TotalFreq))),
		"attr: " + accentStyle.Render(v.respArgs.Attr),
		"freq type: " + accentStyle.Render(v.freqType()),
		"min/max freq: " + accentStyle.Render(fmt.Sprintf("%d/%s", v.respArgs.MinFreq, maxFreq)),
		"sorted by " + sortInfo,
	}
	s := "  " + strings.Join(parts, mutedStyle.Render(" • "))
	if v.loading {
		s += "  " + v.spinner.View()
	}
	if v.notice != "" {
		s += "  " + errorStyle.Render(v.notice)
	}
	if v.info != "" {
		s += "  " + accentStyle.Render(v.info)
	}
	return ansi.Truncate(s, v.width, "…")
}

func (v *wordListView) tableView() string {
	if len(v.items) == 0 {
		return mutedStyle.Render("  No results.")
	}
	ft := v.freqType()
	showPct := v.showPct()
	numW := len(fmt.Sprint(len(v.items)))
	valW := sortedLabelW(v.respArgs.Attr, true)
	freqW := sortedLabelW(ft, true)
	var maxFreq float64
	for _, it := range v.items {
		valW = max(valW, ansi.StringWidth(freqValueLabel(it.Value)))
		freqW = max(freqW, len(formatFreq(it.Freq, ft)))
		maxFreq = max(maxFreq, it.Freq)
	}
	const pctW = 6
	fixedW := 2 + numW + 2 + 2 + freqW + 2
	if showPct {
		fixedW += pctW + 2
	}
	valW = min(valW, max(10, v.width-fixedW-freqTableMinBarWidth))
	barW := max(0, v.width-fixedW-valW-1)

	valDir, freqDir := sortNone, sortDesc
	if v.byValue {
		valDir, freqDir = sortAsc, sortNone
	}
	sep := colHeadStyle.Render("  ")
	var b strings.Builder
	b.WriteString(colHeadStyle.Render(fmt.Sprintf("  %*s  ", numW, "#")))
	b.WriteString(headerCell(v.respArgs.Attr, valW, false, valDir) + sep)
	b.WriteString(headerCell(ft, freqW, true, freqDir) + sep)
	if showPct {
		b.WriteString(headerCell("%", pctW, true, sortNone) + sep)
	}
	b.WriteString("\n")

	from, to := v.nav.visibleRange(len(v.items), v.rowsHeight())
	for i := from; i < to; i++ {
		it := v.items[i]
		sel := i == v.nav.cursor
		base := lipgloss.NewStyle()
		marker := "  "
		if sel {
			base = base.Background(colSelBg)
			marker = accentStyle.Bold(true).Render("❯ ")
		}
		valStyle := base.Bold(sel)
		if it.Value == "" {
			valStyle = valStyle.Foreground(colMuted).Italic(true)
		}
		val := freqValueLabel(it.Value)
		if ansi.StringWidth(val) > valW {
			val = ansi.Truncate(val, valW, "…")
		}
		nums := fmt.Sprintf("  %*s  ", freqW, formatFreq(it.Freq, ft))
		if showPct {
			nums += fmt.Sprintf("%*.1f  ", pctW, v.pct(it.Freq))
		}
		row := base.Foreground(colMuted).Render(fmt.Sprintf("%*d  ", numW, i+1)) +
			valStyle.Render(padRight(val, valW)) +
			base.Render(nums) +
			base.Foreground(colAccent).Render(padRight(bar(it.Freq, maxFreq, barW), barW))
		b.WriteString(marker + row)
		if i < to-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (v *wordListView) Help() string {
	if v.saveDlg != nil {
		return v.saveDlg.Help()
	}
	if v.picker != nil {
		return v.picker.Help()
	}
	return "↑/↓ move • enter concordance • a attribute • t freq type • f/F min/max freq • m/+/- max items • s sort • e save CSV • r reload • esc edit pattern • q quit"
}
