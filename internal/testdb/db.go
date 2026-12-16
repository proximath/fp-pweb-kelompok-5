// Package testdb creates isolated databases only when explicitly configured.
package testdb

import (
	"crypto/rand"
	"database/sql"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"os"
	"path/filepath"
	"testing"
)

func New(t *testing.T, versions ...string) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run MariaDB tests")
	}
	c, e := mysql.ParseDSN(dsn)
	if e != nil || c.DBName != "" {
		t.Fatal("test DSN must have no database name")
	}
	c.ParseTime = true
	c.MultiStatements = true
	base, e := sql.Open("mysql", c.FormatDSN())
	if e != nil {
		t.Fatal(e)
	}
	var b [10]byte
	if _, e = rand.Read(b[:]); e != nil {
		t.Fatal(e)
	}
	c.DBName = fmt.Sprintf("libra_test_%x", b)
	if _, e = base.Exec("CREATE DATABASE " + c.DBName); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		defer base.Close()
		if _, err := base.Exec("DROP DATABASE " + c.DBName); err != nil {
			t.Error(err)
		}
	})
	db, e := sql.Open("mysql", c.FormatDSN())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	for _, v := range versions {
		Apply(t, db, v, "up")
	}
	return db
}
func Apply(t *testing.T, db *sql.DB, v, dir string) {
	t.Helper()
	data, e := os.ReadFile(filepath.Join("../../migrations", v+"."+dir+".sql"))
	if e != nil {
		t.Fatal(e)
	}
	Exec(t, db, string(data))
}
func Exec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, e := db.Exec(q, args...); e != nil {
		t.Fatal(e)
	}
}
func Loans(t *testing.T, db *sql.DB) {
	Exec(t, db, `CREATE TABLE loans(id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,user_id BIGINT UNSIGNED,book_id BIGINT UNSIGNED,status ENUM('borrowed','returned'))`)
}
