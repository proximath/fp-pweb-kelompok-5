package readinglist

import (
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
)

func TestMigration(t *testing.T) {
	db := testdb.New(t, "000001_foundation", "000002_books", "000003_loans", "000004_reviews", "000005_reading_list")
	testdb.Exec(t, db, `INSERT INTO users (name, email, password_hash) VALUES ('Ayu', 'ayu@example.org', 'x');
INSERT INTO books (title) VALUES ('Bumi Manusia');
INSERT INTO reading_list_items (user_id, book_id) VALUES (1, 1)`)

	var status string
	db.QueryRow(`SELECT status FROM reading_list_items`).Scan(&status)
	if status != "want_to_read" {
		t.Errorf("default status = %q", status)
	}
	for _, q := range []string{
		`INSERT INTO reading_list_items (user_id, book_id) VALUES (1, 1)`,
		`INSERT INTO reading_list_items (user_id, book_id) VALUES (1, 99)`,
		`INSERT INTO reading_list_items (user_id, book_id) VALUES (99, 1)`,
		`UPDATE reading_list_items SET status = 'lost'`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
	testdb.Apply(t, db, "000005_reading_list", "down")
	testdb.Apply(t, db, "000005_reading_list", "up")
}
