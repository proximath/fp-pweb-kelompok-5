package readinglist

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	return testdb.New(t, "000001_foundation", "000002_books", "000003_loans", "000005_reading_list")
}

func addUser(t *testing.T, db *sql.DB, name string) uint64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO users (name, email, password_hash) VALUES (?, ?, 'x')`, name, name+"@example.org")
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return uint64(id)
}

func addBook(t *testing.T, db *sql.DB, title string, authors ...string) uint64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO books (title) VALUES (?)`, title)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	for _, name := range authors {
		var authorID int64
		if err := db.QueryRow(`SELECT id FROM authors WHERE name = ?`, name).Scan(&authorID); errors.Is(err, sql.ErrNoRows) {
			r, err := db.Exec(`INSERT INTO authors (name) VALUES (?)`, name)
			if err != nil {
				t.Fatal(err)
			}
			authorID, _ = r.LastInsertId()
		}
		testdb.Exec(t, db, `INSERT INTO book_authors (book_id, author_id) VALUES (?, ?)`, id, authorID)
	}
	return uint64(id)
}

func wantProblem(t *testing.T, err error, status int, message string) *httpx.Problem {
	t.Helper()
	var p *httpx.Problem
	if !errors.As(err, &p) || p.Status != status || (message != "" && p.Message != message) {
		t.Fatalf("err = %v, want %d %q", err, status, message)
	}
	return p
}

func TestAddUpdateRemove(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ctx := context.Background()
	ayu := addUser(t, db, "ayu")
	budi := addUser(t, db, "budi")
	book := addBook(t, db, "Laskar Pelangi", "Andrea Hirata")
	testdb.Exec(t, db, `INSERT INTO categories (name) VALUES ('Fiction')`)
	testdb.Exec(t, db, `INSERT INTO book_categories (book_id, category_id) VALUES (?, 1)`, book)

	it, err := s.Add(ctx, ayu, book, "")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if it.Status != "want_to_read" || it.Book.Title != "Laskar Pelangi" || len(it.Book.Authors) != 1 || it.Book.Authors[0].Name != "Andrea Hirata" || len(it.Book.Categories) != 1 {
		t.Errorf("added item: %+v", it)
	}
	_, err = s.Add(ctx, ayu, book, "reading")
	wantProblem(t, err, 409, "This book is already on your reading list.")
	if _, err := s.Add(ctx, budi, book, "read"); err != nil {
		t.Errorf("another member adding the same book: %v", err)
	}

	p := wantProblem(t, func() error { _, err := s.Add(ctx, ayu, 0, "finished"); return err }(), 400, "")
	if p.Fields["book_id"] == "" || p.Fields["status"] == "" {
		t.Errorf("fields = %v", p.Fields)
	}
	_, err = s.Add(ctx, ayu, 999, "")
	wantProblem(t, err, 404, "")

	it, err = s.Update(ctx, ayu, book, "reading")
	if err != nil || it.Status != "reading" {
		t.Fatalf("Update: %+v, %v", it, err)
	}
	if it, err = s.Update(ctx, ayu, book, "reading"); err != nil || it.Status != "reading" {
		t.Errorf("same status again: %+v, %v", it, err)
	}
	_, err = s.Update(ctx, ayu, book, "")
	wantProblem(t, err, 400, "")
	_, err = s.Update(ctx, ayu, 999, "read")
	wantProblem(t, err, 404, "This book isn't on your reading list.")

	if err := s.Remove(ctx, ayu, book); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	wantProblem(t, s.Remove(ctx, ayu, book), 404, "")
	if l, _ := s.List(ctx, budi, ""); len(l.Items) != 1 {
		t.Error("removing ayu's item touched budi's list")
	}
}

func TestList(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ctx := context.Background()
	ayu := addUser(t, db, "ayu")
	first := addBook(t, db, "Bumi Manusia", "Pramoedya Ananta Toer")
	second := addBook(t, db, "Sapiens", "Yuval Noah Harari")
	third := addBook(t, db, "Educated")
	gone := addBook(t, db, "Gone")
	for i, b := range []uint64{first, second, third, gone} {
		testdb.Exec(t, db, `INSERT INTO reading_list_items (user_id, book_id, status, added_at) VALUES (?, ?, ?, NOW() - INTERVAL ? DAY)`,
			ayu, b, []string{"want_to_read", "want_to_read", "read", "reading"}[i], 10-i)
	}
	testdb.Exec(t, db, `UPDATE books SET deleted_at = NOW() WHERE id = ?`, gone)

	l, err := s.List(ctx, ayu, "")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(l.Items) != 3 || l.Items[0].Book.Title != "Educated" || l.Items[2].Book.Title != "Bumi Manusia" {
		t.Errorf("newest first without deleted books: %+v", l.Items)
	}
	if l.Counts != (Counts{WantToRead: 2, Reading: 0, Read: 1}) {
		t.Errorf("counts = %+v", l.Counts)
	}
	if l.Items[0].Book.Authors == nil || len(l.Items[0].Book.Authors) != 0 {
		t.Error("a book without authors must have an empty list, not null")
	}

	l, _ = s.List(ctx, ayu, "want_to_read")
	if len(l.Items) != 2 || l.Counts.Read != 1 {
		t.Errorf("filtered list: %d items, counts %+v", len(l.Items), l.Counts)
	}
	_, err = s.List(ctx, ayu, "lost")
	wantProblem(t, err, 400, "")

	empty, _ := s.List(ctx, addUser(t, db, "budi"), "")
	if empty.Items == nil || len(empty.Items) != 0 {
		t.Errorf("empty list = %+v", empty)
	}
}
