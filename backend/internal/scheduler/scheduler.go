package scheduler

import (
	"fmt"
	"sync"

	"m365dev-keepalive-ng/internal/db"
	"m365dev-keepalive-ng/internal/graph"
	"m365dev-keepalive-ng/internal/logger"

	"github.com/robfig/cron/v3"
)

// Scheduler manages cron jobs for Graph API tasks.
type Scheduler struct {
	c          *cron.Cron
	client     *graph.Client
	db         *db.DB
	schedLogger *logger.Logger
	mu         sync.Mutex
	jobs       map[string]cron.EntryID // taskID -> cron entry ID
}

func New(client *graph.Client, database *db.DB, schedLogger *logger.Logger) *Scheduler {
	return &Scheduler{
		c:           cron.New(),
		client:      client,
		db:          database,
		schedLogger: schedLogger,
		jobs:        make(map[string]cron.EntryID),
	}
}

// Start loads all enabled tasks from DB and starts the cron runner.
func (s *Scheduler) Start() error {
	tasks, err := s.db.TaskList()
	if err != nil {
		return fmt.Errorf("load tasks: %w", err)
	}
	for _, t := range tasks {
		if t.Enabled {
			if err := s.addJob(t); err != nil {
				s.schedLogger.Error("scheduler", "failed to register task", map[string]any{"task_id": t.ID, "error": err.Error()})
			}
		}
	}
	s.c.Start()
	s.schedLogger.Scheduler("started", map[string]any{"task_count": len(s.jobs)})
	return nil
}

// Stop gracefully stops the scheduler.
func (s *Scheduler) Stop() {
	s.c.Stop()
}

// AddTask registers a new enabled task with the scheduler.
func (s *Scheduler) AddTask(t *db.Task) error {
	if !t.Enabled {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addJob(t)
}

// RemoveTask removes a task from the scheduler.
func (s *Scheduler) RemoveTask(taskID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ok := s.jobs[taskID]; ok {
		s.c.Remove(id)
		delete(s.jobs, taskID)
	}
}

// UpdateTask removes and re-adds a task (handles cron expression or enabled changes).
func (s *Scheduler) UpdateTask(t *db.Task) error {
	s.RemoveTask(t.ID)
	if t.Enabled {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.addJob(t)
	}
	return nil
}

// NextRuns returns the next scheduled run time (unix epoch seconds) for each registered task.
func (s *Scheduler) NextRuns() map[string]int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make(map[string]int64, len(s.jobs))
	for taskID, entryID := range s.jobs {
		entry := s.c.Entry(entryID)
		result[taskID] = entry.Next.Unix()
	}
	return result
}

func (s *Scheduler) addJob(t *db.Task) error {
	taskID := t.ID
	entryID, err := s.c.AddFunc(t.CronExpr, func() {
		s.schedLogger.Scheduler("job_start", map[string]any{"task_id": taskID})
		if err := s.client.RunTaskByID(taskID); err != nil {
			s.schedLogger.Error("scheduler", "task failed", map[string]any{"task_id": taskID, "error": err.Error()})
		}
	})
	if err != nil {
		return fmt.Errorf("add cron job for task %s: %w", t.ID, err)
	}
	s.jobs[t.ID] = entryID
	return nil
}
