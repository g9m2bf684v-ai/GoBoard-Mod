#!/usr/bin/env bash
# Compare GoBoard (single Go binary) with YouyiBoard (PHP/Laravel + Nginx + Redis)
# on the same VPS. Run as root or as a user allowed to inspect the service processes.
#
# RSS is summed with ps. CPU is sampled from /proc for two seconds. Subscription
# latency/RPS use `hey` when installed, otherwise a small concurrent curl loop.
# The script never prints subscription tokens. `hey` still receives the URL in
# argv while it runs, so avoid running it on a host where other users can read
# process arguments, and do not enable shell tracing.
#
# Required for latency/RPS (or pass GOBOARD_SUB_URL / YOUYI_SUB_URL directly):
#   GOBOARD_TOKEN=...  YOUYI_TOKEN=...
# Optional:
#   GOBOARD_URL=http://127.0.0.1:8080  YOUYI_URL=http://127.0.0.1:8081
#   GOBOARD_PROCESS_PATTERN='goboard'
#   YOUYI_PROCESS_PATTERN='php-fpm|nginx|redis-server|artisan'
#   REQUESTS=50 CONCURRENCY=10
#   BENCH_USER_AGENT='clash-verge/2.0.0'
#   BENCH_HTTP=0        # only measure RSS/CPU
#   BENCH_REQUESTS=50   # alias for REQUESTS
#   OUT_FILE=...        # also save the table
#
# GoBoard limits a subscription token to 60 requests/minute and a source IP to
# 300/minute. The default REQUESTS=50 plus one warm-up request stays below the
# per-token limit. Raise it only with additional tokens/instances or expect 429
# responses; the script reports those instead of silently treating them as hits.

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  sed -n '1,40p' "$0" | sed 's/^# \{0,1\}//'
  exit 0
fi

set -uo pipefail
export LC_ALL=C

GOBOARD_URL="${GOBOARD_URL:-http://127.0.0.1:8080}"
YOUYI_URL="${YOUYI_URL:-http://127.0.0.1:8081}"
GOBOARD_SUB_URL="${GOBOARD_SUB_URL:-}"
YOUYI_SUB_URL="${YOUYI_SUB_URL:-}"
GOBOARD_TOKEN="${GOBOARD_TOKEN:-}"
YOUYI_TOKEN="${YOUYI_TOKEN:-}"
GOBOARD_BASE_PATH="${GOBOARD_BASE_PATH:-/api/v1/client/subscribe}"
YOUYI_BASE_PATH="${YOUYI_BASE_PATH:-/api/v1/client/subscribe}"
GOBOARD_PROCESS_PATTERN="${GOBOARD_PROCESS_PATTERN:-goboard}"
YOUYI_PROCESS_PATTERN="${YOUYI_PROCESS_PATTERN:-php-fpm|nginx|redis-server|artisan}"
REQUESTS="${BENCH_REQUESTS:-${REQUESTS:-50}}"
CONCURRENCY="${CONCURRENCY:-10}"
BENCH_USER_AGENT="${BENCH_USER_AGENT:-clash-verge/2.0.0}"
BENCH_HTTP="${BENCH_HTTP:-1}"
OUT_FILE="${OUT_FILE:-}"

command -v ps >/dev/null || { echo "ps is required" >&2; exit 1; }
command -v awk >/dev/null || { echo "awk is required" >&2; exit 1; }
[[ "$REQUESTS" =~ ^[0-9]+$ && "$REQUESTS" -gt 0 ]] || { echo "REQUESTS must be positive" >&2; exit 1; }
[[ "$CONCURRENCY" =~ ^[0-9]+$ && "$CONCURRENCY" -gt 0 ]] || { echo "CONCURRENCY must be positive" >&2; exit 1; }

