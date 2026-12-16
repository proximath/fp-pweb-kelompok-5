package main

import (
	"database/sql"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

type demoLoan struct {
	isbn            string
	borrowedDaysAgo int
	dueInDays       int
	returned        bool
	returnedDaysAgo int
}

type demoShelfItem struct {
	isbn   string
	status string
}

type demoMember struct {
	name, email string
	loans       []demoLoan
	shelf       []demoShelfItem
}

const (
	laskarPelangi = "9789793062792"
	bumiManusia   = "9789799731234"
)

var demoMembers = []demoMember{
	{
		name:  "Ayu Wulandari",
		email: "demo@example.org",
		loans: []demoLoan{
			{isbn: laskarPelangi, borrowedDaysAgo: 20, dueInDays: -13, returned: true, returnedDaysAgo: 14},
			{isbn: bumiManusia, borrowedDaysAgo: 3, dueInDays: 4},
		},
		shelf: []demoShelfItem{{laskarPelangi, "read"}, {bumiManusia, "reading"}},
	},
	{
		name:  "Budi Santoso",
		email: "budi@example.org",
		loans: []demoLoan{
			{isbn: laskarPelangi, borrowedDaysAgo: 9, dueInDays: -2},
		},
		shelf: []demoShelfItem{{bumiManusia, "want_to_read"}},
	},
	{
		name:  "Citra Lestari",
		email: "citra@example.org",
		loans: []demoLoan{
			{isbn: bumiManusia, borrowedDaysAgo: 10, dueInDays: -3, returned: true, returnedDaysAgo: 1},
		},
		shelf: []demoShelfItem{{laskarPelangi, "want_to_read"}},
	},
}

func (l demoLoan) penaltyDays() int {
	if !l.returned {
		return 0
	}
	late := -l.returnedDaysAgo - l.dueInDays
	return max(late, 0) * 2
}

func members(db *sql.DB, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, m := range demoMembers {
		if _, err := tx.Exec(`INSERT INTO users (name, email, password_hash) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE id = id`, m.name, m.email, hash); err != nil {
			return err
		}
		var userID uint64
		var loans int
		err := tx.QueryRow(`SELECT u.id, (SELECT COUNT(*) FROM loans l WHERE l.user_id = u.id) FROM users u WHERE u.email = ?`, m.email).Scan(&userID, &loans)
		if err != nil {
			return err
		}
		if loans == 0 {
			if err := seedLoans(tx, userID, m.loans); err != nil {
				return fmt.Errorf("loans of %s: %w", m.email, err)
			}
		}
		for _, item := range m.shelf {
			_, err := tx.Exec(`INSERT INTO reading_list_items (user_id, book_id, status)
SELECT ?, id, ? FROM books WHERE isbn = ? AND deleted_at IS NULL
ON DUPLICATE KEY UPDATE user_id = user_id`, userID, item.status, item.isbn)
			if err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func seedLoans(tx *sql.Tx, userID uint64, loans []demoLoan) error {
	for _, l := range loans {
		status := "borrowed"
		if l.returned {
			status = "returned"
		}
		res, err := tx.Exec(`INSERT INTO loans (user_id, book_id, borrowed_at, due_date, returned_at, status, penalty_days)
SELECT ?, id, NOW() - INTERVAL ? DAY, CURDATE() + INTERVAL ? DAY, IF(?, NOW() - INTERVAL ? DAY, NULL), ?, ?
FROM books WHERE isbn = ? AND deleted_at IS NULL`,
			userID, l.borrowedDaysAgo, l.dueInDays, l.returned, l.returnedDaysAgo, status, l.penaltyDays(), l.isbn)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return fmt.Errorf("book %s is missing", l.isbn)
		}
		if l.returned {
			continue
		}
		res, err = tx.Exec(`UPDATE books SET stock_available = stock_available - 1 WHERE isbn = ? AND stock_available > 0`, l.isbn)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return fmt.Errorf("no copy of %s left", l.isbn)
		}
	}
	_, err := tx.Exec(`
UPDATE users u
JOIN (
  SELECT user_id, MAX(returned_at + INTERVAL penalty_days DAY) AS until
  FROM loans
  WHERE user_id = ? AND penalty_days > 0
  GROUP BY user_id
) p ON p.user_id = u.id
SET u.blocked_until = GREATEST(COALESCE(u.blocked_until, p.until), p.until)`, userID)
	return err
}
