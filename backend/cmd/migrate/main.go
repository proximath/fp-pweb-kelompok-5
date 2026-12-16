package main

import (
	"database/sql"
	"github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	driver "github.com/golang-migrate/migrate/v4/database/mysql"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/joho/godotenv"
	"log"
	"os"
)

func main() {
	_ = godotenv.Load()
	c, e := mysql.ParseDSN(os.Getenv("DATABASE_URL"))
	if e != nil || c.DBName == "" {
		log.Fatal("Check DATABASE_URL")
	}
	c.MultiStatements = true
	db, e := sql.Open("mysql", c.FormatDSN())
	if e != nil {
		log.Fatal("Invalid connection")
	}
	d, e := driver.WithInstance(db, &driver.Config{})
	if e != nil {
		log.Fatal("Cannot initialize migration driver")
	}
	m, e := migrate.NewWithDatabaseInstance("file://backend/migrations", c.DBName, d)
	if e != nil {
		log.Fatal("Cannot open migrations")
	}
	defer m.Close()
	// Never advance past an absent teammate migration, even on a fresh checkout.
	var target uint
	for _, file := range []string{"000001_foundation", "000002_books", "000003_loans", "000004_reviews", "000005_reading_list"} {
		if _, err := os.Stat("backend/migrations/" + file + ".up.sql"); err != nil {
			break
		}
		target++
	}
	if target == 0 {
		log.Fatal("Missing migrations")
	}
	v, dirty, e := m.Version()
	if dirty || e != nil && e != migrate.ErrNilVersion || v > target {
		log.Fatal("Check schema version and migration files")
	}
	if e = m.Migrate(target); e != nil && e != migrate.ErrNoChange {
		log.Fatal("Migration failed. Check database version and schema.")
	}
	log.Printf("Schema at %06d", target)
}
