package db

import (
	"path/filepath"
	"testing"
)

func TestTaskCountersNoLogs(t *testing.T) {
	database, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	counters, err := database.TaskCounters("task-id", 1)
	if err != nil {
		t.Fatalf("task counters: %v", err)
	}
	if counters.Sent != 0 || counters.Succeeded != 0 || counters.Failed != 0 {
		t.Fatalf("expected zero counters, got %+v", counters)
	}
}
