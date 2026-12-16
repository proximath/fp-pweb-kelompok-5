package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"github.com/golang-jwt/jwt/v5"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"net/http"
	"strconv"
	"time"
)

type User struct {
	ID      uint64     `json:"id"`
	Name    string     `json:"name"`
	Email   string     `json:"email"`
	Role    string     `json:"role"`
	Active  bool       `json:"is_active"`
	Blocked *time.Time `json:"blocked_until"`
	Created time.Time  `json:"created_at"`
}
type Service struct {
	db            *sql.DB
	secret        []byte
	SignupLimit   int
	signup, login httpx.Limit
}

func New(db *sql.DB, key []byte) *Service {
	if len(key) < 32 {
		panic("JWT_SECRET must be at least 32 bytes")
	}
	return &Service{db: db, secret: key, SignupLimit: 5}
}

type claims struct {
	ID   uint64 `json:"id"`
	Role string `json:"role"`
	jwt.RegisteredClaims
}
type reader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func user(ctx context.Context, q reader, id uint64) (User, error) {
	var u User
	e := q.QueryRowContext(ctx, `SELECT id,name,email,role,is_active,blocked_until,created_at FROM users WHERE id=? AND deleted_at IS NULL`, id).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Active, &u.Blocked, &u.Created)
	if errors.Is(e, sql.ErrNoRows) || e == nil && !u.Active {
		return User{}, unauthorized
	}
	return u, e
}

var unauthorized = httpx.Err(401, "Please log in.")

func cookie(r *http.Request, key string) string {
	c, e := r.Cookie(key)
	if e != nil {
		return ""
	}
	return c.Value
}
func hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func random() string       { var b [32]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }

// RefreshTokenHash returns the keepHash for revoking a user's other sessions.
// It is empty without a refresh cookie. Always scope revocation to Current(ctx).ID.
func RefreshTokenHash(r *http.Request) string {
	token := cookie(r, "refresh_token")
	if token == "" {
		return ""
	}
	return hash(token)
}

const lifetime = 7 * 24 * time.Hour

func cookies(w http.ResponseWriter, r *http.Request, access, refresh, csrf string) {
	for k, v := range map[string]string{"access_token": access, "refresh_token": refresh, "csrf_token": csrf} {
		age := int(lifetime.Seconds())
		if k == "access_token" {
			age = 900
		}
		if v == "" {
			age = -1
		}
		http.SetCookie(w, &http.Cookie{Name: k, Value: v, Path: "/", MaxAge: age, Secure: r.TLS != nil, HttpOnly: k != "csrf_token", SameSite: http.SameSiteStrictMode})
	}
}

// issue commits the caller's registration, login or rotation atomically
// before sending credentials.
func (s *Service) issue(w http.ResponseWriter, r *http.Request, tx *sql.Tx, u User) error {
	now := time.Now()
	refresh := random()
	c := claims{u.ID, u.Role, jwt.RegisteredClaims{Subject: strconv.FormatUint(u.ID, 10), ExpiresAt: jwt.NewNumericDate(now.Add(15 * time.Minute)), ID: random()}}
	access, e := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(s.secret)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(r.Context(), `INSERT INTO refresh_tokens(user_id,token_hash,expires_at) VALUES(?,?,?)`, u.ID, hash(refresh), now.Add(lifetime)); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	cookies(w, r, access, refresh, random())
	return nil
}
func (s *Service) rotate(w http.ResponseWriter, r *http.Request) (User, error) {
	ctx := r.Context()
	tokenHash := RefreshTokenHash(r)
	if tokenHash == "" {
		return User{}, unauthorized
	}
	// Only lock the matched token. A next-key lock on the hash index
	// can deadlock a concurrent replay with the replacement token insert.
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return User{}, e
	}
	defer tx.Rollback()
	var id uint64
	e = tx.QueryRowContext(ctx, `SELECT user_id FROM refresh_tokens WHERE token_hash=? AND revoked_at IS NULL AND expires_at>? FOR UPDATE`, tokenHash, time.Now()).Scan(&id)
	if e == sql.ErrNoRows {
		return User{}, unauthorized
	}
	if e != nil {
		return User{}, e
	}
	u, e := user(ctx, tx, id)
	if e != nil {
		return User{}, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE refresh_tokens SET revoked_at=NOW() WHERE token_hash=?`, tokenHash); e != nil {
		return User{}, e
	}
	return u, s.issue(w, r, tx, u)
}
