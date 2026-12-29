package service

import "testing"

func TestParseClientUAAndMatch(t *testing.T) {
	rules, err := ParseClientUA("Clash Verge=clash-verge\nShadowrocket=Shadowrocket\n\nClash Meta=clash-verge\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 3 {
		t.Fatalf("rules = %+v", rules)
	}
	if got := MatchClientUA(rules, "Clash-Verge/1.0 (Windows)"); got != "Clash Verge" {
		t.Fatalf("first match = %q", got)
	}
	if got := MatchClientUA(rules, "Mozilla/5.0"); got != "" {
		t.Fatalf("browser match = %q", got)
	}
	if got := ClientUASource("Shadowrocket=shadowrocket", "SHADOWROCKET/2.0"); got != "Shadowrocket" {
		t.Fatalf("source = %q", got)
	}
	if got := ClientUASource("not a valid rule", "anything"); got != "" {
		t.Fatalf("invalid rules returned source %q", got)
	}
	for _, text := range []string{"missing separator", "=keyword", "name="} {
		if _, err := ParseClientUA("valid=yes\n" + text); err == nil {
			t.Errorf("invalid rule %q accepted", text)
		}
	}
}

func TestOrderSourceText(t *testing.T) {
	cases := map[string]string{
		"client:Clash Verge": "Client (Clash Verge)",
		"client":             "Client",
		"":                   "未知",
		"web:example.com":    "web:example.com",
	}
	for source, want := range cases {
		if got := orderSourceText(source); got != want {
			t.Errorf("orderSourceText(%q) = %q, want %q", source, got, want)
		}
	}
}
