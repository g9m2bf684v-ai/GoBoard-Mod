package v2node

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
)

// ErrUnauthorized is returned for any invalid node or machine credential.
// Handlers deliberately map all such failures to the same bare 404 so the API
// does not reveal whether a node exists.
var ErrUnauthorized = errors.New("v2node: unauthorized")

// NodeToken derives the per-node token from the panel's shared node key.
// The input is the same node ID that is sent in the v2node query string.
func NodeToken(nodeKey string, nodeID int64) string {
	if nodeKey == "" || nodeID <= 0 {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(nodeKey))
	_, _ = mac.Write([]byte(strconv.FormatInt(nodeID, 10)))
	return hex.EncodeToString(mac.Sum(nil))
}

// TokenHash returns the lowercase hex SHA-256 used for machine credentials.
func TokenHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// NewSecret returns n random bytes encoded as lowercase hex.
func NewSecret(n int) string {
	if n <= 0 {
		n = 32
	}
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("v2node: secure random source failed: " + err.Error())
	}
	return hex.EncodeToString(b)
}

func secureEqual(a, b string) bool {
	if a == "" || b == "" || len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func tokenMatches(want, got string) bool {
	return want != "" && got != "" && secureEqual(want, got)
}

func isMachineToken(token string) bool { return strings.HasPrefix(token, TokenPrefix) }
