package ui

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/tomachalek/mymquery/api"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/czcorpus/mquery-common/concordance"
)

// concDetailAttrsSetting is a per-corpus DB setting with the attributes
// shown in the token detail
const concDetailAttrsSetting = "conc.detailAttrs"

// detailAttrsSetting returns the user's selection of the token detail
// attributes for a corpus (nil = the default)
func (env *Env) detailAttrsSetting(corpusID string) []string {
	if attrs, ok := env.concDetailAttrs[corpusID]; ok {
		return attrs
	}
	var attrs []string
	if env.DB != nil {
		if ok, err := env.DB.CorpusSetting(corpusID, concDetailAttrsSetting, &attrs); err != nil || !ok {
			attrs = nil // (a broken setting = the default)
		}
	}
	env.concDetailAttrs[corpusID] = attrs
	return attrs
}

// setDetailAttrsSetting stores the selection (nil = back to the default)
func (env *Env) setDetailAttrsSetting(corpusID string, attrs []string) error {
	if env.DB != nil {
		var err error
		if attrs == nil {
			err = env.DB.DeleteCorpusSetting(corpusID, concDetailAttrsSetting)
		} else {
			err = env.DB.SetCorpusSetting(corpusID, concDetailAttrsSetting, attrs)
		}
		if err != nil {
			return err
		}
	}
	env.concDetailAttrs[corpusID] = attrs
	return nil
}

// attrValue returns the token's value of an attribute ("" if missing)
func attrValue(t *concordance.Token, attr string) string {
	if attr == "word" {
		return t.Word
	}
	return t.Attrs[attr]
}

// defaultDetailAttrs are the attributes returned by /concordance
// (i.e. those configured in MQuery for the corpus)
func (v *concView) defaultDetailAttrs() []string {
	return append([]string{"word"}, v.attrs...)
}

// detailAttrs returns the attributes shown in the token detail
func (v *concView) detailAttrs() []string {
	if attrs := v.env.detailAttrsSetting(v.corpus.ID); attrs != nil {
		return attrs
	}
	return v.defaultDetailAttrs()
}

// inConcordance tells whether an attribute is returned by /concordance
func (v *concView) inConcordance(attr string) bool {
	return attr == "word" || slices.Contains(v.attrs, attr)
}

// allAttrNames returns all positional attributes of the corpus
// (/info order, `word` first, plus any unknown ones from the result)
func (v *concView) allAttrNames() []string {
	ans := []string{"word"}
	for _, a := range append(slices.Clone(v.infoAttrs), v.attrs...) {
		if !slices.Contains(ans, a) {
			ans = append(ans, a)
		}
	}
	return ans
}

// ---------------------------------- attributes missing in /concordance

type tokenCtxMsg struct {
	viewID int
	key    string
	toks   []*concordance.Token
	err    error
}

// detailExtra holds attributes fetched via /token-context for the selected line
type detailExtra struct {
	key     string
	loading bool
	toks    []*concordance.Token
	err     error
}

var errNoTokenPos = errors.New("cannot load other attributes for this line (unknown position)")

// tokenCtxArgs creates a /token-context request covering the line's tokens
// with the attributes of the detail which /concordance does not return.
// The key identifies the request (ok = false: nothing to fetch).
func (v *concView) tokenCtxArgs(line concordance.Line) (args api.TokenContextArgs, key string, ok bool, err error) {
	var missing []string
	for _, a := range v.detailAttrs() {
		if !v.inConcordance(a) {
			missing = append(missing, a)
		}
	}
	if len(missing) == 0 {
		return args, "", false, nil
	}
	idx, perr := strconv.ParseInt(strings.TrimPrefix(line.Ref, "#"), 10, 64)
	if perr != nil || !strings.HasPrefix(line.Ref, "#") {
		return args, "", false, errNoTokenPos
	}
	left, kwic, right := 0, 0, 0
	for _, t := range line.Text.Tokens() {
		switch {
		case t.MatchType == concordance.MatchTypeKWIC:
			kwic++
		case kwic == 0:
			left++
		default:
			right++
		}
	}
	if kwic == 0 {
		return args, "", false, errNoTokenPos
	}
	// (`word` first: the server's line parser takes the first attribute as the word)
	args = api.TokenContextArgs{
		Idx: idx, KWICLen: kwic, LeftCtx: left, RightCtx: right,
		Attrs: append([]string{"word"}, missing...),
	}
	key = strings.Join([]string{
		line.Ref, strconv.Itoa(left), strconv.Itoa(kwic), strconv.Itoa(right),
		strings.Join(missing, ","),
	}, "|")
	return args, key, true, nil
}

