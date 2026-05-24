package graph

import (
	"encoding/base64"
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

func jwtWithPayload(payload string) string {
	enc := base64.RawURLEncoding
	return enc.EncodeToString([]byte(`{"alg":"none"}`)) + "." + enc.EncodeToString([]byte(payload)) + "."
}
