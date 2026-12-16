package loan

import (
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
)

func TestMigration(t *testing.T) {
	db := testdb.New(t, "000001_foundation", "000002_books", "000003_loans")
	testdb.Exec(t, db, `INSERT INTO users (name, email, password_hash) VALUES ('Ayu', 'ayu@example.org', 'x');
INSERT INTO books (title) VALUES ('Bumi Manusia');
INSERT INTO loans (user_id, book_id, due_date) VALUES (1, 1, CURDATE() + INTERVAL 7 DAY)`)

	bad := []string{
		`INSERT INTO loans (user_id, book_id, due_date) VALUES (1, 1, CURDATE())`,
		`INSERT INTO loans (user_id, book_id, due_date) VALUES (99, 1, CURDATE())`,
		`INSERT INTO loans (user_id, book_id, due_date) VALUES (1, 99, CURDATE())`,
	}
	for _, q := range bad {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}

	testdb.Exec(t, db, `UPDATE loans SET status = 'returned', returned_at = NOW() WHERE status = 'borrowed';
INSERT INTO loans (user_id, book_id, due_date) VALUES (1, 1, CURDATE());
UPDATE loans SET status = 'returned', returned_at = NOW() WHERE status = 'borrowed';
INSERT INTO loans (user_id, book_id, due_date) VALUES (1, 1, CURDATE())`)

	var n int
	db.QueryRow(`SELECT COUNT(*) FROM loans`).Scan(&n)
	if n != 3 {
		t.Errorf("loans = %d, want 3: a returned loan must not block borrowing the same book again", n)
	}

	testdb.Apply(t, db, "000003_loans", "down")
	testdb.Apply(t, db, "000003_loans", "up")
}
