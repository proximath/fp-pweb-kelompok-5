package loan

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

var (
	ErrNotFound      = errors.New("loan not found")
	ErrBookNotFound  = errors.New("book not found")
	ErrUserNotFound  = errors.New("user not found")
	ErrAlreadyActive = errors.New("loan already active")
)

type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type BookRef struct {
	ID    uint64  `json:"id"`
	Title string  `json:"title"`
	Cover *string `json:"cover_url"`
}

type UserRef struct {
	ID    uint64 `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type Loan struct {
	ID          uint64     `json:"id"`
	Book        BookRef    `json:"book"`
	User        *UserRef   `json:"user,omitempty"`
	BorrowedAt  time.Time  `json:"borrowed_at"`
	DueDate     string     `json:"due_date"`
	ReturnedAt  *time.Time `json:"returned_at"`
	Status      string     `json:"status"`
	Overdue     bool       `json:"overdue"`
	DaysOverdue int        `json:"days_overdue"`
	PenaltyDays int        `json:"penalty_days"`
	DueIn       int        `json:"-"`
	Due         time.Time  `json:"-"`
	Owner       UserRef    `json:"-"`
}

type Borrower struct {
	Active       bool
	BlockedUntil *time.Time
	Paused       bool
}

type Overdue struct {
	Title string
	Days  int
}

type ListFilter struct {
	Status  string
	Overdue bool
	Query   string
	Limit   int
	Offset  int
}

type Repository struct {
	db DBTX
}

func NewRepository(db DBTX) *Repository {
	return &Repository{db: db}
}

const selectLoan = `
SELECT l.id, b.id, b.title, b.cover_url, u.id, u.name, u.email,
       l.borrowed_at, l.due_date, l.returned_at, l.status, l.penalty_days,
       DATEDIFF(l.due_date, CURDATE())
FROM loans l
JOIN books b ON b.id = l.book_id
JOIN users u ON u.id = l.user_id`

type scanner interface {
	Scan(dest ...any) error
}

func scanLoan(row scanner) (Loan, error) {
	var l Loan
	var returned sql.NullTime
	err := row.Scan(&l.ID, &l.Book.ID, &l.Book.Title, &l.Book.Cover, &l.Owner.ID, &l.Owner.Name, &l.Owner.Email,
		&l.BorrowedAt, &l.Due, &returned, &l.Status, &l.PenaltyDays, &l.DueIn)
	if err != nil {
		return Loan{}, err
	}
	l.DueDate = l.Due.Format("2006-01-02")
	if returned.Valid {
		l.ReturnedAt = &returned.Time
	}
	if l.Status == "borrowed" && l.DueIn < 0 {
		l.Overdue = true
		l.DaysOverdue = -l.DueIn
	}
	return l, nil
}

func (r *Repository) ByID(ctx context.Context, id uint64) (Loan, error) {
	return r.one(ctx, selectLoan+" WHERE l.id = ?", id)
}

func (r *Repository) LockByID(ctx context.Context, id uint64) (Loan, error) {
	return r.one(ctx, selectLoan+" WHERE l.id = ? FOR UPDATE", id)
}

func (r *Repository) one(ctx context.Context, query string, id uint64) (Loan, error) {
	l, err := scanLoan(r.db.QueryRowContext(ctx, query, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Loan{}, ErrNotFound
	}
	if err != nil {
		return Loan{}, fmt.Errorf("select loan %d: %w", id, err)
	}
	return l, nil
}

func (r *Repository) ListMine(ctx context.Context, userID uint64, status string) ([]Loan, error) {
	rows, err := r.db.QueryContext(ctx, selectLoan+`
WHERE l.user_id = ? AND (? = '' OR l.status = ?)
ORDER BY l.borrowed_at DESC, l.id DESC`, userID, status, status)
	if err != nil {
		return nil, fmt.Errorf("list loans of user %d: %w", userID, err)
	}
	return collect(rows)
}

const listWhere = `
WHERE (? = '' OR l.status = ?)
  AND (? = FALSE OR (l.status = 'borrowed' AND l.due_date < CURDATE()))
  AND (? = '' OR u.name LIKE ? OR u.email LIKE ? OR b.title LIKE ?)`

func (r *Repository) List(ctx context.Context, f ListFilter) ([]Loan, int, error) {
	pattern := "%" + escapeLike(f.Query) + "%"
	args := []any{f.Status, f.Status, f.Overdue, f.Query, pattern, pattern, pattern}

	var total int
	err := r.db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM loans l
JOIN books b ON b.id = l.book_id
JOIN users u ON u.id = l.user_id`+listWhere, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count loans: %w", err)
	}

	rows, err := r.db.QueryContext(ctx, selectLoan+listWhere+`
ORDER BY CASE WHEN ? THEN l.due_date END ASC, l.borrowed_at DESC, l.id DESC
LIMIT ? OFFSET ?`, append(args, f.Overdue, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list loans: %w", err)
	}
	items, err := collect(rows)
	return items, total, err
}

