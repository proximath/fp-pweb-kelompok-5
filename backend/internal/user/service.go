package user

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"golang.org/x/crypto/bcrypt"
)

var errUserMissing = httpx.Err(404, "We couldn't find that user.")

type Service struct {
	DB   *sql.DB
	Auth *auth.Service
}

func (s *Service) Profile(ctx context.Context, id uint64) (auth.User, error) {
	u, err := NewRepository(s.DB).ByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return auth.User{}, errUserMissing
	}
	if err != nil {
		return auth.User{}, err
	}
	return publicUser(u), nil
}

func (s *Service) UpdateProfile(ctx context.Context, id uint64, name, email string) (auth.User, error) {
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))
	fields := map[string]string{}
	if !httpx.Text(name, 1, 100) {
		fields["name"] = "Use 1 to 100 characters."
	}
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email || len(email) > 255 {
		fields["email"] = "Enter a valid email."
	}
	if len(fields) > 0 {
		return auth.User{}, httpx.Invalid(fields)
	}

	err := NewRepository(s.DB).UpdateProfile(ctx, id, name, email)
	if errors.Is(err, ErrEmailTaken) {
		return auth.User{}, httpx.Err(409, "An account with this email already exists.")
	}
	if err != nil {
		return auth.User{}, err
	}
	return s.Profile(ctx, id)
}

func (s *Service) ChangePassword(ctx context.Context, id uint64, current, next, keepTokenHash string) error {
	fields := map[string]string{}
	if current == "" {
		fields["current_password"] = "Enter your current password."
	}
	if len(next) < 8 || len(next) > 72 {
		fields["new_password"] = "Use 8 to 72 bytes."
	}
	if len(fields) > 0 {
		return httpx.Invalid(fields)
	}

	u, err := NewRepository(s.DB).ByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return errUserMissing
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(current)) != nil {
		return httpx.Field("current_password", "Current password is incorrect.")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	repo := NewRepository(tx)
	if err := repo.UpdatePasswordHash(ctx, id, string(hash)); err != nil {
		return err
	}
	if err := repo.RevokeRefreshTokens(ctx, id, keepTokenHash); err != nil {
		return err
	}
	return tx.Commit()
}

func publicUser(u User) auth.User {
	return auth.User{
		ID:      u.ID,
		Name:    u.Name,
		Email:   u.Email,
		Role:    u.Role,
		Active:  u.IsActive,
		Blocked: u.BlockedUntil,
		Created: u.CreatedAt,
	}
}

const perPage = 10

type ListedUser struct {
	auth.User
	ActiveLoans int `json:"active_loans"`
}

type UserPage struct {
	Items   []ListedUser `json:"items"`
	Page    int          `json:"page"`
	PerPage int          `json:"per_page"`
	Total   int          `json:"total"`
}

type Change struct {
	Role     *string `json:"role"`
	IsActive *bool   `json:"is_active"`
}

func validRole(role string) bool {
	return role == "admin" || role == "member"
}

func (s *Service) List(ctx context.Context, query, role string, page int) (UserPage, error) {
	query = strings.TrimSpace(query)
	fields := map[string]string{}
	if utf8.RuneCountInString(query) > 100 {
		fields["q"] = "Use up to 100 characters."
	}
	if role != "" && !validRole(role) {
		fields["role"] = "Choose admin or member."
	}
	if len(fields) > 0 {
		return UserPage{}, httpx.Invalid(fields)
	}

	items, total, err := NewRepository(s.DB).List(ctx, ListFilter{
		Query:  query,
		Role:   role,
		Limit:  perPage,
		Offset: (page - 1) * perPage,
	})
	if err != nil {
		return UserPage{}, err
	}

	result := UserPage{Items: make([]ListedUser, 0, len(items)), Page: page, PerPage: perPage, Total: total}
	for _, it := range items {
		result.Items = append(result.Items, ListedUser{User: publicUser(it.User), ActiveLoans: it.ActiveLoans})
	}
	return result, nil
}

func (s *Service) Update(ctx context.Context, actor auth.User, id uint64, c Change, ip string) (auth.User, error) {
	if c.Role == nil && c.IsActive == nil {
		return auth.User{}, httpx.Err(400, "Send a role or an active status to change.")
	}
	if c.Role != nil && !validRole(*c.Role) {
		return auth.User{}, httpx.Field("role", "Choose admin or member.")
	}
	if id == actor.ID {
		return auth.User{}, httpx.Err(409, "You can't change your own role or status.")
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return auth.User{}, err
	}
	defer tx.Rollback()
	repo := NewRepository(tx)

	u, err := repo.LockByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return auth.User{}, errUserMissing
	}
	if err != nil {
		return auth.User{}, err
	}

	if c.IsActive != nil && !*c.IsActive && u.IsActive {
		n, err := repo.ActiveLoanCount(ctx, id)
		if err != nil {
			return auth.User{}, err
		}
		if n > 0 {
			return auth.User{}, httpx.Err(409, fmt.Sprintf("%s still has %s on loan. Deactivate after %s returned.", u.Name, books(n), itOrThey(n)))
		}
	}

	if c.Role != nil && *c.Role != u.Role {
		if err := repo.SetRole(ctx, id, *c.Role); err != nil {
			return auth.User{}, err
		}
		detail, _ := json.Marshal(map[string]string{"from": u.Role, "to": *c.Role})
		if err := repo.Audit(ctx, actor.ID, "role_change", id, ip, string(detail)); err != nil {
			return auth.User{}, err
		}
	}

	if c.IsActive != nil && *c.IsActive != u.IsActive {
		if err := repo.SetActive(ctx, id, *c.IsActive); err != nil {
			return auth.User{}, err
		}
		action := "activate"
		if !*c.IsActive {
			action = "deactivate"
			if err := repo.RevokeRefreshTokens(ctx, id, ""); err != nil {
				return auth.User{}, err
			}
		}
		if err := repo.Audit(ctx, actor.ID, action, id, ip, ""); err != nil {
			return auth.User{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return auth.User{}, err
	}
	return s.Profile(ctx, id)
}

func books(n int) string {
	if n == 1 {
		return "1 book"
	}
	return fmt.Sprintf("%d books", n)
}

func itOrThey(n int) string {
	if n == 1 {
		return "it is"
	}
	return "they are"
}
