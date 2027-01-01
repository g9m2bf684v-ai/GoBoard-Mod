package service

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"goboard/internal/legacy"
	"goboard/internal/node"
)

func TestConvertExternalNodeBasicFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "external.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE v2_server_external (id INTEGER, name TEXT, config TEXT);
		INSERT INTO v2_server_external VALUES
		(1, 'edge', '{"protocol":"vless","host":"edge.example.com","port":443,"auth":{"uuid":"11111111-1111-1111-1111-111111111111"},"network":"ws","network_settings":{"path":"/ws","headers":{"Host":"cdn.example.com"}},"tls":1,"tls_settings":{"server_name":"edge.example.com","fingerprint":"chrome"}}'),
		(2, 'bad', '{"protocol":"wireguard","host":"x","port":1}'),
		(3, 'broken', 'not-json');`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	source, err := legacy.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	seen := map[int64]string{}
	if err := source.Each(context.Background(), "v2_server_external", []string{"name", "config"}, func(row legacy.Row) error {
		converted, reason := convertLegacyExternalNode(row)
		if reason == "" {
			if converted.Protocol != node.VLess || converted.Host != "edge.example.com" || converted.Port != 443 {
				t.Fatalf("converted = %+v", converted)
			}
			if converted.Config.StreamType != node.StreamWS || converted.Config.Path != "/ws" || converted.Config.TLSType != node.TLS {
				t.Fatalf("config = %+v", converted.Config)
			}
			if converted.Client.FixedUUID != "11111111-1111-1111-1111-111111111111" || converted.Client.Host != "cdn.example.com" || converted.Client.SNI != "edge.example.com" {
				t.Fatalf("client = %+v", converted.Client)
			}
			seen[row.Int("id")] = "ok"
		} else {
			seen[row.Int("id")] = reason
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if seen[1] != "ok" || seen[2] == "" || seen[3] == "" {
		t.Fatalf("results = %#v", seen)
	}
}

func TestLegacyExternalNetworkAliases(t *testing.T) {
	if got, ok := legacyExternalNetwork(node.VLess, "splithttp"); !ok || got != "xhttp" {
		t.Fatalf("splithttp = %q, %v", got, ok)
	}
	if _, ok := legacyExternalNetwork(node.VLess, "httpupgrade"); ok {
		t.Fatal("httpupgrade must be reported as unsupported")
	}
	if got, ok := legacyExternalNetwork(node.Hysteria, ""); !ok || got != "udp" {
		t.Fatalf("hysteria default = %q, %v", got, ok)
	}
	if got, ok := legacyExternalNetwork(node.Trojan, "ws"); !ok || got != "ws" {
		t.Fatalf("trojan ws = %q, %v", got, ok)
	}
	if _, ok := legacyExternalNetwork(node.AnyTLS, "ws"); ok {
		t.Fatal("anytls must not accept ws")
	}
}
