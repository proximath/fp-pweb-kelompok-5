package main

import "database/sql"

func demo(db *sql.DB) error {
	tx, e := db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var ready bool
	if e = tx.QueryRow(`SELECT COUNT(*)=2 FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name IN ('loans','reviews')`).Scan(&ready); e != nil {
		return e
	}
	if _, e = tx.Exec(`INSERT INTO categories(name) VALUES('Fiction') ON DUPLICATE KEY UPDATE id=id`); e != nil {
		return e
	}
	for _, b := range []struct {
		isbn, title, author, shelf, synopsis string
		year                                 int
	}{
		{"9789793062792", "Laskar Pelangi", "Andrea Hirata", "B-12", "Ten children fight to keep their small school on Belitung island open.", 2005},
		{"9789799731234", "Bumi Manusia", "Pramoedya Ananta Toer", "B-14", "A young writer finds his voice in colonial Java.", 1980},
	} {
		res, e := tx.Exec(`INSERT INTO books(isbn,title,shelf_location,synopsis,published_year,language,stock_total,stock_available)
SELECT ?,?,?,?,?,'Indonesian',3,3 FROM DUAL WHERE NOT EXISTS(SELECT 1 FROM books WHERE isbn=?)`, b.isbn, b.title, b.shelf, b.synopsis, b.year, b.isbn)
		if e != nil {
			return e
		}
		count, e := res.RowsAffected()
		if e != nil {
			return e
		}
		if count == 1 {
			id, e := res.LastInsertId()
			if e != nil {
				return e
			}
			if _, e = tx.Exec(`INSERT INTO authors(name) SELECT ? FROM DUAL WHERE NOT EXISTS(SELECT 1 FROM authors WHERE name=?)`, b.author, b.author); e != nil {
				return e
			}
			if _, e = tx.Exec(`INSERT INTO book_authors SELECT ?,MIN(id) FROM authors WHERE name=?`, id, b.author); e != nil {
				return e
			}
			if _, e = tx.Exec(`INSERT INTO book_categories SELECT ?,id FROM categories WHERE name='Fiction'`, id); e != nil {
				return e
			}
		}
		if ready {
			_, e = tx.Exec(`INSERT INTO reviews(user_id,book_id,rating,body)
SELECT u.id,b.id,5,'I loved the characters and the setting.'
FROM users u JOIN books b ON b.isbn=?
WHERE u.email='demo@example.org' AND b.deleted_at IS NULL
AND EXISTS(SELECT 1 FROM loans WHERE user_id=u.id AND book_id=b.id)
AND NOT EXISTS(SELECT 1 FROM reviews WHERE user_id=u.id AND book_id=b.id)`, b.isbn)
			if e != nil {
				return e
			}
		}
	}
	return tx.Commit()
}
