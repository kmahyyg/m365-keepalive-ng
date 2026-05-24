package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"m365dev-keepalive-ng/internal/auth"
	"m365dev-keepalive-ng/internal/db"
	"m365dev-keepalive-ng/internal/graph"
	"m365dev-keepalive-ng/internal/logger"
	"m365dev-keepalive-ng/internal/oauth"
	"m365dev-keepalive-ng/internal/scheduler"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

const (
	defaultIntervalSeconds = 180
	minIntervalSeconds     = 3
	globalConfigKey        = "global_config"
)

type globalConfig struct {
	SelectedAPIKeys []string `json:"selected_api_keys"`
	WorkingWeekdays []int    `json:"working_weekdays"`
	StartHour       int      `json:"start_hour"`
	EndHour         int      `json:"end_hour"`
}

type appIntervalConfig struct {
	AppID           string `json:"app_id"`
	IntervalSeconds int    `json:"interval_seconds"`
}

type configResponse struct {
	SelectedAPIKeys []string            `json:"selected_api_keys"`
	WorkingWeekdays []int               `json:"working_weekdays"`
	StartHour       int                 `json:"start_hour"`
	EndHour         int                 `json:"end_hour"`
	AppIntervals    []appIntervalConfig `json:"app_intervals"`
}

// Server holds all dependencies for the HTTP API.
type Server struct {
	db          *db.DB
	auth        *auth.Service
	oauth       *oauth.Service
	graph       *graph.Client
	scheduler   *scheduler.Scheduler
	auditLogger *logger.Logger
}

func NewServer(
	database *db.DB,
	authSvc *auth.Service,
	oauthSvc *oauth.Service,
	graphClient *graph.Client,
	sched *scheduler.Scheduler,
	auditLogger *logger.Logger,
) *Server {
	return &Server{
		db:          database,
		auth:        authSvc,
		oauth:       oauthSvc,
		graph:       graphClient,
		scheduler:   sched,
		auditLogger: auditLogger,
	}
}

// Router builds and returns the chi router.
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(jsonContentType)

	// Auth endpoints (no session required)
	r.Route("/auth", func(r chi.Router) {
		r.Get("/status", s.authStatus)
		r.Post("/setup", s.authSetup)
		r.Post("/login", s.authLogin)
		r.Post("/logout", s.authLogout)
		r.Post("/change-password", s.authChangePassword)
	})

	// Protected endpoints
	r.Group(func(r chi.Router) {
		r.Use(s.auth.Middleware)

		r.Route("/oauth-apps", func(r chi.Router) {
			r.Get("/", s.listOAuthApps)
			r.Post("/", s.createOAuthApp)
			r.Delete("/{id}", s.deleteOAuthApp)
			r.Post("/{id}/test", s.testOAuthApp)
		})

		r.Get("/graph/catalog", s.graphCatalog)
		r.Get("/config", s.getConfig)
		r.Put("/config", s.updateConfig)

		r.Route("/tasks", func(r chi.Router) {
			r.Get("/", s.listTasks)
			r.Post("/", s.createTask)
			r.Put("/{id}", s.updateTask)
			r.Delete("/{id}", s.deleteTask)
			r.Post("/{id}/run", s.runTask)
		})

		r.Get("/logs", s.listLogs)
		r.Delete("/logs", s.cleanupLogs)
		r.Get("/stats", s.stats)
		r.Get("/status", s.status)
	})

	return r
}

// --- helpers ---

