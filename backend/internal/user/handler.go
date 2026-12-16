package user

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
)

func (s *Service) RegisterRoutes(m *http.ServeMux) {
	m.Handle("GET /api/me", s.Auth.Login(httpx.Handler(s.getMe)))
	m.Handle("PUT /api/me", s.Auth.Login(httpx.Handler(s.putMe)))
	m.Handle("PUT /api/me/password", s.Auth.Login(httpx.Handler(s.putPassword)))
	m.Handle("GET /api/users", s.Auth.Admin(httpx.Handler(s.listUsers)))
	m.Handle("PATCH /api/users/{id}", s.Auth.Admin(httpx.Handler(s.patchUser)))
}

func (s *Service) getMe(w http.ResponseWriter, r *http.Request) error {
	u, err := s.Profile(r.Context(), auth.Current(r.Context()).ID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, u)
	return nil
}

func (s *Service) putMe(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	u, err := s.UpdateProfile(r.Context(), auth.Current(r.Context()).ID, in.Name, in.Email)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, u)
	return nil
}

func (s *Service) putPassword(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	id := auth.Current(r.Context()).ID
	if err := s.ChangePassword(r.Context(), id, in.CurrentPassword, in.NewPassword, sessionHash(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusNoContent, nil)
	return nil
}

func (s *Service) listUsers(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.Page(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	result, err := s.List(r.Context(), q.Get("q"), q.Get("role"), page)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, result)
	return nil
}

func (s *Service) patchUser(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ID(r.PathValue("id"))
	if err != nil {
		return err
	}
	var in Change
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	u, err := s.Update(r.Context(), auth.Current(r.Context()), id, in, httpx.IP(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, u)
	return nil
}

func sessionHash(r *http.Request) string {
	c, err := r.Cookie("refresh_token")
	if err != nil || c.Value == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(c.Value))
	return hex.EncodeToString(sum[:])
}
