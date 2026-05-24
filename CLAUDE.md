# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build and Run

```sh
make build          # Full build: frontend (pnpm install + vite build) then Go binary -> bin/m365keepalive
make frontend       # Build frontend only, copies dist -> backend/static
make backend        # Build Go binary only (assumes backend/static exists)
make dev-backend    # Run backend with `go run .` (serves on :18080)
make clean          # Remove all build artifacts
```

Frontend dev server (with API proxy to :18080):
```sh
cd frontend && pnpm dev
```

There are no tests in this project currently.

## Architecture

Single-binary Go server with an embedded SvelteKit SPA. The frontend is built as a static site (adapter-static), copied into `backend/static/`, and embedded via `//go:embed all:static` at compile time.

**Backend** (`backend/`): Go 1.25, chi router, pure-Go SQLite (modernc.org/sqlite), robfig/cron scheduler. All packages live under `internal/` — no exported library API. The dependency graph flows one way: `main` -> `api` -> `{auth, oauth, graph, scheduler}` -> `{db, logger}`.

**Frontend** (`frontend/`): SvelteKit 2 + Svelte 5, Tailwind CSS v4 + DaisyUI v5, TypeScript. Built as a fully client-side SPA with `fallback: 'index.html'`. During development, Vite proxies `/api` to the Go backend.

**Data flow**: The scheduler runs cron jobs that call `graph.Client.RunTaskByID`, which fetches an OAuth token via `oauth.Service`, hits the MS Graph API, and logs results. The web UI is a CRUD interface over oauth_apps and tasks, plus log viewing.

**Key design decisions**:
- All timestamps are stored as integer unix epoch seconds (not RFC3339 strings)
- SQLite is configured with `MaxOpenConns(1)` and WAL mode
- OAuth uses Client Credentials flow (no user-interactive auth)
- The graph task catalog is a hardcoded slice in `graph/graph.go` — adding a new GET endpoint means adding to `Catalog`; complex multi-step tasks (write operations) use a `RunFunc` callback pattern defined in `graph/complex_tasks.go`
- Session tokens are stored in `app_config` table, not a separate sessions table
