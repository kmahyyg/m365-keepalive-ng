# m365dev-keepalive-ng

A headless, single-user local tool that keeps your Microsoft 365 Developer Subscription alive by periodically calling MS Graph API endpoints on a schedule.

## Background

Microsoft 365 Developer Subscriptions require demonstrable active usage of the M365 platform within each 90-day window to remain free. This tool automates that by running scheduled Graph API calls using your Azure AD app credentials.

## Architecture

- **Backend:** Go binary (chi router, SQLite via modernc.org/sqlite, robfig/cron)
- **Frontend:** SvelteKit 2 + Svelte 5, Tailwind CSS v4 + DaisyUI v5, TypeScript (static SPA embedded in binary)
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
./bin/m365keepalive --listen 127.0.0.1:18080 --db ~/.m365keepalive/data.db
# allow access from other devices on your internal network:
./bin/m365keepalive --listen 0.0.0.0:18080 --no-browser
# print version:
./bin/m365keepalive --version
```

By default, the app only listens on `127.0.0.1:18080`. Use `--listen 0.0.0.0:18080` to make it reachable from other devices on your internal network. The app opens your default browser at `http://localhost:18080` on startup unless `--no-browser` is specified.

## First-Run Setup

1. Set a local password to protect the web UI
2. Add an Azure AD app registration (tenant ID, client ID, client secret, your user UPN/object ID)
3. Click **Test** to verify the credentials connect to Graph API
4. Go to **Tasks**, pick an API endpoint and a cron expression, and save
5. Tasks run automatically on schedule; use **Run Now** for immediate execution

## Supported Graph API Endpoints

| Key | Description | Required Permission | Type |
|-----|-------------|---------------------|------|
| `user_get` | Get user profile | `User.Read.All` | Read |
| `users_list` | List all users | `User.Read.All` | Read |
| `mail_list` | List user messages | `Mail.Read` | Read |
| `mail_folders` | List mail folders | `Mail.Read` | Read |
| `calendar_events` | List calendar events | `Calendars.Read` | Read |
| `contacts_list` | List user contacts | `Contacts.Read` | Read |
| `directory_roles` | List directory roles | `Directory.Read.All` | Read |
| `mailbox_settings` | Get mailbox settings | `MailboxSettings.Read` | Read |
| `onedrive_root` | List OneDrive root | `Files.Read.All` | Read |
| `presence_get` | Get user presence | `Presence.Read.All` | Read |
| `people_list` | List relevant people | `People.Read.All` | Read |
| `teams_list` | List all teams | `Team.ReadBasic.All` | Read |
| `sites_list` | List SharePoint sites | `Sites.Read.All` | Read |
| `groups_list` | List groups | `Group.Read.All` | Read |
| `todo_create_delete` | Create and delete a To Do task | `Tasks.ReadWrite.All` | Read-Write |
| `file_upload_delete` | Upload and delete a file on OneDrive | `Files.ReadWrite.All` | Read-Write |
| `mail_send_self` | Send an email to self | `Mail.Send` | Read-Write |

> **Note:** Read-Write tasks perform write operations (create then delete, or send mail). Use a dedicated Azure AD account to avoid data loss.
>
> OneNote Graph APIs are not included because Microsoft no longer supports app-only tokens for those APIs as of March 31, 2025. This tool uses Client Credentials app-only auth.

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
│       ├── graph/      # Graph API client, task catalog, and complex task runners
│       ├── logger/     # Structured JSON logger
│       ├── oauth/      # Client Credentials token fetcher
│       └── scheduler/  # Cron job manager (robfig/cron)
├── frontend/
│   ├── src/
│   │   ├── lib/        # API client, types, shared components
│   │   └── routes/     # SvelteKit pages (dashboard, apps, tasks, logs)
│   ├── package.json
│   └── svelte.config.js
├── docs/
│   ├── plan/           # Implementation plans
│   └── user-initial-config-on-entra-id.md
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
