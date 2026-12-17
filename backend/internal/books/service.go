package books

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"net/http"
)

type Service struct {
	DB                         *sql.DB
	Auth                       *auth.Service
	Store                      Searcher
	HasReviews, HasReadingList bool
	Borrow                     func(context.Context, uint64, uint64) (*BorrowCheck, error)
}
type Name struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}
type Summary struct {
	ListISBN   *string `json:"-"`
	ID         uint64  `json:"id"`
	Title      string  `json:"title"`
	Authors    []Name  `json:"authors"`
	Categories []Name  `json:"categories"`
	Cover      *string `json:"cover_url"`
	Total      int     `json:"stock_total"`
	Available  int     `json:"stock_available"`
}
type Metadata struct {
	ISBN      *string `json:"isbn"`
	Publisher *string `json:"publisher"`
	Year      *int    `json:"published_year"`
	Synopsis  *string `json:"synopsis"`
	Pages     *int    `json:"pages"`
	Language  *string `json:"language"`
	Shelf     *string `json:"shelf_location"`
}
type Detail struct {
	Summary
	Metadata
	Rating struct {
		Average *float64 `json:"average"`
		Count   int      `json:"count"`
	} `json:"rating"`
	Me Member `json:"me"`
}
type Member struct {
	Loan     *uint64      `json:"active_loan_id"`
	Borrowed bool         `json:"has_borrowed"`
	Review   *uint64      `json:"review_id"`
	Status   *string      `json:"reading_list_status"`
	Check    *BorrowCheck `json:"borrow_check"`
}
type BorrowCheck struct {
	Allowed bool    `json:"allowed"`
	Reason  *string `json:"reason"`
	Due     *string `json:"due_date"`
}
type Page struct {
	Items   []Summary `json:"items"`
	Page    int       `json:"page"`
	PerPage int       `json:"per_page"`
	Total   int       `json:"total"`
}

var missing = httpx.Err(404, "Book not found.")

func duplicate(err error) bool {
	var e *mysql.MySQLError
	return errors.As(err, &e) && e.Number == 1062
}
func (s *Service) save(ctx context.Context, id uint64, in input) (uint64, error) {
	if e := in.validate(); e != nil {
		return 0, e
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	out := 0
	if id != 0 {
		out, e = outstanding(ctx, tx, id)
		if e != nil {
			return 0, e
		}
		if in.Total < out {
			return 0, httpx.Err(409, fmt.Sprintf("%d copies are on loan, so the total can't be lower than %d.", out, out))
		}
	}
	for _, rel := range relations {
		ids := rel.ids(in)
		for _, n := range ids {
			var found uint64
			e = tx.QueryRowContext(ctx, "SELECT id FROM "+rel.table+" WHERE id=? LOCK IN SHARE MODE", n).Scan(&found)
			if e == sql.ErrNoRows {
				return 0, httpx.Field(rel.key+"_ids", "Choose an existing "+rel.key+".")
			}
			if e != nil {
				return 0, e
			}
		}
	}
	const values = `title=?,isbn=?,publisher=?,published_year=?,synopsis=?,cover_url=?,pages=?,language=?,shelf_location=?,stock_total=?,stock_available=?`
	args := []any{in.Title, in.ISBN, in.Publisher, in.Year, in.Synopsis, in.Cover, in.Pages, in.Language, in.Shelf, in.Total, in.Total - out}
	if id == 0 {
		var result sql.Result
		result, e = tx.ExecContext(ctx, "INSERT INTO books SET "+values, args...)
		if e == nil {
			var n int64
			n, e = result.LastInsertId()
			id = uint64(n)
		}
	} else {
		_, e = tx.ExecContext(ctx, "UPDATE books SET "+values+" WHERE id=?", append(args, id)...)
	}
	if duplicate(e) {
		return 0, httpx.Err(409, "A book with this ISBN already exists.")
	}
	if e != nil {
		return 0, e
	}
	for _, rel := range relations {
		if _, e = tx.ExecContext(ctx, "DELETE FROM book_"+rel.table+" WHERE book_id=?", id); e != nil {
			return 0, e
		}
		for _, n := range rel.ids(in) {
			if _, e = tx.ExecContext(ctx, "INSERT INTO book_"+rel.table+"(book_id,"+rel.key+"_id) VALUES(?,?)", id, n); e != nil {
				return 0, e
			}
		}
	}
	return id, tx.Commit()
}

// Borrow/return and admin writes must serialize on the same row.
func outstanding(ctx context.Context, tx *sql.Tx, id uint64) (int, error) {
	var out int
	e := tx.QueryRowContext(ctx, "SELECT stock_total-stock_available FROM books WHERE id=? AND deleted_at IS NULL FOR UPDATE", id).Scan(&out)
	if e == sql.ErrNoRows {
		return 0, missing
	}
	return out, e
}
func (s *Service) remove(w http.ResponseWriter, r *http.Request) error {
	id, e := httpx.ID(r.PathValue("id"))
	if e != nil {
		return e
	}
	if e = httpx.Decode(w, r, nil); e != nil {
		return e
	}
	ctx := r.Context()
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	n, e := outstanding(ctx, tx, id)
	if e != nil {
		return e
	}
	if n > 0 {
		return httpx.Err(409, fmt.Sprintf("%d copies are still on loan. You can delete it after they are returned.", n))
	}
	if _, e = tx.ExecContext(ctx, "UPDATE books SET deleted_at=NOW() WHERE id=?", id); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO audit_logs(user_id,action,entity,entity_id,ip) VALUES(?,'delete','book',?,?)`, auth.Current(ctx).ID, id, httpx.IP(r)); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	w.WriteHeader(204)
	return nil
}
