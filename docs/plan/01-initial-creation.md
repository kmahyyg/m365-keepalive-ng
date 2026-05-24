# Plan: m365dev-keepalive-ng

## Context

Microsoft 365 Developer Subscription requires demonstrable active usage of the M365 platform (MS Graph API calls across multiple workloads) within each 90-day window to remain free. This tool automates that by periodically calling a user-selected set of Graph API endpoints on a schedule, using Client Credentials OAuth2 (fully automated, no user interaction after initial setup). The app is a single-user local tool: a Go binary that serves a web UI, opens the browser on startup, and runs a background scheduler.

**OAuth2 choice: Client Credentials flow.** The user provides Azure AD app credentials (client_id, client_secret, tenant_id). The app obtains access tokens automatically using `client_credentials` grant — no browser redirect or user login to MS is needed. Tokens expire in ~1 hour and are re-fetched automatically. The user must also provide their M365 user ID or UPN (email) so user-specific endpoints like `/users/{userId}/messages` can be called.

---

## Architecture Overview

```
m365dev-keepalive-ng/
├── backend/
│   ├── go.mod
│   ├── main.go                  # entry point: open browser, start server
│   ├── internal/
│   │   ├── db/                  # SQLite schema + queries (modernc.org/sqlite)
│   │   ├── auth/                # local password auth + session middleware
│   │   ├── oauth/               # Client Credentials token fetcher + cache
│   │   ├── graph/               # Graph API client + predefined task catalog
│   │   ├── scheduler/           # cron scheduler (robfig/cron/v3)
│   │   ├── api/                 # chi HTTP handlers
│   │   └── logger/              # slog JSON logger + DB writer
│   └── static/                  # embedded frontend dist (go:embed)
├── frontend/
│   ├── package.json
│   ├── tailwind.config.js
│   ├── src/
│   │   ├── index.html           # SPA shell
│   │   ├── css/main.css         # Tailwind + DaisyUI imports
│   │   └── js/
│   │       ├── main.js          # client-side router + page loader
│   │       ├── api.js           # fetch wrapper (reads session cookie)
│   │       └── pages/           # login.js, dashboard.js, apps.js, tasks.js, logs.js
│   └── dist/                    # pnpm build output (embedded by Go)
└── Makefile
```

---

## Database Schema (SQLite)

```sql
CREATE TABLE app_config (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
-- keys: password_hash, setup_done

CREATE TABLE oauth_apps (
    id            TEXT PRIMARY KEY,   -- UUID
    name          TEXT NOT NULL,
    tenant_id     TEXT NOT NULL,
    client_id     TEXT NOT NULL,
    client_secret TEXT NOT NULL,
    user_id       TEXT NOT NULL,      -- M365 user UPN or object ID for /users/{userId}/* calls
    created_at    DATETIME NOT NULL
);

-- cached access tokens (re-fetched when expired, no refresh_token needed)
CREATE TABLE oauth_tokens (
    app_id       TEXT PRIMARY KEY REFERENCES oauth_apps(id),
    access_token TEXT NOT NULL,
    expiry       DATETIME NOT NULL,
    updated_at   DATETIME NOT NULL
);

CREATE TABLE tasks (
    id          TEXT PRIMARY KEY,
    app_id      TEXT NOT NULL REFERENCES oauth_apps(id),
    api_key     TEXT NOT NULL,        -- key into predefined catalog
    cron_expr   TEXT NOT NULL,        -- standard 5-field cron
    enabled     INTEGER NOT NULL DEFAULT 1,
    last_run_at DATETIME,
    created_at  DATETIME NOT NULL
);

CREATE TABLE activity_logs (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    ts         DATETIME NOT NULL,
    level      TEXT NOT NULL,         -- "info" | "warn" | "error"
    event_type TEXT NOT NULL,         -- "api_call" | "user_action" | "auth" | "scheduler"
    payload    TEXT NOT NULL          -- JSON blob
);
```

---

