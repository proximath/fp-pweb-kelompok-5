package user

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"
)

func testTx(t *testing.T) *sql.Tx {
	t.Helper()
	dsn := os.Getenv("LIBRA_TEST_DSN")
	if dsn == "" {
		t.Skip("LIBRA_TEST_DSN is not set")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { tx.Rollback() })
	return tx
}

func insertUser(t *testing.T, tx *sql.Tx, name, email, role string) int64 {
	t.Helper()
	res, err := tx.Exec(`INSERT INTO users (name, email, password_hash, role) VALUES (?, ?, 'hash', ?)`, name, email, role)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}

func insertLoan(t *testing.T, tx *sql.Tx, userID int64, status string) {
	t.Helper()
	res, err := tx.Exec(`INSERT INTO books (title, stock_total, stock_available) VALUES ('Book', 5, 5)`)
	if err != nil {
		t.Fatalf("insert book: %v", err)
	}
	bookID, _ := res.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO loans (user_id, book_id, due_date, status) VALUES (?, ?, CURDATE(), ?)`, userID, bookID, status); err != nil {
		t.Fatalf("insert loan: %v", err)
	}
}

func insertToken(t *testing.T, tx *sql.Tx, userID int64, hash string) {
	t.Helper()
	if _, err := tx.Exec(`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES (?, ?, NOW() + INTERVAL 7 DAY)`, userID, hash); err != nil {
		t.Fatalf("insert token: %v", err)
	}
}

func TestByID(t *testing.T) {
	tx := testTx(t)
	repo := NewRepository(tx)
	ctx := context.Background()
	id := insertUser(t, tx, "Ayu Wulandari", "ayu@repo.test", "member")

	u, err := repo.ByID(ctx, id)
	if err != nil {
		t.Fatalf("ByID: %v", err)
	}
	if u.Name != "Ayu Wulandari" || u.Email != "ayu@repo.test" || u.Role != "member" || !u.IsActive || u.PasswordHash != "hash" || u.BlockedUntil != nil {
		t.Errorf("unexpected user: %+v", u)
	}

	if _, err := repo.ByID(ctx, id+1000000); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing user: err = %v, want ErrNotFound", err)
	}

	if _, err := tx.Exec(`UPDATE users SET deleted_at = NOW() WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ByID(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted user: err = %v, want ErrNotFound", err)
	}
}

func TestByIDReadsBlockedUntil(t *testing.T) {
	tx := testTx(t)
	repo := NewRepository(tx)
	id := insertUser(t, tx, "Budi", "budi@repo.test", "member")
	if _, err := tx.Exec(`UPDATE users SET blocked_until = '2026-12-22 16:00:00' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}

	u, err := repo.ByID(context.Background(), id)
	if err != nil {
		t.Fatalf("ByID: %v", err)
	}
	if u.BlockedUntil == nil || u.BlockedUntil.Format("2006-01-02 15:04") != "2026-12-22 16:00" {
		t.Errorf("BlockedUntil = %v", u.BlockedUntil)
	}
}

func TestUpdateProfile(t *testing.T) {
	tx := testTx(t)
	repo := NewRepository(tx)
	ctx := context.Background()
	id := insertUser(t, tx, "Ayu", "ayu@repo.test", "member")
	insertUser(t, tx, "Budi", "budi@repo.test", "member")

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
	tx := testTx(t)
	repo := NewRepository(tx)
	ctx := context.Background()
	id := insertUser(t, tx, "Ayu", "ayu@repo.test", "member")

	if err := repo.UpdatePasswordHash(ctx, id, "new-hash"); err != nil {
		t.Fatalf("UpdatePasswordHash: %v", err)
	}
	if u, _ := repo.ByID(ctx, id); u.PasswordHash != "new-hash" {
		t.Errorf("PasswordHash = %q", u.PasswordHash)
	}
}

func TestSetRoleAndActive(t *testing.T) {
	tx := testTx(t)
	repo := NewRepository(tx)
	ctx := context.Background()
	id := insertUser(t, tx, "Ayu", "ayu@repo.test", "member")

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
	tx := testTx(t)
	repo := NewRepository(tx)
	ctx := context.Background()
	for _, q := range []string{"DELETE FROM reading_list_items", "DELETE FROM reviews", "DELETE FROM loans", "DELETE FROM refresh_tokens", "DELETE FROM audit_logs", "DELETE FROM users"} {
		if _, err := tx.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	ayu := insertUser(t, tx, "Ayu Wulandari", "ayu@repo.test", "member")
	insertUser(t, tx, "Budi Santoso", "budi@repo.test", "member")
	insertUser(t, tx, "Dewi Sartika", "dewi@repo.test", "admin")
	insertUser(t, tx, "Percent 100%", "pct@repo.test", "member")
	gone := insertUser(t, tx, "Zed Gone", "zed@repo.test", "member")
	if _, err := tx.Exec(`UPDATE users SET deleted_at = NOW() WHERE id = ?`, gone); err != nil {
		t.Fatal(err)
	}
	insertLoan(t, tx, ayu, "borrowed")
	insertLoan(t, tx, ayu, "borrowed")
	insertLoan(t, tx, ayu, "returned")

	names := func(items []ListItem) []string {
		out := []string{}
		for _, it := range items {
			out = append(out, it.Name)
		}
		return out
	}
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
			got := names(items)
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
	tx := testTx(t)
	repo := NewRepository(tx)
	ctx := context.Background()
	id := insertUser(t, tx, "Ayu", "ayu@repo.test", "member")

	if n, err := repo.ActiveLoanCount(ctx, id); err != nil || n != 0 {
		t.Fatalf("no loans: n = %d, err = %v", n, err)
	}
	insertLoan(t, tx, id, "borrowed")
	insertLoan(t, tx, id, "returned")
	if n, err := repo.ActiveLoanCount(ctx, id); err != nil || n != 1 {
		t.Errorf("one active loan: n = %d, err = %v", n, err)
	}
}

func TestRevokeRefreshTokens(t *testing.T) {
	tx := testTx(t)
	repo := NewRepository(tx)
	ctx := context.Background()
	ayu := insertUser(t, tx, "Ayu", "ayu@repo.test", "member")
	budi := insertUser(t, tx, "Budi", "budi@repo.test", "member")
	insertToken(t, tx, ayu, "aaaa-current")
	insertToken(t, tx, ayu, "aaaa-other-1")
	insertToken(t, tx, ayu, "aaaa-other-2")
	insertToken(t, tx, budi, "bbbb-current")

	revoked := func(hash string) bool {
		var r sql.NullTime
		if err := tx.QueryRow(`SELECT revoked_at FROM refresh_tokens WHERE token_hash = ?`, hash).Scan(&r); err != nil {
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
