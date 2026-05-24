package logger

import (
	"encoding/json"
	"log/slog"
	"os"
	"time"

	"m365dev-keepalive-ng/internal/db"
)

// Logger writes structured JSON logs to stdout and the activity_logs table.
type Logger struct {
	db  *db.DB
	log *slog.Logger
}

func New(database *db.DB) *Logger {
	return &Logger{
		db:  database,
		log: slog.New(slog.NewTextHandler(os.Stdout, nil)),
	}
}

func (l *Logger) write(level, eventType string, payload map[string]any) {
	data, _ := json.Marshal(payload)
	_ = l.db.LogInsert(&db.LogEntry{
		Ts:        time.Now().Unix(),
		Level:     level,
		EventType: eventType,
		Payload:   string(data),
	})
	l.log.Info(eventType, "level", level, "payload", string(data))
}

// UserAction logs a user-initiated action (login, logout, app add/delete, etc.).
func (l *Logger) UserAction(action string, details map[string]any) {
	payload := map[string]any{"action": action}
	for k, v := range details {
		payload[k] = v
	}
	l.write("info", "user_action", payload)
}

// APICall logs a Graph API call result.
func (l *Logger) APICall(taskID, apiKey, url string, statusCode int, errMsg string, elapsed time.Duration) {
	level := "info"
	if errMsg != "" {
		level = "error"
	}
	l.write(level, "api_call", map[string]any{
		"task_id":     taskID,
		"api_key":     apiKey,
		"url":         url,
		"status_code": statusCode,
		"error":       errMsg,
		"elapsed_ms":  elapsed.Milliseconds(),
	})
}

// Scheduler logs a scheduler event.
func (l *Logger) Scheduler(event string, details map[string]any) {
	payload := map[string]any{"event": event}
	for k, v := range details {
		payload[k] = v
	}
	l.write("info", "scheduler", payload)
}

// Error logs an error-level event.
func (l *Logger) Error(eventType, msg string, details map[string]any) {
	payload := map[string]any{"message": msg}
	for k, v := range details {
		payload[k] = v
	}
	l.write("error", eventType, payload)
}
