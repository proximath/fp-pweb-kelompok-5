package reviews

import (
	"context"
	"database/sql"
	"errors"
	"github.com/go-sql-driver/mysql"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"time"
)

type Service struct {
	DB    *sql.DB
	Auth  *auth.Service
	limit httpx.Limit
}
type Review struct {
	ID   uint64 `json:"id"`
	Book uint64 `json:"book_id"`
	User struct {
		ID   uint64 `json:"id"`
		Name string `json:"name"`
	} `json:"user"`
	Rating  int       `json:"rating"`
	Body    string    `json:"body"`
	Created time.Time `json:"created_at"`
	Updated time.Time `json:"updated_at"`
	Mine    bool      `json:"mine"`
}
type Page struct {
	Items   []Review `json:"items"`
	Page    int      `json:"page"`
	PerPage int      `json:"per_page"`
	Total   int      `json:"total"`
}

const selection = `SELECT r.id,r.book_id,u.id,u.name,r.rating,r.body,r.created_at,r.updated_at,r.user_id=? FROM reviews r JOIN users u ON r.user_id=u.id `

type scanner interface{ Scan(...any) error }

func scan(row scanner) (Review, error) {
	var v Review
	e := row.Scan(&v.ID, &v.Book, &v.User.ID, &v.User.Name, &v.Rating, &v.Body, &v.Created, &v.Updated, &v.Mine)
	return v, e
}

var noBook = httpx.Err(404, "Book not found.")

func (s *Service) List(ctx context.Context, book, uid uint64, page int) (Page, error) {
	p := Page{[]Review{}, page, 10, 0}
	e := s.DB.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM reviews WHERE book_id=b.id) FROM books b WHERE b.id=? AND b.deleted_at IS NULL`, book).Scan(&p.Total)
	if e == sql.ErrNoRows {
		return p, noBook
	}
	if e != nil {
		return p, e
	}
	rows, e := s.DB.QueryContext(ctx, selection+`WHERE r.book_id=? ORDER BY r.created_at DESC,r.id DESC LIMIT 10 OFFSET ?`, uid, book, (page-1)*10)
	if e != nil {
		return p, e
	}
	defer rows.Close()
	for rows.Next() {
		v, e := scan(rows)
		if e != nil {
			return p, e
		}
		p.Items = append(p.Items, v)
	}
	return p, rows.Err()
}

type input struct {
	Rating int
	Body   string
}

func create(ctx context.Context, tx *sql.Tx, book, uid uint64, in input) (uint64, error) {
	var id uint64
	e := tx.QueryRowContext(ctx, `SELECT id FROM books WHERE id=? AND deleted_at IS NULL LOCK IN SHARE MODE`, book).Scan(&id)
	if e == sql.ErrNoRows {
		return 0, noBook
	}
	if e != nil {
		return 0, e
	}
	var eligible bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM loans WHERE book_id=? AND user_id=?)`, book, uid).Scan(&eligible); e != nil {
		return 0, e
	}
	if !eligible {
		return 0, httpx.Err(403, "Borrow this book to review it.")
	}
	res, e := tx.ExecContext(ctx, `INSERT INTO reviews(book_id,user_id,rating,body) VALUES(?,?,?,?)`, book, uid, in.Rating, in.Body)
	var dbErr *mysql.MySQLError
	if errors.As(e, &dbErr) && dbErr.Number == 1062 {
		return 0, httpx.Err(409, "You already reviewed this book. Edit your review instead.")
	}
	if e != nil {
		return 0, e
	}
	n, e := res.LastInsertId()
	return uint64(n), e
}
func change(ctx context.Context, tx *sql.Tx, id uint64, in input, remove bool, ip string) error {
	u := auth.Current(ctx)
	var owner uint64
	e := tx.QueryRowContext(ctx, `SELECT r.user_id FROM reviews r JOIN books b ON b.id=r.book_id WHERE r.id=? AND b.deleted_at IS NULL FOR UPDATE`, id).Scan(&owner)
	if e == sql.ErrNoRows {
		return httpx.Err(404, "Review not found.")
	}
	if e != nil {
		return e
	}
	if owner != u.ID && !(remove && u.Role == "admin") {
		return httpx.Err(403, "This is not your review.")
	}
	if !remove {
		_, e = tx.ExecContext(ctx, `UPDATE reviews SET rating=?,body=? WHERE id=?`, in.Rating, in.Body, id)
		return e
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM reviews WHERE id=?", id); e != nil {
		return e
	}
	if u.Role == "admin" {
		_, e = tx.ExecContext(ctx, `INSERT INTO audit_logs(user_id,action,entity,entity_id,ip) VALUES(?,'delete','review',?,?)`, u.ID, id, ip)
	}
	return e
}
