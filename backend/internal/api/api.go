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

// Server holds all dependencies for the HTTP API.
type Server struct {
	db        *db.DB
	auth      *auth.Service
	oauth     *oauth.Service
	graph     *graph.Client
	scheduler *scheduler.Scheduler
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

// --- oauth-apps handlers ---

type oauthAppResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	TenantID  string `json:"tenant_id"`
	ClientID  string `json:"client_id"`
	UserID    string `json:"user_id"`
	CreatedAt uint64 `json:"created_at"`
}

func appToResponse(a *db.OAuthApp) oauthAppResponse {
	return oauthAppResponse{
		ID:        a.ID,
		Name:      a.Name,
		TenantID:  a.TenantID,
		ClientID:  a.ClientID,
		UserID:    a.UserID,
		CreatedAt: uint64(a.CreatedAt),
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
		ID:           uuid.New().String(),
		Name:         body.Name,
		TenantID:     body.TenantID,
		ClientID:     body.ClientID,
		ClientSecret: body.ClientSecret,
		UserID:       body.UserID,
		CreatedAt:    time.Now().Unix(),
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
	ID        string  `json:"id"`
	AppID     string  `json:"app_id"`
	APIKey    string  `json:"api_key"`
	CronExpr  string  `json:"cron_expr"`
	Enabled   bool    `json:"enabled"`
	LastRunAt *uint64 `json:"last_run_at"`
	CreatedAt uint64  `json:"created_at"`
}

func taskToResponse(t *db.Task) taskResponse {
	var lastRunAt *uint64
	if t.LastRunAt != nil {
		v := uint64(*t.LastRunAt)
		lastRunAt = &v
	}
	return taskResponse{
		ID:        t.ID,
		AppID:     t.AppID,
		APIKey:    t.APIKey,
		CronExpr:  t.CronExpr,
		Enabled:   t.Enabled,
		LastRunAt: lastRunAt,
		CreatedAt: uint64(t.CreatedAt),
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
		resp = append(resp, taskToResponse(t))
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AppID    string `json:"app_id"`
		APIKey   string `json:"api_key"`
		CronExpr string `json:"cron_expr"`
		Enabled  *bool  `json:"enabled"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.AppID == "" || body.APIKey == "" || body.CronExpr == "" {
		writeError(w, http.StatusBadRequest, "app_id, api_key, cron_expr are required")
		return
	}
	if !graph.ValidateAPIKey(body.APIKey) {
		writeError(w, http.StatusBadRequest, "unknown api_key")
		return
	}
	app, err := s.db.OAuthAppGet(body.AppID)
	if err != nil || app == nil {
		writeError(w, http.StatusBadRequest, "app not found")
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	task := &db.Task{
		ID:        uuid.New().String(),
		AppID:     body.AppID,
		APIKey:    body.APIKey,
		CronExpr:  body.CronExpr,
		Enabled:   enabled,
		CreatedAt: time.Now().Unix(),
	}
	if err := s.db.TaskCreate(task); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	if err := s.scheduler.AddTask(task); err != nil {
		writeError(w, http.StatusBadRequest, "invalid cron expression: "+err.Error())
		_ = s.db.TaskDelete(task.ID)
		return
	}
	s.auditLogger.UserAction("task_created", map[string]any{"task_id": task.ID, "api_key": task.APIKey})
	writeJSON(w, http.StatusCreated, taskToResponse(task))
}

func (s *Server) updateTask(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	task, err := s.db.TaskGet(id)
	if err != nil || task == nil {
		writeError(w, http.StatusNotFound, "task not found")
		return
	}
	var body struct {
		CronExpr string `json:"cron_expr"`
		Enabled  *bool  `json:"enabled"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.CronExpr != "" {
		task.CronExpr = body.CronExpr
	}
	if body.Enabled != nil {
		task.Enabled = *body.Enabled
	}
	if err := s.db.TaskUpdate(id, task.CronExpr, task.Enabled); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	if err := s.scheduler.UpdateTask(task); err != nil {
		writeError(w, http.StatusBadRequest, "invalid cron expression: "+err.Error())
		return
	}
	s.auditLogger.UserAction("task_updated", map[string]any{"task_id": id})
	writeJSON(w, http.StatusOK, taskToResponse(task))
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

	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 50
	}

	entries, err := s.db.LogList(page, limit, eventType, level)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	total, err := s.db.LogCount(eventType, level)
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
	failedAPICalls, err := s.db.LogCount("api_call", "error")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"failed_api_calls": failedAPICalls,
	})
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	nextRuns := s.scheduler.NextRuns()
	writeJSON(w, http.StatusOK, map[string]any{
		"next_runs": nextRuns,
	})
}
