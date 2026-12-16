package user

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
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

func ptr[T any](v T) *T { return &v }

func auditActions(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT action FROM audit_logs ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := []string{}
	for rows.Next() {
		var a string
		rows.Scan(&a)
		got = append(got, a)
	}
	return got
}

func TestServiceList(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ctx := context.Background()
	for i := 0; i < 12; i++ {
		insertUser(t, db, "Member "+string(rune('A'+i)), string(rune('a'+i))+"@svc.test", "member")
	}
	insertUser(t, db, "Dewi", "dewi@svc.test", "admin")

	page, err := s.List(ctx, "", "", 2)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if page.Page != 2 || page.PerPage != 10 || page.Total != 13 || len(page.Items) != 3 {
		t.Errorf("page 2: page=%d per=%d total=%d items=%d", page.Page, page.PerPage, page.Total, len(page.Items))
	}

	page, err = s.List(ctx, "  dewi ", "admin", 1)
	if err != nil || page.Total != 1 || page.Items[0].Name != "Dewi" {
		t.Errorf("search: %+v, %v", page, err)
	}

	page, err = s.List(ctx, "nobody", "", 1)
	if err != nil || page.Items == nil || len(page.Items) != 0 {
		t.Errorf("empty result should be an empty list: %+v, %v", page, err)
	}

	_, err = s.List(ctx, strings.Repeat("a", 101), "owner", 1)
	p := problem(t, err, 400)
	if p.Fields["q"] == "" || p.Fields["role"] != "Choose admin or member." {
		t.Errorf("fields = %v", p.Fields)
	}
}

func TestServiceUpdateValidation(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ctx := context.Background()
	adminID := insertUser(t, db, "Dewi", "dewi@svc.test", "admin")
	admin := auth.User{ID: adminID, Role: "admin"}
	target := insertUser(t, db, "Budi", "budi@svc.test", "member")

	_, err := s.Update(ctx, admin, target, Change{}, "127.0.0.1")
	problem(t, err, 400)

	_, err = s.Update(ctx, admin, target, Change{Role: ptr("owner")}, "127.0.0.1")
	if p := problem(t, err, 400); p.Fields["role"] != "Choose admin or member." {
		t.Errorf("fields = %v", p.Fields)
	}

	_, err = s.Update(ctx, admin, adminID, Change{IsActive: ptr(false)}, "127.0.0.1")
	problem(t, err, 409)
	_, err = s.Update(ctx, admin, adminID, Change{Role: ptr("member")}, "127.0.0.1")
	problem(t, err, 409)

	_, err = s.Update(ctx, admin, target+1000, Change{Role: ptr("admin")}, "127.0.0.1")
	problem(t, err, 404)

	if got := auditActions(t, db); len(got) != 0 {
		t.Errorf("rejected changes were audited: %v", got)
	}
}

func TestServiceDeactivate(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ctx := context.Background()
	admin := auth.User{ID: insertUser(t, db, "Dewi", "dewi@svc.test", "admin"), Role: "admin"}
	budi := insertUser(t, db, "Budi Santoso", "budi@svc.test", "member")
	insertLoan(t, db, budi, "borrowed")
	insertLoan(t, db, budi, "returned")
	insertToken(t, db, budi, "budi-session")

	_, err := s.Update(ctx, admin, budi, Change{IsActive: ptr(false)}, "127.0.0.1")
	if p := problem(t, err, 409); p.Message != "Budi Santoso still has 1 book on loan. Deactivate after it is returned." {
		t.Errorf("message = %q", p.Message)
	}
	insertLoan(t, db, budi, "borrowed")
	_, err = s.Update(ctx, admin, budi, Change{IsActive: ptr(false)}, "127.0.0.1")
	if p := problem(t, err, 409); p.Message != "Budi Santoso still has 2 books on loan. Deactivate after they are returned." {
		t.Errorf("message = %q", p.Message)
	}

	if _, err := db.Exec(`UPDATE loans SET status = 'returned' WHERE user_id = ?`, budi); err != nil {
		t.Fatal(err)
	}
	u, err := s.Update(ctx, admin, budi, Change{IsActive: ptr(false)}, "127.0.0.1")
	if err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if u.Active {
		t.Error("user is still active")
	}
	var revoked sql.NullTime
	db.QueryRow(`SELECT revoked_at FROM refresh_tokens WHERE token_hash = 'budi-session'`).Scan(&revoked)
	if !revoked.Valid {
		t.Error("deactivated user's session was not revoked")
	}

	if _, err := s.Update(ctx, admin, budi, Change{IsActive: ptr(false)}, "127.0.0.1"); err != nil {
		t.Fatalf("deactivating twice: %v", err)
	}
	u, err = s.Update(ctx, admin, budi, Change{IsActive: ptr(true)}, "127.0.0.1")
	if err != nil || !u.Active {
		t.Fatalf("activate: %+v, %v", u, err)
	}

	got := auditActions(t, db)
	if strings.Join(got, ",") != "deactivate,activate" {
		t.Errorf("audit = %v, want deactivate,activate", got)
	}
}

func TestServiceChangeRole(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ctx := context.Background()
	admin := auth.User{ID: insertUser(t, db, "Dewi", "dewi@svc.test", "admin"), Role: "admin"}
	budi := insertUser(t, db, "Budi", "budi@svc.test", "member")
	insertLoan(t, db, budi, "borrowed")

	u, err := s.Update(ctx, admin, budi, Change{Role: ptr("admin")}, "10.0.0.7")
	if err != nil || u.Role != "admin" {
		t.Fatalf("promote: %+v, %v", u, err)
	}
	if _, err := s.Update(ctx, admin, budi, Change{Role: ptr("admin")}, "10.0.0.7"); err != nil {
		t.Fatalf("same role again: %v", err)
	}

	var actor uint64
	var ip, from, to string
	err = db.QueryRow(`SELECT user_id, ip, JSON_VALUE(detail, '$.from'), JSON_VALUE(detail, '$.to') FROM audit_logs WHERE action = 'role_change'`).Scan(&actor, &ip, &from, &to)
	if err != nil {
		t.Fatalf("audit row: %v", err)
	}
	if actor != admin.ID || ip != "10.0.0.7" || from != "member" || to != "admin" {
		t.Errorf("audit = %d %s %s→%s", actor, ip, from, to)
	}
	if got := auditActions(t, db); len(got) != 1 {
		t.Errorf("unchanged role was audited again: %v", got)
	}
}
