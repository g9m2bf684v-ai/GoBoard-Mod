package service

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"

	"golang.org/x/net/dns/dnsmessage"

	"goboard/internal/publicnet"
)

func TestEnsureExternalHostPublicFallsBackToPublicDNS(t *testing.T) {
	restoreExternalDNSHooks(t)
	externalSystemHostLookup = func(context.Context, string) ([]netip.Addr, error) {
		return nil, errors.New("system resolver unavailable")
	}
	externalPublicDNSHosts = []string{"223.5.5.5:53"}
	externalPublicDoHEndpoints = nil
	var calls atomic.Int32
	externalHostUDPQuery = func(context.Context, string, string) ([]netip.Addr, error) {
		calls.Add(1)
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	}
	externalHostDoHQuery = func(context.Context, string, string) ([]netip.Addr, error) {
		return nil, errors.New("unexpected DoH call")
	}
	if err := ensureExternalHostPublic(context.Background(), "node.example.test", false); err != nil {
		t.Fatalf("public DNS fallback failed: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("UDP fallback calls = %d, want 1", calls.Load())
	}
}

func TestEnsureExternalHostPublicFallsBackToDoH(t *testing.T) {
	restoreExternalDNSHooks(t)
	externalSystemHostLookup = func(context.Context, string) ([]netip.Addr, error) {
		return nil, errors.New("system resolver unavailable")
	}
	externalPublicDNSHosts = []string{"udp.example.test:53"}
	externalPublicDoHEndpoints = []string{"https://doh.example.test/dns-query"}
	var udpCalls, dohCalls atomic.Int32
	udpCalled := make(chan struct{})
	externalHostUDPQuery = func(context.Context, string, string) ([]netip.Addr, error) {
		udpCalls.Add(1)
		close(udpCalled)
		return nil, errors.New("UDP DNS blocked")
	}
	externalHostDoHQuery = func(context.Context, string, string) ([]netip.Addr, error) {
		<-udpCalled
		dohCalls.Add(1)
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	}
	if err := ensureExternalHostPublic(context.Background(), "node.example.test", false); err != nil {
		t.Fatalf("DoH fallback failed: %v", err)
	}
	if udpCalls.Load() != 1 || dohCalls.Load() != 1 {
		t.Fatalf("fallback calls: udp=%d doh=%d, want 1/1", udpCalls.Load(), dohCalls.Load())
	}
}

func TestEnsureExternalHostPublicFallsBackFromFakeIPSystemAnswer(t *testing.T) {
	restoreExternalDNSHooks(t)
	externalSystemHostLookup = func(context.Context, string) ([]netip.Addr, error) {
		// A local Clash fake-IP answer must not let the panel reject a real
		// public node domain that the VPS resolver cannot resolve correctly.
		return []netip.Addr{netip.MustParseAddr("198.18.1.234")}, nil
	}
	externalPublicDNSHosts = []string{"223.5.5.5:53"}
	externalPublicDoHEndpoints = nil
	externalHostUDPQuery = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	}
	externalHostDoHQuery = func(context.Context, string, string) ([]netip.Addr, error) {
		return nil, errors.New("unexpected DoH call")
	}
	if err := ensureExternalHostPublic(context.Background(), "node.example.test", false); err != nil {
		t.Fatalf("fake-IP system answer blocked public fallback: %v", err)
	}
}

func TestEnsureExternalHostPublicRejectsPrivateFallbackAddress(t *testing.T) {
	restoreExternalDNSHooks(t)
	externalSystemHostLookup = func(context.Context, string) ([]netip.Addr, error) {
		return nil, errors.New("system resolver unavailable")
	}
	externalPublicDNSHosts = []string{"223.5.5.5:53"}
	externalPublicDoHEndpoints = nil
	externalHostUDPQuery = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}
	externalHostDoHQuery = func(context.Context, string, string) ([]netip.Addr, error) {
		return nil, errors.New("unexpected DoH call")
	}
	err := ensureExternalHostPublic(context.Background(), "node.example.test", false)
	if !errors.Is(err, publicnet.ErrPrivate) {
		t.Fatalf("private fallback error = %v", err)
	}
}

func TestLookupExternalHostUDPQueriesPublicResolver(t *testing.T) {
	addr := startTestUDPDNS(t)
	addrs, err := lookupExternalHostUDP(context.Background(), addr, "node.example.test")
	if err != nil {
		t.Fatal(err)
	}
	if len(addrs) != 1 || addrs[0].String() != "93.184.216.34" {
		t.Fatalf("UDP DNS addresses = %+v", addrs)
	}
}

func restoreExternalDNSHooks(t *testing.T) {
	t.Helper()
	oldSystem := externalSystemHostLookup
	oldHosts := externalPublicDNSHosts
	oldDoH := externalPublicDoHEndpoints
	oldUDP := externalHostUDPQuery
	oldDoHQuery := externalHostDoHQuery
	t.Cleanup(func() {
		externalSystemHostLookup = oldSystem
		externalPublicDNSHosts = oldHosts
		externalPublicDoHEndpoints = oldDoH
		externalHostUDPQuery = oldUDP
		externalHostDoHQuery = oldDoHQuery
	})
}

func startTestUDPDNS(t *testing.T) string {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, readErr := conn.ReadFrom(buf)
			if readErr != nil {
				return
			}
			var query dnsmessage.Message
			if unpackErr := query.Unpack(buf[:n]); unpackErr != nil || len(query.Questions) == 0 {
				continue
			}
			question := query.Questions[0]
			response := dnsmessage.Message{
				Header:    dnsmessage.Header{Response: true, RecursionAvailable: true},
				Questions: query.Questions,
			}
			if question.Type == dnsmessage.TypeA {
				response.Answers = []dnsmessage.Resource{{
					Header: dnsmessage.ResourceHeader{
						Name: question.Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 60,
					},
					Body: &dnsmessage.AResource{A: [4]byte{93, 184, 216, 34}},
				}}
			}
			raw, packErr := response.Pack()
			if packErr != nil {
				continue
			}
			_, _ = conn.WriteTo(raw, addr)
		}
	}()
	return conn.LocalAddr().String()
}
