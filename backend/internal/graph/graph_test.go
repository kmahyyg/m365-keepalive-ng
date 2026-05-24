package graph

import (
	"encoding/base64"
	"errors"
	"testing"
)

func TestFilterValidAPIKeysDropsRemovedCatalogEntries(t *testing.T) {
	keys := FilterValidAPIKeys([]string{"user_get", "onedrive_recent", "onenote_notebooks", "mail_list"})

	want := []string{"user_get", "onenote_notebooks", "mail_list"}
	if len(keys) != len(want) {
		t.Fatalf("got %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("got %v, want %v", keys, want)
		}
	}
}

func TestTokenApplicationRoles(t *testing.T) {
	token := jwtWithPayload(`{"roles":["Mail.Read","User.Read.All"]}`)

	roles, err := tokenApplicationRoles(token)
	if err != nil {
		t.Fatal(err)
	}
	if !roles["Mail.Read"] || !roles["User.Read.All"] {
		t.Fatalf("roles were not parsed: %v", roles)
	}
	if roles["Contacts.Read"] {
		t.Fatalf("unexpected Contacts.Read role: %v", roles)
	}
}

func TestRequireApplicationPermission(t *testing.T) {
	token := jwtWithPayload(`{"roles":["Mail.Read"]}`)

	if err := requireApplicationPermission(token, "Mail.Read"); err != nil {
		t.Fatalf("expected Mail.Read to be allowed: %v", err)
	}
	if err := requireApplicationPermission(token, "Contacts.Read"); err == nil {
		t.Fatal("expected missing Contacts.Read to fail")
	}
}

func TestRunnableAPISummaryIncludesPermissionDiagnostics(t *testing.T) {
	client := New(staticTokenSource{token: jwtWithPayload(`{"roles":["Mail.Read","User.Read.All"]}`)}, nil, nil)

	summary, err := client.RunnableAPISummary("app-id", []string{"user_get", "mail_list", "contacts_list", "missing_key"})
	if err != nil {
		t.Fatal(err)
	}

	assertStringSlice(t, summary.RunnableKeys, []string{"user_get", "mail_list"})
	assertStringSlice(t, summary.GrantedPermissions, []string{"Mail.Read", "User.Read.All"})
	assertStringSlice(t, summary.MissingPermissions, []string{"Contacts.Read"})
	if summary.RefreshedToken {
		t.Fatal("expected cached token source not to report refresh")
	}
}

func TestRunnableAPISummaryRefreshesTokenWhenNoAPIsMatch(t *testing.T) {
	source := &refreshableTokenSource{
		cachedToken: jwtWithPayload(`{"roles":["User.Read.All"]}`),
		freshToken:  jwtWithPayload(`{"roles":["Mail.Read"]}`),
	}
	client := New(source, nil, nil)

	summary, err := client.RunnableAPISummary("app-id", []string{"mail_list"})
	if err != nil {
		t.Fatal(err)
	}

	assertStringSlice(t, summary.RunnableKeys, []string{"mail_list"})
	assertStringSlice(t, summary.GrantedPermissions, []string{"Mail.Read"})
	if !summary.RefreshedToken {
		t.Fatal("expected token refresh")
	}
	if source.freshCalls != 1 {
		t.Fatalf("expected one fresh token call, got %d", source.freshCalls)
	}
}

func TestRunnableAPISummaryDoesNotRefreshWhenAPIsMatch(t *testing.T) {
	source := &refreshableTokenSource{
		cachedToken: jwtWithPayload(`{"roles":["Mail.Read"]}`),
		freshToken:  jwtWithPayload(`{"roles":["Contacts.Read"]}`),
	}
	client := New(source, nil, nil)

	summary, err := client.RunnableAPISummary("app-id", []string{"mail_list"})
	if err != nil {
		t.Fatal(err)
	}

	assertStringSlice(t, summary.RunnableKeys, []string{"mail_list"})
	if summary.RefreshedToken {
		t.Fatal("did not expect token refresh")
	}
	if source.freshCalls != 0 {
		t.Fatalf("expected no fresh token calls, got %d", source.freshCalls)
	}
}

func jwtWithPayload(payload string) string {
	enc := base64.RawURLEncoding
	return enc.EncodeToString([]byte(`{"alg":"none"}`)) + "." + enc.EncodeToString([]byte(payload)) + "."
}

type staticTokenSource struct {
	token string
	err   error
}

func (s staticTokenSource) TokenSource(string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	return s.token, nil
}

type refreshableTokenSource struct {
	cachedToken string
	freshToken  string
	freshCalls  int
}

func (s *refreshableTokenSource) TokenSource(string) (string, error) {
	if s.cachedToken == "" {
		return "", errors.New("missing cached token")
	}
	return s.cachedToken, nil
}

func (s *refreshableTokenSource) TokenSourceFresh(string) (string, error) {
	s.freshCalls++
	if s.freshToken == "" {
		return "", errors.New("missing fresh token")
	}
	return s.freshToken, nil
}

func assertStringSlice(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}
