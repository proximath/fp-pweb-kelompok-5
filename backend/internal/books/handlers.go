package books

import (
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"net/http"
	"strings"
)

func (s *Service) RegisterRoutes(m *http.ServeMux) {
	m.Handle("GET /api/books/lookup", s.Auth.Admin(httpx.Handler(s.lookup)))
	m.Handle("GET /api/books/{id}/store-listing", s.Auth.Login(httpx.Handler(s.listing)))
	m.Handle("GET /api/books", s.Auth.Login(httpx.Handler(s.list)))
	m.Handle("GET /api/books/{id}", s.Auth.Login(httpx.Handler(s.detail)))
	m.Handle("POST /api/books", s.Auth.Admin(httpx.Handler(s.write)))
	m.Handle("PUT /api/books/{id}", s.Auth.Admin(httpx.Handler(s.write)))
	m.Handle("DELETE /api/books/{id}", s.Auth.Admin(httpx.Handler(s.remove)))
	for _, rel := range relations {
		m.Handle("GET /api/"+rel.table, s.Auth.Login(httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			q := strings.TrimSpace(r.URL.Query().Get("q"))
			if !httpx.Text(q, 0, 100) {
				return httpx.Field("q", "Use at most 100 characters.")
			}
			names, e := s.names(r.Context(), rel, q)
			if e != nil {
				return e
			}
			httpx.JSON(w, 200, names)
			return nil
		})))
		m.Handle("POST /api/"+rel.table, s.Auth.Admin(httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			var in struct{ Name string }
			if e := httpx.Decode(w, r, &in); e != nil {
				return e
			}
			in.Name = strings.TrimSpace(in.Name)
			if !httpx.Text(in.Name, 1, rel.max) {
				return httpx.Field("name", "Enter a valid name.")
			}
			res, e := s.DB.ExecContext(r.Context(), "INSERT INTO "+rel.table+"(name) VALUES(?)", in.Name)
			if duplicate(e) {
				return httpx.Err(409, "This category already exists.")
			}
			if e != nil {
				return e
			}
			id, e := res.LastInsertId()
			if e != nil {
				return e
			}
			httpx.JSON(w, 201, Name{uint64(id), in.Name})
			return nil
		})))
	}
}
func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	f, e := filter(r)
	if e != nil {
		return e
	}
	p, e := s.List(r.Context(), f)
	if e != nil {
		return e
	}
	httpx.JSON(w, 200, p)
	return nil
}
func (s *Service) detail(w http.ResponseWriter, r *http.Request) error {
	id, e := httpx.ID(r.PathValue("id"))
	if e != nil {
		return e
	}
	d, e := s.Detail(r.Context(), id, auth.Current(r.Context()).ID)
	if e != nil {
		return e
	}
	httpx.JSON(w, 200, d)
	return nil
}
func (s *Service) write(w http.ResponseWriter, r *http.Request) error {
	var id uint64
	var e error
	var in input
	if r.Method == "PUT" {
		id, e = httpx.ID(r.PathValue("id"))
		if e != nil {
			return e
		}
	}
	if e = httpx.Decode(w, r, &in); e != nil {
		return e
	}
	id, e = s.save(r.Context(), id, in)
	if e != nil {
		return e
	}
	d, e := s.Detail(r.Context(), id, auth.Current(r.Context()).ID)
	if e != nil {
		return e
	}
	status := 200
	if r.Method == "POST" {
		status = 201
		httpx.Location(w, "books", id)
	}
	httpx.JSON(w, status, d)
	return nil
}