func jsonContentType(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

// --- auth handlers ---

func (s *Server) authStatus(w http.ResponseWriter, r *http.Request) {
	setupDone, err := s.auth.IsSetupDone()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	loggedIn := false
	if setupDone {
		token := auth.TokenFromRequest(r)
		loggedIn, _ = s.auth.ValidateSession(token)
	}
	writeJSON(w, http.StatusOK, map[string]bool{
		"setup_done": setupDone,
		"logged_in":  loggedIn,
	})
}

func (s *Server) authSetup(w http.ResponseWriter, r *http.Request) {
	done, _ := s.auth.IsSetupDone()
	if done {
		writeError(w, http.StatusConflict, "already set up")
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := s.auth.Setup(body.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.auditLogger.UserAction("setup", nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) authLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	token, err := s.auth.Login(body.Password)
	if err != nil {
		s.auditLogger.UserAction("login_failed", nil)
		writeError(w, http.StatusUnauthorized, "invalid password")
		return
	}
	expiry := time.Now().Add(24 * time.Hour)
	http.SetCookie(w, auth.SessionCookie(token, expiry))
	s.auditLogger.UserAction("login", nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) authLogout(w http.ResponseWriter, r *http.Request) {
	token := auth.TokenFromRequest(r)
	_ = s.auth.Logout(token)
	http.SetCookie(w, auth.ClearCookie())
	s.auditLogger.UserAction("logout", nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) authChangePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := s.auth.ChangePassword(body.CurrentPassword, body.NewPassword); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	http.SetCookie(w, auth.ClearCookie())
	s.auditLogger.UserAction("password_changed", nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- oauth-apps handlers ---

type oauthAppResponse struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	TenantID        string `json:"tenant_id"`
	ClientID        string `json:"client_id"`
	UserID          string `json:"user_id"`
	IntervalSeconds int    `json:"interval_seconds"`
	CreatedAt       uint64 `json:"created_at"`
}

func appToResponse(a *db.OAuthApp) oauthAppResponse {
	return oauthAppResponse{
		ID:              a.ID,
		Name:            a.Name,
		TenantID:        a.TenantID,
		ClientID:        a.ClientID,
		UserID:          a.UserID,
		IntervalSeconds: a.IntervalSeconds,
		CreatedAt:       uint64(a.CreatedAt),
	}
}

func (s *Server) listOAuthApps(w http.ResponseWriter, r *http.Request) {
	apps, err := s.db.OAuthAppList()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	resp := make([]oauthAppResponse, 0, len(apps))
	for _, a := range apps {
		resp = append(resp, appToResponse(a))
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) createOAuthApp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name         string `json:"name"`
		TenantID     string `json:"tenant_id"`
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
		UserID       string `json:"user_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Name == "" || body.TenantID == "" || body.ClientID == "" || body.ClientSecret == "" || body.UserID == "" {
		writeError(w, http.StatusBadRequest, "name, tenant_id, client_id, client_secret, user_id are required")
		return
	}
	app := &db.OAuthApp{
		ID:              uuid.New().String(),
		Name:            body.Name,
		TenantID:        body.TenantID,
		ClientID:        body.ClientID,
		ClientSecret:    body.ClientSecret,
		UserID:          body.UserID,
		IntervalSeconds: defaultIntervalSeconds,
		CreatedAt:       time.Now().Unix(),
	}
	if err := s.db.OAuthAppCreate(app); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	s.auditLogger.UserAction("app_created", map[string]any{"app_id": app.ID, "name": app.Name})
	writeJSON(w, http.StatusCreated, appToResponse(app))
}

func (s *Server) deleteOAuthApp(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	app, err := s.db.OAuthAppGet(id)
	if err != nil || app == nil {
		writeError(w, http.StatusNotFound, "app not found")
		return
	}
	if err := s.db.OAuthAppDelete(id); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	s.auditLogger.UserAction("app_deleted", map[string]any{"app_id": id})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) testOAuthApp(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.oauth.TestConnectivity(id); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.auditLogger.UserAction("app_tested", map[string]any{"app_id": id, "result": "ok"})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- graph catalog ---

func (s *Server) graphCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, graph.MarshalCatalog())
}

// --- task handlers ---

type taskResponse struct {
	ID                string  `json:"id"`
	AppID             string  `json:"app_id"`
	Enabled           bool    `json:"enabled"`
	LastRunAt         *uint64 `json:"last_run_at"`
	CreatedAt         uint64  `json:"created_at"`
	APICallsSent      int     `json:"api_calls_sent"`
	APICallsSucceeded int     `json:"api_calls_succeeded"`
	APICallsFailed    int     `json:"api_calls_failed"`
}

func taskToResponse(t *db.Task, counters db.TaskCounters) taskResponse {
	var lastRunAt *uint64
	if t.LastRunAt != nil {
		v := uint64(*t.LastRunAt)
		lastRunAt = &v
	}
	return taskResponse{
		ID:                t.ID,
		AppID:             t.AppID,
		Enabled:           t.Enabled,
		LastRunAt:         lastRunAt,
		CreatedAt:         uint64(t.CreatedAt),
		APICallsSent:      counters.Sent,
		APICallsSucceeded: counters.Succeeded,
		APICallsFailed:    counters.Failed,
	}
}

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := s.db.TaskList()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	resp := make([]taskResponse, 0, len(tasks))
	for _, t := range tasks {
		counters, err := s.db.TaskCounters(t.ID, t.CreatedAt)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "db error")
			return
		}
		resp = append(resp, taskToResponse(t, counters))
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AppID   string `json:"app_id"`
		Enabled *bool  `json:"enabled"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.AppID == "" {
		writeError(w, http.StatusBadRequest, "app_id is required")
		return
	}
	app, err := s.db.OAuthAppGet(body.AppID)
	if err != nil || app == nil {
		writeError(w, http.StatusBadRequest, "app not found")
		return
	}
	existing, err := s.db.TaskByAppID(body.AppID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	if existing != nil {
		writeError(w, http.StatusConflict, "task already exists for app")
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	task := &db.Task{
		ID:        uuid.New().String(),
		AppID:     body.AppID,
		Enabled:   enabled,
		CreatedAt: time.Now().Unix(),
	}
	if err := s.db.TaskCreate(task); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	if err := s.scheduler.AddTask(task); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		_ = s.db.TaskDelete(task.ID)
		return
	}
	s.auditLogger.UserAction("task_created", map[string]any{"task_id": task.ID, "app_id": task.AppID})
	writeJSON(w, http.StatusCreated, taskToResponse(task, db.TaskCounters{}))
}

func (s *Server) updateTask(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	task, err := s.db.TaskGet(id)
	if err != nil || task == nil {
		writeError(w, http.StatusNotFound, "task not found")
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Enabled != nil {
		task.Enabled = *body.Enabled
	}
	if err := s.db.TaskUpdateEnabled(id, task.Enabled); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	if err := s.scheduler.UpdateTask(task); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.auditLogger.UserAction("task_updated", map[string]any{"task_id": id})
	counters, err := s.db.TaskCounters(task.ID, task.CreatedAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	writeJSON(w, http.StatusOK, taskToResponse(task, counters))
}

func (s *Server) deleteTask(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	task, err := s.db.TaskGet(id)
	if err != nil || task == nil {
		writeError(w, http.StatusNotFound, "task not found")
		return
	}
	s.scheduler.RemoveTask(id)
	if err := s.db.TaskDelete(id); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	s.auditLogger.UserAction("task_deleted", map[string]any{"task_id": id})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) runTask(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.graph.RunTaskByID(id); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.auditLogger.UserAction("task_run_manual", map[string]any{"task_id": id})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- logs ---

func (s *Server) listLogs(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	eventType := r.URL.Query().Get("event_type")
	level := r.URL.Query().Get("level")
	appID := r.URL.Query().Get("app_id")

	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 50
	}

	entries, err := s.db.LogList(page, limit, eventType, level, appID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	total, err := s.db.LogCount(eventType, level, appID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"entries": entries,
		"total":   total,
		"page":    page,
		"limit":   limit,
	})
}

func (s *Server) cleanupLogs(w http.ResponseWriter, r *http.Request) {
	cutoff := time.Now().Unix() - 7*24*60*60
	deleted, err := s.db.LogDeleteBefore(cutoff)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	s.auditLogger.UserAction("logs_cleanup", map[string]any{"deleted": deleted})
	writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted})
}

// --- status ---

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	failedAPICalls, err := s.db.LogCount("api_call", "error", "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"failed_api_calls": failedAPICalls,
	})
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"running_tasks": s.scheduler.RunningTasks(),
	})
}

// --- config ---

func defaultGlobalConfig() globalConfig {
	keys := make([]string, 0, len(graph.Catalog))
	for _, entry := range graph.Catalog {
		keys = append(keys, entry.Key)
	}
	return globalConfig{
		SelectedAPIKeys: keys,
		WorkingWeekdays: []int{1, 2, 3, 4, 5},
		StartHour:       9,
		EndHour:         22,
	}
}

func (s *Server) loadGlobalConfig() (globalConfig, error) {
	cfg := defaultGlobalConfig()
	ok, err := s.db.ConfigJSONGet(globalConfigKey, &cfg)
	if err != nil {
		return cfg, err
	}
	if !ok {
		return cfg, nil
	}
	return cfg, nil
}

func (s *Server) getConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.loadGlobalConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	apps, err := s.db.OAuthAppList()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	resp := configResponse{
		SelectedAPIKeys: cfg.SelectedAPIKeys,
		WorkingWeekdays: cfg.WorkingWeekdays,
		StartHour:       cfg.StartHour,
		EndHour:         cfg.EndHour,
		AppIntervals:    make([]appIntervalConfig, 0, len(apps)),
	}
	for _, app := range apps {
		resp.AppIntervals = append(resp.AppIntervals, appIntervalConfig{AppID: app.ID, IntervalSeconds: app.IntervalSeconds})
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) updateConfig(w http.ResponseWriter, r *http.Request) {
	var body configResponse
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cfg := globalConfig{
		SelectedAPIKeys: body.SelectedAPIKeys,
		WorkingWeekdays: body.WorkingWeekdays,
		StartHour:       body.StartHour,
		EndHour:         body.EndHour,
	}
	if err := validateConfig(cfg); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	for _, interval := range body.AppIntervals {
		if interval.IntervalSeconds < minIntervalSeconds {
			writeError(w, http.StatusBadRequest, "interval_seconds must be at least 3")
			return
		}
		app, err := s.db.OAuthAppGet(interval.AppID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "db error")
			return
		}
		if app == nil {
			writeError(w, http.StatusBadRequest, "app not found")
			return
		}
	}
	if err := s.db.ConfigJSONSet(globalConfigKey, cfg); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	for _, interval := range body.AppIntervals {
		if err := s.db.OAuthAppSetInterval(interval.AppID, interval.IntervalSeconds); err != nil {
			writeError(w, http.StatusInternalServerError, "db error")
			return
		}
	}
	s.scheduler.Reload()
	s.auditLogger.UserAction("config_updated", nil)
	s.getConfig(w, r)
}

func validateConfig(cfg globalConfig) error {
	if len(cfg.SelectedAPIKeys) == 0 {
		return &validationError{"at least one API must be selected"}
	}
	for _, key := range cfg.SelectedAPIKeys {
		if !graph.ValidateAPIKey(key) {
			return &validationError{"unknown api key: " + key}
		}
	}
	if len(cfg.WorkingWeekdays) == 0 {
		return &validationError{"at least one weekday must be selected"}
	}
	seen := map[int]bool{}
	for _, day := range cfg.WorkingWeekdays {
		if day < 0 || day > 6 {
			return &validationError{"weekday must be between 0 and 6"}
		}
		if seen[day] {
			return &validationError{"duplicate weekday"}
		}
		seen[day] = true
	}
	if cfg.StartHour < 0 || cfg.StartHour > 23 || cfg.EndHour < 0 || cfg.EndHour > 24 {
		return &validationError{"working hours out of range"}
	}
	if cfg.StartHour >= cfg.EndHour {
		return &validationError{"start_hour must be before end_hour"}
	}
	return nil
}

type validationError struct {
	msg string
}

func (e *validationError) Error() string {
	return e.msg
}
