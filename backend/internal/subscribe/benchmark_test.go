package subscribe

import (
	"fmt"
	"testing"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

var benchmarkFormats = []Format{
	Links, ClashMeta, Clash, Stash, SingBox, Shadowrocket,
	QuantumultX, Loon, Surge, Surfboard, SIP008,
}

func benchmarkRequest(b *testing.B, format Format, servers []db.Server) *Request {
	b.Helper()
	req := &Request{
		User:    &db.User{ID: 7, Uuid: "12345678-90ab-cdef-1234-567890abcdef"},
		Servers: servers, Client: Client{Format: format},
	}
	switch format {
	case ClashMeta, Clash, Stash, SingBox, Surge, Surfboard:
		template, err := format.NewTemplate(format.DefaultTemplate())
		if err != nil {
			b.Fatal(err)
		}
		req.Template = template
	}
	return req
}

func BenchmarkRenderAllFormats(b *testing.B) {
	servers := allProtocolServers()
	for _, format := range benchmarkFormats {
		b.Run(string(format), func(b *testing.B) {
			req := benchmarkRequest(b, format, servers)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				body, _, err := req.Render()
				if err != nil || len(body) == 0 {
					b.Fatalf("render: len=%d err=%v", len(body), err)
				}
			}
		})
	}
}

func BenchmarkRenderClashMeta500(b *testing.B) {
	servers := make([]db.Server, 500)
	for i := range servers {
		servers[i] = db.Server{
			ID: int64(i + 1), Name: fmt.Sprintf("node-%03d", i),
			Protocol: node.VLess, Host: fmt.Sprintf("n%d.example.com", i), Port: 443,
			Config: node.Config{TLSType: node.TLS, StreamType: node.StreamWS, Path: "/ws"},
			Client: node.Client{SNI: fmt.Sprintf("n%d.example.com", i)},
		}
	}
	req := benchmarkRequest(b, ClashMeta, servers)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		body, _, err := req.Render()
		if err != nil || len(body) == 0 {
			b.Fatalf("render: len=%d err=%v", len(body), err)
		}
	}
}
