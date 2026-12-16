package auth

import (
	"database/sql"
	"errors"
	"github.com/go-sql-driver/mysql"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
)

func (s *Service) RegisterRoutes(m *http.ServeMux) {
	m.Handle("POST /api/auth/register", httpx.Handler(s.register))
	m.Handle("POST /api/auth/login", httpx.Handler(s.signIn))
	m.Handle("POST /api/auth/refresh", httpx.Handler(s.refresh))
	m.Handle("POST /api/auth/logout", s.Login(httpx.Handler(s.logout)))
}
func (s *Service) register(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Name, Email, Password string }
	if e := httpx.Decode(w, r, &in); e != nil {
		return e
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	fields := map[string]string{}
	if !httpx.Text(in.Name, 1, 100) {
		fields["name"] = "Use 1 to 100 characters."
	}
	if a, e := mail.ParseAddress(in.Email); e != nil || a.Address != in.Email || len(in.Email) > 255 {
		fields["email"] = "Enter a valid email."
	}
	if len(in.Password) < 8 || len(in.Password) > 72 {
		fields["password"] = "Use 8 to 72 bytes."
	}
	if len(fields) > 0 {
		return httpx.Invalid(fields)
	}
	if _, e := s.signup.Take(w, httpx.IP(r), s.SignupLimit, 15*time.Minute); e != nil {
		return e
	}
	pass, e := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if e != nil {
		return e
	}
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	res, e := tx.ExecContext(ctx, `INSERT INTO users(name,email,password_hash) VALUES(?,?,?)`, in.Name, in.Email, pass)
	var me *mysql.MySQLError
	if errors.As(e, &me) && me.Number == 1062 {
		return httpx.Err(409, "An account with this email already exists.")
	}
	if e != nil {
		return e
	}
	id, e := res.LastInsertId()
	if e != nil {
		return e
	}
	u, e := user(ctx, tx, uint64(id))
	if e != nil {
		return e
	}
	if e = s.issue(w, r, tx, u); e != nil {
		return e
	}
	httpx.JSON(w, 201, u)
	return nil
}

var dummy, _ = bcrypt.GenerateFromPassword([]byte("dummy login comparison"), bcrypt.DefaultCost)

func (s *Service) signIn(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Email, Password string }
	if e := httpx.Decode(w, r, &in); e != nil {
		return e
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Email == "" || len(in.Email) > 255 {
		return httpx.Field("email", "Enter your email.")
	}
	if in.Password == "" || len(in.Password) > 72 {
		return httpx.Field("password", "Enter your password (up to 72 bytes).")
	}
	ip := httpx.IP(r)
	ctx := r.Context()
	var id uint64
	var password []byte
	e := s.db.QueryRowContext(ctx, `SELECT id,password_hash FROM users WHERE email=? AND deleted_at IS NULL`, in.Email).Scan(&id, &password)
	// The database collation may resolve multiple email spellings to one user.
	identity := "user:" + strconv.FormatUint(id, 10)
	if e == sql.ErrNoRows {
		password = dummy
		identity = "email:" + in.Email
	} else if e != nil {
		return e
	}
	release, e := s.login.Take(w, ip+"\x00"+identity, 5, 15*time.Minute)
	if e != nil {
		return e
	}
	if bcrypt.CompareHashAndPassword(password, []byte(in.Password)) != nil || id == 0 {
		if _, e = s.db.ExecContext(ctx, `INSERT INTO audit_logs(user_id,action,ip) VALUES(NULLIF(?,0),'login_failed',?)`, id, ip); e != nil {
			return e
		}
		time.Sleep(150 * time.Millisecond)
		return httpx.Err(401, "Email or password is incorrect.")
	}
	release()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	u, e := user(ctx, tx, id)
	if e == unauthorized {
		if _, e = tx.ExecContext(ctx, `INSERT INTO audit_logs(user_id,action,ip) VALUES(?,'login_failed',?)`, id, ip); e != nil {
			return e
		}
		if e = tx.Commit(); e != nil {
			return e
		}
		return httpx.Err(403, "This account is deactivated. Ask a librarian.")
	}
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO audit_logs(user_id,action,ip) VALUES(?,'login',?)`, id, ip); e != nil {
		return e
	}
	if e = s.issue(w, r, tx, u); e != nil {
		return e
	}
	httpx.JSON(w, 200, u)
	return nil
}
func (s *Service) refresh(w http.ResponseWriter, r *http.Request) error {
	if e := csrf(r); e != nil {
		return e
	}
	if e := httpx.Decode(w, r, nil); e != nil {
		return e
	}
	_, e := s.rotate(w, r)
	if e == unauthorized {
		cookies(w, r, "", "", "")
	}
	if e != nil {
		return e
	}
	w.WriteHeader(204)
	return nil
}
func (s *Service) logout(w http.ResponseWriter, r *http.Request) error {
	if e := httpx.Decode(w, r, nil); e != nil {
		return e
	}
	if _, e := s.db.ExecContext(r.Context(), `UPDATE refresh_tokens SET revoked_at=NOW() WHERE user_id=? AND token_hash=?`, Current(r.Context()).ID, hash(cookie(r, "refresh_token"))); e != nil {
		return e
	}
	cookies(w, r, "", "", "")
	w.WriteHeader(204)
	return nil
}
