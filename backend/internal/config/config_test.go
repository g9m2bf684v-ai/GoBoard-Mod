package config

import (
	"strings"
	"testing"
)

func TestParseDSNForcesUTF8MB4AndParseTime(t *testing.T) {
	cfg, err := ParseDSN("user:pass@tcp(127.0.0.1:3306)/goboard?charset=utf8mb3&collation=utf8mb3_general_ci")
	if err != nil {
		t.Fatal(err)
	}
	dsn := cfg.FormatDSN()
	for _, want := range []string{"charset=utf8mb4", "collation=utf8mb4_general_ci", "parseTime=true"} {
		if !strings.Contains(dsn, want) {
			t.Errorf("DSN %q does not contain %q", dsn, want)
		}
	}
	if strings.Contains(dsn, "utf8mb3") {
		t.Errorf("DSN kept an unsafe charset: %q", dsn)
	}
}
