package books

import (
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/reviews"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/web"
	"net/http"
	"slices"
	"strconv"
)

type View struct {
	User                auth.User
	Book                Detail
	Books               Page
	Reviews             reviews.Page
	ReviewsReady        bool
	Authors, Categories []Name
	Filter              Filter
	Previous, Next      string
	Form                bool
	First, Last         int
	Pages               []pageLink
}

type pageLink struct {
	Label, URL string
	Current    bool
}

func (v View) Average() float64 {
	if v.Book.Rating.Average == nil {
		return 0
	}
	return *v.Book.Rating.Average
}
func (v View) SelectedAuthor(id uint64) bool   { return contains(v.Book.Authors, id) }
func (v View) SelectedCategory(id uint64) bool { return contains(v.Book.Categories, id) }
func contains(items []Name, id uint64) bool {
	return slices.ContainsFunc(items, func(n Name) bool { return n.ID == id })
}
func (v *View) paginate(r *http.Request, page, total int) {
	link := func(n int) string { q := r.URL.Query(); q.Set("page", strconv.Itoa(n)); return "?" + q.Encode() }
	size := v.Books.PerPage
	if size == 0 {
		size = v.Reviews.PerPage
	}
	if size <= 0 {
		return
	}
	last := (total + size - 1) / size
	if page > 1 {
		v.Previous = link(max(1, min(page-1, last)))
	}
	if page < last {
		v.Next = link(page + 1)
	}
	if v.Books.PerPage == 0 || page > last {
		return
	}
	v.First = (page-1)*size + 1
	v.Last = min(total, page*size)
	// Keep the first and last pages visible even for large result sets.
	start := max(1, min(page-1, last-2))
	end := min(last, start+2)
	for i := 1; i <= last; i++ {
		if i == 2 && start > 3 {
			v.Pages = append(v.Pages, pageLink{Label: "…"})
			i = start
		} else if i == end+1 && last > end+2 {
			v.Pages = append(v.Pages, pageLink{Label: "…"})
			i = last
		}
		v.Pages = append(v.Pages, pageLink{Label: strconv.Itoa(i), URL: link(i), Current: i == page})
	}
}
func (s *Service) RegisterPages(m *http.ServeMux, renderer *web.Renderer, ratings *reviews.Service) {
	for _, route := range []struct {
		path, name, title string
		admin             bool
	}{
		{"/{$}", "catalog", "Book catalog", false},
		{"/books", "catalog", "Book catalog", false},
		{"/admin/books", "admin_books", "Manage books", true},
		{"/books/{id}", "book", "Book details", false},
		{"/admin/books/new", "book_form", "Add book", true},
		{"/admin/books/{id}/edit", "book_form", "Edit book", true},
	} {
		guard := s.Auth.Page
		active := "catalog"
		if route.admin {
			guard = s.Auth.AdminPage
			active = "admin"
		}
		m.Handle("GET "+route.path, guard(httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			ctx := r.Context()
			v := View{User: auth.Current(ctx), ReviewsReady: s.HasReviews}
			page := web.Page{Title: route.title, Active: active, Viewer: &web.Viewer{Name: v.User.Name, Role: v.User.Role}}
			var e error
			if raw := r.PathValue("id"); raw != "" {
				id, e := httpx.ID(raw)
				if e != nil {
					return e
				}
				v.Book, e = s.Detail(ctx, id, v.User.ID)
				if e == missing {
					page.Title = "Not found"
					renderer.Render(w, http.StatusNotFound, "not_found", page)
					return nil
				}
				if e != nil {
					return e
				}
			}
			if route.name != "book" {
				v.Categories, e = s.names(ctx, relations[1], "")
				if e != nil {
					return e
				}
			}
			switch route.name {
			case "book_form":
				v.Form = true
				v.Authors, e = s.names(ctx, relations[0], "")
				if e != nil {
					return e
				}
				for _, a := range v.Book.Authors {
					if !contains(v.Authors, a.ID) {
						v.Authors = append(v.Authors, a)
					}
				}
				v.Books, e = s.List(ctx, Filter{Page: 1})
				if e != nil {
					return e
				}
				v.paginate(r, v.Books.Page, v.Books.Total)
			case "catalog", "admin_books":
				v.Filter, e = filter(r)
				if e != nil {
					return e
				}
				v.Books, e = s.List(ctx, v.Filter)
				if e != nil {
					return e
				}
				v.paginate(r, v.Books.Page, v.Books.Total)
			case "book":
				page.Title = v.Book.Title
				if s.HasReviews {
					n, e := httpx.Page(r)
					if e != nil {
						return e
					}
					v.Reviews, e = ratings.List(ctx, v.Book.ID, v.User.ID, n)
					if e != nil {
						return e
					}
					v.paginate(r, n, v.Reviews.Total)
				}
			}
			page.Data = v
			renderer.Render(w, http.StatusOK, route.name, page)
			return nil
		})))
	}
}
