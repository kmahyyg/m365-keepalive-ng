package graph

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"m365dev-keepalive-ng/internal/db"
	"m365dev-keepalive-ng/internal/httpclient"
	"m365dev-keepalive-ng/internal/logger"
)

const graphBase = "https://graph.microsoft.com/v1.0"

// CatalogEntry describes a predefined Graph API task.
type CatalogEntry struct {
	Key              string `json:"key"`
	Description      string `json:"description"`
	EndpointTemplate string `json:"endpoint_template"`
	Permission       string `json:"permission"`
	Method           string `json:"method"`
	IsComplex        bool   `json:"is_complex"`
	// RunFunc is called for complex multi-step tasks. Not serialized.
	RunFunc func(c *Client, app *db.OAuthApp, token string) apiResult `json:"-"`
}

// Catalog is the full list of supported Graph API tasks.
var Catalog = []CatalogEntry{
	// Read-only: User.Read.All
	{Key: "user_get", Description: "Get user profile", EndpointTemplate: "/users/{userId}", Permission: "User.Read.All", Method: "GET"},
	{Key: "users_list", Description: "List all users", EndpointTemplate: "/users?$top=10", Permission: "User.Read.All", Method: "GET"},
	// Read-only: Mail.Read
	{Key: "mail_list", Description: "List user messages", EndpointTemplate: "/users/{userId}/messages?$top=10", Permission: "Mail.Read", Method: "GET"},
	{Key: "mail_folders", Description: "List mail folders", EndpointTemplate: "/users/{userId}/mailFolders", Permission: "Mail.Read", Method: "GET"},
	// Read-only: Calendars.Read
	{Key: "calendar_events", Description: "List calendar events", EndpointTemplate: "/users/{userId}/events?$top=10", Permission: "Calendars.Read", Method: "GET"},
	// Read-only: Files.Read.All
	{Key: "onedrive_root", Description: "List OneDrive root", EndpointTemplate: "/users/{userId}/drive/root/children", Permission: "Files.Read.All", Method: "GET"},
	// Read-only: Team.ReadBasic.All
	{Key: "teams_list", Description: "List all teams", EndpointTemplate: "/teams?$top=10", Permission: "Team.ReadBasic.All", Method: "GET"},
	// Read-only: Sites.Read.All
	{Key: "sites_list", Description: "List SharePoint sites", EndpointTemplate: "/sites?search=*", Permission: "Sites.Read.All", Method: "GET"},
	// Read-only: Group.Read.All
	{Key: "groups_list", Description: "List groups", EndpointTemplate: "/groups?$top=10", Permission: "Group.Read.All", Method: "GET"},
	// Read-only: Contacts.Read
	{Key: "contacts_list", Description: "List user contacts", EndpointTemplate: "/users/{userId}/contacts?$top=10", Permission: "Contacts.Read", Method: "GET"},
	// Read-only: Directory.Read.All
	{Key: "directory_roles", Description: "List directory roles", EndpointTemplate: "/directoryRoles", Permission: "Directory.Read.All", Method: "GET"},
	// Read-only: MailboxSettings.Read
	{Key: "mailbox_settings", Description: "Get mailbox settings", EndpointTemplate: "/users/{userId}/mailboxSettings", Permission: "MailboxSettings.Read", Method: "GET"},
	// Read-only: Notes.Read.All
	{Key: "onenote_notebooks", Description: "List OneNote notebooks", EndpointTemplate: "/users/{userId}/onenote/notebooks", Permission: "Notes.Read.All", Method: "GET"},
	// Read-only: Presence.Read.All
	{Key: "presence_get", Description: "Get user presence", EndpointTemplate: "/users/{userId}/presence", Permission: "Presence.Read.All", Method: "GET"},
	// Read-only: People.Read.All
	{Key: "people_list", Description: "List relevant people", EndpointTemplate: "/users/{userId}/people?$top=10", Permission: "People.Read.All", Method: "GET"},
	// Read-write: Tasks.ReadWrite.All
	{Key: "todo_create_delete", Description: "Create and delete a To Do task", EndpointTemplate: "/users/{userId}/todo/lists", Permission: "Tasks.ReadWrite.All", Method: "MULTI", IsComplex: true, RunFunc: todoCreateDelete},
	// Read-write: Files.ReadWrite.All
	{Key: "file_upload_delete", Description: "Upload and delete a file on OneDrive", EndpointTemplate: "/users/{userId}/drive/root", Permission: "Files.ReadWrite.All", Method: "MULTI", IsComplex: true, RunFunc: fileUploadDelete},
	// Read-write: Mail.Send
	{Key: "mail_send_self", Description: "Send an email to sehttp://localhost:18080/configlf", EndpointTemplate: "/users/{userId}/sendMail", Permission: "Mail.Send", Method: "MULTI", IsComplex: true, RunFunc: mailSendSelf},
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

// FreshTokenSourcer can bypass the token cache.
type FreshTokenSourcer interface {
	TokenSourceFresh(appID string) (string, error)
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

// DefaultScheduledAPIKeys returns the API keys that are valid for the app-only scheduler.
func DefaultScheduledAPIKeys() []string {
	keys := make([]string, 0, len(Catalog))
	for _, entry := range Catalog {
		keys = append(keys, entry.Key)
	}
	return keys
}

// FilterValidAPIKeys drops stale keys that no longer exist in the catalog.
func FilterValidAPIKeys(keys []string) []string {
	filtered := make([]string, 0, len(keys))
	for _, key := range keys {
		if ValidateAPIKey(key) {
			filtered = append(filtered, key)
		}
	}
	return filtered
}

// RunnableAPISummary describes the selected APIs that can run with an app token.
type RunnableAPISummary struct {
	RunnableKeys       []string
	GrantedPermissions []string
	MissingPermissions []string
	RefreshedToken     bool
}

// RunnableAPIKeys returns selected APIs whose required application permission is present in the token.
func (c *Client) RunnableAPIKeys(appID string, selectedKeys []string) ([]string, error) {
	summary, err := c.RunnableAPISummary(appID, selectedKeys)
	if err != nil {
		return nil, err
	}
	return summary.RunnableKeys, nil
}

// RunnableAPISummary returns runnable APIs plus permission diagnostics for selected APIs.
func (c *Client) RunnableAPISummary(appID string, selectedKeys []string) (RunnableAPISummary, error) {
	token, err := c.ts.TokenSource(appID)
	if err != nil {
		return RunnableAPISummary{}, fmt.Errorf("get token: %w", err)
	}
	summary, err := runnableAPISummaryFromToken(token, selectedKeys)
	if err != nil {
		return RunnableAPISummary{}, err
	}
	if len(summary.RunnableKeys) > 0 {
		return summary, nil
	}

	freshSource, ok := c.ts.(FreshTokenSourcer)
	if !ok {
		return summary, nil
	}
	freshToken, err := freshSource.TokenSourceFresh(appID)
	if err != nil {
		return RunnableAPISummary{}, fmt.Errorf("refresh token: %w", err)
	}
	freshSummary, err := runnableAPISummaryFromToken(freshToken, selectedKeys)
	if err != nil {
		return RunnableAPISummary{}, err
	}
	freshSummary.RefreshedToken = true
	return freshSummary, nil
}

func runnableAPISummaryFromToken(token string, selectedKeys []string) (RunnableAPISummary, error) {
	roles, err := tokenApplicationRoles(token)
	if err != nil {
		return RunnableAPISummary{}, err
	}
	summary := RunnableAPISummary{
		RunnableKeys:       make([]string, 0, len(selectedKeys)),
		GrantedPermissions: sortedPermissions(roles),
		MissingPermissions: make([]string, 0),
	}
	missingPermissions := make(map[string]bool)
	for _, key := range selectedKeys {
		entry, ok := catalogByKey[key]
		if !ok {
			continue
		}
		if roles[entry.Permission] {
			summary.RunnableKeys = append(summary.RunnableKeys, key)
		} else {
			missingPermissions[entry.Permission] = true
		}
	}
	summary.MissingPermissions = sortedPermissions(missingPermissions)
	return summary, nil
}

func sortedPermissions(permissions map[string]bool) []string {
	result := make([]string, 0, len(permissions))
	for permission := range permissions {
		result = append(result, permission)
	}
	sort.Strings(result)
	return result
}

// RunTaskAPI executes one selected Graph API for an app-targeted task and logs the result.
func (c *Client) RunTaskAPI(task *db.Task, apiKey string) error {
	app, err := c.db.OAuthAppGet(task.AppID)
	if err != nil || app == nil {
		return fmt.Errorf("app %s not found", task.AppID)
	}

	entry, ok := catalogByKey[apiKey]
	if !ok {
		return fmt.Errorf("unknown api_key: %s", apiKey)
	}

	token, err := c.ts.TokenSource(task.AppID)
	if err != nil {
		c.apiCallLogger.APICall(logger.APICallInfo{
			TaskID:     task.ID,
			AppID:      task.AppID,
			AppName:    app.Name,
			APIKey:     apiKey,
			URL:        "",
			StatusCode: 0,
			RequestID:  "",
			Error:      err.Error(),
			Elapsed:    0,
		})
		return fmt.Errorf("get token: %w", err)
	}
	if err := requireApplicationPermission(token, entry.Permission); err != nil {
		c.apiCallLogger.APICall(logger.APICallInfo{
			TaskID:     task.ID,
			AppID:      task.AppID,
			AppName:    app.Name,
			APIKey:     apiKey,
			URL:        "",
			StatusCode: 0,
			RequestID:  "",
			Error:      err.Error(),
			Elapsed:    0,
		})
		return err
	}

	start := time.Now()
	var result apiResult

	if entry.RunFunc != nil {
		result = entry.RunFunc(c, app, token)
	} else {
		endpoint := strings.ReplaceAll(entry.EndpointTemplate, "{userId}", url.PathEscape(app.UserID))
		fullURL := graphBase + endpoint
		result.URL = fullURL
		result = doRequest(http.MethodGet, fullURL, token, nil, "")
	}

	elapsed := time.Since(start)

	errMsg := ""
	if result.Err != nil {
		errMsg = result.Err.Error()
	}
	c.apiCallLogger.APICall(logger.APICallInfo{
		TaskID:     task.ID,
		AppID:      task.AppID,
		AppName:    app.Name,
		APIKey:     apiKey,
		URL:        result.URL,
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
	URL        string
	Err        error
}

func doRequest(method, fullURL, token string, body io.Reader, contentType string) apiResult {
	req, err := httpclient.NewRequest(method, fullURL, body)
	if err != nil {
		return apiResult{URL: fullURL, Err: err}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	} else if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := httpclient.Do(req)
	if err != nil {
		return apiResult{URL: fullURL, Err: fmt.Errorf("http request: %w", err)}
	}
	defer resp.Body.Close()

	requestID := resp.Header.Get("request-id")
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	snippet := strings.TrimSpace(string(respBody))

	if resp.StatusCode >= 400 {
		return apiResult{
			StatusCode: resp.StatusCode,
			Snippet:    snippet,
			RequestID:  requestID,
			URL:        fullURL,
			Err:        fmt.Errorf("graph %d: %s", resp.StatusCode, snippet),
		}
	}
	return apiResult{StatusCode: resp.StatusCode, Snippet: snippet, RequestID: requestID, URL: fullURL}
}

func doGet(fullURL, token string) apiResult {
	return doRequest(http.MethodGet, fullURL, token, nil, "")
}

func requireApplicationPermission(token, permission string) error {
	roles, err := tokenApplicationRoles(token)
	if err != nil {
		return err
	}
	if !roles[permission] {
		return fmt.Errorf("missing application permission %s", permission)
	}
	return nil
}

func tokenApplicationRoles(token string) (map[string]bool, error) {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return nil, fmt.Errorf("invalid access token")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("decode token payload: %w", err)
	}
	var claims struct {
		Roles []string `json:"roles"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, fmt.Errorf("parse token claims: %w", err)
	}
	roles := make(map[string]bool, len(claims.Roles))
	for _, role := range claims.Roles {
		roles[role] = true
	}
	return roles, nil
}

// doRequestFull is like doRequest but returns the full response body for parsing.
func doRequestFull(method, fullURL, token string, body io.Reader, contentType string) (apiResult, []byte) {
	req, err := httpclient.NewRequest(method, fullURL, body)
	if err != nil {
		return apiResult{URL: fullURL, Err: err}, nil
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	} else if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := httpclient.Do(req)
	if err != nil {
		return apiResult{URL: fullURL, Err: fmt.Errorf("http request: %w", err)}, nil
	}
	defer resp.Body.Close()

	requestID := resp.Header.Get("request-id")
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20)) // 1MB max
	snippet := string(respBody)
	if len(snippet) > 512 {
		snippet = snippet[:512]
	}
	snippet = strings.TrimSpace(snippet)

	if resp.StatusCode >= 400 {
		return apiResult{
			StatusCode: resp.StatusCode,
			Snippet:    snippet,
			RequestID:  requestID,
			URL:        fullURL,
			Err:        fmt.Errorf("graph %d: %s", resp.StatusCode, snippet),
		}, respBody
	}
	return apiResult{StatusCode: resp.StatusCode, Snippet: snippet, RequestID: requestID, URL: fullURL}, respBody
}

// RunTaskByID loads the task from DB and executes the first catalog entry.
func (c *Client) RunTaskByID(taskID string) error {
	task, err := c.db.TaskGet(taskID)
	if err != nil {
		return err
	}
	if task == nil {
		return fmt.Errorf("task %s not found", taskID)
	}
	if len(Catalog) == 0 {
		return fmt.Errorf("graph catalog is empty")
	}
	if err := c.RunTaskAPI(task, Catalog[0].Key); err != nil {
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
