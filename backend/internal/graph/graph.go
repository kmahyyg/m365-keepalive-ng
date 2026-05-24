package graph

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"m365dev-keepalive-ng/internal/db"
	"m365dev-keepalive-ng/internal/logger"
)

const graphBase = "https://graph.microsoft.com/v1.0"

// CatalogEntry describes a predefined Graph API task.
type CatalogEntry struct {
	Key         string `json:"key"`
	Description string `json:"description"`
	// EndpointTemplate may contain {userId} which is substituted at runtime.
	EndpointTemplate string `json:"endpoint_template"`
	Permission       string `json:"permission"`
}

// Catalog is the full list of supported Graph API tasks.
var Catalog = []CatalogEntry{
	{Key: "user_get", Description: "Get user profile", EndpointTemplate: "/users/{userId}", Permission: "User.Read.All"},
	{Key: "users_list", Description: "List all users", EndpointTemplate: "/users?$top=10", Permission: "User.Read.All"},
	{Key: "mail_list", Description: "List user messages", EndpointTemplate: "/users/{userId}/messages?$top=10", Permission: "Mail.Read"},
	{Key: "mail_folders", Description: "List mail folders", EndpointTemplate: "/users/{userId}/mailFolders", Permission: "Mail.Read"},
	{Key: "calendar_events", Description: "List calendar events", EndpointTemplate: "/users/{userId}/events?$top=10", Permission: "Calendars.Read"},
	{Key: "onedrive_root", Description: "List OneDrive root", EndpointTemplate: "/users/{userId}/drive/root/children", Permission: "Files.Read.All"},
	{Key: "onedrive_recent", Description: "List recent files", EndpointTemplate: "/users/{userId}/drive/recent", Permission: "Files.Read.All"},
	{Key: "teams_list", Description: "List all teams", EndpointTemplate: "/teams?$top=10", Permission: "Team.ReadBasic.All"},
	{Key: "sites_list", Description: "List SharePoint sites", EndpointTemplate: "/sites?search=*", Permission: "Sites.Read.All"},
	{Key: "groups_list", Description: "List groups", EndpointTemplate: "/groups?$top=10", Permission: "Group.Read.All"},
}

// catalogByKey is a lookup map built at init time.
var catalogByKey = func() map[string]CatalogEntry {
	m := make(map[string]CatalogEntry, len(Catalog))
	for _, e := range Catalog {
		m[e.Key] = e
	}
	return m
}()

// TokenSourcer is the interface the graph client uses to get access tokens.
type TokenSourcer interface {
	TokenSource(appID string) (string, error)
}

// Client executes Graph API tasks.
type Client struct {
	ts            TokenSourcer
	db            *db.DB
	apiCallLogger *logger.Logger
}

func New(ts TokenSourcer, database *db.DB, apiCallLogger *logger.Logger) *Client {
	return &Client{ts: ts, db: database, apiCallLogger: apiCallLogger}
}

// RunTask executes a single task and logs the result.
func (c *Client) RunTask(task *db.Task) error {
	app, err := c.db.OAuthAppGet(task.AppID)
	if err != nil || app == nil {
		return fmt.Errorf("app %s not found", task.AppID)
	}

	entry, ok := catalogByKey[task.APIKey]
	if !ok {
		return fmt.Errorf("unknown api_key: %s", task.APIKey)
	}

	endpoint := strings.ReplaceAll(entry.EndpointTemplate, "{userId}", url.PathEscape(app.UserID))
	fullURL := graphBase + endpoint

	token, err := c.ts.TokenSource(task.AppID)
	if err != nil {
		c.apiCallLogger.APICall(logger.APICallInfo{
			TaskID:     task.ID,
			AppID:      task.AppID,
			AppName:    app.Name,
			APIKey:     task.APIKey,
			URL:        fullURL,
			StatusCode: 0,
			RequestID:  "",
			Error:      err.Error(),
			Elapsed:    0,
		})
		return fmt.Errorf("get token: %w", err)
	}

	start := time.Now()
	result := doGet(fullURL, token)
	elapsed := time.Since(start)

	errMsg := ""
	if result.Err != nil {
		errMsg = result.Err.Error()
	}
	c.apiCallLogger.APICall(logger.APICallInfo{
		TaskID:     task.ID,
		AppID:      task.AppID,
		AppName:    app.Name,
		APIKey:     task.APIKey,
		URL:        fullURL,
		StatusCode: result.StatusCode,
		RequestID:  result.RequestID,
		Error:      errMsg,
		Elapsed:    elapsed,
	})

	return result.Err
}

// apiResult holds the outcome of a Graph API call.
type apiResult struct {
	StatusCode int
	Snippet    string
	RequestID  string
	Err        error
}

func doGet(fullURL, token string) apiResult {
	req, err := http.NewRequest(http.MethodGet, fullURL, nil)
	if err != nil {
		return apiResult{Err: err}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return apiResult{Err: fmt.Errorf("http request: %w", err)}
	}
	defer resp.Body.Close()

	requestID := resp.Header.Get("request-id")
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	snippet := strings.TrimSpace(string(body))

	if resp.StatusCode >= 400 {
		return apiResult{
			StatusCode: resp.StatusCode,
			Snippet:    snippet,
			RequestID:  requestID,
			Err:        fmt.Errorf("graph %d: %s", resp.StatusCode, snippet),
		}
	}
	return apiResult{StatusCode: resp.StatusCode, Snippet: snippet, RequestID: requestID}
}

// RunTaskByID loads the task from DB and executes it.
func (c *Client) RunTaskByID(taskID string) error {
	task, err := c.db.TaskGet(taskID)
	if err != nil {
		return err
	}
	if task == nil {
		return fmt.Errorf("task %s not found", taskID)
	}
	if err := c.RunTask(task); err != nil {
		return err
	}
	return c.db.TaskSetLastRun(taskID, time.Now().Unix())
}

// MarshalCatalog returns the catalog as JSON-serializable slice.
func MarshalCatalog() []CatalogEntry {
	return Catalog
}

// ValidateAPIKey returns true if the key exists in the catalog.
func ValidateAPIKey(key string) bool {
	_, ok := catalogByKey[key]
	return ok
}
