# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build and Run

```sh
make build          # Full build: frontend (pnpm install + vite build) then Go binary -> bin/m365keepalive
make frontend       # Build frontend only, copies dist -> backend/static
make backend        # Build Go binary only (assumes backend/static exists)
make dev-backend    # Run backend with `go run .` (serves on 127.0.0.1:18080)
make clean          # Remove all build artifacts
```

Frontend dev server (with API proxy to :18080):
```sh
cd frontend && pnpm dev
```

Backend CLI flags (defaults shown):
```sh
./bin/m365keepalive --listen 127.0.0.1:18080 --db ~/.m365keepalive/data.db --no-browser=false
./bin/m365keepalive --version
```

Run the one existing backend test:
```sh
cd backend && go test ./...
```

## Architecture

Single-binary Go server with an embedded SvelteKit SPA. The frontend is built as a static site (adapter-static), copied into `backend/static/`, and embedded via `//go:embed all:static` at compile time.

**Backend** (`backend/`): Go 1.25, chi router, pure-Go SQLite (modernc.org/sqlite). All packages live under `internal/` — no exported library API. The dependency graph flows one way: `main` -> `api` -> `{auth, oauth, graph, scheduler}` -> `{db, logger}`.

**Frontend** (`frontend/`): SvelteKit 2 + Svelte 5, Tailwind CSS v4 + DaisyUI v5, TypeScript. Built as a fully client-side SPA with `fallback: 'index.html'`. During development, Vite proxies `/api` to the Go backend.

**Data flow**: The scheduler runs per-app goroutine workers that fire on each app's `interval_seconds` timer. Each tick picks a random API key from `SelectedAPIKeys` (global config) and calls `graph.Client.RunTaskAPI`. The manual run endpoint (`POST /tasks/{id}/run`) calls `RunTaskByID`, which always uses `Catalog[0].Key`. Workers check `isWorkingTime` before executing — calls outside configured weekdays/hours are silently skipped.

**Key design decisions**:
- All timestamps are stored as integer unix epoch seconds (not RFC3339 strings)
- SQLite is configured with `MaxOpenConns(1)` and WAL mode
- OAuth uses Client Credentials flow (no user-interactive auth)
- The graph task catalog is a hardcoded slice in `graph/graph.go` — adding a new GET endpoint means adding to `Catalog`; complex multi-step tasks (write operations) use a `RunFunc` callback pattern defined in `graph/complex_tasks.go`
- Session tokens are stored in `app_config` table, not a separate sessions table
- Auth is single-user, single-session: every login clears all existing sessions
- Each `oauth_app` can have at most one `task` (enforced in `createTask`)
- Schema validation runs on DB open; if the schema is incompatible (e.g. old `api_key`/`cron_expr` columns on `tasks`, or missing `interval_seconds` on `oauth_apps`), startup fails with a fatal error — delete and recreate the DB

## Extending the Graph API

**Read-only task**: Add an entry to the `Catalog` slice in `graph/graph.go`. Each entry needs an ID, display name, description, required permissions, and the API path.

**Complex/write task**: Add a `RunFunc` callback in `graph/complex_tasks.go` and reference it from the catalog entry. The callback receives an HTTP client with a valid bearer token already attached.

## Frontend Patterns

Routes map to `frontend/src/routes/` directories. All API calls go through the typed wrapper in `frontend/src/lib/api.ts`. Reactive state uses Svelte 5 `$state` runes; shared auth state lives in `frontend/src/lib/auth.svelte.ts`. TypeScript strict mode is enabled — avoid `any`.

## Database

Schema is defined inline in `backend/internal/db/db.go` (no migration files). Tables: `app_config` (key-value store including sessions), `oauth_apps`, `oauth_tokens`, `tasks`, `activity_logs`. To add a column, alter the `CREATE TABLE` statement and handle the upgrade manually if the DB already exists in production.
