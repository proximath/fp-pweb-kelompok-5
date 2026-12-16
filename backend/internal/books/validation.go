package books

import (
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type input struct {
	Metadata
	Title      string   `json:"title"`
	Cover      *string  `json:"cover_url"`
	Total      int      `json:"stock_total"`
	Authors    []uint64 `json:"author_ids"`
	Categories []uint64 `json:"category_ids"`
}

func validISBN(s string) bool {
	if len(s) != 10 && len(s) != 13 {
		return false
	}
	sum := 0
	for i, c := range s {
		if c < '0' || c > '9' {
			return false
		}
		weight := 10 - i
		if len(s) == 13 {
			weight = 1 + 2*(i%2)
		}
		sum += weight * int(c-'0')
	}
	if len(s) == 10 {
		return sum%11 == 0
	}
	return sum%10 == 0
}
func (in *input) validate() error {
	f := map[string]string{}
	in.Title = strings.TrimSpace(in.Title)
	if !httpx.Text(in.Title, 1, 255) {
		f["title"] = "Use 1 to 255 characters."
	}
	for _, item := range []struct {
		v     **string
		key   string
		limit int
	}{
		{&in.ISBN, "isbn", 32}, {&in.Publisher, "publisher", 150}, {&in.Synopsis, "synopsis", 5000}, {&in.Cover, "cover_url", 500}, {&in.Language, "language", 30}, {&in.Shelf, "shelf_location", 50},
	} {
		if *item.v == nil {
			continue
		}
		v := strings.TrimSpace(**item.v)
		if v == "" {
			*item.v = nil
			continue
		}
		if !httpx.Text(v, 1, item.limit) {
			f[item.key] = "Shorten this value."
		}
		*item.v = &v
	}
	if in.ISBN != nil {
		v := strings.NewReplacer("-", "", " ", "").Replace(*in.ISBN)
		if !validISBN(v) {
			f["isbn"] = "Enter a valid 10 or 13 digit ISBN."
		}
		in.ISBN = &v
	}
	if in.Cover != nil {
		u, e := url.Parse(*in.Cover)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			f["cover_url"] = "Enter an HTTPS URL."
		}
	}
	if in.Year != nil && (*in.Year < 1000 || *in.Year > time.Now().Year()) {
		f["published_year"] = "Enter a year between 1000 and this year."
	}
	if in.Pages != nil && (*in.Pages < 1 || *in.Pages > 65535) {
		f["pages"] = "Use 1 to 65535 pages."
	}
	if in.Total < 1 || in.Total > 999 {
		f["stock_total"] = "Use 1 to 999 copies."
	}
	if len(in.Authors) < 1 || len(in.Authors) > 10 {
		f["author_ids"] = "Choose 1 to 10 authors."
	}
	if len(in.Categories) > 5 {
		f["category_ids"] = "Choose at most 5 categories."
	}
	for _, rel := range relations {
		seen := map[uint64]bool{}
		for _, v := range rel.ids(*in) {
			if v == 0 || seen[v] {
				f[rel.key+"_ids"] = "Choose distinct valid entries."
			}
			seen[v] = true
		}
	}
	if len(f) > 0 {
		return httpx.Invalid(f)
	}
	return nil
}

type Filter struct {
	Q, Sort   string
	Category  uint64
	Available bool
	Page      int
}

func filter(r *http.Request) (Filter, error) {
	q := r.URL.Query()
	f := Filter{Q: strings.TrimSpace(q.Get("q")), Sort: q.Get("sort"), Available: q.Get("available") == "true"}
	if !httpx.Text(f.Q, 0, 100) {
		return f, httpx.Field("q", "Use at most 100 characters.")
	}
	if f.Sort != "" && f.Sort != "title" && f.Sort != "newest" {
		return f, httpx.Field("sort", "Choose title or newest.")
	}
	if v := q.Get("available"); v != "" && v != "true" && v != "false" {
		return f, httpx.Field("available", "Use true or false.")
	}
	var e error
	if v := q.Get("category"); v != "" {
		f.Category, e = httpx.ID(v)
		if e != nil {
			return f, e
		}
	}
	f.Page, e = httpx.Page(r)
	return f, e
}
