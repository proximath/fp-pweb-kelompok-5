package user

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
	ErrNotFound   = errors.New("user not found")
	ErrEmailTaken = errors.New("email already used")
)

type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type User struct {
	ID           uint64
	Name         string
	Email        string
	PasswordHash string
	Role         string
	IsActive     bool
	BlockedUntil *time.Time
	CreatedAt    time.Time
}

type ListFilter struct {
	Query  string
	Role   string
	Limit  int
	Offset int
}

type ListItem struct {
	User
	ActiveLoans int
}

type Repository struct {
	db DBTX
}

func NewRepository(db DBTX) *Repository {
	return &Repository{db: db}
}

const selectUser = `
SELECT id, name, email, password_hash, role, is_active, blocked_until, created_at
FROM users
WHERE id = ? AND deleted_at IS NULL`

func (r *Repository) ByID(ctx context.Context, id uint64) (User, error) {
	return r.scanUser(ctx, selectUser, id)
}

func (r *Repository) LockByID(ctx context.Context, id uint64) (User, error) {
	return r.scanUser(ctx, selectUser+" FOR UPDATE", id)
}

func (r *Repository) scanUser(ctx context.Context, query string, id uint64) (User, error) {
	var u User
	var blocked sql.NullTime
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.IsActive, &blocked, &u.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("select user %d: %w", id, err)
	}
	if blocked.Valid {
		u.BlockedUntil = &blocked.Time
	}
	return u, nil
}

func (r *Repository) UpdateProfile(ctx context.Context, id uint64, name, email string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET name = ?, email = ? WHERE id = ? AND deleted_at IS NULL`,
		name, email, id)
	if isDuplicate(err) {
		return ErrEmailTaken
	}
	if err != nil {
		return fmt.Errorf("update profile of user %d: %w", id, err)
	}
	return nil
}

func (r *Repository) UpdatePasswordHash(ctx context.Context, id uint64, hash string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET password_hash = ? WHERE id = ? AND deleted_at IS NULL`,
		hash, id)
	if err != nil {
		return fmt.Errorf("update password of user %d: %w", id, err)
	}
	return nil
}

func (r *Repository) SetRole(ctx context.Context, id uint64, role string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET role = ? WHERE id = ? AND deleted_at IS NULL`,
		role, id)
	if err != nil {
		return fmt.Errorf("set role of user %d: %w", id, err)
	}
	return nil
}

func (r *Repository) SetActive(ctx context.Context, id uint64, active bool) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET is_active = ? WHERE id = ? AND deleted_at IS NULL`,
		active, id)
	if err != nil {
		return fmt.Errorf("set active of user %d: %w", id, err)
	}
	return nil
}

const listWhere = `
FROM users u
WHERE u.deleted_at IS NULL
  AND (? = '' OR u.name LIKE ? OR u.email LIKE ?)
  AND (? = '' OR u.role = ?)`

func (r *Repository) List(ctx context.Context, f ListFilter) ([]ListItem, int, error) {
	pattern := "%" + escapeLike(f.Query) + "%"
	args := []any{f.Query, pattern, pattern, f.Role, f.Role}

	var total int
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*)"+listWhere, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}

	rows, err := r.db.QueryContext(ctx, `
SELECT u.id, u.name, u.email, u.role, u.is_active, u.blocked_until, u.created_at,
       (SELECT COUNT(*) FROM loans l WHERE l.user_id = u.id AND l.status = 'borrowed') AS active_loans`+
		listWhere+`
ORDER BY u.name, u.id
LIMIT ? OFFSET ?`, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	items := []ListItem{}
	for rows.Next() {
		var it ListItem
		var blocked sql.NullTime
		if err := rows.Scan(&it.ID, &it.Name, &it.Email, &it.Role, &it.IsActive, &blocked, &it.CreatedAt, &it.ActiveLoans); err != nil {
			return nil, 0, fmt.Errorf("scan user: %w", err)
		}
		if blocked.Valid {
			it.BlockedUntil = &blocked.Time
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	return items, total, nil
}

func (r *Repository) ActiveLoanCount(ctx context.Context, id uint64) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM loans WHERE user_id = ? AND status = 'borrowed'`, id).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count active loans of user %d: %w", id, err)
	}
	return n, nil
}

func (r *Repository) RevokeRefreshTokens(ctx context.Context, userID uint64, keepHash string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE refresh_tokens SET revoked_at = NOW()
		 WHERE user_id = ? AND revoked_at IS NULL AND token_hash <> ?`,
		userID, keepHash)
	if err != nil {
		return fmt.Errorf("revoke refresh tokens of user %d: %w", userID, err)
	}
	return nil
}

func (r *Repository) Audit(ctx context.Context, actorID uint64, action string, targetID uint64, ip, detail string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO audit_logs (user_id, action, entity, entity_id, ip, detail)
		 VALUES (?, ?, 'user', ?, ?, NULLIF(?, ''))`,
		actorID, action, targetID, ip, detail)
	if err != nil {
		return fmt.Errorf("audit %s on user %d: %w", action, targetID, err)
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
