package main

import (
	"database/sql"
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
	"golang.org/x/crypto/bcrypt"
)

func seedAll(t *testing.T, db *sql.DB) {
	t.Helper()
	if err := demo(db); err != nil {
		t.Fatal(err)
	}
	if err := members(db, "member123"); err != nil {
		t.Fatal(err)
	}
	if err := demo(db); err != nil {
		t.Fatal(err)
	}
}

func TestMembers(t *testing.T) {
	db := testdb.New(t, "000001_foundation", "000002_books", "000003_loans", "000004_reviews", "000005_reading_list")
	seedAll(t, db)
	seedAll(t, db)

	var users, loans, borrowed, shelf, reviews int
	err := db.QueryRow(`SELECT
  (SELECT COUNT(*) FROM users WHERE role = 'member'),
  (SELECT COUNT(*) FROM loans),
  (SELECT COUNT(*) FROM loans WHERE status = 'borrowed'),
  (SELECT COUNT(*) FROM reading_list_items),
  (SELECT COUNT(*) FROM reviews)`).Scan(&users, &loans, &borrowed, &shelf, &reviews)
	if err != nil || users != 3 || loans != 4 || borrowed != 2 || shelf != 4 || reviews != 2 {
		t.Fatalf("users %d, loans %d, borrowed %d, shelf %d, reviews %d, %v", users, loans, borrowed, shelf, reviews, err)
	}

	var laskar, bumi int
	db.QueryRow(`SELECT (SELECT stock_available FROM books WHERE isbn = ?), (SELECT stock_available FROM books WHERE isbn = ?)`, laskarPelangi, bumiManusia).Scan(&laskar, &bumi)
	if laskar != 2 || bumi != 2 {
		t.Errorf("stock: Laskar %d, Bumi %d; want 2 and 2", laskar, bumi)
	}

	var overdue int
	db.QueryRow(`SELECT DATEDIFF(CURDATE(), l.due_date) FROM loans l JOIN users u ON u.id = l.user_id WHERE u.email = 'budi@example.org' AND l.status = 'borrowed'`).Scan(&overdue)
	if overdue != 2 {
		t.Errorf("Budi's loan is %d days overdue, want 2", overdue)
	}

	var penalty int
	var paused bool
	db.QueryRow(`SELECT l.penalty_days, u.blocked_until > NOW() FROM loans l JOIN users u ON u.id = l.user_id WHERE u.email = 'citra@example.org'`).Scan(&penalty, &paused)
	if penalty != 4 || !paused {
		t.Errorf("Citra: penalty %d, paused %v; want 4 and true", penalty, paused)
	}

	var ayuPaused sql.NullTime
	var hash string
	db.QueryRow(`SELECT blocked_until, password_hash FROM users WHERE email = 'demo@example.org'`).Scan(&ayuPaused, &hash)
	if ayuPaused.Valid {
		t.Error("Ayu returned on time but is paused")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte("member123")) != nil {
		t.Error("demo password not set")
	}
}

func TestMembersKeepExistingAccounts(t *testing.T) {
	db := testdb.New(t, "000001_foundation", "000002_books", "000003_loans", "000004_reviews", "000005_reading_list")
	testdb.Exec(t, db, `INSERT INTO users (name, email, password_hash) VALUES ('Budi', 'budi@example.org', 'kept')`)
	seedAll(t, db)
	var hash string
	db.QueryRow(`SELECT password_hash FROM users WHERE email = 'budi@example.org'`).Scan(&hash)
	if hash != "kept" {
		t.Error("an existing password was overwritten")
	}
}
