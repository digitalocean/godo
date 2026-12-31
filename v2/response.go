package v2

import (
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"time"

	"github.com/google/go-querystring/query"
)

// ListOptions specifies optional pagination parameters for List methods.
type ListOptions struct {
	Page    int    `url:"page,omitempty"`
	PerPage int    `url:"per_page,omitempty"`
	Token   string `url:"page_token,omitempty"`
}

// Response wraps the HTTP response and optional list metadata.
type Response struct {
	*http.Response
	Links *Links
	Meta  *Meta
	Rate  Rate
}

// Rate describes API rate limit status from response headers.
type Rate struct {
	Limit     int       `json:"limit"`
	Remaining int       `json:"remaining"`
	Reset     time.Time `json:"reset"`
}

// Meta describes generic information about a response.
type Meta struct {
	Total int `json:"total"`
	Page  int `json:"page,omitempty"`
	Pages int `json:"pages,omitempty"`
}

// Links manages links returned with a list response.
type Links struct {
	Pages   *Pages       `json:"pages,omitempty"`
	Actions []LinkAction `json:"actions,omitempty"`
}

// Pages are pages specified in Links.
type Pages struct {
	First string `json:"first,omitempty"`
	Prev  string `json:"prev,omitempty"`
	Last  string `json:"last,omitempty"`
	Next  string `json:"next,omitempty"`
}

// LinkAction is a pointer to an action resource.
type LinkAction struct {
	ID   int    `json:"id,omitempty"`
	Rel  string `json:"rel,omitempty"`
	HREF string `json:"href,omitempty"`
}

// CurrentPage is the current page of the list.
func (l *Links) CurrentPage() (int, error) {
	return l.Pages.current()
}

// NextPageToken is the page token to request the next page of the list.
func (l *Links) NextPageToken() (string, error) {
	return l.Pages.nextPageToken()
}

// PrevPageToken is the page token to request the previous page of the list.
func (l *Links) PrevPageToken() (string, error) {
	return l.Pages.prevPageToken()
}

// IsLastPage returns true if the current page is the last.
func (l *Links) IsLastPage() bool {
	if l.Pages == nil {
		return true
	}
	return l.Pages.isLast()
}

func (p *Pages) current() (int, error) {
	switch {
	case p == nil:
		return 1, nil
	case p.Prev == "" && p.Next != "":
		return 1, nil
	case p.Prev != "":
		prevPage, err := pageForURL(p.Prev)
		if err != nil {
			return 0, err
		}
		return prevPage + 1, nil
	}
	return 0, nil
}

func (p *Pages) nextPageToken() (string, error) {
	if p == nil || p.Next == "" {
		return "", nil
	}
	return pageTokenFromURL(p.Next)
}

func (p *Pages) prevPageToken() (string, error) {
	if p == nil || p.Prev == "" {
		return "", nil
	}
	return pageTokenFromURL(p.Prev)
}

func (p *Pages) isLast() bool {
	return p.Next == ""
}

func pageForURL(urlText string) (int, error) {
	u, err := url.ParseRequestURI(urlText)
	if err != nil {
		return 0, err
	}
	page, err := strconv.Atoi(u.Query().Get("page"))
	if err != nil {
		return 0, err
	}
	return page, nil
}

func pageTokenFromURL(urlText string) (string, error) {
	u, err := url.ParseRequestURI(urlText)
	if err != nil {
		return "", err
	}
	return u.Query().Get("page_token"), nil
}

func addOptions(s string, opt interface{}) (string, error) {
	v := reflect.ValueOf(opt)
	if v.Kind() == reflect.Ptr && v.IsNil() {
		return s, nil
	}

	origURL, err := url.Parse(s)
	if err != nil {
		return s, err
	}

	origValues := origURL.Query()
	newValues, err := query.Values(opt)
	if err != nil {
		return s, err
	}
	for k, vals := range newValues {
		origValues[k] = vals
	}
	origURL.RawQuery = origValues.Encode()
	return origURL.String(), nil
}

// setQueryParam adds or replaces a single query parameter on a relative URL path.
func setQueryParam(path, key, value string) (string, error) {
	u, err := url.Parse(path)
	if err != nil {
		return path, err
	}
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// setQueryParamList adds or replaces a repeated query parameter on a relative URL path.
func setQueryParamList(path, key string, values []string) (string, error) {
	u, err := url.Parse(path)
	if err != nil {
		return path, err
	}
	q := u.Query()
	q.Del(key)
	for _, v := range values {
		q.Add(key, v)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
