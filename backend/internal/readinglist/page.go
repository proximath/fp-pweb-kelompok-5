package readinglist

import (
	"net/http"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/web"
)

type Tab struct {
	Status string
	Label  string
	Count  int
	Active bool
}

type StatusOption struct {
	Value string
	Label string
}

type PageView struct {
	Status  string
	Label   string
	Items   []Item
	Tabs    []Tab
	Options []StatusOption
}

var options = []StatusOption{
	{"want_to_read", "Want to read"},
	{"reading", "Reading"},
	{"read", "Read"},
}

func (s *Service) RegisterPages(m *http.ServeMux, renderer *web.Renderer) {
	m.Handle("GET /reading-list", s.Auth.Page(httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		viewer := auth.Current(r.Context())
		status := r.URL.Query().Get("status")
		if status == "" {
			status = "want_to_read"
		}
		list, err := s.List(r.Context(), viewer.ID, status)
		if err != nil {
			return err
		}
		renderer.Render(w, http.StatusOK, "reading_list", web.Page{
			Title:  "Reading list",
			Active: "reading-list",
			Viewer: &web.Viewer{Name: viewer.Name, Role: viewer.Role},
			Data:   pageView(status, list),
		})
		return nil
	})))
}

func pageView(status string, list List) PageView {
	counts := map[string]int{"want_to_read": list.Counts.WantToRead, "reading": list.Counts.Reading, "read": list.Counts.Read}
	v := PageView{Status: status, Items: list.Items, Options: options}
	for _, o := range options {
		v.Tabs = append(v.Tabs, Tab{Status: o.Value, Label: o.Label, Count: counts[o.Value], Active: o.Value == status})
		if o.Value == status {
			v.Label = o.Label
		}
	}
	return v
}
