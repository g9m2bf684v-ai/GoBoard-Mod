package web

import (
	"strings"
	"testing"

	"goboard/internal/service"
)

func TestCrispScriptOnlyAllowedWhenEnabled(t *testing.T) {
	enabled := service.Settings{}
	enabled.Crisp = service.CrispSettings{CrispEnabled: true, CrispWebsiteID: "123e4567-e89b-12d3-a456-426614174000"}
	policy := userPolicy(&enabled, "nonce")
	if !strings.Contains(policy, "https://client.crisp.chat") || !strings.Contains(policy, "wss://client.crisp.chat") {
		t.Fatalf("Crisp policy missing origins: %s", policy)
	}
	if strings.Contains(adminPolicy, "crisp.chat") {
		t.Fatalf("admin policy must not allow Crisp: %s", adminPolicy)
	}

	disabled := service.Settings{}
	disabled.Crisp = service.CrispSettings{CrispEnabled: false, CrispWebsiteID: "123e4567-e89b-12d3-a456-426614174000"}
	if strings.Contains(userPolicy(&disabled, "nonce"), "crisp.chat") {
		t.Fatal("disabled Crisp should not be allowed")
	}
	invalid := service.Settings{}
	invalid.Crisp = service.CrispSettings{CrispEnabled: true, CrispWebsiteID: "bad"}
	if strings.Contains(userPolicy(&invalid, "nonce"), "crisp.chat") {
		t.Fatal("invalid Crisp website id should not be allowed")
	}
}