## Go Backend

### Libraries
- `modernc.org/sqlite` — pure-Go SQLite, no CGO, cross-platform
- `github.com/go-chi/chi/v5` — lightweight HTTP router
- `golang.org/x/oauth2` — OAuth2 client (used for client_credentials grant)
- `github.com/robfig/cron/v3` — cron scheduler
- `golang.org/x/crypto/bcrypt` — password hashing
- `github.com/google/uuid` — UUID generation
- `log/slog` (stdlib) — structured JSON logging

### main.go responsibilities
1. Parse flags: `--listen` (default `127.0.0.1:18080`), `--db` (default `~/.m365keepalive/data.db`), `--no-browser` (default false), `--version`
2. Initialize DB (run migrations inline via `db.Exec`)
3. Start HTTP server
4. Unless `--no-browser` is set, open default browser to the local listen URL using `os/exec` (`open` on macOS, `xdg-open` on Linux, `start` on Windows)

### Local Auth (`internal/auth`)
- `POST /api/auth/setup` — first-run; bcrypt-hash password, store in `app_config`
- `POST /api/auth/login` — verify password, generate 32-byte random session token, store with 24h expiry in `app_config`, set `Set-Cookie: session=<token>; HttpOnly; SameSite=Strict; Path=/`
- `POST /api/auth/logout` — delete session from `app_config`
- `GET /api/auth/status` — returns `{"setup_done": bool, "logged_in": bool}`
- Middleware: all `/api/*` except `/api/auth/*` require valid non-expired session cookie

### OAuth2 Client Credentials (`internal/oauth`)
No browser redirect. Flow per API call:
1. Check `oauth_tokens` for app_id; if access_token exists and `expiry > now + 60s`, use it
2. Otherwise: POST to `https://login.microsoftonline.com/{tenant_id}/oauth2/v2.0/token` with `grant_type=client_credentials`, `client_id`, `client_secret`, `scope=https://graph.microsoft.com/.default`
3. Store new token in `oauth_tokens`

`internal/oauth` exposes a `TokenSource(appID string) (string, error)` function used by the graph client.

`POST /api/oauth-apps/:id/test` — verify credentials by fetching a token and calling `GET /users/{userId}` to confirm connectivity.

### Graph API Task Catalog (`internal/graph`)
Static map. All endpoints use application permissions (Client Credentials). `{userId}` is substituted from `oauth_apps.user_id` at runtime.

| Key | Description | Endpoint | Required App Permission |
|-----|-------------|----------|------------------------|
| `user_get` | Get user profile | `GET /users/{userId}` | `User.Read.All` |
| `users_list` | List all users | `GET /users?$top=10` | `User.Read.All` |
| `mail_list` | List user messages | `GET /users/{userId}/messages?$top=10` | `Mail.Read` |
| `mail_folders` | List mail folders | `GET /users/{userId}/mailFolders` | `Mail.Read` |
| `calendar_events` | List calendar events | `GET /users/{userId}/events?$top=10` | `Calendars.Read` |
| `onedrive_root` | List OneDrive root | `GET /users/{userId}/drive/root/children` | `Files.Read.All` |
| `onedrive_recent` | Recent files | `GET /users/{userId}/drive/recent` | `Files.Read.All` |
| `teams_list` | List all teams | `GET /teams?$top=10` | `Team.ReadBasic.All` |
| `sites_list` | List SharePoint sites | `GET /sites?search=*` | `Sites.Read.All` |
| `groups_list` | List groups | `GET /groups?$top=10` | `Group.Read.All` |

Each task execution: get token via `oauth.TokenSource` → HTTP GET to `https://graph.microsoft.com/v1.0{endpoint}` → log result (HTTP status, truncated response body) to `activity_logs`.

