# Go Library API

A small REST API for a library. Admins manage books, and members sign up, borrow books, and pay a fine when they return them late.

Built with Go, Fiber v3, and MySQL. Runs with a single `docker compose up`.

## Features

- Book catalog with search and pagination
- Sign up and log in with JWT, passwords hashed with bcrypt
- Borrow and return books, with stock updated in the same database transaction
- Database migrations run automatically on startup

## Getting started

Requires Docker. Go 1.27 is only needed if you want to run the app outside Docker.

```bash
cp .env.example .env      # then change the passwords and set JWT_SECRET (32+ characters)
docker compose up --build
curl http://localhost:8080/health   # {"status":"ok"}
```

To run the app with Go and keep only MySQL in Docker:

```bash
docker compose up -d mysql
go run ./cmd/api
```

## API

🔓 public · 🔑 needs `Authorization: Bearer <token>` · 👑 admin only

| Method | Path | Access | Description |
|---|---|---|---|
| GET | `/health` | 🔓 | App and database status |
| POST | `/users/register` | 🔓 | Sign up `{name, email, password}` |
| POST | `/users/login` | 🔓 | Log in `{email, password}` and get a token |
| GET | `/users/me` | 🔑 | Your profile |
| GET | `/books?q=&page=&limit=` | 🔓 | List and search books by title or author |
| GET | `/books/:id` | 🔓 | Book details |
| POST | `/books` | 👑 | Add a book `{title, author, isbn, stock}` |
| PUT | `/books/:id` | 👑 | Update a book |
| DELETE | `/books/:id` | 👑 | Delete a book that has never been borrowed |
| POST | `/loans` | 🔑 | Borrow a book `{book_id}` |
| GET | `/loans/me` | 🔑 | Your loan history |
| POST | `/loans/:id/return` | 🔑 | Return a book (borrower or admin) |

Errors look like `{"error": "message"}`. Error messages are in Indonesian.

### Loan rules

- Up to 3 books at a time
- Loan period is 7 days
- Late fine is Rp1,000 per day, and a partial day counts as a full day

### Creating an admin

New users are always members. Sign up, promote the account in MySQL, then log in again to get a token with the new role:

```bash
docker compose exec mysql mysql -u library -p library -e "UPDATE users SET role = 'admin' WHERE email = 'you@example.com';"
```

## Tests

The integration tests in `cmd/api` call every endpoint against a real MySQL database. Start the test database first. It runs on port 3307 and keeps its data in memory, so your development data is never touched.

```bash
docker compose up -d --wait mysql-test
go test ./...
```

To run only the unit tests, without a database:

```bash
go test -short ./...
```
