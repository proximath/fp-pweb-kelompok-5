package gramedia

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Product struct {
	Title   string  `json:"title"`
	Author  string  `json:"author"`
	ISBN    *string `json:"isbn"`
	Image   *string `json:"image"`
	URL     string  `json:"url"`
	Format  string  `json:"format"`
	InStock bool    `json:"in_stock"`
	Price   struct {
		Current  int    `json:"current"`
		Original int    `json:"original"`
		Discount int    `json:"discount_percent"`
		Currency string `json:"currency"`
	} `json:"price"`
}
type Client struct {
	base string
	http *http.Client
}

func New() *Client {
	return &Client{"https://www.gramedia.com/ai", &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (c *Client) Search(ctx context.Context, q string, size int, inStock bool) ([]Product, error) {
	params := url.Values{"q": {q}}
	if inStock {
		params.Set("in_stock", "true")
	}
	return c.fetch(ctx, "/search", params, size)
}
func (c *Client) BestSellers(ctx context.Context, size int) ([]Product, error) {
	return c.fetch(ctx, "/best-sellers", url.Values{"type": {"book"}, "in_stock": {"true"}}, size)
}
func trim(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	return string(r[:min(n, len(r))])
}
func safe(s, prefix string) bool {
	u, e := url.Parse(s)
	return e == nil && len(s) <= 500 && strings.HasPrefix(s, prefix) && !strings.ContainsAny(u.Path, "\\\r\n") && !strings.Contains(u.Path, "/../")
}

var unavailable = errors.New("Gramedia unavailable")

func (c *Client) fetch(ctx context.Context, path string, v url.Values, size int) ([]Product, error) {
	if size < 1 || size > 50 {
		return nil, unavailable
	}
	v.Set("size", strconv.Itoa(size))
	r, e := http.NewRequestWithContext(ctx, "GET", c.base+path+"?"+v.Encode(), nil)
	if e != nil {
		return nil, e
	}
	r.Header.Set("User-Agent", "Libra")
	res, e := c.http.Do(r)
	if e != nil {
		return nil, unavailable
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, unavailable
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	var data struct {
		Results []Product `json:"results"`
	}
	if e != nil || len(b) > 1<<20 || json.Unmarshal(b, &data) != nil || data.Results == nil {
		return nil, unavailable
	}
	items := data.Results[:min(len(data.Results), size)]
	for i := range items {
		p := &items[i]
		p.Title = trim(p.Title, 255)
		p.Author = trim(p.Author, 150)
		p.Format = trim(p.Format, 50)
		p.Price.Currency = trim(p.Price.Currency, 3)
		if p.Title == "" {
			return nil, unavailable
		}
		if !safe(p.URL, "https://www.gramedia.com/products/") {
			p.URL = ""
		}
		if p.Image != nil && !safe(*p.Image, "https://cdn.gramedia.com/") {
			p.Image = nil
		}
		if p.ISBN != nil {
			v := trim(*p.ISBN, 20)
			if v == "" {
				p.ISBN = nil
			} else {
				p.ISBN = &v
			}
		}
	}
	return items, nil
}
