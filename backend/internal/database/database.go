package database

import (
	"context"
	"database/sql"
	"github.com/go-sql-driver/mysql"
	"github.com/joho/godotenv"
	"log"
	"os"
	"time"
)

func Open(dsn string) (*sql.DB, error) {
	c, e := mysql.ParseDSN(dsn)
	if e != nil {
		return nil, e
	}
	c.ParseTime = true
	c.Loc = time.Local
	c.MultiStatements = false
	c.Timeout = 4 * time.Second
	db, e := sql.Open("mysql", c.FormatDSN())
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(20)
	db.SetConnMaxLifetime(3 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if e = db.PingContext(ctx); e != nil {
		db.Close()
		return nil, e
	}
	return db, nil
}
func Connect() *sql.DB {
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		log.Fatal("Invalid .env")
	}
	db, err := Open(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal("Check DATABASE_URL and MariaDB availability.")
	}
	return db
}
