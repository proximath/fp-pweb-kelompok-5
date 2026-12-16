package user

import (
	"net/http"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/web"
)

type ProfileView struct {
	User   auth.User
	Joined string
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

}
