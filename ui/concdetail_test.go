package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/tomachalek/mymquery/api"
	"github.com/tomachalek/mymquery/storage"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/czcorpus/mquery-common/concordance"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func detailTestLine(t *testing.T) concordance.Line {
	var line concordance.Line
	require.NoError(t, json.Unmarshal([]byte(`{"ref":"#100","text":[
		{"type":"token","word":"Zvedl","attrs":{"lemma":"zvednout"}},
		{"type":"token","word":"psovi","strong":true,"matchType":"kwic","attrs":{"lemma":"pes"}},
		{"type":"token","word":"hlavu","attrs":{"lemma":"hlava"}}
	]}`), &line))
	return line
}

// newDetailTestView creates a concordance view (corpus attrs word, lemma, tag;
// /concordance returns word and lemma only) with a DB and a /token-context server
func newDetailTestView(t *testing.T) (*concView, *[]url.Values) {
	var requests []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/token-context/syn", r.URL.Path)
		requests = append(requests, r.URL.Query())
		w.Write([]byte(`{"context":{"ref":"#100","text":[
			{"type":"token","word":"Zvedl","attrs":{"tag":"VpYS"}},
			{"type":"token","word":"psovi","strong":true,"attrs":{"tag":"NNMS3"}},
			{"type":"token","word":"hlavu","attrs":{"tag":"NNFS4"}}
		]}}`))
	}))
	t.Cleanup(srv.Close)
	client, err := api.NewClient(srv.URL, nil, time.Second)
	require.NoError(t, err)
	env := NewEnv(client, "", 50, 10)
	db, err := storage.Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	env.DB = db

	v := newConcViewWithNote(env, searchTarget{CorpusItem: api.CorpusItem{ID: "syn"}}, "x", "")
	v.infoAttrs = []string{"word", "lemma", "tag"}
	v.resp = &api.ConcordanceResponse{ConcSize: 1, Lines: []concordance.Line{detailTestLine(t)}}
	v.updateAttrs()
	v.SetSize(100, 30)
	return v, &requests
}

func sendKey(v *concView, key string) tea.Cmd {
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	switch key {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	case " ":
		msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
	}
	_, cmd := v.Update(msg)
	return cmd
}

func TestDetailAttrsDefault(t *testing.T) {
	v, requests := newDetailTestView(t)
	assert.Nil(t, sendKey(v, "enter")) // all shown attributes are in the concordance
	assert.Equal(t, []string{"word", "lemma"}, v.detailAttrs())
	content := ansi.Strip(v.tokensContent(80))
	assert.Contains(t, content, "psovi")
	assert.NotContains(t, content, "tag")
	assert.Empty(t, *requests)
}

func TestDetailAttrsSelectionFetchesMissing(t *testing.T) {
	v, requests := newDetailTestView(t)
	sendKey(v, "enter")
	sendKey(v, "o")
	require.NotNil(t, v.detailAttrPicker)
	assert.Contains(t, ansi.Strip(v.View()), "Token detail attributes")
	// word, lemma, tag: uncheck lemma, check tag
	sendKey(v, "down")
	sendKey(v, " ")
	sendKey(v, "down")
	sendKey(v, " ")
	cmd := sendKey(v, "enter")
	require.Nil(t, v.detailAttrPicker)
	require.NotNil(t, cmd)
	assert.Equal(t, []string{"word", "tag"}, v.detailAttrs())
	assert.Contains(t, ansi.Strip(v.tokensContent(80)), "loading attributes")

	v.Update(cmd())
	require.Len(t, *requests, 1)
	q := (*requests)[0]
	assert.Equal(t, "100", q.Get("idx"))
	assert.Equal(t, "1", q.Get("leftCtx"))
	assert.Equal(t, "1", q.Get("kwicLen"))
	assert.Equal(t, "1", q.Get("rightCtx"))
	assert.Equal(t, []string{"word", "tag"}, q["attr"])
	content := ansi.Strip(v.tokensContent(80))
	assert.Contains(t, content, "NNMS3")
	assert.NotContains(t, content, "zvednout")
	// the same line is not fetched again
	assert.Nil(t, v.refreshDetail())

	// stored per corpus
	var stored []string
	ok, err := v.env.DB.CorpusSetting("syn", concDetailAttrsSetting, &stored)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, []string{"word", "tag"}, stored)
	delete(v.env.concDetailAttrs, "syn") // (as in a new session)
	assert.Equal(t, []string{"word", "tag"}, v.env.detailAttrsSetting("syn"))

	// `v` shows only the selected attributes available in the concordance
	v.env.concAllAttrs = true
	assert.Equal(t, []string{"word"}, v.kwicAttrNames())

	// reset to the default
	sendKey(v, "o")
	sendKey(v, "d")
	assert.Equal(t, []string{"word", "lemma"}, v.detailAttrs())
	ok, _ = v.env.DB.CorpusSetting("syn", concDetailAttrsSetting, &stored)
	assert.False(t, ok)
}

func TestDetailAttrPickerNeedsOne(t *testing.T) {
	v, _ := newDetailTestView(t)
	sendKey(v, "enter")
	sendKey(v, "o")
	sendKey(v, "a") // all
	sendKey(v, "a") // none
	sendKey(v, "enter")
	require.NotNil(t, v.detailAttrPicker)
	assert.Contains(t, v.detailAttrPicker.View(80), "at least one")
	sendKey(v, "esc")
	assert.Nil(t, v.detailAttrPicker)
	assert.NotNil(t, v.detail)
}

func TestMergeTokenAttrs(t *testing.T) {
	toks := detailTestLine(t).Text.Tokens()
	// the fetched left context is shorter (corpus start)
	fetched := []*concordance.Token{
		{Word: "psovi", Strong: true, Attrs: map[string]string{"tag": "N3"}},
		{Word: "hlavu", Attrs: map[string]string{"tag": "N4", "lemma": "other"}},
	}
	got := mergeTokenAttrs(toks, fetched)
	require.Len(t, got, 3)
	assert.Equal(t, "", got[0].Attrs["tag"])
	assert.Equal(t, "N3", got[1].Attrs["tag"])
	assert.Equal(t, concordance.MatchTypeKWIC, got[1].MatchType)
	assert.Equal(t, "hlava", got[2].Attrs["lemma"]) // the concordance value is kept
	assert.Equal(t, "N4", got[2].Attrs["tag"])
	_, ok := toks[1].Attrs["tag"]
	assert.False(t, ok, "the original tokens are not modified")
}
