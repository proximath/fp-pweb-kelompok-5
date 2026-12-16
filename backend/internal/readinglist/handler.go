package readinglist

import (
	"net/http"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
)

func (s *Service) RegisterRoutes(m *http.ServeMux) {
	m.Handle("GET /api/reading-list", s.Auth.Login(httpx.Handler(s.list)))
	m.Handle("GET /api/reading-list/recommendations", s.Auth.Login(httpx.Handler(s.recommendations)))
	m.Handle("POST /api/reading-list", s.Auth.Login(httpx.Handler(s.add)))
	m.Handle("PATCH /api/reading-list/{bookId}", s.Auth.Login(httpx.Handler(s.update)))
	m.Handle("DELETE /api/reading-list/{bookId}", s.Auth.Login(httpx.Handler(s.remove)))
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	result, err := s.List(r.Context(), auth.Current(r.Context()).ID, r.URL.Query().Get("status"))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, result)
	return nil
}

func (s *Service) add(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		BookID uint64 `json:"book_id"`
		Status string `json:"status"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	item, err := s.Add(r.Context(), auth.Current(r.Context()).ID, in.BookID, in.Status)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, item)
	return nil
}

func (s *Service) update(w http.ResponseWriter, r *http.Request) error {
	bookID, err := httpx.ID(r.PathValue("bookId"))
	if err != nil {
		return err
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	item, err := s.Update(r.Context(), auth.Current(r.Context()).ID, bookID, in.Status)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, item)
	return nil
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request) error {
	bookID, err := httpx.ID(r.PathValue("bookId"))
	if err != nil {
		return err
	}
	if err := httpx.Decode(w, r, nil); err != nil {
		return err
	}
	if err := s.Remove(r.Context(), auth.Current(r.Context()).ID, bookID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
