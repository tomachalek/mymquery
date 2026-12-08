package api

import (
	"context"
	"net/url"
	"strconv"
)

// Word list frequency types (WordListArgs.SortBy)
const (
	WordListFreq    = "frq"
	WordListARF     = "arf"
	WordListDocFreq = "docf"
)

// WordListMaxItems is the server limit of WordListArgs.MaxItems
const WordListMaxItems = 1000

// WordListArgs mirrors query arguments of GET /word-list/:corpusId
type WordListArgs struct {
	// Pattern is a regexp matched against whole attribute values (case-sensitive)
	Pattern   string
	Subcorpus string
	// Attr is a positional attribute (server default is `word`)
	Attr string
	// SortBy is a frequency type (WordListFreq, WordListARF, WordListDocFreq;
	// server default is `frq`)
	SortBy string
	// MinFreq is a minimum frequency of an item (server default is 1)
	MinFreq int
	// MaxFreq is a maximum frequency of an item (0 = no limit)
	MaxFreq int
	// MaxItems is the max. number of items (server default is 50,
	// max. WordListMaxItems)
	MaxItems int
}

func (a WordListArgs) values() url.Values {
	v := url.Values{}
	v.Set("pattern", a.Pattern)
	if a.Subcorpus != "" {
		v.Set("subcorpus", a.Subcorpus)
	}
	if a.Attr != "" {
		v.Set("attr", a.Attr)
	}
	if a.SortBy != "" {
		v.Set("sortBy", a.SortBy)
	}
	if a.MinFreq > 0 {
		v.Set("minFreq", strconv.Itoa(a.MinFreq))
	}
	if a.MaxFreq > 0 {
		v.Set("maxFreq", strconv.Itoa(a.MaxFreq))
	}
	if a.MaxItems > 0 {
		v.Set("maxItems", strconv.Itoa(a.MaxItems))
	}
	return v
}

type WordListItem struct {
	Value string `json:"value"`
	// Freq is the frequency of the response's SortBy type
	// (fractional for `arf`)
	Freq float64 `json:"freq"`
}

type WordListResponse struct {
	Items []WordListItem `json:"items"`
	// TotalTypes is the number of all the values matching the pattern
	// and frequency limits (incl. those cut by maxItems)
	TotalTypes int64 `json:"totalTypes"`
	// TotalFreq is the sum of frequencies of all the matching values
	TotalFreq int64  `json:"totalFreq"`
	Attr      string `json:"attr"`
	SortBy    string `json:"sortBy"`
}

func (c *Client) WordList(ctx context.Context, corpusID string, args WordListArgs) (*WordListResponse, error) {
	var resp WordListResponse
	if err := c.get(ctx, &resp, args.values(), "word-list", corpusID); err != nil {
		return nil, err
	}
	return &resp, nil
}
