package oauth

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"m365dev-keepalive-ng/internal/db"
	"m365dev-keepalive-ng/internal/httpclient"
)

const graphScope = "https://graph.microsoft.com/.default"

// Service fetches and caches Client Credentials access tokens.
type Service struct {
	db *db.DB
	mu sync.Mutex
}

func New(database *db.DB) *Service {
	return &Service{db: database}
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	TokenType   string `json:"token_type"`
	Error       string `json:"error"`
	ErrorDesc   string `json:"error_description"`
}

// TokenSource returns a valid access token for the given app, fetching a new
// one if the cached token is missing or expires within 60 seconds.
func (s *Service) TokenSource(appID string) (string, error) {
	return s.tokenSource(appID, false)
}

// TokenSourceFresh fetches a new access token and updates the cache.
func (s *Service) TokenSourceFresh(appID string) (string, error) {
	return s.tokenSource(appID, true)
}

func (s *Service) tokenSource(appID string, forceRefresh bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !forceRefresh {
		cached, err := s.db.TokenGet(appID)
		if err != nil {
			return "", fmt.Errorf("read cached token: %w", err)
		}
		if cached != nil && time.Now().Unix()+60 < cached.Expiry {
			return cached.AccessToken, nil
		}
	}

	app, err := s.db.OAuthAppGet(appID)
	if err != nil {
		return "", fmt.Errorf("get app: %w", err)
	}
	if app == nil {
		return "", fmt.Errorf("app %s not found", appID)
	}

	token, expiry, err := fetchToken(app.TenantID, app.ClientID, app.ClientSecret)
	if err != nil {
		return "", err
	}

	if err := s.db.TokenUpsert(&db.OAuthToken{
		AppID:       appID,
		AccessToken: token,
		Expiry:      expiry,
		UpdatedAt:   time.Now().Unix(),
	}); err != nil {
		return "", fmt.Errorf("cache token: %w", err)
	}
	return token, nil
}

func fetchToken(tenantID, clientID, clientSecret string) (string, int64, error) {
	tokenURL := fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/token", tenantID)

	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("scope", graphScope)

	req, err := httpclient.NewRequest(http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, fmt.Errorf("build token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := httpclient.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return "", 0, fmt.Errorf("read token response: %w", err)
	}

	var tr tokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return "", 0, fmt.Errorf("parse token response: %w", err)
	}
	if tr.Error != "" {
		return "", 0, fmt.Errorf("token error %s: %s", tr.Error, tr.ErrorDesc)
	}
	if tr.AccessToken == "" {
		return "", 0, fmt.Errorf("empty access token in response")
	}

	expiry := time.Now().Unix() + int64(tr.ExpiresIn)
	return tr.AccessToken, expiry, nil
}

// TestConnectivity fetches a token and calls GET /users/{userId} to verify credentials.
func (s *Service) TestConnectivity(appID string) error {
	app, err := s.db.OAuthAppGet(appID)
	if err != nil || app == nil {
		return fmt.Errorf("app not found")
	}

	// Force a fresh token fetch for the test
	token, _, err := fetchToken(app.TenantID, app.ClientID, app.ClientSecret)
	if err != nil {
		return fmt.Errorf("authentication failed: %w", err)
	}

	endpoint := fmt.Sprintf("https://graph.microsoft.com/v1.0/users/%s", url.PathEscape(app.UserID))
	req, err := httpclient.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := httpclient.Do(req)
	if err != nil {
		return fmt.Errorf("graph request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("graph returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}
