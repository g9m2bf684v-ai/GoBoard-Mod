package v2node

import (
	"testing"

	"goboard/internal/node"
)

func TestNodeSettingsUsesHTTPSForTLSByDefault(t *testing.T) {
	server := testServer(node.VLess, node.Config{Port: 443, TLSType: node.TLS})
	server.Client.SNI = "cdn.example.com"
	got, err := normalizeNodeSettings(server, NodeSettingsInput{ListenIP: "0.0.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if got.CertMode != "http" {
		t.Fatalf("cert_mode = %q", got.CertMode)
	}
	if !needsCertificate(server) {
		t.Fatal("TLS node must need a certificate")
	}
	if needsCertificate(testServer(node.VLess, node.Config{Port: 443, TLSType: node.TLSReality})) {
		t.Fatal("REALITY must not require a certificate mode")
	}
}

func TestNodeSettingsTrustedXFFWideningRejected(t *testing.T) {
	server := testServer(node.VLess, node.Config{Port: 443, TLSType: node.TLS})
	if _, err := normalizeNodeSettings(server, NodeSettingsInput{ListenIP: "0.0.0.0", TrustedXForwardedFor: []string{"10.0.0.0/8", "bogus"}}); err == nil {
		t.Fatal("invalid entry must reject the whole list")
	}
}
