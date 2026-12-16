package user

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"golang.org/x/crypto/bcrypt"
)

func problem(t *testing.T, err error, status int) *httpx.Problem {
	t.Helper()
	var p *httpx.Problem
	if !errors.As(err, &p) || p.Status != status {
		t.Fatalf("err = %v, want a %d problem", err, status)
	}
	return p
}

func insertUserWithPassword(t *testing.T, db *sql.DB, email, password string) uint64 {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	res, err := db.Exec(`INSERT INTO users (name, email, password_hash) VALUES ('Ayu', ?, ?)`, email, hash)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return uint64(id)
}

func TestServiceProfile(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	id := insertUser(t, db, "Ayu Wulandari", "ayu@svc.test", "member")

	u, err := s.Profile(context.Background(), id)
	if err != nil {
		t.Fatalf("Profile: %v", err)
	}
	if u.ID != id || u.Name != "Ayu Wulandari" || u.Email != "ayu@svc.test" || u.Role != "member" || !u.Active {
		t.Errorf("unexpected profile: %+v", u)
	}

	_, err = s.Profile(context.Background(), id+1000)
	problem(t, err, 404)
}

func TestServiceUpdateProfile(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ctx := context.Background()
	id := insertUser(t, db, "Ayu", "ayu@svc.test", "member")
	insertUser(t, db, "Budi", "budi@svc.test", "member")

	u, err := s.UpdateProfile(ctx, id, "  Ayu Wulandari  ", "  Ayu.W@Svc.Test ")
	if err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	if u.Name != "Ayu Wulandari" || u.Email != "ayu.w@svc.test" {
		t.Errorf("not trimmed or lowercased: %+v", u)
	}

	tests := []struct {
		name, inName, inEmail string
		wantFields            []string
	}{
		{"blank name", "   ", "ayu@svc.test", []string{"name"}},
		{"long name", strings.Repeat("a", 101), "ayu@svc.test", []string{"name"}},
		{"bad email", "Ayu", "not-an-email", []string{"email"}},
		{"email with display name", "Ayu", "Ayu <ayu@svc.test>", []string{"email"}},
		{"both", "", "", []string{"name", "email"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.UpdateProfile(ctx, id, tt.inName, tt.inEmail)
			p := problem(t, err, 400)
			if len(p.Fields) != len(tt.wantFields) {
				t.Fatalf("fields = %v, want %v", p.Fields, tt.wantFields)
			}
			for _, f := range tt.wantFields {
				if p.Fields[f] == "" {
					t.Errorf("missing field error %q in %v", f, p.Fields)
				}
			}
		})
	}

	_, err = s.UpdateProfile(ctx, id, "Ayu", "BUDI@svc.test")
	if p := problem(t, err, 409); p.Message != "An account with this email already exists." {
		t.Errorf("message = %q", p.Message)
	}
}

func TestServiceChangePassword(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ctx := context.Background()
	id := insertUserWithPassword(t, db, "ayu@svc.test", "old-password")
	insertToken(t, db, id, "current-session")
	insertToken(t, db, id, "other-session")

	p := problem(t, s.ChangePassword(ctx, id, "", "short", ""), 400)
	if p.Fields["current_password"] == "" || p.Fields["new_password"] == "" {
		t.Errorf("fields = %v", p.Fields)
	}

	p = problem(t, s.ChangePassword(ctx, id, "old-password", strings.Repeat("a", 73), ""), 400)
	if p.Fields["new_password"] != "Use 8 to 72 bytes." {
		t.Errorf("fields = %v", p.Fields)
	}

	p = problem(t, s.ChangePassword(ctx, id, "wrong-password", "new-password", "current-session"), 400)
	if p.Fields["current_password"] != "Current password is incorrect." {
		t.Errorf("fields = %v", p.Fields)
	}

	if err := s.ChangePassword(ctx, id, "old-password", "new-password", "current-session"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	u, _ := NewRepository(db).ByID(ctx, id)
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte("new-password")) != nil {
		t.Error("new password does not match the stored hash")
	}

	var current, other sql.NullTime
	db.QueryRow(`SELECT revoked_at FROM refresh_tokens WHERE token_hash = 'current-session'`).Scan(&current)
	db.QueryRow(`SELECT revoked_at FROM refresh_tokens WHERE token_hash = 'other-session'`).Scan(&other)
	if current.Valid || !other.Valid {
		t.Errorf("current revoked = %v, other revoked = %v; want false, true", current.Valid, other.Valid)
	}
}