strip_base() { local value="$1"; printf '%s' "${value%/}"; }
make_url() {
  local full="$1" token="$2" base="$3" origin="$4"
  if [[ -n "$full" ]]; then
    [[ "$full" =~ ^https?:// ]] || { echo "subscription URL must start with http:// or https://" >&2; return 1; }
    printf '%s' "$full"
    return 0
  fi
  [[ -n "$token" ]] || return 1
  [[ "$token" =~ ^[A-Za-z0-9._-]+$ ]] || { echo "subscription token contains unsupported characters" >&2; return 1; }
  base="$(strip_base "$base")"
  origin="$(strip_base "$origin")"
  if [[ "$base" == http://* || "$base" == https://* ]]; then
    printf '%s?token=%s' "$base" "$token"
  else
    base="${base#/}"
    printf '%s/%s?token=%s' "$origin" "$base" "$token"
  fi
}

# Sum RSS (KiB) and CPU ticks for processes whose full command line matches the
# supplied ERE. The benchmark itself and the inspection commands are excluded.
list_pids() {
  local pattern="$1"
  ps -eo pid=,args= 2>/dev/null | awk -v pat="$pattern" '
    {
      line = tolower($0)
      if (line ~ /benchmark_compare\.sh/ || line ~ /[a]wk -v pat/ || line ~ /^[ ]*[0-9]+ ps -eo/) next
      if (line ~ tolower(pat)) print $1
    }'
}

rss_kib() {
  local pattern="$1" pids
  pids="$(list_pids "$pattern")"
  [[ -n "$pids" ]] || { echo 0; return; }
  ps -o rss= -p "$(printf '%s' "$pids" | paste -sd, -)" 2>/dev/null | awk '{sum += $1} END {printf "%.0f", sum+0}'
}

cpu_ticks() {
  local pattern="$1" pid total=0 ticks clk
  local -a pids
  mapfile -t pids < <(list_pids "$pattern")
  for pid in "${pids[@]}"; do
    [[ -r "/proc/$pid/stat" ]] || continue
    ticks="$(awk '{sub(/^.*\) /, ""); print $12 + $13}' "/proc/$pid/stat" 2>/dev/null)" || continue
    total=$((total + ${ticks:-0}))
  done
  printf '%s' "$total"
}

cpu_percent() {
  local pattern="$1" clk before after
  [[ -d /proc && -r /proc/$$/stat ]] || { echo "n/a"; return; }
  clk="$(getconf CLK_TCK 2>/dev/null || echo 100)"
  before="$(cpu_ticks "$pattern")"
  sleep 2
  after="$(cpu_ticks "$pattern")"
  awk -v a="$before" -v b="$after" -v clk="$clk" 'BEGIN {
    if (b < a) { print "n/a"; exit }
    printf "%.2f", ((b - a) / clk) / 2 * 100
  }'
}

to_ms() {
  local value="$1"
  case "$value" in
    *ms) printf '%.3f' "${value%ms}" ;;
    *us) awk -v v="${value%us}" 'BEGIN {printf "%.3f", v/1000}' ;;
    *s) awk -v v="${value%s}" 'BEGIN {printf "%.3f", v*1000}' ;;
    *) printf '%.3f' "$value" ;;
  esac
}

# Set global benchmark variables: BENCH_TOOL BENCH_RPS BENCH_P50 BENCH_P95
# BENCH_P99 BENCH_BAD. They contain empty strings when a value is unavailable.
run_hey() {
  local url="$1" out
  if ! out="$(hey -n "$REQUESTS" -c "$CONCURRENCY" -t 15 -m GET \
      -H "User-Agent: $BENCH_USER_AGENT" -H "Accept: text/plain, application/json" "$url" 2>&1)"; then
    echo "hey failed (URL redacted)" >&2
    return 1
  fi
  BENCH_TOOL=hey
  BENCH_RPS="$(awk '/^Requests\/sec:/ {print $2; exit}' <<<"$out")"
  BENCH_P50="$(awk '/^[ ]*50% in/ {printf "%.3f", $3 * 1000; exit}' <<<"$out")"
  BENCH_P95="$(awk '/^[ ]*95% in/ {printf "%.3f", $3 * 1000; exit}' <<<"$out")"
  BENCH_P99="$(awk '/^[ ]*99% in/ {printf "%.3f", $3 * 1000; exit}' <<<"$out")"
  BENCH_BAD="$(awk '
    /Status code distribution:/ { in_status=1; next }
    in_status && /^[[:space:]]*\[[0-9][0-9][0-9]\]/ {
      match($0, /\[[0-9][0-9][0-9]\]/); code=substr($0, RSTART+1, RLENGTH-2)
      if (code != "200") bad += $(NF-1)
    }
    END { print bad+0 }
  ' <<<"$out")"
}

