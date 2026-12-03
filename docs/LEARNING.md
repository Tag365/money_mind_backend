# Learning Go with this project

Written for someone who knows C++, Java and TypeScript (and CI, Docker,
SQL) and only needs what's specific to Go: syntax, idioms and traps. Three
parts: what's different, a short tour of the code, and exercises that build
the rest of the backend (issues #2–#4). Deployment (#5) is left out on
purpose: nothing about it is specific to Go.

## Reading list

- [A Tour of Go](https://go.dev/tour/): skim it in an hour or two. Run the
  examples about slices, interfaces and goroutines.
- [The Go spec](https://go.dev/ref/spec): short and readable. Look things up
  in it rather than in blog posts.
- [Effective Go](https://go.dev/doc/effective_go) and
  [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments): the
  idioms reviewers expect.
- [100 Go Mistakes](https://100go.co/): the gotchas, grouped by topic.

## Coming from C++ / Java / TS

| You know | In Go |
|----------|-------|
| Classes, inheritance | Structs plus methods. Embedding promotes an inner type's methods, but there is no virtual dispatch and no `super`: it's composition (`httpx.statusRecorder`). |
| `implements` (Java) | Interfaces are satisfied structurally, like TS. Declare small ones where they're used (`account.Store`, `server.Pinger`), not next to the implementation. |
| Exceptions | Errors are return values: `if err != nil { return fmt.Errorf("context: %w", err) }`. `%w` wraps; `errors.Is` checks for a sentinel value and `errors.As` for a type (`httpx.WriteError`). `panic` is for bugs only. |
| RAII / `finally` | `defer` runs when the **function** returns, not the block, and evaluates its arguments right away. A `defer` inside a loop is usually a mistake. |
| Constructors, overloading, default args | None of them. Use `NewX(...)` functions, and make the zero value useful when you can (an empty `bytes.Buffer` works). For optional values, use a pointer (`*int`) or an options struct. |
| `public`/`private` | An upper-case first letter means exported from the **package**. Everything in one package (one directory) sees everything else. An `internal/` directory can't be imported from outside its parent. |
| `null` / `undefined` | Every type has a zero value (`0`, `""`, `false`, `nil`). Struct fields are never "missing", so `*T` is how you say "optional" (`Account.ClosingDay`). |
| Java reference semantics | Structs, like C++, are copied on assignment and when passed. Pointers are explicit but have no arithmetic. Returning `&local` is fine: escape analysis moves it to the heap. |
| `std::vector`, `ArrayList` | Slices are a (pointer, len, cap) view of an array. `append` may or may not reallocate, so two slices can share or stop sharing memory. Always use the result: `s = append(s, x)`. |
| Enums | A named type plus constants (`account.Type`). Nothing stops invalid values, so write a `Valid()` method. Use `iota` for numeric ones. |
| Generics | Supported since Go 1.18, with constraints (`func Map[T, U any](...)`), but methods can't have their own type parameters. Most code doesn't need generics; interfaces usually do the job. |
| async/await, Promises | Goroutines (`go f()`) are cheap, and blocking calls are fine, so functions aren't split into async and sync. Cancellation and deadlines travel in `context.Context` as the first argument (every store method). Channels and `select` coordinate them (`cmd/api/main.go`). |
| Threads + locks | `sync.Mutex`, `sync.WaitGroup` and `errgroup` all exist. Always run tests with `-race` (CI does). |
| Build systems | `go build`, `go test`, `go vet`, `gofmt`. A module is `go.mod`, a package is a directory. Unused imports and unused variables are compile **errors**. |

### Traps worth knowing up front

1. **A nil pointer inside an interface isn't nil.** If `var p *MyErr = nil; var err error = p`, then `err != nil` is true. Return a literal `nil` for "no error", never a typed nil pointer.
2. **Maps** are unordered (random iteration order, on purpose) and crash the program on concurrent writes; it's a fatal error, not a race. Protect them with a mutex.
3. **Value vs pointer receivers.** A method on `T` gets a copy, so changes are lost. If any method needs `*T`, make them all `*T`. Only `*T` satisfies an interface with pointer-receiver methods.
4. **`for i, v := range s`**: `v` is a copy. Since Go 1.22 each iteration gets new variables, so closures capturing them are safe.
5. **Strings** are immutable byte sequences, not UTF-16. `len(s)` counts bytes, and `range s` yields runes.
6. **Shadowing with `:=`**: in `x, err := ...` inside an `if` or a closure, `err` can be a new variable that hides the outer one. `go vet` catches some of these cases.
7. **JSON** silently ignores unexported fields, and a nil slice encodes as `null` (see `account.PostgresStore.List`).

## Tour of the code

Follow `POST /v1/accounts`:

1. `cmd/api/main.go`: wiring, graceful shutdown with `signal.NotifyContext` and a goroutine.
2. `internal/server/server.go`: standard library `ServeMux` with method and `{id}` patterns, and middleware as `func(http.Handler) http.Handler`.
3. `internal/account/handler.go` → `account.go` → `store.go`: decode and validate, then the SQL in a transaction (`database.WithTx` takes a closure).
4. `internal/account/*_test.go`: table-driven tests, `httptest`, and a fake that satisfies the interface.
5. `internal/database/`: the pgx pool, migrations embedded with `//go:embed`, and `dbtest`, which gives every integration test its own schema.

`internal/statement/` has the same layout, with the exercises in it.

## Go tooling worth knowing

```bash
go test -race -run 'TestStoreUpdate$' -v ./internal/statement
```

```bash
go doc net/http.ServeMux
```

```bash
go test -cover ./...
```

- `gofmt` isn't optional in Go culture; set your editor (gopls) to format on save.
- `go vet` comes with Go; [staticcheck](https://staticcheck.dev/) is the usual stricter linter.
- `go mod tidy` after adding or removing imports; `go.sum` is the lockfile.
- The `make` targets in the README are shortcuts for these; `make itest` needs `make db-up`.

## Exercises

Each one states the requirement, not the steps. Where a test exists, it is
the spec. Run `make check` and `make itest` before each commit.

### A. Statements (issue #2)

1. **`statement.PostgresStore.Delete`**: un-skip `TestStoreDelete`.
2. **`statement.PostgresStore.Update`**, including moving a statement between
   accounts: un-skip `TestStoreUpdate`. Think about lock order: two updates
   moving statements in opposite directions between the same accounts must
   not deadlock. Write a test that runs those two updates in parallel
   goroutines (`sync.WaitGroup` or `errgroup`).
3. **Handler tests for statements** with a fake `Store`. Then pull the shared
   test helpers into a package, or don't, and decide whether the duplication
   bothers you more than the extra coupling would. Go culture tolerates
   ("a little copying is better than a little dependency").
4. **`balance_now_cents`** on accounts: the balance minus statements with
   `payment_date > now()`.
5. **Pagination** for `GET /v1/statements` (keyset pagination, not OFFSET).
6. Optional: generate the server interfaces from `api/openapi.yaml` with
   [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) and compare it
   with the hand-written handlers.

### B. Remaining endpoints (issue #3)

Add a package per feature and register it in `server.go`. Schema changes go
in a new `0002_*.sql`; never edit a migration that has already run.

7. **Settings**: `GET /v1/settings` and `PUT /v1/settings/{key}` (an upsert).
8. **Tags** with `parent_id`. Choose and test what deleting a parent does.
9. **Tags on statements** (`statement_tags`), written in the statement's transaction.
10. **Transfers**: two linked statements in one transaction. Deleting either deletes both.
11. **Totals by month in the client's time zone** (`?tz=Europe/Berlin`).
    Validate it with `time.LoadLocation`, and group in SQL with `AT TIME ZONE`.
12. **Bulk import**: idempotent when the same file is imported twice. Consider
    `pgx.CopyFrom` or `pgx.Batch` and measure the speed difference.
13. **CSV export** streamed straight from `rows` to the `http.ResponseWriter`
    (`encoding/csv`), without building it in memory.
14. Replace the hand-written scanning with `pgx.CollectRows` and
    `pgx.RowToStructByName`, or try [sqlc](https://sqlc.dev/), and decide
    which you'd keep.

### C. Recurring statements (issue #4)

15. **`Occurrence(start, unit, every, n)`** as a pure function with thorough
    table tests: month-end clamping, leap years, DST changes. Port the logic
    from `RecurrenceUnit.occurrence` in the app.
16. **Recurrence endpoints**: create, edit, stop.
17. **The job**: a goroutine with a `time.Ticker`, started from `main` and
    stopped through `ctx`, with `main` waiting for it to finish. It must be
    safe when two server instances run it at once (`FOR UPDATE SKIP LOCKED`)
    and catch up after downtime.

### D. Go extras

18. Structured JSON logs (`slog.NewJSONHandler`) and a request ID passed
    through `context.Context` (`context.WithValue` with an unexported key type).
19. `net/http/pprof` on a separate admin listener; profile the bulk import.
20. A benchmark (`func BenchmarkX(b *testing.B)`, with `b.Loop()`) and a fuzz
    test (`func FuzzX(f *testing.F)`) for `Occurrence`.
