package user

import (
	"net/http"
	"strconv"
	"time"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/web"
)

type ProfileView struct {
	User   auth.User
	Joined string
}

type UserRow struct {
	ListedUser
	You         bool
	PausedUntil string
}

type UsersView struct {
	Rows           []UserRow
	Query, Role    string
	Total          int
	Previous, Next string
}

func (s *Service) RegisterPages(m *http.ServeMux, renderer *web.Renderer) {
	m.Handle("GET /profile", s.Auth.Page(httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		viewer := auth.Current(r.Context())
		u, err := s.Profile(r.Context(), viewer.ID)
		if err != nil {
			return err
		}
		renderer.Render(w, http.StatusOK, "profile", web.Page{
			Title:  "Profile",
			Active: "profile",
			Viewer: &web.Viewer{Name: u.Name, Role: u.Role},
			Data:   ProfileView{User: u, Joined: u.Created.Format("2 Jan 2006")},
		})
		return nil
	})))

	m.Handle("GET /admin/users", s.Auth.AdminPage(httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		viewer := auth.Current(r.Context())
		page, err := httpx.Page(r)
		if err != nil {
			return err
		}
		q := r.URL.Query()
		result, err := s.List(r.Context(), q.Get("q"), q.Get("role"), page)
		if err != nil {
			return err
		}

		view := UsersView{Query: q.Get("q"), Role: q.Get("role"), Total: result.Total}
		now := time.Now()
		for _, it := range result.Items {
			row := UserRow{ListedUser: it, You: it.ID == viewer.ID}
			if it.Blocked != nil && it.Blocked.After(now) {
				row.PausedUntil = it.Blocked.Format("2 Jan")
			}
			view.Rows = append(view.Rows, row)
		}
		link := func(n int) string {
			v := r.URL.Query()
			v.Set("page", strconv.Itoa(n))
			return "?" + v.Encode()
		}
		if page > 1 {
			view.Previous = link(page - 1)
		}
		if page*perPage < result.Total {
			view.Next = link(page + 1)
		}

		renderer.Render(w, http.StatusOK, "admin_users", web.Page{
			Title:  "Users",
			Active: "admin",
			Viewer: &web.Viewer{Name: viewer.Name, Role: viewer.Role},
			Data:   view,
		})
		return nil
	})))
}
