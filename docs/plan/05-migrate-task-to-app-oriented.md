# Migrate Tasks to App-Oriented Scheduling

## Summary

Migrate tasks from API-targeted scheduling (`app + api + cron`) to app-targeted scheduling (`app + enabled state`). Each Azure AD app can have one task. A running task sends Graph API calls at the app's configured interval, randomly selecting one API from the global API selection each tick.

This version does not support database migration from older task schemas. Because the application has not gone live, users must delete or recreate the database before using this version.

## Key Changes

- Replace task behavior with one app-targeted task per Azure AD app.
- Remove task-level API selection and cron expression from the UI and API behavior.
- Add task controls for Start, Stop, and Delete.
- Show task counters for API calls sent, succeeded, and failed since task creation, calculated from `activity_logs`.
- Add global configuration for selected Graph APIs.
- Add per-app outgoing API call interval, with a minimum of 3 seconds to enforce no faster than 20 requests per minute per app.
- Add global working-time configuration:
  - default weekdays: Monday through Friday
  - default hours: 09:00 to 22:00 server local time
- Add password change support on the configuration page.
- Add app filtering on the activity logs page.

## Backend Implementation

- Keep the initialization schema as the source of truth:
  - `oauth_apps` includes `interval_seconds INTEGER NOT NULL DEFAULT 180`
  - `tasks` includes `id`, `app_id`, `enabled`, `last_run_at`, and `created_at`
  - old `tasks.api_key` and `tasks.cron_expr` are not supported
- On startup, validate the database schema and return a clear error if an old database is detected.
- Store global Graph API and working-time configuration in `app_config` as JSON.
- Expose configuration APIs:
  - `GET /api/config`
  - `PUT /api/config`
- Update task APIs:
  - `GET /api/tasks` returns task counters
  - `POST /api/tasks` accepts only `app_id`
  - `PUT /api/tasks/{id}` updates enabled state
  - `DELETE /api/tasks/{id}` deletes the app task
- Update scheduler behavior:
  - one worker per enabled app task
  - wait for the app interval before each automatic call
  - skip calls outside configured working time
  - randomly choose one selected Graph API per tick
  - update `last_run_at` after successful execution
- Continue logging each Graph call with `task_id`, `app_id`, `app_name`, `api_key`, status, error, and elapsed time.
- Add `POST /api/auth/change-password`, requiring current password and clearing sessions after success.
- Add `app_id` filtering to `GET /api/logs`.

## Frontend Implementation

- Update the Tasks page:
  - create tasks by selecting an existing Azure AD app
  - remove API and cron inputs
  - show app name, status, counters, and last run
  - provide Start, Stop, and Delete actions
- Add a Configuration page:
  - Graph API selection from the catalog
  - weekday and hour working-time controls
  - per-app interval controls
  - password change form
- Add the Configuration page to navigation.
- Update Logs page with an Azure AD app filter.
- Update Dashboard to show app task runtime status instead of cron next runs.

## Test Plan

- Run `cd backend && go test ./...`.
- Run `cd frontend && pnpm run build`.
- Run `make build` or `cd backend && go build -o ../bin/m365keepalive .` after copying frontend static assets.
- Manual checks:
  - fresh database initializes successfully
  - old database fails startup with the recreate-database error
  - task creation requires only an app
  - duplicate app tasks are rejected
  - Start, Stop, and Delete work
  - counters update from activity logs
  - Logs app filter returns entries for the selected app
  - config rejects intervals below 3 seconds
  - scheduler skips calls outside working time
  - password change invalidates the current session

## Assumptions

- "Local time" means the server process local timezone.
- Random API selection means one selected Graph API per app interval tick.
- Users must recreate the database when upgrading from any older task schema.
