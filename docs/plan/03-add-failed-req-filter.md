# Plan: Failed API Call Counter + Level Filter

## Context

The dashboard currently shows OAuth Apps count, Tasks count, and Total Logs -- but no visibility into failures. Users need a quick way to see if API calls are failing, and a way to drill into errors on the logs page. This adds:
1. A "Failed API Calls" stat card on the dashboard
2. A "level" filter dropdown on the logs page (info/error)

## Changes

### 1. DB Layer (backend/internal/db/db.go)

Add `level` parameter to both `LogList` and `LogCount`. Build WHERE clauses dynamically when either/both `eventType` and `level` are provided. Requires adding `"strings"` to imports.

```go
func (d *DB) LogList(page, limit int, eventType, level string) ([]*LogEntry, error)
func (d *DB) LogCount(eventType, level string) (int, error)
```

Both use the same pattern: collect conditions/args slices, join with AND.

### 2. API Layer (backend/internal/api/api.go)

- **Modify `listLogs`**: Read `level` query param, pass to `LogList` and `LogCount`.
- **Add `GET /api/stats` endpoint**: Returns `{"failed_api_calls": N}` via `LogCount("api_call", "error")`. Register in the protected route group.

### 3. Frontend Types (frontend/src/lib/types.ts)

Add:
```typescript
export interface StatsResponse {
    failed_api_calls: number;
}
```

### 4. Logs Page (frontend/src/routes/logs/+page.svelte)

- Add `filterLevel` state variable (default `''`)
- Append `&level=${encodeURIComponent(filterLevel)}` to the fetch URL in `load()`
- Add a second `<select>` dropdown: All levels / info / error (reuses existing `onFilterChange`)

### 5. Dashboard (frontend/src/routes/+page.svelte)

- Fetch `/api/stats` in parallel with existing calls
- Add a 4th stat card "Failed API Calls" with `text-error` styling
- Change grid to `md:grid-cols-2 lg:grid-cols-4` for better responsiveness
- Update skeleton loading to show 4 placeholders

## Implementation Order

1. DB layer (foundation)
2. API layer (depends on DB)
3. Frontend types
4. Logs page filter
5. Dashboard stat card

## Files to Modify

- `backend/internal/db/db.go`
- `backend/internal/api/api.go`
- `frontend/src/lib/types.ts`
- `frontend/src/routes/logs/+page.svelte`
- `frontend/src/routes/+page.svelte`

## Verification

1. `make build` -- confirms Go compiles and frontend builds
2. Run backend, hit `GET /api/stats` -- should return `{"failed_api_calls": 0}` (or actual count)
3. Hit `GET /api/logs?level=error` -- should return only error-level entries
4. Start frontend dev server, check dashboard shows the new card
5. Check logs page has the level dropdown and filtering works
