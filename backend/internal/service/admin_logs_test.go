package service

import (
	"strings"
	"testing"
)

func TestRedactBodyHidesSecrets(t *testing.T) {
	input := `{
		"password":"plain-password",
		"node_key":"node-secret",
		"config":{"api_key":"api-secret","cf_api_token":"cf-secret"},
		"headers":{"Authorization":"Bearer bearer-secret"},
		"field":"uuid",
		"value":"user-uuid-secret",
		"name":"visible-name"
	}`
	got := redactBody([]byte(input))
	for _, secret := range []string{
		"plain-password", "node-secret", "api-secret", "cf-secret",
		"bearer-secret", "user-uuid-secret",
	} {
		if strings.Contains(got, secret) {
			t.Errorf("audit log leaked %q: %s", secret, got)
		}
	}
	if !strings.Contains(got, "visible-name") {
		t.Errorf("non-sensitive field was removed: %s", got)
	}
}
