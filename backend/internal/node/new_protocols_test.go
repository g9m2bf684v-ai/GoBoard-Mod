package node

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestNewProtocolsNormalize(t *testing.T) {
	wgKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	cases := []struct {
		name     string
		protocol Protocol
		config   Config
		client   Client
		want     func(Config, Client) error
	}{
		{
			name: "tuic", protocol: TUIC,
			config: Config{Port: 443}, client: Client{SNI: "tuic.example.com"},
			want: func(c Config, client Client) error {
				if c.TLSType != TLS || c.CongestionControl != "cubic" || c.UDPRelayMode != "native" {
					return errors.New("tuic defaults")
				}
				return nil
			},
		},
		{
			name: "tuic disable sni", protocol: TUIC,
			config: Config{Port: 443, DisableSNI: true},
			want: func(c Config, client Client) error {
				if c.TLSType != TLS || client.SNI != "" {
					return errors.New("tuic disable-sni")
				}
				return nil
			},
		},
		{
			name: "naive", protocol: Naive,
			config: Config{Port: 443}, client: Client{SNI: "naive.example.com"},
			want: func(c Config, _ Client) error {
				if c.TLSType != TLS || c.Transport != TransportTCP {
					return errors.New("naive defaults")
				}
				return nil
			},
		},
		{
			name: "hysteria1", protocol: Hysteria1,
			config: Config{Port: 443, Obfs: ObfsPlain, UpMbps: 20, DownMbps: 100}, client: Client{SNI: "hy1.example.com", UpMbps: 20, DownMbps: 100},
			want: func(c Config, _ Client) error {
				if c.TLSType != TLS || c.Obfs != ObfsPlain || c.UpMbps != 20 {
					return errors.New("hysteria1 defaults")
				}
				return nil
			},
		},
		{
			name: "ssr", protocol: SSR,
			config: Config{Port: 8388, Cipher: "aes-128-gcm", SSRProtocol: "origin", SSRObfs: "plain"},
			want: func(c Config, _ Client) error {
				if c.TLSType != TLSNone || c.Cipher != "aes-128-gcm" || c.SSRProtocol != "origin" {
					return errors.New("ssr fields")
				}
				return nil
			},
		},
		{
			name: "wireguard", protocol: WireGuard,
			config: Config{Port: 51820, WireGuardPeerPublicKey: wgKey, WireGuardAddress: []string{"10.0.0.2/32"}},
			want: func(c Config, _ Client) error {
				if c.TLSType != TLSNone || c.WireGuardPeerPublicKey != wgKey || c.WireGuardMTU != 1420 || c.WireGuardPrivateKey == "" {
					return errors.New("wireguard defaults")
				}
				return nil
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, client, err := tc.config.Normalize(tc.protocol, tc.client)
			if err != nil {
				t.Fatal(err)
			}
			if err := tc.want(got, client); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNewProtocolsRejectInvalidConfig(t *testing.T) {
	if _, _, err := (Config{Port: 443, Cipher: "not-a-cipher", SSRProtocol: "origin", SSRObfs: "plain"}).Normalize(SSR, Client{}); err == nil {
		t.Fatal("SSR cipher should be validated")
	}
	wgKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	if _, _, err := (Config{Port: 51820, WireGuardPeerPublicKey: "bad", WireGuardAddress: []string{"10.0.0.2/32"}}).Normalize(WireGuard, Client{}); err == nil {
		t.Fatal("WireGuard peer key should be validated")
	}
	if _, _, err := (Config{Port: 51820, WireGuardPeerPublicKey: wgKey}).Normalize(WireGuard, Client{}); err == nil || !strings.Contains(err.Error(), "地址") {
		t.Fatalf("WireGuard address error = %v", err)
	}
}
