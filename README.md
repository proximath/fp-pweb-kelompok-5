# Web Programming Final Project: Libra

Libra is a library management web app. It covers the whole lending cycle, from a searchable catalog to borrowing, returns, due dates and penalties for late returns. Libra also lets readers review books and keep a reading list with personalized recommendations.

## Members

| Nama | NRP | Github |
| --------------- | --------------- | --------------- |
| I Gede Made Adi Putra Adnyana | 5025251153 | `@proximath` |
| Cokorda Bagus Laksmana Iswara | 5025251273 | `@proogramer-u` |
| Ananda Rasyid Putra Santoso | 5025231130 | `@Rasyid637` |


## Stack

- Backend: Go 1.24 (`net/http`, `database/sql`), `github.com/go-sql-driver/mysql`, `golang.org/x/crypto/bcrypt`
- Database: MariaDB 10.11 (XAMPP), migrations with [golang-migrate](https://github.com/golang-migrate/migrate)
- Frontend: pages rendered by Go `html/template`, vanilla JavaScript (`fetch`) for actions, Bootstrap 5 from a CDN
- External API: Gramedia search (book lookup, store price, reading list recommendations)

## Setup

You need Go 1.24 or newer and MariaDB, e.g. from [XAMPP](https://www.apachefriends.org/). Run every command from the repository root. The app reads `.env` and the `frontend/` folder relative to the folder you start it in.

1. Start MySQL/MariaDB in the XAMPP control panel.
2. Create the database:
   ```
   /opt/lampp/bin/mariadb -u root -e "CREATE DATABASE libra CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"
   ```
   (or create `libra` in phpMyAdmin with collation `utf8mb4_unicode_ci`).
3. Create your settings file and fill it in:
   ```
   cp .env.example .env
   ```

   | Variable | Meaning |
   | --- | --- |
   | `DATABASE_URL` | MariaDB connection, e.g. `root@tcp(127.0.0.1:3306)/libra` (XAMPP's `root` has no password) |
   | `HTTP_ADDR` | Address the server listens on (default `127.0.0.1:8080`) |
   | `JWT_SECRET` | Random string of at least 32 bytes, e.g. `head -c 32 /dev/urandom \| base64` |
   | `ADMIN_EMAIL`, `ADMIN_PASSWORD` | The admin account the seed creates (password 8–72 characters) |
   | `DEMO_PASSWORD` | Password for the demo members (optional; without it no demo members are created) |
   | `SIGNUP_LIMIT` | Sign-ups allowed per IP address per 15 minutes |

   `.env` is ignored by git. Never commit it.
4. Create the tables, add the admin and the demo data, and start the server:
   ```
   go run ./backend/cmd/migrate
   go run ./backend/cmd/seed -demo
   go run ./backend/cmd/server
   ```
5. Open `http://127.0.0.1:8080`.

## Demo data

`seed -demo` adds 25 books in 12 categories and three members. Their password is `DEMO_PASSWORD`:

| Account | Shows |
| --- | --- |
| `ADMIN_EMAIL` | Admin menu: manage books, loans and users |
| `demo@example.org` (Ayu) | A normal member: an active loan, a returned loan, a review, a reading list and recommendations |
| `budi@example.org` (Budi) | A loan two days overdue, borrowing is refused until it is returned |
| `citra@example.org` (Citra) | Returned a book late, so borrowing is paused for a few days |

## Tests

The tests create and drop their own temporary databases on the MariaDB server given in `TEST_DATABASE_URL`. Without it, database tests are skipped.

```
TEST_DATABASE_URL='root@tcp(127.0.0.1:3306)/' go test ./...
go vet ./...
```

## Project layout

```
backend/
  cmd/server/      web server: API, pages and static files
  cmd/migrate/     applies the database migrations
  cmd/seed/        admin account and demo data
  internal/        one package per module: auth, user, books, reviews, loan,
                   readinglist, gramedia, httpx (shared helpers), web (templates)
  migrations/      golang-migrate SQL files
frontend/
  templates/       layout, navbar and one template per page
  static/          JavaScript, CSS and images
```
