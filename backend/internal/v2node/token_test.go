package v2node

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func TestNodeTokenVector(t *testing.T) {
	if got, want := NodeToken("secret", 42), "93c121e7aa437a1e01e3c512c6f0ce3c821a839025dca4408f85616de4aaee70"; got != want {
		t.Fatalf("NodeToken = %q, want %q", got, want)
	}
	if got := NodeToken("", 42); got != "" {
		t.Fatalf("empty key must produce an empty token, got %q", got)
	}
}

func TestTokenHashVector(t *testing.T) {
	if got, want := TokenHash("gvm_test"), "3f0791d05217ee2b36fc4f4f42873451b3227e11d48b540e2c61f5ecf704be28"; got != want {
		t.Fatalf("TokenHash = %q, want %q", got, want)
	}
}

func TestTokenComparisons(t *testing.T) {
	token := NodeToken("secret", 7)
	if !tokenMatches(token, token) {
		t.Fatal("identical token must match")
	}
	if tokenMatches(token, "") || tokenMatches("", token) || tokenMatches(token, token+"x") {
		t.Fatal("empty or different-length tokens must not match")
	}
}

func TestNewSecretLength(t *testing.T) {
	if got := len(NewSecret(32)); got != 64 {
		t.Fatalf("32 random bytes encoded in hex = %d chars, want 64", got)
	}
	if NewSecret(32) == NewSecret(32) {
		t.Fatal("two generated secrets must differ")
	}
}

func TestParseTraffic(t *testing.T) {
	got, err := ParseTraffic([]byte(`{"12":[1024,2048],"bad":[1,2],"13":["3",4096]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got[12] != [2]int64{1024, 2048} {
		t.Fatalf("id 12 = %v", got[12])
	}
	if got[13] != [2]int64{3, 4096} {
		t.Fatalf("id 13 = %v", got[13])
	}
	if _, ok := got[0]; ok {
		t.Fatal("invalid user id was accepted")
	}
	if empty, err := ParseTraffic(nil); err != nil || len(empty) != 0 {
		t.Fatalf("empty body = %v, %v", empty, err)
	}
	if _, err := ParseTraffic([]byte(`[]`)); err == nil {
		t.Fatal("array traffic body must be rejected like the source panel")
	}
}

func TestParseTrafficRejectsNegativeAndOverflow(t *testing.T) {
	for _, body := range []string{
		`{"1":[-1,0]}`,
		`{"1":[0,-9]}`,
		`{"1":["3","-9"]}`,
		`{"1":[9223372036854775808,0]}`,
		`{"1":[1.5,0]}`,
		`{"1":["999999999999999999999",0]}`,
	} {
		if _, err := ParseTraffic([]byte(body)); err == nil {
			t.Fatalf("traffic %s was accepted", body)
		}
	}
	// MaxInt64 is a valid BIGINT and must still be accepted.
	got, err := ParseTraffic([]byte(`{"1":[9223372036854775807,0]}`))
	if err != nil || got[1][0] != 9223372036854775807 {
		t.Fatalf("max bigint = %v, %v", got, err)
	}
}

func TestParseTrafficBodyLimits(t *testing.T) {
	var body strings.Builder
	body.WriteByte('{')
	for i := 1; i <= maxReportEntries+1; i++ {
		if i > 1 {
			body.WriteByte(',')
		}
		body.WriteString(`"` + strconv.Itoa(i) + `":[1,2]`)
	}
	body.WriteByte('}')
	if _, err := ParseTraffic([]byte(body.String())); err == nil {
		t.Fatal("over-limit report was accepted")
	}
}

func TestParseAlive(t *testing.T) {
	got, err := ParseAlive([]byte(`{"12":["1.2.3.4_7","5.6.7.8_7",9]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got[12]) != 3 || got[12][0] != "1.2.3.4_7" || got[12][2] != "9" {
		t.Fatalf("alive = %#v", got)
	}
	if _, err := ParseAlive([]byte(`{"12":"1.2.3.4"}`)); err != nil {
		t.Fatalf("non-array value must be ignored, got %v", err)
	}
}

func TestParseAliveCapsIPsPerUser(t *testing.T) {
	var body strings.Builder
	body.WriteString(`{"12":[`)
	for i := 0; i < maxAliveIPsPerUser+5; i++ {
		if i > 0 {
			body.WriteByte(',')
		}
		body.WriteString(`"10.0.` + strconv.Itoa(i/250) + `.` + strconv.Itoa(i%250+1) + `"`)
	}
	body.WriteString(`]}`)
	got, err := ParseAlive([]byte(body.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(got[12]) != maxAliveIPsPerUser {
		t.Fatalf("alive IPs = %d, want %d", len(got[12]), maxAliveIPsPerUser)
	}
}

func TestParseAliveStripsNodeSuffix(t *testing.T) {
	ips := parseAliveIPs([]string{"1.2.3.4_7", "5.6.7.8", "not-an-ip", "9.9.9.9_abc"})
	if len(ips) != 3 || ips[0].String() != "1.2.3.4" || ips[1].String() != "5.6.7.8" || ips[2].String() != "9.9.9.9" {
		t.Fatalf("parsed IPs = %v", ips)
	}
}

func TestNormalizeMachineInput(t *testing.T) {
	in, err := normalizeMachineInput(MachineInput{Name: "  hk-1  ", ServerIDs: []int64{1, 1, 0, -1, 2}, Remark: "line A"})
	if err != nil {
		t.Fatal(err)
	}
	if in.Name != "hk-1" || in.LogLevel != "info" || len(in.ServerIDs) != 2 || in.ServerIDs[0] != 1 || in.ServerIDs[1] != 2 {
		t.Fatalf("normalized = %#v", in)
	}
	if _, err := normalizeMachineInput(MachineInput{Name: "", ServerIDs: []int64{1}}); err == nil {
		t.Fatal("empty machine name must fail")
	}
	if _, err := normalizeMachineInput(MachineInput{Name: "x", LogLevel: "trace"}); err == nil {
		t.Fatal("unknown log level must fail")
	}
}

func TestMachineJSONIncludesNodeErrors(t *testing.T) {
	body, err := json.Marshal(Machine{NodeErrors: []NodeError{}})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, ok := decoded["node_errors"]; !ok {
		t.Fatalf("node_errors missing from machine JSON: %s", body)
	}
}
