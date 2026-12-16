package database_test

import (
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
	"testing"
)

func TestSchema(t *testing.T) {
	db := testdb.New(t, "000001_foundation", "000002_books")
	testdb.Exec(t, db, `INSERT INTO users(name,email,password_hash) VALUES('A','a@example.org','x');
INSERT INTO books(title,isbn) VALUES('A','9789793062792'),('B',NULL),('C',NULL)`)
	for _, q := range []string{`INSERT INTO users(name,email,password_hash) VALUES('B','a@example.org','x')`, `INSERT INTO books(title,isbn) VALUES('D','9789793062792')`, `UPDATE books SET stock_available=2 WHERE id=1`} {
		if _, err := db.Exec(q); err == nil {
			t.Error(q)
		}
	}
	testdb.Apply(t, db, "000002_books", "down")
	testdb.Apply(t, db, "000001_foundation", "down")
}