func collect(rows *sql.Rows) ([]Loan, error) {
	defer rows.Close()
	items := []Loan{}
	for rows.Next() {
		l, err := scanLoan(rows)
		if err != nil {
			return nil, fmt.Errorf("scan loan: %w", err)
		}
		items = append(items, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read loans: %w", err)
	}
	return items, nil
}

const selectBorrower = `
SELECT is_active, blocked_until, COALESCE(blocked_until > NOW(), FALSE)
FROM users
WHERE id = ? AND deleted_at IS NULL`

func (r *Repository) Borrower(ctx context.Context, userID uint64) (Borrower, error) {
	return r.borrower(ctx, selectBorrower, userID)
}

func (r *Repository) LockBorrower(ctx context.Context, userID uint64) (Borrower, error) {
	return r.borrower(ctx, selectBorrower+" FOR UPDATE", userID)
}

func (r *Repository) borrower(ctx context.Context, query string, userID uint64) (Borrower, error) {
	var b Borrower
	var blocked sql.NullTime
	err := r.db.QueryRowContext(ctx, query, userID).Scan(&b.Active, &blocked, &b.Paused)
	if errors.Is(err, sql.ErrNoRows) {
		return Borrower{}, ErrUserNotFound
	}
	if err != nil {
		return Borrower{}, fmt.Errorf("select borrower %d: %w", userID, err)
	}
	if blocked.Valid {
		b.BlockedUntil = &blocked.Time
	}
	return b, nil
}

const selectStock = `SELECT stock_available FROM books WHERE id = ? AND deleted_at IS NULL`

func (r *Repository) Stock(ctx context.Context, bookID uint64) (int, error) {
	return r.stock(ctx, selectStock, bookID)
}

func (r *Repository) LockStock(ctx context.Context, bookID uint64) (int, error) {
	return r.stock(ctx, selectStock+" FOR UPDATE", bookID)
}

func (r *Repository) stock(ctx context.Context, query string, bookID uint64) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, query, bookID).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrBookNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("select stock of book %d: %w", bookID, err)
	}
	return n, nil
}

func (r *Repository) OldestOverdue(ctx context.Context, userID uint64) (*Overdue, error) {
	var o Overdue
	err := r.db.QueryRowContext(ctx, `
SELECT b.title, DATEDIFF(CURDATE(), l.due_date)
FROM loans l
JOIN books b ON b.id = l.book_id
WHERE l.user_id = ? AND l.status = 'borrowed' AND l.due_date < CURDATE()
ORDER BY l.due_date, l.id
LIMIT 1`, userID).Scan(&o.Title, &o.Days)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("select overdue loan of user %d: %w", userID, err)
	}
	return &o, nil
}

func (r *Repository) ActiveCount(ctx context.Context, userID uint64) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM loans WHERE user_id = ? AND status = 'borrowed'`, userID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count active loans of user %d: %w", userID, err)
	}
	return n, nil
}

func (r *Repository) IsBorrowing(ctx context.Context, userID, bookID uint64) (bool, error) {
	var yes bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM loans WHERE user_id = ? AND book_id = ? AND status = 'borrowed')`,
		userID, bookID).Scan(&yes)
	if err != nil {
		return false, fmt.Errorf("check loan of user %d for book %d: %w", userID, bookID, err)
	}
	return yes, nil
}

func (r *Repository) DueDate(ctx context.Context, days int) (string, error) {
	var due time.Time
	if err := r.db.QueryRowContext(ctx, `SELECT CURDATE() + INTERVAL ? DAY`, days).Scan(&due); err != nil {
		return "", fmt.Errorf("compute due date: %w", err)
	}
	return due.Format("2006-01-02"), nil
}

func (r *Repository) Insert(ctx context.Context, userID, bookID uint64, days int) (uint64, error) {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO loans (user_id, book_id, due_date) VALUES (?, ?, CURDATE() + INTERVAL ? DAY)`,
		userID, bookID, days)
	if isDuplicate(err) {
		return 0, ErrAlreadyActive
	}
	if err != nil {
		return 0, fmt.Errorf("insert loan: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("insert loan: %w", err)
	}
	return uint64(id), nil
}

func (r *Repository) TakeCopy(ctx context.Context, bookID uint64) error {
	return r.changeStock(ctx, `UPDATE books SET stock_available = stock_available - 1 WHERE id = ? AND stock_available > 0`, bookID)
}

func (r *Repository) PutCopyBack(ctx context.Context, bookID uint64) error {
	return r.changeStock(ctx, `UPDATE books SET stock_available = stock_available + 1 WHERE id = ? AND stock_available < stock_total`, bookID)
}

func (r *Repository) changeStock(ctx context.Context, query string, bookID uint64) error {
	res, err := r.db.ExecContext(ctx, query, bookID)
	if err != nil {
		return fmt.Errorf("change stock of book %d: %w", bookID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("change stock of book %d: %w", bookID, err)
	}
	if n != 1 {
		return fmt.Errorf("change stock of book %d: stock out of range", bookID)
	}
	return nil
}

func (r *Repository) MarkReturned(ctx context.Context, loanID uint64, penaltyPerDay int) error {
	_, err := r.db.ExecContext(ctx, `
UPDATE loans
SET status = 'returned',
    returned_at = NOW(),
    penalty_days = GREATEST(DATEDIFF(CURDATE(), due_date), 0) * ?
WHERE id = ? AND status = 'borrowed'`, penaltyPerDay, loanID)
	if err != nil {
		return fmt.Errorf("return loan %d: %w", loanID, err)
	}
	return nil
}

func (r *Repository) ApplyPenalty(ctx context.Context, loanID uint64) error {
	_, err := r.db.ExecContext(ctx, `
UPDATE users u
JOIN loans l ON l.user_id = u.id
SET u.blocked_until = GREATEST(
      COALESCE(u.blocked_until, l.returned_at + INTERVAL l.penalty_days DAY),
      l.returned_at + INTERVAL l.penalty_days DAY)
WHERE l.id = ? AND l.penalty_days > 0`, loanID)
	if err != nil {
		return fmt.Errorf("apply penalty of loan %d: %w", loanID, err)
	}
	return nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func isDuplicate(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}
