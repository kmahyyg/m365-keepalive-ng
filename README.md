# m365dev-keepalive-ng

A headless, single-user local tool that keeps your Microsoft 365 Developer Subscription alive by periodically calling MS Graph API endpoints on a schedule.

## Background

Microsoft 365 Developer Subscriptions require demonstrable active usage of the M365 platform within each 90-day window to remain free. This tool automates that by running scheduled Graph API calls using your Azure AD app credentials.

## Architecture

- **Backend:** Go binary (chi router, SQLite via modernc.org/sqlite, robfig/cron)
- **Frontend:** Tailwind CSS v3 + DaisyUI v4 + vanilla JS, served embedded in the binary
- **Auth:** Client Credentials OAuth2 flow (no browser redirect required)
- **Storage:** SQLite at `~/.m365keepalive/data.db`

## Prerequisites

- Go 1.23+
- Node.js + pnpm
- An Azure AD app registration with:
  - Client Credentials grant enabled
  - Application permissions granted and admin-consented (see [Supported Endpoints](#supported-graph-api-endpoints))

## Build

```sh
make build
```

This runs `pnpm install && pnpm run build` for the frontend, then `go build` for the backend. The binary embeds the frontend assets.

## Run

```sh
./bin/m365keepalive
# or with custom options:
./bin/m365keepalive --port 18080 --db ~/.m365keepalive/data.db
```

The app opens your default browser at `http://localhost:18080` on startup.

## First-Run Setup

1. Set a local password to protect the web UI
2. Add an Azure AD app registration (tenant ID, client ID, client secret, your user UPN/object ID)
3. Click **Test** to verify the credentials connect to Graph API
4. Go to **Tasks**, pick an API endpoint and a cron expression, and save
5. Tasks run automatically on schedule; use **Run Now** for immediate execution

## Supported Graph API Endpoints

| Key | Description | Required Permission |
|-----|-------------|---------------------|
| `user_get` | Get user profile | `User.Read.All` |
| `users_list` | List all users | `User.Read.All` |
| `mail_list` | List user messages | `Mail.Read` |
| `mail_folders` | List mail folders | `Mail.Read` |
| `calendar_events` | List calendar events | `Calendars.Read` |
| `onedrive_root` | List OneDrive root | `Files.Read.All` |
| `onedrive_recent` | List recent files | `Files.Read.All` |
| `teams_list` | List all teams | `Team.ReadBasic.All` |
| `sites_list` | List SharePoint sites | `Sites.Read.All` |
| `groups_list` | List groups | `Group.Read.All` |

## Project Structure

```
m365dev-keepalive-ng/
├── backend/
│   ├── main.go
│   ├── go.mod
│   └── internal/
│       ├── api/        # HTTP handlers (chi)
│       ├── auth/       # Local password + session management
│       ├── db/         # SQLite schema and CRUD
│       ├── graph/      # Graph API client and task catalog
│       ├── logger/     # Structured JSON logger
│       ├── oauth/      # Client Credentials token fetcher
│       └── scheduler/  # Cron job manager (robfig/cron)
├── frontend/
│   ├── src/
│   │   ├── index.html
│   │   ├── css/main.css
│   │   └── js/         # main.js, api.js, pages/
│   ├── package.json
│   └── tailwind.config.js
├── docs/plan/          # Implementation plan
├── Makefile
└── README.md
```

## API Reference

All endpoints are under `/api`. Protected endpoints require a valid session cookie.

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| GET | `/api/auth/status` | No | Setup and login status |
| POST | `/api/auth/setup` | No | First-run password setup |
| POST | `/api/auth/login` | No | Login |
| POST | `/api/auth/logout` | Yes | Logout |
| GET | `/api/oauth-apps` | Yes | List app registrations |
| POST | `/api/oauth-apps` | Yes | Add app registration |
| DELETE | `/api/oauth-apps/:id` | Yes | Remove app registration |
| POST | `/api/oauth-apps/:id/test` | Yes | Test credentials |
| GET | `/api/graph/catalog` | Yes | List available API tasks |
| GET | `/api/tasks` | Yes | List tasks |
| POST | `/api/tasks` | Yes | Create task |
| PUT | `/api/tasks/:id` | Yes | Update task (cron, enabled) |
| DELETE | `/api/tasks/:id` | Yes | Delete task |
| POST | `/api/tasks/:id/run` | Yes | Run task immediately |
| GET | `/api/logs` | Yes | Activity logs (paginated) |
| GET | `/api/status` | Yes | Scheduler next-run times |

## Logging

All Graph API calls and user actions are logged as JSON rows in the `activity_logs` SQLite table and to stdout. The Logs page in the UI shows them with filtering by event type (`api_call`, `user_action`, `scheduler`).
