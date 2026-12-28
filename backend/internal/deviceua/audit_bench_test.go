package deviceua

import "testing"

func BenchmarkAuditParseUA(b *testing.B) {
	uas := []string{
		"ClashMetaForAndroid/2.10.0 clash.meta",
		"v2rayN/6.0",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/126.0 Safari/537.36",
		"ZzUnknownClient/1.0",
	}
	header := func(string) string { return "" }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Parse(header, uas[i&3])
	}
}
