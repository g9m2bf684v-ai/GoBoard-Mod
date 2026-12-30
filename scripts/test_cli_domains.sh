#!/bin/bash
# Unit tests for the Staff / reverse-proxy domain helpers in install.sh.
# Run from any directory: bash scripts/test_cli_domains.sh
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
TEST_DIR=$(mktemp -d)

export GOBOARD_INSTALL_LIBRARY=1
# shellcheck disable=SC1091
. "$ROOT/install.sh"
unset GOBOARD_INSTALL_LIBRARY
trap 'rm -rf "$TEST_DIR"' EXIT

fail() {
    echo "FAIL: $*" >&2
    exit 1
}

assert_eq() {
    local got=$1 want=$2 label=$3
    [[ $got == "$want" ]] || fail "$label: got [$got], want [$want]"
}

is_valid_domain staff1.example.com || fail "valid staff domain rejected"
is_valid_domain panel2.example.com || fail "valid reverse-proxy domain rejected"
is_valid_domain a.b || fail "short valid domain rejected"
! is_valid_domain "bad domain" || fail "whitespace domain accepted"
! is_valid_domain "staff.example.com." || fail "trailing-dot domain accepted"
! is_valid_domain "127.0.0.1" || fail "IPv4 accepted as domain"
! is_valid_domain "-bad.example.com" || fail "leading-hyphen domain accepted"

for value in 127.0.0.1 10.0.0.0/8 ::1 2001:db8::/32; do
    valid_ip_or_cidr "$value" || fail "valid proxy address rejected: $value"
done
for value in 999.1.1.1 10.0.0.0/33 1.2.3.4/ foo:bar; do
    ! valid_ip_or_cidr "$value" || fail "invalid proxy address accepted: $value"
done

assert_eq "$(trusted_proxy_merge '' '10.0.0.0/8')" "127.0.0.1,::1,10.0.0.0/8" "trusted proxy append"
assert_eq "$(trusted_proxy_merge '127.0.0.1,::1' '127.0.0.1')" "127.0.0.1,::1" "trusted proxy duplicate"
assert_eq "$(trusted_proxy_remove_value '127.0.0.1,::1,10.0.0.0/8' '10.0.0.0/8')" "127.0.0.1,::1" "trusted proxy remove"

AUTHORIZED_DOMAINS_FILE="$TEST_DIR/authorized-domains.tsv"
authorized_domain_add staff staff1.example.com
authorized_domain_add reverse_proxy panel2.example.com
authorized_domain_exists staff1.example.com || fail "staff domain not stored"
authorized_domain_exists panel2.example.com || fail "reverse-proxy domain not stored"
if authorized_domain_exists nope.example.com; then
    fail "unexpected domain exists"
fi
list_output=$(domain_list)
[[ $list_output == *"staff1.example.com"* ]] || fail "domain_list missed staff domain"
[[ $list_output == *"panel2.example.com"* ]] || fail "domain_list missed reverse-proxy domain"
authorized_domain_remove staff1.example.com
if authorized_domain_exists staff1.example.com; then
    fail "staff domain was not removed"
fi

CADDYFILE="$TEST_DIR/Caddyfile"
cat >"$CADDYFILE" <<'CONF'
example.com {
    respond "keep"
}
CONF
caddy_append_domain_block "$CADDYFILE" staff staff1.example.com 8080 "ops@example.com"
grep -Fqx "# BEGIN GOBOARD_STAFF_DOMAIN staff1.example.com" "$CADDYFILE" || fail "missing Caddy begin marker"
grep -Fqx "# END GOBOARD_STAFF_DOMAIN staff1.example.com" "$CADDYFILE" || fail "missing Caddy end marker"
grep -Fq "reverse_proxy 127.0.0.1:8080" "$CADDYFILE" || fail "missing Caddy proxy target"
grep -Fq "tls ops@example.com" "$CADDYFILE" || fail "missing Caddy TLS email"
caddy_remove_domain_block "$CADDYFILE" staff staff1.example.com || fail "Caddy remove failed"
if grep -Fqx "# BEGIN GOBOARD_STAFF_DOMAIN staff1.example.com" "$CADDYFILE"; then
    fail "Caddy marker was not removed"
fi
grep -Fq 'respond "keep"' "$CADDYFILE" || fail "Caddy removal damaged existing config"

block=$(nginx_domain_block reverse_proxy panel2.example.com 8080)
[[ $block == *"# BEGIN GOBOARD_REVERSE_PROXY_DOMAIN panel2.example.com"* ]] || fail "missing Nginx begin marker"
[[ $block == *"# END GOBOARD_REVERSE_PROXY_DOMAIN panel2.example.com"* ]] || fail "missing Nginx end marker"
[[ $block == *"server_name panel2.example.com;"* ]] || fail "missing Nginx server_name"
[[ $block == *"proxy_set_header X-Forwarded-Proto \$scheme;"* ]] || fail "missing Nginx forwarded proto"
[[ $block == *"proxy_set_header X-Real-IP \$remote_addr;"* ]] || fail "missing Nginx real IP"

CONF="$TEST_DIR/goboard.env"
printf "GOBOARD_TRUSTED_PROXIES='127.0.0.1,::1,10.0.0.0/8'\n" >"$CONF"
assert_eq "$(trusted_proxy_list | tr '\n' ',')" "127.0.0.1,::1,10.0.0.0/8," "trusted proxy list"

# A domain added to Caddy must be removed from Caddy even if another proxy is active.
CADDYFILE="$TEST_DIR/Caddyfile"
cat >"$CADDYFILE" <<'CONF'
example.com {
    respond "keep"
}
CONF
caddy_append_domain_block "$CADDYFILE" reverse_proxy panel3.example.com 8080 ""
assert_eq "$(domain_config_proxy reverse_proxy panel3.example.com)" "caddy" "domain_config_proxy detects Caddy marker"

# A failed Caddy validation must restore the old file and not record the domain.
mkdir -p "$TEST_DIR/fakebin"
cat >"$TEST_DIR/fakebin/caddy" <<'FAKE'
#!/bin/sh
echo "simulated caddy failure" >&2
exit 1
FAKE
chmod +x "$TEST_DIR/fakebin/caddy"
PATH="$TEST_DIR/fakebin:$PATH"
CADDYFILE="$TEST_DIR/Caddyfile"
cat >"$CADDYFILE" <<'CONF'
example.com {
    respond "keep"
}
CONF
if domain_config_add staff rollback.example.com caddy ""; then
    fail "domain_config_add should fail when caddy validate fails"
fi
if grep -Fqx "# BEGIN GOBOARD_STAFF_DOMAIN rollback.example.com" "$CADDYFILE"; then
    fail "failed Caddy validation left the new block behind"
fi
if authorized_domain_exists rollback.example.com; then
    fail "failed Caddy validation recorded the domain"
fi

echo "cli domain tests passed"