// fetchDetailAttrs loads attributes missing in the selected line (if needed)
func (v *concView) fetchDetailAttrs() tea.Cmd {
	if v.detail == nil || v.detailMode != detailTokens {
		return nil
	}
	line, ok := v.selectedLine()
	if !ok {
		return nil
	}
	args, key, ok, err := v.tokenCtxArgs(line)
	if err != nil {
		v.extra = detailExtra{err: err}
		return nil
	}
	if !ok || v.extra.key == key {
		return nil
	}
	v.extra = detailExtra{key: key, loading: true}
	client, ctx, corpusID, viewID := v.env.Client, v.ctx, v.corpus.ID, v.id
	return func() tea.Msg {
		resp, err := client.TokenContext(ctx, corpusID, args)
		msg := tokenCtxMsg{viewID: viewID, key: key, err: err}
		if err == nil {
			msg.toks = resp.Context.Text.Tokens()
		}
		return msg
	}
}

func (v *concView) handleTokenCtx(msg tokenCtxMsg) {
	if msg.viewID != v.id || msg.key != v.extra.key {
		return
	}
	v.extra.loading = false
	v.extra.toks, v.extra.err = msg.toks, msg.err
	if errors.Is(msg.err, context.Canceled) {
		v.extra.err = nil
	}
	if v.detail != nil {
		v.detail.refresh(false)
	}
}

// detailTokens returns the selected line's tokens with the fetched
// attributes added, plus a status of the fetch ("" = nothing to report)
func (v *concView) detailTokens(line concordance.Line) ([]*concordance.Token, string, error) {
	toks := line.Text.Tokens()
	_, key, ok, err := v.tokenCtxArgs(line)
	switch {
	case err != nil:
		return toks, "", err
	case !ok:
		return toks, "", nil
	case v.extra.key != key:
		return toks, "", nil // (to be fetched)
	case v.extra.loading:
		return toks, "loading attributes…", nil
	case v.extra.err != nil:
		return toks, "", v.extra.err
	}
	return mergeTokenAttrs(toks, v.extra.toks), "", nil
}

// mergeTokenAttrs adds attributes of `fetched` tokens (from /token-context,
// KWIC marked as `strong`) to copies of the line's `toks`. The tokens are
// aligned by the first KWIC token (the fetched left context may be shorter,
// e.g. at the corpus start).
func mergeTokenAttrs(toks, fetched []*concordance.Token) []*concordance.Token {
	kLine := slices.IndexFunc(toks, func(t *concordance.Token) bool {
		return t.MatchType == concordance.MatchTypeKWIC
	})
	kFetched := slices.IndexFunc(fetched, func(t *concordance.Token) bool { return t.Strong })
	offset := 0
	if kLine >= 0 && kFetched >= 0 {
		offset = kFetched - kLine
	}
	ans := make([]*concordance.Token, len(toks))
	for i, t := range toks {
		nt := *t
		nt.Attrs = make(map[string]string, len(t.Attrs))
		for k, val := range t.Attrs {
			nt.Attrs[k] = val
		}
		if j := i + offset; j >= 0 && j < len(fetched) {
			for k, val := range fetched[j].Attrs {
				if _, ok := nt.Attrs[k]; !ok {
					nt.Attrs[k] = val
				}
			}
		}
		ans[i] = &nt
	}
	return ans
}

// ---------------------------------- attribute selection

func (v *concView) openDetailAttrPicker() {
	names := v.allAttrNames()
	items := attrSelectItems(names, v.env, v.corpus.ID)
	for i := range items {
		if v.inConcordance(items[i].Value) {
			items[i].Hint = strings.TrimSuffix("default · "+items[i].Hint, " · ")
		}
	}
	v.detailAttrPicker = newCheckList("Token detail attributes", items, v.detailAttrs())
}

func (v *concView) updateDetailAttrPicker(msg tea.KeyMsg) (ResultView, tea.Cmd) {
	res, vals := v.detailAttrPicker.Update(msg)
	var err error
	switch res {
	case checkPending:
		return v, nil
	case checkApplied:
		err = v.env.setDetailAttrsSetting(v.corpus.ID, vals)
	case checkReset:
		err = v.env.setDetailAttrsSetting(v.corpus.ID, nil)
	}
	if err != nil {
		v.detailAttrPicker.err = "failed to save the setting: " + err.Error()
		return v, nil
	}
	v.detailAttrPicker = nil
	return v, v.refreshDetail()
}
