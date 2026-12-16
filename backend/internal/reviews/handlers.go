package reviews

import (
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *Service) RegisterRoutes(m *http.ServeMux) {
	for _, route := range []string{"GET /api/books/{id}/reviews", "POST /api/books/{id}/reviews", "PUT /api/reviews/{id}", "DELETE /api/reviews/{id}"} {
		m.Handle(route, s.Auth.Login(httpx.Handler(s.handle)))
	}
}
func (s *Service) handle(w http.ResponseWriter, r *http.Request) error {
	id, e := httpx.ID(r.PathValue("id"))
	if e != nil {
		return e
	}
	ctx := r.Context()
	uid := auth.Current(ctx).ID
	if r.Method == "GET" || r.Method == "HEAD" {
		page, e := httpx.Page(r)
		if e != nil {
			return e
		}
		p, e := s.List(ctx, id, uid, page)
		if e != nil {
			return e
		}
		httpx.JSON(w, 200, p)
		return nil
	}
	var in input
	remove := r.Method == "DELETE"
	if remove {
		if e = httpx.Decode(w, r, nil); e != nil {
			return e
		}
	} else {
		if e = httpx.Decode(w, r, &in); e != nil {
			return e
		}
		in.Body = strings.TrimSpace(in.Body)
		if !httpx.Text(in.Body, 1, 2000) {
			return httpx.Field("body", "Use 1 to 2000 characters.")
		}
		if in.Rating < 1 || in.Rating > 5 {
			return httpx.Field("rating", "Choose a rating from 1 to 5.")
		}
	}
	if r.Method == "POST" {
		if _, e = s.limit.Take(w, strconv.FormatUint(uid, 10), 5, 10*time.Minute); e != nil {
			return e
		}
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	status := 200
	if r.Method == "POST" {
		status = 201
		id, e = create(ctx, tx, id, uid, in)
	} else {
		e = change(ctx, tx, id, in, remove, httpx.IP(r))
	}
	if e != nil {
		return e
	}
	var v Review
	if remove {
		status = 204
	} else {
		v, e = scan(tx.QueryRowContext(ctx, selection+"WHERE r.id=?", uid, id))
		if e != nil {
			return e
		}
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	httpx.JSON(w, status, v)
	return nil
}
