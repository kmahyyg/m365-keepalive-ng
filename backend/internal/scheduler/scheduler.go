package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"sync"
	"time"

	"m365dev-keepalive-ng/internal/db"
	"m365dev-keepalive-ng/internal/graph"
	"m365dev-keepalive-ng/internal/logger"
)

const (
	globalConfigKey               = "global_config"
	defaultIntervalSeconds        = 180
	minScheduledTaskJitterSeconds = 1
	maxScheduledTaskJitterSeconds = 5
)

type globalConfig struct {
	SelectedAPIKeys []string `json:"selected_api_keys"`
	WorkingWeekdays []int    `json:"working_weekdays"`
	StartHour       int      `json:"start_hour"`
	EndHour         int      `json:"end_hour"`
}

// Scheduler manages app-targeted Graph API workers.
type Scheduler struct {
	client      *graph.Client
	db          *db.DB
	schedLogger *logger.Logger
	mu          sync.Mutex
	jobs        map[string]context.CancelFunc
	started     bool
}

func New(client *graph.Client, database *db.DB, schedLogger *logger.Logger) *Scheduler {
	return &Scheduler{
		client:      client,
		db:          database,
		schedLogger: schedLogger,
		jobs:        make(map[string]context.CancelFunc),
	}
}

// Start loads all enabled tasks from DB and starts their workers.
func (s *Scheduler) Start() error {
	s.mu.Lock()
	s.started = true
	s.mu.Unlock()
	if err := s.Reload(); err != nil {
		return err
	}
	s.schedLogger.Scheduler("started", map[string]any{"task_count": len(s.RunningTasks())})
	return nil
}

// Stop gracefully stops all workers.
func (s *Scheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for taskID, cancel := range s.jobs {
		cancel()
		delete(s.jobs, taskID)
	}
	s.started = false
}

// Reload restarts workers from the current DB state.
func (s *Scheduler) Reload() error {
	tasks, err := s.db.TaskList()
	if err != nil {
		return fmt.Errorf("load tasks: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started {
		return nil
	}
	for taskID, cancel := range s.jobs {
		cancel()
		delete(s.jobs, taskID)
	}
	for _, task := range tasks {
		if task.Enabled {
			s.addWorkerLocked(task)
		}
	}
	return nil
}

// AddTask registers a new enabled task with the scheduler.
func (s *Scheduler) AddTask(t *db.Task) error {
	if !t.Enabled {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started {
		return nil
	}
	s.addWorkerLocked(t)
	return nil
}

// RemoveTask removes a task from the scheduler.
func (s *Scheduler) RemoveTask(taskID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel, ok := s.jobs[taskID]; ok {
		cancel()
		delete(s.jobs, taskID)
	}
}

// UpdateTask removes and re-adds a task after an enabled-state change.
func (s *Scheduler) UpdateTask(t *db.Task) error {
	s.RemoveTask(t.ID)
	return s.AddTask(t)
}

// RunningTasks returns IDs for currently active workers.
func (s *Scheduler) RunningTasks() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]string, 0, len(s.jobs))
	for taskID := range s.jobs {
		result = append(result, taskID)
	}
	return result
}

