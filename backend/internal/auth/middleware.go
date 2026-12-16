package auth

import (
	"context"
	"crypto/subtle"
	"github.com/golang-jwt/jwt/v5"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"net/http"
	"net/url"
	"strings"
)

type key struct{}

func Current(ctx context.Context) User { u, _ := ctx.Value(key{}).(User); return u }
func LocalNext(path string) string {
	u, e := url.ParseRequestURI(path)
	if e != nil || !strings.HasPrefix(path, "/") || u.Host != "" || strings.HasPrefix(u.Path, "//") || strings.ContainsAny(u.Path, "\\\r\n") {
		return "/books"
	}
	return path
}
func csrf(r *http.Request) error {
	if r.Method == "GET" || r.Method == "HEAD" {
		return nil
	}
	v := cookie(r, "csrf_token")
	if v == "" || subtle.ConstantTimeCompare([]byte(v), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
		return httpx.Err(403, "Invalid CSRF token.")
	}
	return nil
}
func (s *Service) guard(h http.Handler, admin, page bool) http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		if e := csrf(r); e != nil {
			return e
		}
		var c claims
		_, e := jwt.ParseWithClaims(cookie(r, "access_token"), &c, func(*jwt.Token) (any, error) { return s.secret, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
		var u User
		if e == nil {
			u, e = user(r.Context(), s.db, c.ID)
		} else if page {
			u, e = s.rotate(w, r)
		} else {
			e = unauthorized
		}
		if e == unauthorized && page {
			http.Redirect(w, r, "/login?next="+url.QueryEscape(LocalNext(r.URL.RequestURI())), 302)
			return nil
		}
		if e != nil {
			return e
		}
		if admin && u.Role != "admin" {
			return httpx.Err(403, "Only administrators can do that.")
		}
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), key{}, u)))
		return nil
	})
}
func (s *Service) Login(h http.Handler) http.Handler     { return s.guard(h, false, false) }
func (s *Service) Admin(h http.Handler) http.Handler     { return s.guard(h, true, false) }
func (s *Service) Page(h http.Handler) http.Handler      { return s.guard(h, false, true) }
func (s *Service) AdminPage(h http.Handler) http.Handler { return s.guard(h, true, true) }
