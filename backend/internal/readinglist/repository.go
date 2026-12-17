package readinglist

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/books"
)

var (
	ErrNotFound  = errors.New("not on the reading list")
	ErrDuplicate = errors.New("already on the reading list")
)

type Item struct {
	Book      books.Summary `json:"book"`
	Status    string        `json:"status"`
	AddedAt   time.Time     `json:"added_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

type Counts struct {
	WantToRead int `json:"want_to_read"`
	Reading    int `json:"reading"`
	Read       int `json:"read"`
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const selectItems = `
SELECT b.id, b.title, b.cover_url, b.stock_total, b.stock_available, r.status, r.added_at, r.updated_at
FROM reading_list_items r
JOIN books b ON b.id = r.book_id AND b.deleted_at IS NULL
WHERE r.user_id = ?`

func (r *Repository) List(ctx context.Context, userID uint64, status string) ([]Item, error) {
	return r.items(ctx, userID, selectItems+` AND (? = '' OR r.status = ?)
ORDER BY r.added_at DESC, b.id DESC`, userID, status, status)
}

func (r *Repository) Get(ctx context.Context, userID, bookID uint64) (Item, error) {
	items, err := r.items(ctx, userID, selectItems+` AND r.book_id = ?`, userID, bookID)
	if err != nil {
		return Item{}, err
	}
	if len(items) == 0 {
		return Item{}, ErrNotFound
	}
	return items[0], nil
}

func (r *Repository) items(ctx context.Context, userID uint64, query string, args ...any) ([]Item, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list reading list of user %d: %w", userID, err)
	}
	defer rows.Close()
	items := []Item{}
	for rows.Next() {
		var it Item
		b := &it.Book
		if err := rows.Scan(&b.ID, &b.Title, &b.Cover, &b.Total, &b.Available, &it.Status, &it.AddedAt, &it.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan reading list item: %w", err)
		}
		b.Authors = []books.Name{}
		b.Categories = []books.Name{}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read reading list: %w", err)
	}
	if len(items) == 0 {
		return items, nil
	}
	if err := r.fillNames(ctx, userID, items); err != nil {
		return nil, err
	}
	return items, nil
}

const listAuthors = `
SELECT r.book_id, a.id, a.name
FROM reading_list_items r
JOIN book_authors ba ON ba.book_id = r.book_id
JOIN authors a ON a.id = ba.author_id
WHERE r.user_id = ?
ORDER BY a.id`

const listCategories = `
SELECT r.book_id, c.id, c.name
FROM reading_list_items r
JOIN book_categories bc ON bc.book_id = r.book_id
JOIN categories c ON c.id = bc.category_id
WHERE r.user_id = ?
ORDER BY c.id`

func (r *Repository) fillNames(ctx context.Context, userID uint64, items []Item) error {
	index := map[uint64]*books.Summary{}
	for i := range items {
		index[items[i].Book.ID] = &items[i].Book
	}
	for _, query := range []string{listAuthors, listCategories} {
		rows, err := r.db.QueryContext(ctx, query, userID)
		if err != nil {
			return fmt.Errorf("list names for reading list: %w", err)
		}
		for rows.Next() {
			var bookID uint64
			var n books.Name
			if err := rows.Scan(&bookID, &n.ID, &n.Name); err != nil {
				rows.Close()
				return fmt.Errorf("scan name: %w", err)
			}
			b, ok := index[bookID]
			if !ok {
				continue
			}
			if query == listAuthors {
				b.Authors = append(b.Authors, n)
			} else {
				b.Categories = append(b.Categories, n)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return fmt.Errorf("read names: %w", err)
		}
	}
	return nil
}

func (r *Repository) Counts(ctx context.Context, userID uint64) (Counts, error) {
	var c Counts
	err := r.db.QueryRowContext(ctx, `
SELECT COALESCE(SUM(r.status = 'want_to_read'), 0), COALESCE(SUM(r.status = 'reading'), 0), COALESCE(SUM(r.status = 'read'), 0)
FROM reading_list_items r
JOIN books b ON b.id = r.book_id AND b.deleted_at IS NULL
WHERE r.user_id = ?`, userID).Scan(&c.WantToRead, &c.Reading, &c.Read)
	if err != nil {
		return Counts{}, fmt.Errorf("count reading list of user %d: %w", userID, err)
	}
	return c, nil
}

func (r *Repository) BookExists(ctx context.Context, bookID uint64) (bool, error) {
	var yes bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM books WHERE id = ? AND deleted_at IS NULL)`, bookID).Scan(&yes)
	if err != nil {
		return false, fmt.Errorf("check book %d: %w", bookID, err)
	}
	return yes, nil
}

func (r *Repository) Insert(ctx context.Context, userID, bookID uint64, status string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO reading_list_items (user_id, book_id, status) VALUES (?, ?, ?)`, userID, bookID, status)
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		return ErrDuplicate
	}
	if err != nil {
		return fmt.Errorf("add book %d to reading list: %w", bookID, err)
	}
	return nil
}

func (r *Repository) SetStatus(ctx context.Context, userID, bookID uint64, status string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE reading_list_items SET status = ? WHERE user_id = ? AND book_id = ?`, status, userID, bookID)
	if err != nil {
		return fmt.Errorf("update reading list item %d: %w", bookID, err)
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, userID, bookID uint64) error {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM reading_list_items WHERE user_id = ? AND book_id = ?`, userID, bookID)
	if err != nil {
		return fmt.Errorf("remove book %d from reading list: %w", bookID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("remove book %d from reading list: %w", bookID, err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
