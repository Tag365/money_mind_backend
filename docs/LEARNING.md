# Learning Go with this project

This guide has three parts: how to read the code, where each Go idea shows
up, and a list of exercises that build the rest of the backend (issues #1–#5).

Before you start, take the official [Tour of Go](https://go.dev/tour/) up to
and including "Methods and interfaces". Keep
[Go by Example](https://gobyexample.com/) open while you work.

## 1. Follow one request through the code

Read the files in this order. Follow `POST /v1/accounts`:

1. **`cmd/api/main.go`** – the program starts here. It loads the config,
   connects to the database, runs migrations and starts the HTTP server. Note
   how `run()` returns errors instead of crashing.
2. **`internal/server/server.go`** – builds the router. Requests pass through
   the middleware (`Logger` → `Recoverer` → `RequireToken`) and then reach a
   handler.
3. **`internal/httpx/middleware.go`** – what each middleware does.
4. **`internal/account/handler.go`** – `create` decodes the JSON, validates
   it, calls the store and writes the response.
5. **`internal/account/account.go`** – the types and `Validate`.
6. **`internal/account/store.go`** – the SQL. `Create` uses a transaction so
   the account and its opening balance statement are written together.
7. **`internal/database/migrations/0001_init.sql`** – the tables.
8. **`internal/account/handler_test.go`** and **`store_test.go`** – how it's
   tested, with a fake store and with a real database.

Then read `internal/statement/` – same layout, now you'll recognise it.

## 2. Go ideas and where to find them

| Idea | Where |
|------|-------|
| Packages, exported (`Upper`) vs unexported (`lower`) names | every file |
| Structs and JSON struct tags | `account/account.go` |
| Pointers for optional values (`*int` → JSON `null`) | `Account.ClosingDay` |
| Named types and constants as enums | `account.Type` |
| Methods (value and pointer receivers) | `CreateInput.Validate`, `*PostgresStore` |
| Interfaces, declared where they are used | `account.Store`, `server.Pinger` |
| Errors as values, wrapping with `%w`, `errors.Is` / `errors.As` | `httpx/json.go`, `store.go` |
| `defer` for cleanup | `rows.Close()`, `cancel()` |
| `context.Context` for cancellation and timeouts | every store method |
| Closures | `database.WithTx`, middleware |
| Goroutines and channels, `select` | `cmd/api/main.go` |
| `embed` to ship files inside the binary | `database/migrate.go` |
| Table-driven tests, subtests, `t.Helper`, `t.Cleanup` | `*_test.go` |
| `net/http` routing with methods and `{id}` | `Register` functions |

## 3. Running things

```bash
make db-up     # PostgreSQL in Docker
make run       # the server
make test      # fast tests, no database
make itest     # all tests including SQL
```

Useful Go commands:

```bash
go doc net/http.ServeMux     # documentation in the terminal
```

```bash
gofmt -w .                   # format everything (your editor should do it on save)
```

```bash
go test -run TestStoreCreate -v ./internal/statement   # one test, verbose
```

Use VS Code with the Go extension or GoLand: "go to definition" on any name is
the fastest way to learn the standard library.

## 4. Exercises

Do them in order. Each builds on the last. Run `make check` and `make itest`
after each one, and commit when they pass.

### Part A – finish statements (issue #2)

1. **Delete a statement.** Implement `PostgresStore.Delete` in
   `internal/statement/store.go`. The comment above it lists the steps.
   Remove the `t.Skip` line in `TestStoreDelete` and make it pass.
2. **Edit and move a statement.** Implement `PostgresStore.Update`, then
   un-skip `TestStoreUpdate`. The hard part: moving a statement between
   accounts must fix both balances.
3. **Handler tests.** In `internal/statement/handler_test.go`, write a
   `fakeStore` (copy the idea from the account package) and test create,
   get, update and delete through HTTP.
4. **Balance as of now.** `balance_cents` includes statements dated in the
   future. Add `balance_now_cents` to `GET /v1/accounts`: the balance minus
   the sum of statements with `payment_date > now()`. (Hint: a subquery.)
5. **Update the OpenAPI file** for anything you changed.

### Part B – the rest of the data (issue #3)

Create a new package for each, with the same four files. Add each to
`internal/server/server.go`. If you need a table change, add a new
migration file `0002_....sql` – never edit `0001_init.sql` after it ran.

6. **Settings** – the easiest one: `GET /v1/settings`,
   `PUT /v1/settings/{key}`. Try `INSERT ... ON CONFLICT (key) DO UPDATE`.
7. **Tags** – CRUD, with `parent_id`. Decide what deleting a parent does
   (move children up? refuse?) and write a test for it.
8. **Tags on statements** – add `tags: [uuid]` to `Statement`, stored in
   `statement_tags`. Write them in the same transaction as the statement.
9. **Transfers** – `POST /v1/transfers` creates two statements that point at
   each other (`transfer_id`), in one transaction. Deleting one deletes both.
10. **Totals** – `GET /v1/totals?from=...&to=...&tz=Europe/Berlin` grouped by
    month in the user's time zone. Look up `date_trunc('month', payment_date
    AT TIME ZONE $1)`. Validate `tz` with `time.LoadLocation`.
11. **Bulk import** – `POST /v1/statements/bulk` that inserts many statements
    in one transaction. Importing the same file twice must not duplicate
    anything (client IDs plus `ON CONFLICT DO NOTHING` get you most of the way).
12. **CSV export** – `GET /v1/export.csv` using `encoding/csv`, writing rows
    straight to the `http.ResponseWriter` while reading them from the database.

### Part C – recurring statements (issue #4)

13. **Occurrence dates.** Write a pure function
    `Occurrence(start time.Time, unit string, every, n int) time.Time` with
    lots of table-driven tests (Jan 31 + 1 month = Feb 28, leap years, ...).
    The Dart version is `RecurrenceUnit.occurrence` in the app.
14. **Recurrence endpoints** – create, edit, stop.
15. **The job.** A goroutine started in `main.go` with a `time.Ticker` that
    creates due statements. It must be safe to run twice at once (try
    `SELECT ... FOR UPDATE SKIP LOCKED`) and must catch up after downtime.
    Stop it cleanly when the server shuts down (pass it `ctx`).

### Part D – deploy (issue #5)

16. `docker compose up --build` runs the whole thing. Put it on your server
    behind Tailscale or WireGuard, add HTTPS (e.g. Caddy as a reverse proxy).
17. Backups: a scheduled `pg_dump`, and actually try restoring one.

## When you're stuck

- Read the error message completely; Go's are usually precise.
- `go vet ./...` catches many mistakes the compiler doesn't.
- Add `t.Logf(...)` in a test and run it with `-v`.
- `make db-shell` and run your SQL by hand first.