run_curl_loop() {
  local url="$1" tmp start end elapsed ok bad times
  command -v curl >/dev/null || { echo "curl is required for the curl fallback" >&2; return 1; }
  tmp="$(mktemp -d)" || return 1
  local cfg="$tmp/curl.conf" results="$tmp/results"
  # mktemp creates a 0700 directory; the URL stays in a private config file so it
  # is not repeated in every curl argv.
  {
    printf 'url = "%s"\n' "$url"
    printf 'user-agent = "%s"\n' "$BENCH_USER_AGENT"
    printf 'header = "Accept: text/plain, application/json"\n'
    printf 'output = "/dev/null"\n'
    printf 'max-time = 15\nconnect-timeout = 5\n'
    printf 'silent\nshow-error\n'
    printf 'write-out = "%%{http_code} %%{time_total}\\n"\n'
  } > "$cfg"
  start="$(now_seconds)"
  seq 1 "$REQUESTS" | xargs -P "$CONCURRENCY" -I{} curl --config "$cfg" >"$results" 2>/dev/null || true
  end="$(now_seconds)"
  elapsed="$(awk -v a="$start" -v b="$end" 'BEGIN { if (b <= a) print 0; else printf "%.9f", b-a }')"
  times="$tmp/times"
  awk '{print $2}' "$results" | grep -E '^[0-9]+([.][0-9]+)?$' > "$times" || true
  ok="$(awk '$1 == 200 {n++} END {print n+0}' "$results")"
  bad="$(awk '$1 != 200 {n++} END {print n+0}' "$results")"
  BENCH_TOOL=curl
  BENCH_BAD="$bad"
  BENCH_RPS="$(awk -v n="$ok" -v e="$elapsed" 'BEGIN { if (e > 0) printf "%.2f", n/e; else print 0 }')"
  BENCH_P50="$(sort -n "$times" | awk -v p=0.50 '{a[NR]=$1} END { if (NR) printf "%.3f", a[int((NR-1)*p)+1]*1000 }')"
  BENCH_P95="$(sort -n "$times" | awk -v p=0.95 '{a[NR]=$1} END { if (NR) printf "%.3f", a[int((NR-1)*p)+1]*1000 }')"
  BENCH_P99="$(sort -n "$times" | awk -v p=0.99 '{a[NR]=$1} END { if (NR) printf "%.3f", a[int((NR-1)*p)+1]*1000 }')"
  rm -rf "$tmp"
  [[ "$ok" -gt 0 ]]
}

now_seconds() {
  if [[ -n "${EPOCHREALTIME:-}" ]]; then
    printf '%s' "${EPOCHREALTIME/,/.}"
    return
  fi
  local ns
  ns="$(date +%s%N 2>/dev/null || true)"
  if [[ "$ns" =~ ^[0-9]+$ ]]; then
    awk -v n="$ns" 'BEGIN { printf "%.9f", n / 1000000000 }'
    return
  fi
  if command -v python3 >/dev/null; then
    python3 -c 'import time; print(f"{time.time():.9f}")'
    return
  fi
  date +%s
}

benchmark_http() {
  local url="$1"
  BENCH_TOOL="" BENCH_RPS="" BENCH_P50="" BENCH_P95="" BENCH_P99="" BENCH_BAD=""
  # One warm-up; GoBoard counts it against the 60/minute token budget.
  curl -sS -o /dev/null --max-time 15 -A "$BENCH_USER_AGENT" "$url" >/dev/null 2>&1 || true
  if command -v hey >/dev/null; then
    run_hey "$url" || return 1
  else
    run_curl_loop "$url" || return 1
  fi
}

pct_saved() {
  awk -v before="$1" -v after="$2" 'BEGIN {
    if (before == "" || before == 0 || before == "n/a" || after == "" || after == "n/a") { print "n/a"; exit }
    printf "%.1f%%", (before - after) / before * 100
  }'
}
pct_gain() {
  awk -v before="$1" -v after="$2" 'BEGIN {
    if (before == "" || before == 0 || before == "n/a" || after == "" || after == "n/a") { print "n/a"; exit }
    printf "%.1f%%", (after - before) / before * 100
  }'
}

fmt_mb() { awk -v kib="$1" 'BEGIN {printf "%.2f", kib/1024}'; }

