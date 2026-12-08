package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWordListArgsValues(t *testing.T) {
	v := WordListArgs{Pattern: ".*ing"}.values()
	if v.Encode() != "pattern=.%2Aing" {
		t.Fatalf("unexpected defaults: %s", v.Encode())
	}
	v = WordListArgs{
		Pattern: "a.*", Subcorpus: "s1", Attr: "lemma", SortBy: WordListARF,
		MinFreq: 2, MaxFreq: 10, MaxItems: 100,
	}.values()
	want := map[string]string{
		"pattern": "a.*", "subcorpus": "s1", "attr": "lemma", "sortBy": "arf",
		"minFreq": "2", "maxFreq": "10", "maxItems": "100",
	}
	for k, w := range want {
		if got := v.Get(k); got != w {
			t.Errorf("%s = %q, want %q", k, got, w)
		}
	}
}

func TestWordList(t *testing.T) {
	var gotPattern string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/word-list/syn", func(w http.ResponseWriter, r *http.Request) {
		gotPattern = r.URL.Query().Get("pattern")
		w.Write([]byte(`{"items":[{"value":"going","freq":12.5},{"value":"being","freq":3}],` +
			`"totalTypes":120,"totalFreq":5000,"attr":"word","sortBy":"arf","resultType":"wordList"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, err := NewClient(srv.URL+"/api", nil, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.WordList(context.Background(), "syn", WordListArgs{Pattern: ".*ing", SortBy: WordListARF})
	if err != nil {
		t.Fatal(err)
	}
	if gotPattern != ".*ing" {
		t.Errorf("pattern = %q", gotPattern)
	}
	if len(resp.Items) != 2 || resp.Items[0].Value != "going" || resp.Items[0].Freq != 12.5 {
		t.Errorf("unexpected items: %+v", resp.Items)
	}
	if resp.TotalTypes != 120 || resp.TotalFreq != 5000 || resp.SortBy != "arf" {
		t.Errorf("unexpected totals: %+v", resp)
	}
}
