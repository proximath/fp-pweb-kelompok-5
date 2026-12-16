package user

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	return testdb.New(t, "000001_foundation", "000002_books", "000003_loans")
}

func insertUser(t *testing.T, db *sql.DB, name, email, role string) uint64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO users (name, email, password_hash, role) VALUES (?, ?, 'hash', ?)`, name, email, role)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	id, _ := res.LastInsertId()
	return uint64(id)
}

func insertLoan(t *testing.T, db *sql.DB, userID uint64, status string) {
	t.Helper()
	res, err := db.Exec(`INSERT INTO books (title) VALUES ('A book')`)
	if err != nil {
		t.Fatalf("insert book: %v", err)
	}
	bookID, _ := res.LastInsertId()
	if _, err := db.Exec(`INSERT INTO loans (user_id, book_id, due_date, status) VALUES (?, ?, CURDATE(), ?)`, userID, bookID, status); err != nil {
		t.Fatalf("insert loan: %v", err)
	}
}

func insertToken(t *testing.T, db *sql.DB, userID uint64, hash string) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES (?, ?, NOW() + INTERVAL 7 DAY)`, userID, hash); err != nil {
		t.Fatalf("insert token: %v", err)
	}
}

func TestByID(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	ctx := context.Background()
	id := insertUser(t, db, "Ayu Wulandari", "ayu@repo.test", "member")

	u, err := repo.ByID(ctx, id)
	if err != nil {
		t.Fatalf("ByID: %v", err)
	}
	if u.Name != "Ayu Wulandari" || u.Email != "ayu@repo.test" || u.Role != "member" || !u.IsActive || u.PasswordHash != "hash" || u.BlockedUntil != nil {
		t.Errorf("unexpected user: %+v", u)
	}

	if _, err := repo.ByID(ctx, id+1000); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing user: err = %v, want ErrNotFound", err)
	}

	testdb.Exec(t, db, `UPDATE users SET deleted_at = NOW() WHERE id = ?`, id)
	if _, err := repo.ByID(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted user: err = %v, want ErrNotFound", err)
	}
}

func TestByIDReadsBlockedUntil(t *testing.T) {
	db := testDB(t)
	id := insertUser(t, db, "Budi", "budi@repo.test", "member")
	testdb.Exec(t, db, `UPDATE users SET blocked_until = '2026-12-22 16:00:00' WHERE id = ?`, id)

	u, err := NewRepository(db).ByID(context.Background(), id)
	if err != nil {
		t.Fatalf("ByID: %v", err)
	}
	if u.BlockedUntil == nil || u.BlockedUntil.Format("2006-01-02 15:04") != "2026-12-22 16:00" {
		t.Errorf("BlockedUntil = %v", u.BlockedUntil)
	}
}

func TestLockByID(t *testing.T) {
	db := testDB(t)
	id := insertUser(t, db, "Ayu", "ayu@repo.test", "member")
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	u, err := NewRepository(tx).LockByID(context.Background(), id)
	if err != nil || u.ID != id {
		t.Fatalf("LockByID: %+v, %v", u, err)
	}
	if _, err := NewRepository(tx).LockByID(context.Background(), id+1000); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing user: err = %v, want ErrNotFound", err)
	}
}

func TestUpdateProfile(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	ctx := context.Background()
	id := insertUser(t, db, "Ayu", "ayu@repo.test", "member")
	insertUser(t, db, "Budi", "budi@repo.test", "member")

	if err := repo.UpdateProfile(ctx, id, "Ayu W.", "ayu.w@repo.test"); err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	u, _ := repo.ByID(ctx, id)
	if u.Name != "Ayu W." || u.Email != "ayu.w@repo.test" {
		t.Errorf("profile not saved: %+v", u)
	}

	if err := repo.UpdateProfile(ctx, id, "Ayu W.", "budi@repo.test"); !errors.Is(err, ErrEmailTaken) {
		t.Errorf("duplicate email: err = %v, want ErrEmailTaken", err)
	}
}

func TestUpdatePasswordHash(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	ctx := context.Background()
	id := insertUser(t, db, "Ayu", "ayu@repo.test", "member")

	if err := repo.UpdatePasswordHash(ctx, id, "new-hash"); err != nil {
		t.Fatalf("UpdatePasswordHash: %v", err)
	}
	if u, _ := repo.ByID(ctx, id); u.PasswordHash != "new-hash" {
		t.Errorf("PasswordHash = %q", u.PasswordHash)
	}
}

func TestSetRoleAndActive(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	ctx := context.Background()
	id := insertUser(t, db, "Ayu", "ayu@repo.test", "member")

	if err := repo.SetRole(ctx, id, "admin"); err != nil {
		t.Fatalf("SetRole: %v", err)
	}
	if err := repo.SetActive(ctx, id, false); err != nil {
		t.Fatalf("SetActive: %v", err)
	}
	u, _ := repo.ByID(ctx, id)
	if u.Role != "admin" || u.IsActive {
		t.Errorf("unexpected user: %+v", u)
	}
}

