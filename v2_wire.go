package godo

import (
	"context"
	"net/http"

	"github.com/digitalocean/godo/v2"
)

// v2Invoker adapts *Client to v2.Invoker without an import cycle in package v2.
type v2Invoker struct {
	c *Client
}

func (a *v2Invoker) NewRequest(ctx context.Context, method, urlStr string, body interface{}) (*http.Request, error) {
	return a.c.NewRequest(ctx, method, urlStr, body)
}

func (a *v2Invoker) Do(ctx context.Context, req *http.Request, v interface{}) (*v2.Response, error) {
	resp, err := a.c.Do(ctx, req, v)
	if resp == nil {
		return nil, err
	}
	out := &v2.Response{
		Response: resp.Response,
		Links:    convertV2Links(resp.Links),
		Meta:     convertV2Meta(resp.Meta),
		Rate: v2.Rate{
			Limit:     resp.Limit,
			Remaining: resp.Remaining,
			Reset:     resp.Reset.Time,
		},
	}
	return out, err
}

func convertV2Links(in *Links) *v2.Links {
	if in == nil {
		return nil
	}
	out := &v2.Links{}
	if in.Pages != nil {
		out.Pages = &v2.Pages{
			First: in.Pages.First,
			Prev:  in.Pages.Prev,
			Last:  in.Pages.Last,
			Next:  in.Pages.Next,
		}
	}
	if len(in.Actions) > 0 {
		out.Actions = make([]v2.LinkAction, len(in.Actions))
		for i, a := range in.Actions {
			out.Actions[i] = v2.LinkAction{ID: a.ID, Rel: a.Rel, HREF: a.HREF}
		}
	}
	return out
}

func convertV2Meta(in *Meta) *v2.Meta {
	if in == nil {
		return nil
	}
	return &v2.Meta{Total: in.Total, Page: in.Page, Pages: in.Pages}
}

func newV2Client(c *Client) *v2.Client {
	return v2.New(&v2Invoker{c: c})
}
