# Plan: Add Full Graph API Permission Support

## Context

The m365dev-keepalive-ng application keeps Microsoft 365 Developer Subscriptions alive by making scheduled Graph API calls. Currently it supports 10 read-only GET endpoints. The goal is to expand coverage to all intended permissions, including read-write operations (Tasks.ReadWrite, Files.ReadWrite.All, Mail.Send) that require POST/PUT/DELETE HTTP methods and multi-step logic (create-then-cleanup).

## Target Permissions

**Read-only (new GET catalog entries):**
- Contacts.Read
- Directory.Read.All
- MailboxSettings.Read
- Presence.Read.All
- People.Read.All

**Read-write (new complex multi-step tasks):**
- Tasks.ReadWrite (create To Do list + task, then delete both)
- Files.ReadWrite.All (upload random file, then delete it)
- Mail.Send (send email to self)

**Already covered:** Calendars.Read, Files.Read.All, Mail.Read, Sites.Read.All, User.Read.All, Group.Read.All

**Excluded:** Notes.Read.All / OneNote Graph APIs are not supported by this app-only tool. Microsoft no longer accepts app-only tokens for OneNote Graph APIs as of March 31, 2025; they require delegated app+user tokens.

## Implementation

### Step 1: Add generic HTTP helper and extend CatalogEntry

**File: `backend/internal/graph/graph.go`**

Add `doRequest(method, fullURL, token string, body io.Reader, contentType string) apiResult` that generalizes `doGet`. Refactor `doGet` to call it.

Extend `CatalogEntry`:
```go
type CatalogEntry struct {
    Key              string `json:"key"`
    Description      string `json:"description"`
    EndpointTemplate string `json:"endpoint_template"`
    Permission       string `json:"permission"`
    Method           string `json:"method"`
    IsComplex        bool   `json:"is_complex"`
    RunFunc          func(c *Client, app *db.OAuthApp, token string) apiResult `json:"-"`
}
```

- `Method`: "GET" for simple tasks, "MULTI" for complex. Defaults to "GET" for existing entries.
- `IsComplex`: true for write tasks (frontend can show a badge).
- `RunFunc`: callback for multi-step tasks. When set, `RunTask` calls it instead of the simple doGet path.

Update `RunTask` dispatch logic: if `entry.RunFunc != nil`, call it; otherwise use the existing simple path with `doRequest`.

Add `URL` field to `apiResult` so complex tasks can report which URL they hit.

### Step 2: Add new read-only catalog entries

Append to `Catalog` slice:

| Key | Endpoint | Permission |
|-----|----------|------------|
| `contacts_list` | `/users/{userId}/contacts?$top=10` | `Contacts.Read` |
| `directory_roles` | `/directoryRoles` | `Directory.Read.All` |
| `mailbox_settings` | `/users/{userId}/mailboxSettings` | `MailboxSettings.Read` |
| `presence_get` | `/users/{userId}/presence` | `Presence.Read.All` |
| `people_list` | `/users/{userId}/people?$top=10` | `People.Read.All` |

All use Method "GET", RunFunc nil.

### Step 3: Implement complex write tasks

**New file: `backend/internal/graph/randcontent.go`**
- `randomHex(n int) string` - crypto/rand hex string
- `randomFileSize() int` - between 1024 and 1048576 bytes
- `randomBytes(size int) []byte` - random file content

**New file: `backend/internal/graph/complex_tasks.go`**

Three RunFunc implementations:

**A. `todoCreateDelete` (Tasks.ReadWrite)**
1. POST `/users/{userId}/todo/lists` - create list with name "KeepAlive-{random8}"
2. POST `/users/{userId}/todo/lists/{listId}/tasks` - create task with random title/body
3. DELETE `/users/{userId}/todo/lists/{listId}/tasks/{taskId}` - delete the task
4. DELETE `/users/{userId}/todo/lists/{listId}` - delete the list

**B. `fileUploadDelete` (Files.ReadWrite.All)**
1. Generate random bytes (1KB-1MB)
2. PUT `/users/{userId}/drive/root:/keepalive-{timestamp}-{random6}.bin:/content` - upload
3. Parse response for item ID
4. DELETE `/users/{userId}/drive/items/{itemId}` - delete the file

**C. `mailSendSelf` (Mail.Send)**
1. POST `/users/{userId}/sendMail` - single atomic call, sends email to self with random subject/body. Returns 202 with no body.

Error handling: best-effort cleanup. If creation succeeds but deletion fails, return the error from the failed step. Cleanup attempts for earlier steps are fire-and-forget.

### Step 4: Update frontend types

**File: `frontend/src/lib/types.ts`**

Add `method` and `is_complex` fields to `CatalogEntry` interface.

### Step 5: Build and commit

Run `make build` to verify compilation succeeds.

### Step 6: Update documentation

**File: `docs/user-initial-config-on-entra-id.md`**
- Update the permissions table with all new permissions
- Add a warning about using a separate/dedicated AAD account to avoid data loss from write operations

**File: `README.md`**
- Update the "Supported Graph API Endpoints" table
- Update the architecture description (frontend is now SvelteKit, not vanilla JS)

**File: `CLAUDE.md`**
- Update if any architectural notes need revision

**File: `docs/plan/04-add-full-intended-support-graph-api-call.md`**
- Copy this plan

### Step 7: Final commit and push

## Key Files to Modify

- `backend/internal/graph/graph.go` - extend CatalogEntry, add doRequest, update RunTask, add catalog entries
- `backend/internal/graph/randcontent.go` (new) - random content utilities
- `backend/internal/graph/complex_tasks.go` (new) - RunFunc implementations
- `frontend/src/lib/types.ts` - add method/is_complex to CatalogEntry
- `docs/user-initial-config-on-entra-id.md` - expanded permissions table + safety warning
- `README.md` - updated endpoints table and architecture
- `docs/plan/04-add-full-intended-support-graph-api-call.md` (new) - plan copy

## No Changes Needed

- Database schema (api_key is just a text field referencing catalog keys)
- API layer (catalog endpoint auto-serializes new fields)
- Scheduler (calls RunTaskByID which dispatches correctly)

## Verification

1. `make build` succeeds (frontend + backend compile)
2. Inspect `GET /api/graph/catalog` response includes new entries with correct method/is_complex fields
3. Code review: complex tasks properly clean up after themselves, random content uses crypto/rand for unpredictability
