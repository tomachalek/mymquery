package ui

import (
	"strings"
	"testing"

	"github.com/tomachalek/mymquery/api"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func keyMsg(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func newTestWordListView(t *testing.T, target searchTarget) *wordListView {
	t.Helper()
	v := newWordListView(newTestEnv(t), target, ".*ing").(*wordListView)
	v.attrs = []string{"word", "lemma"}
	v.chooseAttr()
	v.SetSize(100, 20)
	return v
}

func loadWordList(v *wordListView, args api.WordListArgs, resp *api.WordListResponse) {
	v.reqID++
	v.Update(wordListLoadedMsg{viewID: v.id, reqID: v.reqID, args: args, resp: resp})
}

func TestWordListAliasSubcorpusRejected(t *testing.T) {
	target := searchTarget{
		CorpusItem: api.CorpusItem{ID: "syn", Subcorpora: []api.Subcorpus{{ID: "fiction"}}},
		Subc:       "fiction",
	}
	v := newTestWordListView(t, target)
	if cmd := v.fetch(); cmd != nil {
		t.Fatal("no request expected for an alias subcorpus")
	}
	if v.err != errWordListAlias || v.loading {
		t.Fatalf("expected the alias error, got %v (loading %v)", v.err, v.loading)
	}
	// a saved subcorpus is fine
	target.Subc = "abc123"
	v = newTestWordListView(t, target)
	if cmd := v.fetch(); cmd == nil || v.err != nil {
		t.Fatalf("expected a request, got err %v", v.err)
	}
}

func TestWordListRenderingAndSettings(t *testing.T) {
	v := newTestWordListView(t, searchTarget{CorpusItem: api.CorpusItem{ID: "syn"}})
	args := api.WordListArgs{Pattern: ".*ing", Attr: "word", SortBy: api.WordListARF, MinFreq: 1, MaxItems: 50}
	v.sortBy = api.WordListARF
	loadWordList(v, args, &api.WordListResponse{
		Items:      []api.WordListItem{{Value: "going", Freq: 1234.567}, {Value: "being", Freq: 3}},
		TotalTypes: 2, TotalFreq: 5000, Attr: "word", SortBy: "arf",
	})
	out := ansi.Strip(v.View())
	if !strings.Contains(out, "1,234.57") || !strings.Contains(out, "3.00") {
		t.Errorf("arf values not formatted:\n%s", out)
	}
	if strings.Contains(out, " % ") {
		t.Errorf("no %% column expected for arf:\n%s", out)
	}
	if v.env.wlSortBy != api.WordListARF || v.env.wlAttr["syn"] != "word" {
		t.Errorf("settings not remembered: %q %q", v.env.wlSortBy, v.env.wlAttr["syn"])
	}
	// value sort
	v.updateKeys(keyMsg("s"))
	if v.items[0].Value != "being" {
		t.Errorf("expected value order, got %+v", v.items)
	}
	rows := v.csvRows()
	if len(rows) != 3 || strings.Join(rows[0], ",") != "word,arf" || rows[1][1] != "3" {
		t.Errorf("unexpected CSV rows: %v", rows)
	}

	// frq shows the percentage of the total
	args.SortBy = api.WordListFreq
	loadWordList(v, args, &api.WordListResponse{
		Items:      []api.WordListItem{{Value: "going", Freq: 2500}},
		TotalTypes: 10, TotalFreq: 5000, Attr: "word", SortBy: "frq",
	})
	out = ansi.Strip(v.View())
	if !strings.Contains(out, "2,500") || !strings.Contains(out, "50.0") {
		t.Errorf("expected freq and pct:\n%s", out)
	}
	if !strings.Contains(out, "10 values, showing 1 (+ for more)") {
		t.Errorf("expected a limit hint:\n%s", out)
	}
}

func TestWordListConcordanceQuery(t *testing.T) {
	v := newTestWordListView(t, searchTarget{CorpusItem: api.CorpusItem{ID: "syn"}, Subc: "abc"})
	v.respArgs = api.WordListArgs{Attr: "lemma"}
	c := v.concordanceFor(api.WordListItem{Value: `a.b"c`}).(*concView)
	if want := `[lemma="a\.b\"c"]`; c.Query() != want {
		t.Errorf("query = %s, want %s", c.Query(), want)
	}
	if c.corpus.Subc != "abc" {
		t.Errorf("subcorpus not inherited")
	}
}

func TestWordListMaxItemsCap(t *testing.T) {
	v := newTestWordListView(t, searchTarget{CorpusItem: api.CorpusItem{ID: "syn"}})
	v.maxItems = api.WordListMaxItems
	if _, cmd := v.updateKeys(keyMsg("+")); cmd != nil || v.maxItems != api.WordListMaxItems {
		t.Errorf("max items must not exceed the server limit, got %d", v.maxItems)
	}
	v.env.wlMaxItems = 5000
	v2 := newWordListView(v.env, v.corpus, "x").(*wordListView)
	if v2.maxItems != api.WordListMaxItems {
		t.Errorf("initial max items not capped: %d", v2.maxItems)
	}
}

func TestFeaturesWordListBeforeChat(t *testing.T) {
	fs := DefaultFeatures()
	n := len(fs)
	if fs[n-1].ID != "chat" || fs[n-2].ID != "corpora" || fs[n-3].ID != "wordlist" {
		t.Errorf("unexpected feature order: %s, %s, %s", fs[n-3].ID, fs[n-2].ID, fs[n-1].ID)
	}
}