func TestList(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	ctx := context.Background()
	ayu := insertUser(t, db, "Ayu Wulandari", "ayu@repo.test", "member")
	insertUser(t, db, "Budi Santoso", "budi@repo.test", "member")
	insertUser(t, db, "Dewi Sartika", "dewi@repo.test", "admin")
	insertUser(t, db, "Percent 100%", "pct@repo.test", "member")
	gone := insertUser(t, db, "Zed Gone", "zed@repo.test", "member")
	testdb.Exec(t, db, `UPDATE users SET deleted_at = NOW() WHERE id = ?`, gone)
	insertLoan(t, db, ayu, "borrowed")
	insertLoan(t, db, ayu, "borrowed")
	insertLoan(t, db, ayu, "returned")

	tests := []struct {
		name      string
		filter    ListFilter
		wantNames []string
		wantTotal int
	}{
		{"all, sorted by name", ListFilter{Limit: 10}, []string{"Ayu Wulandari", "Budi Santoso", "Dewi Sartika", "Percent 100%"}, 4},
		{"search name", ListFilter{Query: "santo", Limit: 10}, []string{"Budi Santoso"}, 1},
		{"search email", ListFilter{Query: "dewi@", Limit: 10}, []string{"Dewi Sartika"}, 1},
		{"role filter", ListFilter{Role: "admin", Limit: 10}, []string{"Dewi Sartika"}, 1},
		{"percent is literal", ListFilter{Query: "%", Limit: 10}, []string{"Percent 100%"}, 1},
		{"underscore is literal", ListFilter{Query: "_", Limit: 10}, []string{}, 0},
		{"page 2", ListFilter{Limit: 2, Offset: 2}, []string{"Dewi Sartika", "Percent 100%"}, 4},
		{"past the end", ListFilter{Limit: 2, Offset: 10}, []string{}, 4},
		{"injection attempt is just text", ListFilter{Query: "' OR '1'='1", Limit: 10}, []string{}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items, total, err := repo.List(ctx, tt.filter)
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			got := []string{}
			for _, it := range items {
				got = append(got, it.Name)
			}
			if total != tt.wantTotal || len(got) != len(tt.wantNames) {
				t.Fatalf("got %v (total %d), want %v (total %d)", got, total, tt.wantNames, tt.wantTotal)
			}
			for i := range got {
				if got[i] != tt.wantNames[i] {
					t.Fatalf("got %v, want %v", got, tt.wantNames)
				}
			}
		})
	}

	items, _, _ := repo.List(ctx, ListFilter{Query: "ayu", Limit: 10})
	if len(items) != 1 || items[0].ActiveLoans != 2 {
		t.Errorf("Ayu's active loans: %+v", items)
	}
}

func TestActiveLoanCount(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	ctx := context.Background()
	id := insertUser(t, db, "Ayu", "ayu@repo.test", "member")

	if n, err := repo.ActiveLoanCount(ctx, id); err != nil || n != 0 {
		t.Fatalf("no loans: n = %d, err = %v", n, err)
	}
	insertLoan(t, db, id, "borrowed")
	insertLoan(t, db, id, "returned")
	if n, err := repo.ActiveLoanCount(ctx, id); err != nil || n != 1 {
		t.Errorf("one active loan: n = %d, err = %v", n, err)
	}
}

func TestRevokeRefreshTokens(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	ctx := context.Background()
	ayu := insertUser(t, db, "Ayu", "ayu@repo.test", "member")
	budi := insertUser(t, db, "Budi", "budi@repo.test", "member")
	insertToken(t, db, ayu, "aaaa-current")
	insertToken(t, db, ayu, "aaaa-other-1")
	insertToken(t, db, ayu, "aaaa-other-2")
	insertToken(t, db, budi, "bbbb-current")

	revoked := func(hash string) bool {
		var r sql.NullTime
		if err := db.QueryRow(`SELECT revoked_at FROM refresh_tokens WHERE token_hash = ?`, hash).Scan(&r); err != nil {
			t.Fatal(err)
		}
		return r.Valid
	}

	if err := repo.RevokeRefreshTokens(ctx, ayu, "aaaa-current"); err != nil {
		t.Fatalf("RevokeRefreshTokens: %v", err)
	}
	if revoked("aaaa-current") || !revoked("aaaa-other-1") || !revoked("aaaa-other-2") || revoked("bbbb-current") {
		t.Error("keep one: wrong tokens revoked")
	}

	if err := repo.RevokeRefreshTokens(ctx, ayu, ""); err != nil {
		t.Fatalf("RevokeRefreshTokens all: %v", err)
	}
	if !revoked("aaaa-current") || revoked("bbbb-current") {
		t.Error("revoke all: wrong tokens revoked")
	}
}

func TestAudit(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	ctx := context.Background()
	admin := insertUser(t, db, "Dewi", "dewi@repo.test", "admin")
	target := insertUser(t, db, "Budi", "budi@repo.test", "member")

	if err := repo.Audit(ctx, admin, "role_change", target, "127.0.0.1", `{"from":"member","to":"admin"}`); err != nil {
		t.Fatalf("Audit with detail: %v", err)
	}
	if err := repo.Audit(ctx, admin, "deactivate", target, "127.0.0.1", ""); err != nil {
		t.Fatalf("Audit without detail: %v", err)
	}

	rows, err := db.Query(`SELECT user_id, action, entity, entity_id, ip, COALESCE(JSON_VALUE(detail, '$.to'), '-') FROM audit_logs ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var actor, entityID uint64
		var action, entity, ip, to string
		if err := rows.Scan(&actor, &action, &entity, &entityID, &ip, &to); err != nil {
			t.Fatal(err)
		}
		if actor != admin || entity != "user" || entityID != target || ip != "127.0.0.1" {
			t.Errorf("unexpected row: %d %s %s %d %s", actor, action, entity, entityID, ip)
		}
		got = append(got, action+":"+to)
	}
	if len(got) != 2 || got[0] != "role_change:admin" || got[1] != "deactivate:-" {
		t.Errorf("audit rows = %v", got)
	}
}