### Scheduler (`internal/scheduler`)
- Single `robfig/cron/v3` instance, started at server startup
- On startup: load all enabled tasks from DB, register each with its cron expression and a job ID map (`taskID → cron.EntryID`)
- On task create/enable: `cron.AddFunc(expr, jobFn)`, store entry ID
- On task delete/disable: `cron.Remove(entryID)`
- Each job: call graph client, write JSON log to `activity_logs`, update `tasks.last_run_at`

### REST API (`internal/api`)
```
GET  /api/auth/status
POST /api/auth/setup
POST /api/auth/login
POST /api/auth/logout

GET    /api/oauth-apps
POST   /api/oauth-apps
DELETE /api/oauth-apps/:id
POST   /api/oauth-apps/:id/test     (verify credentials + connectivity)

GET  /api/graph/catalog             (list predefined task catalog)

GET    /api/tasks
POST   /api/tasks
PUT    /api/tasks/:id               (update cron_expr, enabled)
DELETE /api/tasks/:id
POST   /api/tasks/:id/run           (manual trigger, synchronous)

GET  /api/logs?page=1&limit=50&event_type=
GET  /api/status                    (scheduler: next run times per task)
```

All responses: `Content-Type: application/json`. Errors: `{"error": "message"}`.

### Logging (`internal/logger`)
Wraps `slog` with a custom handler that writes to both stdout (text) and `activity_logs` table (JSON payload). Every Graph API call and user action (login, logout, app add/delete, task create/run) is logged.

---

## Frontend

### Stack
- pnpm + Tailwind CSS CLI v3 + DaisyUI v4
- Vanilla JS, no framework, no bundler
- Single `index.html` SPA shell; pages loaded by client-side router in `main.js`
- `api.js`: fetch wrapper that includes credentials (cookie) and handles 401 → redirect to login

### Pages
1. **Setup** (`/setup`) — shown when `setup_done=false`; set app password
2. **Login** (`/login`) — password entry; redirect to `/` on success
3. **Dashboard** (`/`) — summary: # apps, # tasks, recent 10 log entries, next scheduled runs
4. **OAuth Apps** (`/apps`) — list/add/delete Azure AD app registrations; "Test" button per app
5. **Tasks** (`/tasks`) — select app + API key from catalog + cron expression; enable/disable/delete; "Run Now" button
6. **Logs** (`/logs`) — paginated table of `activity_logs`; filter by event_type

### Build
`package.json` scripts:
- `build`: `tailwindcss -i src/css/main.css -o dist/css/main.css --minify && cp src/index.html dist/ && cp -r src/js dist/js`
- `dev`: `tailwindcss -i src/css/main.css -o dist/css/main.css --watch`

Makefile copies `frontend/dist` → `backend/static` before Go build. Go embeds via `//go:embed static`.

---

## Makefile

```makefile
.PHONY: build frontend backend clean

build: frontend backend

frontend:
	cd frontend && pnpm install && pnpm run build
	rm -rf backend/static && cp -r frontend/dist backend/static

backend:
	cd backend && go build -o ../bin/m365keepalive .

clean:
	rm -rf frontend/dist backend/static bin/
```

---

## Implementation Order

1. DB layer — schema init, CRUD helpers for all 5 tables
2. Auth — password setup/login/session middleware
3. OAuth client credentials — token fetch + cache
4. Graph client + catalog — HTTP client, task map, executor
5. Scheduler — cron integration, dynamic job management
6. REST API handlers — wire all endpoints with chi
7. main.go — server startup, browser open, embed static
8. Frontend — pages: login → apps → tasks → logs → dashboard

---

## Verification

1. `make build` — clean build, no errors
2. Run `./bin/m365keepalive`; browser opens to setup page
3. Set password, log in
4. Add an Azure AD app (requires a real Azure AD app registration with `client_credentials` grant and appropriate application permissions granted + admin consent)
5. Click "Test" — should return success with user profile data
6. Create a task (e.g., `user_get`, cron `0 9 * * *`)
7. Click "Run Now" — verify log entry appears in Logs page with HTTP 200
8. Confirm `activity_logs` row has correct JSON payload in SQLite
