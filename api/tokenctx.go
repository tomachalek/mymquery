package api

import (
	"context"
	"net/url"
	"strconv"

	"github.com/czcorpus/mquery-common/concordance"
)

// TokenContextArgs mirrors query arguments of GET /token-context/:corpusId
type TokenContextArgs struct {
	// Idx is the corpus position of the first KWIC token
	Idx      int64
	KWICLen  int
	LeftCtx  int
	RightCtx int
	// Attrs are positional attributes to return (any of the corpus registry,
	// unlike /concordance which returns only the attributes configured in MQuery)
	Attrs []string
}

func (a TokenContextArgs) values() url.Values {
	v := url.Values{}
	v.Set("idx", strconv.FormatInt(a.Idx, 10))
	v.Set("kwicLen", strconv.Itoa(max(1, a.KWICLen)))
	// (always sent, the server defaults are around 25 tokens)
	v.Set("leftCtx", strconv.Itoa(a.LeftCtx))
	v.Set("rightCtx", strconv.Itoa(a.RightCtx))
	for _, attr := range a.Attrs {
		v.Add("attr", attr)
	}
	return v
}

type TokenContextResponse struct {
	Context concordance.Line `json:"context"`
}

func (c *Client) TokenContext(ctx context.Context, corpusID string, args TokenContextArgs) (*TokenContextResponse, error) {
	var resp TokenContextResponse
	if err := c.get(ctx, &resp, args.values(), "token-context", corpusID); err != nil {
		return nil, err
	}
	return &resp, nil
}
