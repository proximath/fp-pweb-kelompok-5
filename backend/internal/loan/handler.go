package loan

import (
	"net/http"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
)

func (s *Service) RegisterRoutes(m *http.ServeMux) {
	m.Handle("POST /api/loans", s.Auth.Login(httpx.Handler(s.borrow)))
	m.Handle("POST /api/loans/{id}/return", s.Auth.Login(httpx.Handler(s.giveBack)))
	m.Handle("GET /api/loans/me", s.Auth.Login(httpx.Handler(s.mine)))
	m.Handle("GET /api/loans", s.Auth.Admin(httpx.Handler(s.list)))
}

func (s *Service) borrow(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		BookID uint64 `json:"book_id"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if in.BookID == 0 {
		return httpx.Field("book_id", "Choose a book.")
	}
	l, err := s.Borrow(r.Context(), auth.Current(r.Context()).ID, in.BookID)
	if err != nil {
		return err
	}
	httpx.Location(w, "loans", l.ID)
	httpx.JSON(w, http.StatusCreated, l)
	return nil
}

func (s *Service) giveBack(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ID(r.PathValue("id"))
	if err != nil {
		return err
	}
	if err := httpx.Decode(w, r, nil); err != nil {
		return err
	}
	result, err := s.Return(r.Context(), auth.Current(r.Context()), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, result)
	return nil
}

func (s *Service) mine(w http.ResponseWriter, r *http.Request) error {
	items, err := s.Mine(r.Context(), auth.Current(r.Context()).ID, r.URL.Query().Get("status"))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string][]Loan{"items": items})
	return nil
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.Page(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	result, err := s.List(r.Context(), q.Get("status"), q.Get("overdue"), q.Get("q"), page)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, result)
	return nil
}