go_rss="$(rss_kib "$GOBOARD_PROCESS_PATTERN")"
you_rss="$(rss_kib "$YOUYI_PROCESS_PATTERN")"
go_cpu="$(cpu_percent "$GOBOARD_PROCESS_PATTERN")"
you_cpu="$(cpu_percent "$YOUYI_PROCESS_PATTERN")"
go_mb="$(fmt_mb "$go_rss")"
you_mb="$(fmt_mb "$you_rss")"

go_rps="" go_p50="" go_p95="" go_p99="" go_bad=""
you_rps="" you_p50="" you_p95="" you_p99="" you_bad=""
go_url="$(make_url "$GOBOARD_SUB_URL" "$GOBOARD_TOKEN" "$GOBOARD_BASE_PATH" "$GOBOARD_URL" || true)"
you_url="$(make_url "$YOUYI_SUB_URL" "$YOUYI_TOKEN" "$YOUYI_BASE_PATH" "$YOUYI_URL" || true)"

if [[ "$BENCH_HTTP" != "0" && -n "$go_url" && -n "$you_url" ]]; then
  if benchmark_http "$go_url"; then
    go_rps="$BENCH_RPS" go_p50="$BENCH_P50" go_p95="$BENCH_P95" go_p99="$BENCH_P99" go_bad="$BENCH_BAD"
  fi
  if benchmark_http "$you_url"; then
    you_rps="$BENCH_RPS" you_p50="$BENCH_P50" you_p95="$BENCH_P95" you_p99="$BENCH_P99" you_bad="$BENCH_BAD"
  fi
fi

print_table() {
  echo "GoBoard vs YouyiBoard — same host, $(date -u '+%Y-%m-%dT%H:%M:%SZ')"
  echo "RSS pattern GoBoard: $GOBOARD_PROCESS_PATTERN"
  echo "RSS pattern Youyi  : $YOUYI_PROCESS_PATTERN"
  echo
  printf '%-24s %14s %14s %18s\n' "Metric" "GoBoard" "YouyiBoard" "GoBoard advantage"
  printf '%-24s %14s %14s %18s\n' "------------------------" "--------------" "--------------" "------------------"
  printf '%-24s %14s %14s %18s\n' "RAM RSS (MiB)" "$go_mb" "$you_mb" "$(pct_saved "$you_mb" "$go_mb")"
  printf '%-24s %14s %14s %18s\n' "Idle CPU (%)" "$go_cpu" "$you_cpu" "$(pct_saved "$you_cpu" "$go_cpu")"
  if [[ -n "$go_rps" && -n "$you_rps" ]]; then
    printf '%-24s %14s %14s %18s\n' "Requests/sec ($BENCH_TOOL)" "$go_rps" "$you_rps" "$(pct_gain "$you_rps" "$go_rps")"
    printf '%-24s %14s %14s %18s\n' "p50 latency (ms)" "${go_p50:-n/a}" "${you_p50:-n/a}" "$(pct_saved "$you_p50" "$go_p50")"
    printf '%-24s %14s %14s %18s\n' "p95 latency (ms)" "${go_p95:-n/a}" "${you_p95:-n/a}" "$(pct_saved "$you_p95" "$go_p95")"
    printf '%-24s %14s %14s %18s\n' "p99 latency (ms)" "${go_p99:-n/a}" "${you_p99:-n/a}" "$(pct_saved "$you_p99" "$go_p99")"
  else
    echo
    echo "Latency/RPS skipped: set GOBOARD_TOKEN and YOUYI_TOKEN (or *_SUB_URL), and BENCH_HTTP=1."
  fi
  if [[ -n "$go_bad" || -n "$you_bad" ]]; then
    echo
    echo "Non-200 responses: GoBoard=${go_bad:-0}, YouyiBoard=${you_bad:-0}."
    echo "If these contain 429, the per-token/IP rate limit was reached; results are not peak capacity."
  fi
  echo
  echo "RSS is the sum of resident pages and includes shared pages. Both stacks are measured with the exact patterns above;"
  echo "adjust GOBOARD_PROCESS_PATTERN / YOUYI_PROCESS_PATTERN to include or exclude nginx, php-fpm, queue workers, Caddy, etc."
  echo "A positive RAM/CPU/latency figure means GoBoard uses less; a positive RPS figure means GoBoard serves more."
}

print_table | tee "${OUT_FILE:-/dev/stdout}"
