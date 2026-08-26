# tele-bot

Go Telegram bot using `github.com/go-telegram/bot` v1.22.0, SQLite via `github.com/mattn/go-sqlite3` (Go 1.26.x).

## Commands

```sh
go build -o tele-bot    # build
./tele-bot              # run (creates/migrates db.sqlite on startup)
go test ./...           # tests (import/export CSV, scheduler, ping)
```

## Env

Token is read from `os.Getenv("TOKEN")`; `main` loads `.env` via `loadEnv` (env.go) at startup. `.env` is gitignored. Do not commit a real token.

## Behavior

- Background monitor (net.go) pings every host every 60s (4 attempts, 500ms apart). A host flips to broken after 4 consecutive failed rounds, and back to working after 4 consecutive successful rounds; each flip sends a Telegram notification to all `sessions`.
- Background scheduler (net.go) sends the list of faulty hosts at 08:00 and 16:00 daily.
- All notification broadcasts go through `notifyAll`.

## Handlers

| Handler | Trigger | Behavior |
|---|---|---|
| `handlerStart` | `/start` | registers chat in `sessions` |
| `handlerStop` | `/stop` | removes chat from `sessions` |
| `handlerList` | `/list`, `/list err`, `/list work`, `/list all` | lists faulty / working / all hosts |
| `handlerStatus` | `/status <name>` | shows one host's status |
| `handlerAdd` | `/add` | step-by-step add (name, addr, type) via `addPending` map in default handler |
| `handlerDel` | `/del <name>` | removes a host |
| `handlerImport` | `/import` | waits for a CSV document via `importPending` map |
| `handlerExport` | `/export` | sends hosts.csv document |
| `handlerCancel` | `/cancel` | aborts pending add/import flow |
| `handlerHelp` | default handler | runs pending flows, else shows help |

## Structure

| Path | Role |
|---|---|
| `main.go` | Entrypoint; env, db init, handler registration, monitor/scheduler start |
| `env.go` | `.env` loader |
| `sql.go` | SQLite CRUD for `sessions` and `hosts` + schema migration |
| `session.go` | `/start` `/stop` handlers |
| `handlers.go` | All command handlers + CSV import/export + `/add` conversation state |
| `net.go` | ping, monitor loop, 08:00/16:00 scheduler, `notifyAll` |
| `import_export_test.go` | Tests for CSV import/export and scheduler |

SQLite schema (`hosts`): ID INTEGER PK AUTOINCREMENT, addr, name, type ("router"/"ap"), working BOOL DEFAULT TRUE, time_created. `sqlInit` rebuilds mismatched legacy tables.

## Tests & lint

`go test ./...`, `go vet ./...`. No lint tooling beyond vet.