func (s *Scheduler) addWorkerLocked(t *db.Task) {
	if oldCancel, ok := s.jobs[t.ID]; ok {
		oldCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	taskID := t.ID
	s.jobs[taskID] = cancel
	go s.runWorker(ctx, taskID)
}

func (s *Scheduler) runWorker(ctx context.Context, taskID string) {
	for {
		task, app, interval, err := s.loadTaskRuntime(taskID)
		if err != nil {
			s.schedLogger.Error("scheduler", "load task runtime failed", map[string]any{"task_id": taskID, "error": err.Error()})
			return
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		cfg, err := s.loadGlobalConfig()
		if err != nil {
			s.schedLogger.Error("scheduler", "load config failed", map[string]any{"task_id": taskID, "error": err.Error()})
			continue
		}
		if !isWorkingTime(time.Now(), cfg) {
			continue
		}
		if len(cfg.SelectedAPIKeys) == 0 {
			s.schedLogger.Error("scheduler", "no selected APIs", map[string]any{"task_id": taskID, "app_id": app.ID})
			continue
		}
		runnableSummary, err := s.client.RunnableAPISummary(app.ID, cfg.SelectedAPIKeys)
		if err != nil {
			s.schedLogger.Error("scheduler", "load runnable APIs failed", map[string]any{"task_id": taskID, "app_id": app.ID, "error": err.Error()})
			continue
		}
		if len(runnableSummary.RunnableKeys) == 0 {
			s.schedLogger.Error("scheduler", "no runnable APIs", map[string]any{
				"task_id":             taskID,
				"app_id":              app.ID,
				"selected_api_keys":   cfg.SelectedAPIKeys,
				"granted_permissions": runnableSummary.GrantedPermissions,
				"missing_permissions": runnableSummary.MissingPermissions,
				"refreshed_token":     runnableSummary.RefreshedToken,
			})
			continue
		}
		apiKey := runnableSummary.RunnableKeys[rand.IntN(len(runnableSummary.RunnableKeys))]
		jitterSeconds := randomScheduledTaskJitterSeconds()
		s.schedLogger.Scheduler("job_start", map[string]any{"task_id": taskID, "app_id": app.ID, "api_key": apiKey, "jitter_seconds": jitterSeconds})
		jitter := time.NewTimer(time.Duration(jitterSeconds) * time.Second)
		select {
		case <-ctx.Done():
			jitter.Stop()
			return
		case <-jitter.C:
		}
		if err := s.client.RunTaskAPI(task, apiKey); err != nil {
			s.schedLogger.Error("scheduler", "task failed", map[string]any{"task_id": taskID, "app_id": app.ID, "api_key": apiKey, "error": err.Error()})
			continue
		}
		if err := s.db.TaskSetLastRun(taskID, time.Now().Unix()); err != nil {
			s.schedLogger.Error("scheduler", "set last run failed", map[string]any{"task_id": taskID, "error": err.Error()})
		}
	}
}

func (s *Scheduler) loadTaskRuntime(taskID string) (*db.Task, *db.OAuthApp, time.Duration, error) {
	task, err := s.db.TaskGet(taskID)
	if err != nil {
		return nil, nil, 0, err
	}
	if task == nil || !task.Enabled {
		return nil, nil, 0, fmt.Errorf("task not found or disabled")
	}
	app, err := s.db.OAuthAppGet(task.AppID)
	if err != nil {
		return nil, nil, 0, err
	}
	if app == nil {
		return nil, nil, 0, fmt.Errorf("app %s not found", task.AppID)
	}
	seconds := app.IntervalSeconds
	if seconds < 3 {
		seconds = 3
	}
	return task, app, time.Duration(seconds) * time.Second, nil
}

func randomScheduledTaskJitterSeconds() int {
	return minScheduledTaskJitterSeconds + rand.IntN(maxScheduledTaskJitterSeconds-minScheduledTaskJitterSeconds+1)
}

func (s *Scheduler) loadGlobalConfig() (globalConfig, error) {
	cfg := defaultGlobalConfig()
	raw, ok, err := s.db.ConfigGet(globalConfigKey)
	if err != nil || !ok {
		return cfg, err
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return cfg, err
	}
	cfg.SelectedAPIKeys = graph.FilterValidAPIKeys(cfg.SelectedAPIKeys)
	return cfg, nil
}

func defaultGlobalConfig() globalConfig {
	return globalConfig{
		SelectedAPIKeys: graph.DefaultScheduledAPIKeys(),
		WorkingWeekdays: []int{1, 2, 3, 4, 5},
		StartHour:       9,
		EndHour:         22,
	}
}

func isWorkingTime(now time.Time, cfg globalConfig) bool {
	weekday := int(now.Weekday())
	allowedDay := false
	for _, day := range cfg.WorkingWeekdays {
		if day == weekday {
			allowedDay = true
			break
		}
	}
	if !allowedDay {
		return false
	}
	hour := now.Hour()
	return hour >= cfg.StartHour && hour < cfg.EndHour
}
