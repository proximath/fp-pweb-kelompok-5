package books

import (
	"context"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/gramedia"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"net/http"
	"strings"
)

type Searcher interface {
	Search(context.Context, string, int, bool) ([]gramedia.Product, error)
}

func (s *Service) lookup(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if !httpx.Text(q, 2, 100) {
		msg := "Type at least 2 characters."
		if !httpx.Text(q, 0, 100) {
			msg = "Use at most 100 characters."
		}
		return httpx.Field("q", msg)
	}
	out := []map[string]any{}
	ok := false
	if s.Store != nil {
		items, e := s.Store.Search(r.Context(), q, 5, false)
		if e == nil {
			ok = true
			for _, p := range items {
				out = append(out, map[string]any{"title": p.Title, "author": p.Author, "isbn": p.ISBN, "cover_url": p.Image, "format": p.Format, "gramedia_url": p.URL})
			}
		}
	}
	httpx.JSON(w, 200, map[string]any{"available": ok, "results": out})
	return nil
}
func (s *Service) listing(w http.ResponseWriter, r *http.Request) error {
	id, e := httpx.ID(r.PathValue("id"))
	if e != nil {
		return e
	}
	d, e := s.book(r.Context(), id)
	if e != nil {
		return e
	}
	out := map[string]any{"available": false}
	if s.Store != nil && len(d.Authors) > 0 {
		author := d.Authors[0].Name
		items, err := s.Store.Search(r.Context(), d.Title+" "+author, 10, false)
		if err == nil {
			for _, p := range items {
				if p.URL == "" || !strings.EqualFold(strings.TrimSpace(p.Author), strings.TrimSpace(author)) || !strings.Contains(strings.ToLower(p.Title), strings.ToLower(d.Title)) {
					continue
				}
				if len(out) > 1 && !p.InStock {
					continue
				}
				out = map[string]any{"available": true, "title": p.Title, "price": p.Price.Current, "original_price": p.Price.Original, "currency": p.Price.Currency, "discount_percent": p.Price.Discount, "in_stock": p.InStock, "gramedia_url": p.URL}
				if p.InStock {
					break
				}
			}
		}
	}
	httpx.JSON(w, 200, out)
	return nil
}
