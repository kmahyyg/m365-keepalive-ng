package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// DB wraps sql.DB with helper methods.
type DB struct {
	*sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS app_config (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS oauth_apps (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    tenant_id     TEXT NOT NULL,
    client_id     TEXT NOT NULL,
    client_secret TEXT NOT NULL,
    user_id       TEXT NOT NULL,
    created_at    DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS oauth_tokens (
    app_id       TEXT PRIMARY KEY REFERENCES oauth_apps(id) ON DELETE CASCADE,
    access_token TEXT NOT NULL,
    expiry       DATETIME NOT NULL,
    updated_at   DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS tasks (
    id          TEXT PRIMARY KEY,
    app_id      TEXT NOT NULL REFERENCES oauth_apps(id) ON DELETE CASCADE,
    api_key     TEXT NOT NULL,
    cron_expr   TEXT NOT NULL,
    enabled     INTEGER NOT NULL DEFAULT 1,
    last_run_at DATETIME,
    created_at  DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS activity_logs (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    ts         INTEGER NOT NULL,
    level      TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload    TEXT NOT NULL
);

PRAGMA foreign_keys = ON;
PRAGMA journal_mode = WAL;
`

// Open opens (or creates) the SQLite database at the given path.
func Open(dbPath string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	sqlDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	sqlDB.SetMaxOpenConns(1) // SQLite is single-writer
	if _, err := sqlDB.Exec(schema); err != nil {
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	if err := migrateActivityLogs(sqlDB); err != nil {
		return nil, fmt.Errorf("migrate activity_logs: %w", err)
	}
	return &DB{sqlDB}, nil
}

// migrateActivityLogs converts ts column from DATETIME text to unix epoch integer.
func migrateActivityLogs(sqlDB *sql.DB) error {
	var colType string
	row := sqlDB.QueryRow(`SELECT type FROM pragma_table_info('activity_logs') WHERE name='ts'`)
	if err := row.Scan(&colType); err != nil {
		return nil
	}
	if colType == "INTEGER" {
		return nil
	}
	_, err := sqlDB.Exec(`
		DROP TABLE IF EXISTS activity_logs;
		CREATE TABLE activity_logs (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			ts         INTEGER NOT NULL,
			level      TEXT NOT NULL,
			event_type TEXT NOT NULL,
			payload    TEXT NOT NULL
		);
	`)
	return err
}

// --- app_config ---

func (d *DB) ConfigGet(key string) (string, bool, error) {
	var val string
	err := d.QueryRow(`SELECT value FROM app_config WHERE key = ?`, key).Scan(&val)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	return val, err == nil, err
}

func (d *DB) ConfigSet(key, value string) error {
	_, err := d.Exec(`INSERT INTO app_config(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

func (d *DB) ConfigDelete(key string) error {
	_, err := d.Exec(`DELETE FROM app_config WHERE key = ?`, key)
	return err
}

// --- oauth_apps ---

type OAuthApp struct {
	ID           string
	Name         string
	TenantID     string
	ClientID     string
	ClientSecret string
	UserID       string
	CreatedAt    time.Time
}

func (d *DB) OAuthAppCreate(a *OAuthApp) error {
	_, err := d.Exec(
		`INSERT INTO oauth_apps(id,name,tenant_id,client_id,client_secret,user_id,created_at) VALUES(?,?,?,?,?,?,?)`,
		a.ID, a.Name, a.TenantID, a.ClientID, a.ClientSecret, a.UserID, a.CreatedAt,
	)
	return err
}

func (d *DB) OAuthAppList() ([]*OAuthApp, error) {
	rows, err := d.Query(`SELECT id,name,tenant_id,client_id,client_secret,user_id,created_at FROM oauth_apps ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var apps []*OAuthApp
	for rows.Next() {
		a := &OAuthApp{}
		if err := rows.Scan(&a.ID, &a.Name, &a.TenantID, &a.ClientID, &a.ClientSecret, &a.UserID, &a.CreatedAt); err != nil {
			return nil, err
		}
		apps = append(apps, a)
	}
	return apps, rows.Err()
}

func (d *DB) OAuthAppGet(id string) (*OAuthApp, error) {
	a := &OAuthApp{}
	err := d.QueryRow(
		`SELECT id,name,tenant_id,client_id,client_secret,user_id,created_at FROM oauth_apps WHERE id=?`, id,
	).Scan(&a.ID, &a.Name, &a.TenantID, &a.ClientID, &a.ClientSecret, &a.UserID, &a.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return a, err
}

func (d *DB) OAuthAppDelete(id string) error {
	_, err := d.Exec(`DELETE FROM oauth_apps WHERE id=?`, id)
	return err
}

// --- oauth_tokens ---

type OAuthToken struct {
	AppID       string
	AccessToken string
	Expiry      time.Time
	UpdatedAt   time.Time
}

func (d *DB) TokenUpsert(t *OAuthToken) error {
	_, err := d.Exec(
		`INSERT INTO oauth_tokens(app_id,access_token,expiry,updated_at) VALUES(?,?,?,?)
         ON CONFLICT(app_id) DO UPDATE SET access_token=excluded.access_token, expiry=excluded.expiry, updated_at=excluded.updated_at`,
		t.AppID, t.AccessToken, t.Expiry, t.UpdatedAt,
	)
	return err
}

func (d *DB) TokenGet(appID string) (*OAuthToken, error) {
	t := &OAuthToken{}
	err := d.QueryRow(
		`SELECT app_id,access_token,expiry,updated_at FROM oauth_tokens WHERE app_id=?`, appID,
	).Scan(&t.AppID, &t.AccessToken, &t.Expiry, &t.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return t, err
}

// --- tasks ---

type Task struct {
	ID         string
	AppID      string
	APIKey     string
	CronExpr   string
	Enabled    bool
	LastRunAt  *time.Time
	CreatedAt  time.Time
}

func (d *DB) TaskCreate(t *Task) error {
	_, err := d.Exec(
		`INSERT INTO tasks(id,app_id,api_key,cron_expr,enabled,created_at) VALUES(?,?,?,?,?,?)`,
		t.ID, t.AppID, t.APIKey, t.CronExpr, boolToInt(t.Enabled), t.CreatedAt,
	)
	return err
}

func (d *DB) TaskList() ([]*Task, error) {
	rows, err := d.Query(`SELECT id,app_id,api_key,cron_expr,enabled,last_run_at,created_at FROM tasks ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []*Task
	for rows.Next() {
		t := &Task{}
		var enabled int
		if err := rows.Scan(&t.ID, &t.AppID, &t.APIKey, &t.CronExpr, &enabled, &t.LastRunAt, &t.CreatedAt); err != nil {
			return nil, err
		}
		t.Enabled = enabled != 0
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

func (d *DB) TaskGet(id string) (*Task, error) {
	t := &Task{}
	var enabled int
	err := d.QueryRow(
		`SELECT id,app_id,api_key,cron_expr,enabled,last_run_at,created_at FROM tasks WHERE id=?`, id,
	).Scan(&t.ID, &t.AppID, &t.APIKey, &t.CronExpr, &enabled, &t.LastRunAt, &t.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t.Enabled = enabled != 0
	return t, nil
}

func (d *DB) TaskUpdate(id, cronExpr string, enabled bool) error {
	_, err := d.Exec(`UPDATE tasks SET cron_expr=?, enabled=? WHERE id=?`, cronExpr, boolToInt(enabled), id)
	return err
}

func (d *DB) TaskSetLastRun(id string, t time.Time) error {
	_, err := d.Exec(`UPDATE tasks SET last_run_at=? WHERE id=?`, t, id)
	return err
}

func (d *DB) TaskDelete(id string) error {
	_, err := d.Exec(`DELETE FROM tasks WHERE id=?`, id)
	return err
}

// --- activity_logs ---

type LogEntry struct {
	ID        int64  `json:"id"`
	Ts        int64  `json:"ts"` // unix epoch seconds
	Level     string `json:"level"`
	EventType string `json:"event_type"`
	Payload   string `json:"payload"`
}

func (d *DB) LogInsert(e *LogEntry) error {
	_, err := d.Exec(
		`INSERT INTO activity_logs(ts,level,event_type,payload) VALUES(?,?,?,?)`,
		e.Ts, e.Level, e.EventType, e.Payload,
	)
	return err
}

func (d *DB) LogList(page, limit int, eventType string) ([]*LogEntry, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	offset := (page - 1) * limit

	var (
		rows *sql.Rows
		err  error
	)
	if eventType != "" {
		rows, err = d.Query(
			`SELECT id,ts,level,event_type,payload FROM activity_logs WHERE event_type=? ORDER BY id DESC LIMIT ? OFFSET ?`,
			eventType, limit, offset,
		)
	} else {
		rows, err = d.Query(
			`SELECT id,ts,level,event_type,payload FROM activity_logs ORDER BY id DESC LIMIT ? OFFSET ?`,
			limit, offset,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []*LogEntry
	for rows.Next() {
		e := &LogEntry{}
		if err := rows.Scan(&e.ID, &e.Ts, &e.Level, &e.EventType, &e.Payload); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

func (d *DB) LogCount(eventType string) (int, error) {
	var count int
	var err error
	if eventType != "" {
		err = d.QueryRow(`SELECT COUNT(*) FROM activity_logs WHERE event_type=?`, eventType).Scan(&count)
	} else {
		err = d.QueryRow(`SELECT COUNT(*) FROM activity_logs`).Scan(&count)
	}
	return count, err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
