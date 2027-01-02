#!/bin/bash
# GoBoard-Mod one-click installer and operations menu.
# Public:  curl -fsSL https://raw.githubusercontent.com/OWNER/REPO/main/install.sh | sudo bash -s -- --domain panel.example.com
# Private: fetch this file with the GitHub API and pass --token / GITHUB_TOKEN.
# The release asset replaces the REPO= line with the publishing repository.
set -Eeuo pipefail

REPO=${GOBOARD_REPO:-g9m2bf684v-ai/GoBoard-Mod}
BIN_DIR=/usr/local/goboard
CONF=/etc/goboard/goboard.env
UNIT=/etc/systemd/system/goboard.service
DOMAIN_FILE=/etc/goboard/domain
AUTHORIZED_DOMAINS_FILE=${GOBOARD_AUTHORIZED_DOMAINS_FILE:-/etc/goboard/authorized-domains.tsv}
CADDYFILE=${GOBOARD_CADDYFILE:-/etc/caddy/Caddyfile}
DOMAIN_RE='^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$'
BACKUP_DEFAULT=/usr/local/goboard/backups
ROLLBACK_DIR=/usr/local/goboard/.rollback
ROLLBACK_KEEP=5
SERVICE=goboard
LOCK_FILE=${GOBOARD_LOCK_FILE:-/var/lock/goboard-installer.lock}
HEALTH_TIMEOUT=${GOBOARD_HEALTH_TIMEOUT:-30}

GITHUB_TOKEN=${GITHUB_TOKEN:-}
GOBOARD_VERSION=${GOBOARD_VERSION:-}
DOMAIN=${GOBOARD_DOMAIN:-}
DOMAIN_EXPLICIT=0
if [[ -n ${GOBOARD_DOMAIN:-} ]]; then DOMAIN_EXPLICIT=1; fi
PORT=""
EMAIL=""
DB_HOST=${GOBOARD_DB_HOST:-}
DB_PORT=${GOBOARD_DB_PORT:-3306}
DB_NAME=${GOBOARD_DB_NAME:-goboard}
DB_USER=${GOBOARD_DB_USER:-}
DB_PASSWORD=${GOBOARD_DB_PASSWORD:-}
DB_ROOT_PASSWORD=${MYSQL_ROOT_PASSWORD:-}
DB_ROOT_USER=${MYSQL_ROOT_USER:-root}
AMQP_URL=${GOBOARD_AMQP_URL:-}
JWT_SECRET=${GOBOARD_JWT_SECRET:-}
RABBITMQ_MODE=auto
PROXY_MODE=auto
RABBITMQ_USER=""
RABBITMQ_PASSWORD=""
RABBITMQ_VHOST=goboard
MYSQL_PROVISIONED_USER=""
MYSQL_PROVISIONED_PASSWORD=""
MYSQL_PROVISIONED_DB=""
BASE_PACKAGES_DONE=0
COMMAND=""
COMMAND_ARG=""
REST_ARGS=()
INTERACTIVE=0
tmp=""
release_json=""
TOKEN_CONFIG=""
RECOVERY_HINT=""
ROUTINES_WRAPPER=""
PROXY_CORE_TMP=""
PROXY_CORE_TARGET_TMP=""
PROXY_CORE_SYSTEMD_ENV=""
PROXY_CORE_SYSTEMD_ENV_LOADED=0
IMPORT_STAGE=""
IMPORT_STAGE_SEQ=0

cleanup() {
    [[ -n ${tmp:-} && -d $tmp ]] && rm -rf "$tmp"
    [[ -n ${release_json:-} && -f $release_json ]] && rm -f "$release_json"
    [[ -n ${TOKEN_CONFIG:-} && -f $TOKEN_CONFIG ]] && rm -f "$TOKEN_CONFIG"
    [[ -n ${ROUTINES_WRAPPER:-} && -f $ROUTINES_WRAPPER ]] && rm -f "$ROUTINES_WRAPPER" || true
    if [[ -n ${PROXY_CORE_TMP:-} && -d $PROXY_CORE_TMP ]]; then rm -rf "$PROXY_CORE_TMP"; fi
    if [[ -n ${PROXY_CORE_TARGET_TMP:-} && -f $PROXY_CORE_TARGET_TMP ]]; then rm -f "$PROXY_CORE_TARGET_TMP"; fi
    if [[ -n ${IMPORT_STAGE:-} && -d $IMPORT_STAGE ]]; then rm -rf "$IMPORT_STAGE"; fi
    return 0
}
trap cleanup EXIT

die() {
    echo "错误：$*" >&2
    if [[ -n ${RECOVERY_HINT:-} ]]; then
        printf '%s\n' "$RECOVERY_HINT" >&2
    fi
    exit 1
}

warn() {
    echo "警告：$*" >&2
}

require_cmd() {
    command -v "$1" >/dev/null 2>&1 || die "缺少命令 $1，请先安装"
}

require_root() {
    [[ $EUID -eq 0 ]] || die "请使用 root 运行：sudo bash install.sh（或 sudo goboard）"
}

require_systemd() {
    [[ -d /run/systemd/system ]] || die "仅支持使用 systemd 的 Linux 系统"
}

tty_available() {
    [[ -r /dev/tty ]]
}

require_tty() {
    tty_available || die "需要交互终端（/dev/tty 不可用）。curl | bash 不会读取脚本 stdin；请通过 SSH 终端运行，或在自动安装时提供 --domain 等参数和所需的数据库环境变量。"
}

confirm() {
    local answer
    require_tty
    read -rp "$1 [y/N]: " answer </dev/tty || return 1
    [[ $answer == [yY] || $answer == [yY][eE][sS] ]]
}

# ask <variable> <prompt> <pattern>: the current value of the variable is the default
ask() {
    local answer current
    current=${!1-}
    require_tty
    while true; do
        read -rp "$2${current:+ [$current]}: " answer </dev/tty || die "已取消"
        answer=${answer:-$current}
        [[ $answer =~ $3 ]] && break
        echo "输入不正确，请重试。" >&2
    done
    printf -v "$1" %s "$answer"
}

ask_password() {
    require_tty
    while true; do
        IFS= read -rsp "MySQL 密码：" db_password </dev/tty || die "已取消"
        echo
        # The configuration file is sourced by sh and systemd; these characters behave differently there.
        [[ $db_password && $db_password != *[\'\\]* ]] && break
        echo "密码不能为空，也不能包含 ' 或 \\。" >&2
    done
}

validate_domain() {
    local d=$1
    [[ -n $d ]] || die "--domain 不能为空"
    [[ $d != *://* && $d != */* && $d != *' '* ]] || die "--domain 只填写主机名，不要带协议、路径或空格"
    local re='^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$'
    [[ $d =~ $re ]] || die "域名格式不正确：$d"
    ((${#d} <= 253)) || die "域名过长：$d"
}

validate_email() {
    local e=$1
    [[ -n $e && $e =~ ^[^[:space:]@]+@[^[:space:]@]+$ ]] || die "邮箱格式不正确：$e"
}

validate_repo() {
    local r=$1
    [[ $r =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]] || die "--repo 应为 owner/repo，例如 g9m2bf684v-ai/GoBoard-Mod"
}

validate_tag() {
    local t=$1
    [[ $t == latest || $t =~ ^[A-Za-z0-9._-]+$ ]] || die "版本标签格式不正确：$t"
}

parse_args() {
    local value
    while (($#)); do
        case $1 in
            -h|--help)
                COMMAND=help
                shift
                return 0
                ;;
            --domain) [[ $# -ge 2 ]] || die "--domain 需要参数"; DOMAIN=$2; DOMAIN_EXPLICIT=1; shift 2 ;;
            --domain=*) DOMAIN=${1#*=}; DOMAIN_EXPLICIT=1; shift ;;
            --port) [[ $# -ge 2 ]] || die "--port 需要参数"; PORT=$2; shift 2 ;;
            --port=*) PORT=${1#*=}; shift ;;
            --email) [[ $# -ge 2 ]] || die "--email 需要参数"; EMAIL=$2; shift 2 ;;
            --email=*) EMAIL=${1#*=}; shift ;;
            --repo) [[ $# -ge 2 ]] || die "--repo 需要参数"; REPO=$2; shift 2 ;;
            --repo=*) REPO=${1#*=}; shift ;;
            --token) [[ $# -ge 2 ]] || die "--token 需要参数"; GITHUB_TOKEN=$2; shift 2 ;;
            --token=*) GITHUB_TOKEN=${1#*=}; shift ;;
            --version) [[ $# -ge 2 ]] || die "--version 需要参数"; GOBOARD_VERSION=$2; shift 2 ;;
            --version=*) GOBOARD_VERSION=${1#*=}; shift ;;
            --db-host) [[ $# -ge 2 ]] || die "--db-host 需要参数"; DB_HOST=$2; shift 2 ;;
            --db-host=*) DB_HOST=${1#*=}; shift ;;
            --db-port) [[ $# -ge 2 ]] || die "--db-port 需要参数"; DB_PORT=$2; shift 2 ;;
            --db-port=*) DB_PORT=${1#*=}; shift ;;
            --db-name) [[ $# -ge 2 ]] || die "--db-name 需要参数"; DB_NAME=$2; shift 2 ;;
            --db-name=*) DB_NAME=${1#*=}; shift ;;
            --db-user) [[ $# -ge 2 ]] || die "--db-user 需要参数"; DB_USER=$2; shift 2 ;;
            --db-user=*) DB_USER=${1#*=}; shift ;;
            --db-password) [[ $# -ge 2 ]] || die "--db-password 需要参数"; DB_PASSWORD=$2; shift 2 ;;
            --db-password=*) DB_PASSWORD=${1#*=}; shift ;;
            --mysql-root-password) [[ $# -ge 2 ]] || die "--mysql-root-password 需要参数"; DB_ROOT_PASSWORD=$2; shift 2 ;;
            --mysql-root-password=*) DB_ROOT_PASSWORD=${1#*=}; shift ;;
            --rabbitmq) RABBITMQ_MODE=yes; shift ;;
            --no-rabbitmq) RABBITMQ_MODE=no; shift ;;
            --proxy) [[ $# -ge 2 ]] || die "--proxy 需要参数"; PROXY_MODE=$2; shift 2 ;;
            --proxy=*) PROXY_MODE=${1#*=}; shift ;;
            backup-settings)
                COMMAND="backup-settings"
                shift
                REST_ARGS=("$@")
                return 0
                ;;
            --)
                shift
                while (($#)); do
                    if [[ -z $COMMAND ]]; then COMMAND=$1; shift; continue; fi
                    if [[ $COMMAND == import || $COMMAND == restore || $COMMAND == logs ]] && [[ -z $COMMAND_ARG ]]; then
                        COMMAND_ARG=$1
                        shift
                        continue
                    fi
                    die "多余的参数：$1"
                done
                return 0
                ;;
            -*)
                die "未知参数：$1（使用 --help 查看用法）"
                ;;
            *)
                if [[ -z $COMMAND ]]; then
                    COMMAND=$1
                elif [[ $COMMAND == import || $COMMAND == restore || $COMMAND == logs ]] && [[ -z $COMMAND_ARG ]]; then
                    COMMAND_ARG=$1
                else
                    die "多余的参数：$1"
                fi
                shift
                ;;
        esac
    done
}

validate_cli() {
    validate_repo "$REPO"
    [[ -n $GITHUB_TOKEN ]] || true
    [[ -z $DOMAIN ]] || validate_domain "$DOMAIN"
    if [[ -n $PORT ]]; then
        [[ $PORT =~ ^[0-9]{1,5}$ ]] || die "端口必须在 1 到 65535 之间"
        ((10#$PORT >= 1 && 10#$PORT <= 65535)) || die "端口必须在 1 到 65535 之间"
    fi
    [[ -z $EMAIL ]] || validate_email "$EMAIL"
    [[ -z $GOBOARD_VERSION ]] || validate_tag "$GOBOARD_VERSION"
    if [[ -n $JWT_SECRET && ${#JWT_SECRET} -lt 32 ]]; then die "GOBOARD_JWT_SECRET 至少需要 32 字节"; fi
    if [[ -n $JWT_SECRET && $JWT_SECRET == *[\'\\]* ]]; then die "GOBOARD_JWT_SECRET 不能包含单引号或反斜杠"; fi
    if [[ -n $AMQP_URL ]]; then
        [[ $AMQP_URL == amqp://* || $AMQP_URL == amqps://* ]] || die "GOBOARD_AMQP_URL 应以 amqp:// 或 amqps:// 开头"
        [[ $AMQP_URL != *[\'\\]* ]] || die "GOBOARD_AMQP_URL 不能包含单引号或反斜杠"
    fi
    if [[ -n $DB_PORT ]]; then
        [[ $DB_PORT =~ ^[0-9]{1,5}$ ]] || die "MySQL 端口必须在 1 到 65535 之间"
        ((10#$DB_PORT >= 1 && 10#$DB_PORT <= 65535)) || die "MySQL 端口必须在 1 到 65535 之间"
    fi
    if [[ -n $DB_NAME ]]; then [[ $DB_NAME =~ ^[A-Za-z0-9_-]+$ ]] || die "数据库名格式不正确：$DB_NAME"; fi
    if [[ -n $DB_USER ]]; then [[ $DB_USER =~ ^[A-Za-z0-9_-]+$ ]] || die "数据库用户格式不正确：$DB_USER"; fi
    if [[ -n $DB_HOST ]]; then [[ $DB_HOST =~ ^[A-Za-z0-9._:-]+$ ]] || die "MySQL host 格式不正确：$DB_HOST"; fi
    case $PROXY_MODE in auto|caddy|nginx|none) ;; *) die "--proxy 只支持 auto / caddy / nginx / none";; esac
    case $RABBITMQ_MODE in auto|yes|no) ;; *) die "RabbitMQ 模式只支持 auto / yes / no";; esac
    case ${COMMAND:-} in
        ""|install|menu|update|rollback|backup|import|restore|status|logs|lock-status|backup-settings|start|stop|restart|admin-path|help|import-xboard|service) ;;
        *) die "未知命令：$COMMAND" ;;
    esac
}

lock_holder_pids() {
    if command -v fuser >/dev/null 2>&1; then
        fuser "$LOCK_FILE" 2>/dev/null | tr -s ' ' | sed 's/^ //; s/ $//' || true
    fi
}

lock_status() {
    local pids
    if [[ ! -e $LOCK_FILE ]]; then
        echo "锁文件不存在：$LOCK_FILE（当前没有 install.sh / goboard 在运行）"
        return 0
    fi
    pids=$(lock_holder_pids)
    if [[ -n $pids ]]; then
        echo "锁正在被占用：$LOCK_FILE"
        echo "占用进程 PID: $pids"
        if command -v ps >/dev/null 2>&1; then
            # shellcheck disable=SC2086
            ps -o pid,ppid,etime,cmd -p $pids 2>/dev/null || true
        fi
        echo "如确认是其他会话或残留进程，请先关闭该会话，或执行：kill $pids"
    else
        echo "锁文件存在，但 fuser 未检测到占用（可能 fuser 未安装，或锁已释放）。"
        echo "相关进程："
        ps -ef 2>/dev/null | grep -E '(/usr/local/bin/goboard|install\.sh|journalctl -u goboard)' | grep -v grep || true
    fi
}

acquire_lock() {
    [[ -n ${LOCK_FILE:-} ]] || die "LOCK_FILE 未设置"
    require_cmd flock
    mkdir -p "$(dirname "$LOCK_FILE")"
    exec 9>"$LOCK_FILE"
    if ! flock -n 9; then
        local pids
        pids=$(lock_holder_pids)
        if [[ -n $pids ]]; then
            die "另一个 install.sh / goboard 正在运行（锁：$LOCK_FILE；占用 PID: $pids）。请先关闭其他 goboard 会话，或执行：sudo goboard lock-status"
        fi
        die "另一个 install.sh / goboard 正在运行（锁：$LOCK_FILE）。请先关闭其他 goboard 会话，或执行：sudo goboard lock-status"
    fi
}

arch_name() {
    case $(uname -m) in
        x86_64 | amd64) echo amd64 ;;
        aarch64 | arm64) echo arm64 ;;
        *) die "不支持的架构 $(uname -m)，仅支持 amd64 和 arm64" ;;
    esac
}

current_version() {
    "$BIN_DIR/goboard" version 2>/dev/null || echo unknown
}

current_installed() {
    [[ -e $CONF && -x $BIN_DIR/goboard ]]
}

init_github_auth() {
    TOKEN_CONFIG=""
    if [[ -n ${GITHUB_TOKEN:-} ]]; then
        TOKEN_CONFIG=$(mktemp)
        chmod 600 "$TOKEN_CONFIG"
        printf 'header = "Authorization: Bearer %s"\n' "$GITHUB_TOKEN" >"$TOKEN_CONFIG"
    fi
}

# github_api_get_try <path> <outfile> [fatal]. Returns non-zero on transport or HTTP error.
github_api_get_try() {
    local path=$1 out=$2 fatal=${3:-0} code rc
    local args=(-sS -L --retry 2 --max-time 30 -H 'Accept: application/vnd.github+json' \
        -H 'X-GitHub-Api-Version: 2022-11-28' -w '%{http_code}' -o "$out")
    [[ -n $TOKEN_CONFIG ]] && args+=(-K "$TOKEN_CONFIG")
    set +e
    code=$(curl "${args[@]}" "https://api.github.com$path")
    rc=$?
    set -e
    last_http_code=$code
    last_curl_rc=$rc
    if ((rc != 0)); then
        if ((fatal)); then die "无法连接 GitHub API（curl 退出码 $rc）；请检查网络/DNS/代理"; fi
        return 1
    fi
    [[ $code == 200 ]] || return 1
}

github_api_get() {
    local path=$1 out=$2
    if github_api_get_try "$path" "$out" 0; then
        return 0
    fi
    if ((last_curl_rc != 0)); then
        die "无法连接 GitHub API（curl 退出码 $last_curl_rc）；请检查网络/DNS/代理"
    fi
    case $last_http_code in
        401|403)
            die "GitHub API 认证失败（HTTP $last_http_code）。仓库如果是 private，请传 --token 或 GITHUB_TOKEN（需要 contents:read / repo 权限），并确认 token 已过期；不要把 token 写进日志。"
            ;;
        404)
            die "GitHub API 返回 404。请确认：仓库 $REPO 存在且当前 token 有权限；如果是 private 仓库必须传 --token/GITHUB_TOKEN；Release 及 tag（--version）已创建；仓库尚未公开时不能不带 token 下载。"
            ;;
        *)
            die "GitHub API 请求失败（HTTP $last_http_code，路径 $path）"
            ;;
    esac
}

# github_download <absolute-url> <outfile> [accept]
github_download() {
    local url=$1 out=$2 accept=${3:-application/octet-stream} code rc
    local args=(-sS -L --retry 3 --max-time 300 -H "Accept: $accept" -w '%{http_code}' -o "$out")
    [[ -n $TOKEN_CONFIG ]] && args+=(-K "$TOKEN_CONFIG")
    set +e
    code=$(curl "${args[@]}" "$url")
    rc=$?
    set -e
    if ((rc != 0)); then
        die "下载失败（curl 退出码 $rc）：${url%%\?*}"
    fi
    if [[ $code != 200 ]]; then
        case $code in
            401|403) die "下载 Release/仓库文件失败（HTTP $code）。仓库可能为 private：请传 --token 或 GITHUB_TOKEN，并确认 token 有 contents:read 权限。" ;;
            404) die "下载 Release/仓库文件失败（HTTP 404）。请确认该 tag 的 Release 已发布并上传了 install.sh / 二进制 / checksums.txt；private 仓库还必须带 token。" ;;
            *) die "下载失败（HTTP $code）：${url%%\?*}" ;;
        esac
    fi
}

json_tag_name() {
    local file=$1 value=""
    if command -v jq >/dev/null 2>&1; then
        value=$(jq -r '.tag_name // empty' "$file" 2>/dev/null || true)
    elif command -v python3 >/dev/null 2>&1; then
        value=$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1],encoding="utf-8")); print(d.get("tag_name",""))' "$file" 2>/dev/null || true)
    elif command -v perl >/dev/null 2>&1; then
        value=$(perl -MJSON::PP -0777 -e 'my $f=shift; open my $h,"<",$f or exit 1; local $/; my $d=decode_json(<$h>); print defined $d->{tag_name} ? $d->{tag_name} : "";' "$file" 2>/dev/null || true)
    else
        value=$(sed -n 's/^  "tag_name": "\(.*\)",$/\1/p' "$file" | head -n 1)
    fi
    [[ $value != null ]] || value=""
    printf '%s' "$value"
}

json_asset_url() {
    local file=$1 name=$2 value=""
    if command -v jq >/dev/null 2>&1; then
        value=$(jq -r --arg n "$name" '[.assets[]? | select(.name == $n) | .url] | first // empty' "$file" 2>/dev/null || true)
    elif command -v python3 >/dev/null 2>&1; then
        value=$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1],encoding="utf-8")); print(next((a.get("url","") for a in d.get("assets",[]) if a.get("name")==sys.argv[2]), ""))' "$file" "$name" 2>/dev/null || true)
    elif command -v perl >/dev/null 2>&1; then
        value=$(perl -MJSON::PP -0777 -e 'my($f,$n)=@ARGV; open my $h,"<",$f or exit 1; local $/; my $d=decode_json(<$h>); for my $a (@{$d->{assets}//[]}) { if (($a->{name}//"") eq $n) { print $a->{url}//""; last } }' "$file" "$name" 2>/dev/null || true)
    else
        value=$(awk -v n="$name" '
            /"assets": \[/ { inside=1; next }
            inside && /^[[:space:]]*\][[:space:]]*,?$/ { inside=0 }
            inside && /^[[:space:]]*"url": "/ { line=$0; sub(/^.*"url": "/,"",line); sub(/".*$/,"",line); url=line }
            inside && /^[[:space:]]*"name": "/ { line=$0; sub(/^.*"name": "/,"",line); sub(/".*$/,"",line); if (line==n) { print url; exit } }
        ' "$file")
    fi
    [[ $value != null ]] || value=""
    printf '%s' "$value"
}

resolve_release() {
    local path
    if [[ -n ${RESOLVED_TAG:-} && -n ${release_json:-} && -f $release_json ]]; then
        return 0
    fi
    if [[ -n ${GOBOARD_VERSION:-} && $GOBOARD_VERSION != latest ]]; then
        path="/repos/$REPO/releases/tags/$GOBOARD_VERSION"
    else
        path="/repos/$REPO/releases/latest"
    fi
    release_json=$(mktemp)
    github_api_get "$path" "$release_json"
    RESOLVED_TAG=$(json_tag_name "$release_json")
    [[ -n $RESOLVED_TAG ]] || die "Release JSON 中没有 tag_name；请确认 Release 已发布"
    new_version=$RESOLVED_TAG
}

release_asset_url() {
    local name=$1 url
    url=$(json_asset_url "$release_json" "$name")
    [[ -n $url ]] || die "Release $RESOLVED_TAG 中没有资产 $name；请确认 CI 已上传（tags 必须为 v* 或数字标签）"
    printf '%s' "$url"
}

# Download the selected release, verify SHA-256 and unpack next to the target
# (some servers mount /tmp noexec). The temp config/asset remains until exit.
download_release() {
    local arch tar expected actual asset_url install_asset=""
    resolve_release
    arch=$(arch_name)
    tar="goboard-linux-$arch.tar.gz"
    tmp=$(mktemp -d /usr/local/.goboard.XXXXXX)
    chmod 755 "$tmp"
    echo "正在下载 GoBoard-Mod $RESOLVED_TAG ($arch)..." >&2
    asset_url=$(release_asset_url checksums.txt)
    github_download "$asset_url" "$tmp/checksums.txt"
    expected=$(awk -v f="$tar" '$2 == f { print $1; exit }' "$tmp/checksums.txt")
    [[ -n $expected ]] || die "checksums.txt 中没有 $tar"
    asset_url=$(release_asset_url "$tar")
    github_download "$asset_url" "$tmp/$tar"
    if command -v sha256sum >/dev/null 2>&1; then
        actual=$(sha256sum "$tmp/$tar" | awk '{ print $1 }')
    elif command -v shasum >/dev/null 2>&1; then
        actual=$(shasum -a 256 "$tmp/$tar" | awk '{ print $1 }')
    else
        die "缺少 sha256sum / shasum，无法校验安装包"
    fi
    [[ $actual == "$expected" ]] || die "SHA-256 校验失败：期望 $expected，实际 $actual"
    echo "SHA-256 OK: $tar" >&2
    tar -xzf "$tmp/$tar" -C "$tmp" || die "解压安装包失败"
    [[ -x $tmp/goboard/goboard ]] || die "安装包中没有可执行的 goboard 程序"
    # The release asset is our installer; verify its syntax before it can replace /usr/local/bin/goboard.
    install_asset=$(json_asset_url "$release_json" install.sh)
    if [[ -n $install_asset ]]; then
        # Run in a subshell: a failed optional asset must not abort the whole release download.
        if (github_download "$install_asset" "$tmp/install.sh" && bash -n "$tmp/install.sh"); then
            chmod 755 "$tmp/install.sh"
        else
            rm -f "$tmp/install.sh"
            warn "Release 中的 install.sh 资产缺失或语法检查失败，稍后将尝试从仓库 main 获取"
        fi
    fi
    new_version=$("$tmp/goboard/goboard" version 2>/dev/null || true)
    [[ -n $new_version ]] || new_version=$RESOLVED_TAG
}

# Backward-compatible name used by some older callers.
download() { download_release "$@"; }

fetch_main_installer() {
    local out
    out=$(mktemp)
    github_download "https://api.github.com/repos/$REPO/contents/install.sh?ref=main" "$out" "application/vnd.github.raw"
    if ! bash -n "$out"; then
        rm -f "$out"
        die "从仓库 main 下载的 install.sh 未通过 bash -n，已保留当前脚本"
    fi
    printf '%s' "$out"
}

install_self_script() {
    local src="" remote=""
    if [[ -n ${tmp:-} && -f $tmp/install.sh ]]; then
        src=$tmp/install.sh
    elif [[ -n ${BASH_SOURCE[0]:-} && -f ${BASH_SOURCE[0]:-} && -r ${BASH_SOURCE[0]:-} ]]; then
        src=${BASH_SOURCE[0]}
    else
        remote=$(fetch_main_installer)
        src=$remote
    fi
    [[ -s $src ]] || die "找不到可安装的 goboard 菜单脚本"
    bash -n "$src" || { [[ -n $remote ]] && rm -f "$remote"; die "goboard 菜单脚本未通过 bash -n"; }
    mkdir -p /usr/local/bin
    if [[ ! -f /usr/local/bin/goboard ]] || ! cmp -s "$src" /usr/local/bin/goboard; then
        install -D -m 755 "$src" /usr/local/bin/goboard
        echo "已安装命令：/usr/local/bin/goboard（可直接运行 goboard）" >&2
    fi
    if [[ -n $remote ]]; then rm -f "$remote"; fi
}

# with_conf <file> <command...>: run a command with the settings in the file
# shellcheck disable=SC1090
with_conf() (
    set -a
    . "$1"
    shift
    "$@"
)

env_value() {
    [[ -f $CONF ]] || return 0
    # shellcheck disable=SC2016
    with_conf "$CONF" sh -c 'printf "%s" "${'"$1"':-}"'
}

# set_env_value <file> <key> <value>: replace or append KEY='value'
set_env_value() {
    local file=$1 key=$2 value=$3 tmpf
    tmpf=$(mktemp)
    awk -v key="$key" -v value="$value" '
        BEGIN { done = 0 }
        index($0, key "=") == 1 { if (!done) { print key "=" value; done = 1 } next }
        { print }
        END { if (!done) print key "=" value }
    ' "$file" >"$tmpf"
    cat "$tmpf" >"$file"
    rm -f "$tmpf"
}

ensure_conf() {
    local key value pair
    [[ -e $CONF ]] || return 0
    for pair in "GOBOARD_WEB_DIR=$BIN_DIR/web" "GOBOARD_UPLOAD_DIR=$BIN_DIR/data/uploads" "GOBOARD_BACKUP_DIR=$BACKUP_DEFAULT" "GOBOARD_MYSQLDUMP=mysqldump" "GOBOARD_MYSQL=mysql"; do
        key=${pair%%=*}; value=${pair#*=}
        if [[ -z $(env_value "$key") ]]; then
            set_env_value "$CONF" "$key" "'$value'"
        fi
    done
    install -d -o goboard -g goboard -m 700 "$(env_value GOBOARD_BACKUP_DIR)" 2>/dev/null || true
    local upload_dir
    upload_dir=$(env_value GOBOARD_UPLOAD_DIR)
    if [[ -n $upload_dir ]] && ! install -d -o goboard -g goboard -m 755 "$upload_dir"; then
        echo "警告：无法创建上传目录 $upload_dir，请检查权限或 GOBOARD_UPLOAD_DIR" >&2
    fi
    if [[ -n $upload_dir && -d $upload_dir ]]; then
        if ! chown goboard:goboard "$upload_dir" || ! chmod 755 "$upload_dir"; then
            echo "警告：无法修正上传目录所有者或权限：$upload_dir，请手动执行 chown goboard:goboard 和 chmod 755" >&2
        fi
    fi
}

install_declared_user() {
    id goboard >/dev/null 2>&1 || useradd --system --shell /usr/sbin/nologin --home-dir /usr/local/goboard goboard
}

# 旧版本的 unit 没有 WorkingDirectory；相对路径在 systemd 下会落到根目录。
ensure_unit_working_directory() {
    local tmpf
    [[ -f $UNIT ]] || return 0
    if grep -q '^[[:space:]]*WorkingDirectory=' "$UNIT"; then
        return 0
    fi
    tmpf=$(mktemp)
    awk '1; !added && /^\[Service\]$/ { print "WorkingDirectory=/usr/local/goboard"; added = 1 }' "$UNIT" >"$tmpf"
    cat "$tmpf" >"$UNIT"
    rm -f "$tmpf"
}

# Replace only the released files; the directory also holds backups and rollback points.
install_files() {
    local file
    install -d -o goboard -g goboard -m 700 "$(env_value GOBOARD_BACKUP_DIR)"
    mkdir -p "$BIN_DIR"
    for file in "$tmp"/goboard/*; do
        [[ -e $file ]] || continue
        rm -rf "${BIN_DIR:?}/${file##*/}"
        mv "$file" "$BIN_DIR/"
    done
    chmod 755 "$BIN_DIR/goboard"
    ensure_unit_working_directory
    [[ -e $UNIT ]] || install -m 644 "$BIN_DIR/goboard.service" "$UNIT"
    systemctl daemon-reload
}

service_exists() {
    local unit=$1
    systemctl list-unit-files --type=service --no-legend "$unit.service" 2>/dev/null | grep -q "^$unit\.service"
}

service_active() {
    systemctl is-active --quiet "$1" 2>/dev/null
}

start_service() {
    local listen waited
    listen=$(env_value GOBOARD_LISTEN)
    [[ -n $listen ]] || listen=127.0.0.1:8080
    [[ $listen == :* ]] && listen=127.0.0.1$listen
    systemctl daemon-reload
    systemctl enable --quiet "$SERVICE"
    systemctl restart "$SERVICE"
    echo "正在等待 GoBoard 启动..." >&2
    for ((waited = 0; waited < HEALTH_TIMEOUT; waited++)); do
        sleep 1
        if ! systemctl is-active --quiet "$SERVICE"; then
            journalctl -u "$SERVICE" -n 30 --no-pager >&2 || true
            echo "GoBoard 启动失败，日志见上。" >&2
            return 1
        fi
        if curl -fsS --noproxy '*' --max-time 5 "http://$listen/api/v1/user/config" 2>/dev/null | grep -q '"registration_enabled"'; then
            return 0
        fi
    done
    journalctl -u "$SERVICE" -n 30 --no-pager >&2 || true
    echo "GoBoard 运行中，但 ${HEALTH_TIMEOUT}s 内未就绪；可执行 journalctl -u $SERVICE -f 查看日志。" >&2
    return 1
}

stop_service() {
    systemctl stop "$SERVICE" 2>/dev/null || true
}

restart_service() {
    start_service
}

service_logs() {
    if [[ ${1:-} == follow ]]; then
        journalctl -u "$SERVICE" -n 100 --no-pager -f 9>&-
    else
        journalctl -u "$SERVICE" -n 100 --no-pager 9>&-
    fi
}

run_goboard() {
    runuser -u goboard -- "$BIN_DIR/goboard" "$@" 9>&-
}

run_goboard_tty() {
    require_tty
    runuser -u goboard -- "$BIN_DIR/goboard" "$@" </dev/tty 9>&-
}

backup_dir() {
    env_value GOBOARD_BACKUP_DIR
}

# Parse the backup path printed by the backend or fall back to the newest file.
parse_backup_path() {
    local out=$1 dir=$2 file
    file=$(printf '%s\n' "$out" | sed -n 's/^已保存到 \(.*\)（.*$/\1/p' | tail -n 1)
    if [[ -z $file || ! -f $file ]]; then
        file=$(find "$dir" -maxdepth 1 -type f -name '*.sql.gz' -printf '%T@ %p\n' 2>/dev/null |
            sort -nr | head -n 1 | cut -d' ' -f2-)
    fi
    printf '%s' "$file"
}

verify_backup_file() {
    local file=$1
    [[ -n $file && -f $file && -s $file ]] || die "备份文件不存在或为空：${file:-<empty>}"
    if [[ $file == *.gz ]] && command -v gzip >/dev/null 2>&1; then
        gzip -t "$file" || die "备份文件 gzip 校验失败：$file"
    fi
}

# backup_capture [ENV=value ...] prints the verified backup path on stdout and logs on stderr.
backup_capture() {
    local out rc file dir
    [[ -x $BIN_DIR/goboard ]] || die "GoBoard 尚未安装"
    dir=$(backup_dir)
    [[ -n $dir ]] || die "尚未设置 GOBOARD_BACKUP_DIR"
    set +e
    out=$(with_conf "$CONF" runuser -u goboard -- env "$@" "$BIN_DIR/goboard" backup 2>&1)
    rc=$?
    set -e
    [[ -n $out ]] && echo "$out" >&2
    file=$(parse_backup_path "$out" "$dir")
    [[ -n $file && -f $file ]] || return 1
    verify_backup_file "$file"
    [[ $rc -eq 0 ]] || warn "备份已保存，但上传或其他步骤报告了错误；仍可使用本地备份"
    printf '%s\n' "$file"
}

backup_now() {
    backup_capture
}

list_backups() {
    local dir
    dir=$(backup_dir)
    echo "备份目录：$dir"
    if [[ -d $dir ]]; then
        find "$dir" -maxdepth 1 -type f -name '*.sql.gz' -printf '%TY-%Tm-%Td %TH:%TM %10s %f\n' 2>/dev/null | sort -r
    else
        echo "目录不存在"
    fi
}

# Build a temporary mysqldump wrapper that adds --single-transaction --routines --triggers.
make_routines_mysqldump() {
    local configured real wrapper
    configured=$(env_value GOBOARD_MYSQLDUMP)
    configured=${configured:-mysqldump}
    real=$(command -v "$configured" 2>/dev/null || true)
    [[ -n $real ]] || real=$(command -v mysqldump 2>/dev/null || true)
    [[ -n $real && -x $real ]] || die "找不到 mysqldump；请设置 GOBOARD_MYSQLDUMP"
    wrapper=$(mktemp "$BIN_DIR/.goboard-mysqldump.XXXXXX")
    chmod 755 "$wrapper"
    printf '#!/bin/sh\nexec %q --single-transaction --routines --triggers "$@"\n' "$real" >"$wrapper"
    chmod 755 "$wrapper"
    printf '%s' "$wrapper"
}

manual_backup() {
    local wrapper file size
    [[ -e $CONF ]] || die "尚未安装 GoBoard"
    ensure_conf
    wrapper=$(make_routines_mysqldump)
    ROUTINES_WRAPPER=$wrapper
    set +e
    file=$(backup_capture "GOBOARD_MYSQLDUMP=$wrapper")
    local rc=$?
    set -e
    rm -f "$wrapper"
    ROUTINES_WRAPPER=""
    ((rc == 0)) || die "备份失败"
    size=$(stat -c '%s' "$file" 2>/dev/null || stat -f '%z' "$file" 2>/dev/null || echo '?')
    printf '备份文件：%s\n大小：%s 字节\n' "$file" "$size"
}

prune_rollbacks() {
    find "$ROLLBACK_DIR" -mindepth 1 -maxdepth 1 -type d -printf '%T@ %p\n' 2>/dev/null |
        sort -nr | tail -n +$((ROLLBACK_KEEP + 1)) | cut -d' ' -f2- | xargs -r -I{} rm -rf -- "{}"
}

make_rollback_point() {
    local point db
    mkdir -p "$ROLLBACK_DIR"
    chgrp goboard "$ROLLBACK_DIR" 2>/dev/null || true
    chmod 750 "$ROLLBACK_DIR"
    point=$(mktemp -d "$ROLLBACK_DIR/$(date -u +%Y%m%dT%H%M%SZ)-XXXXXX")
    chgrp goboard "$point" 2>/dev/null || true
    chmod 750 "$point"
    echo "正在创建更新回滚点..." >&2
    cp -a "$BIN_DIR/goboard" "$point/goboard"
    if [[ -d $BIN_DIR/web ]]; then cp -a "$BIN_DIR/web" "$point/web"; fi
    [[ -f $UNIT ]] && cp -a "$UNIT" "$point/goboard.service"
    [[ -f $CONF ]] && cp -a "$CONF" "$point/goboard.env"
    "$BIN_DIR/goboard" version 2>/dev/null >"$point/version" || echo unknown >"$point/version"
    if ! db=$(backup_now); then
        rm -rf "$point"
        die "更新前备份失败，已中止更新"
    fi
    cp "$db" "$point/db.sql.gz"
    chgrp goboard "$point/db.sql.gz" 2>/dev/null || true
    chmod 640 "$point/db.sql.gz"
    prune_rollbacks
    rollback_point_path=$point
    echo "回滚点：$point" >&2
}

mysql_restore_file() {
    local file=$1 dsn user pass addr host port db tmpf client re_tcp re_unix
    client=$(env_value GOBOARD_MYSQL)
    client=${client:-mysql}
    command -v "$client" >/dev/null 2>&1 || die "找不到 mysql 客户端；请设置 GOBOARD_MYSQL"
    dsn=$(env_value GOBOARD_DSN)
    re_tcp='^([^:]+):(.*)@tcp\(([^)]+)\)/([^?]+)'
    re_unix='^([^:]+):(.*)@unix\(([^)]+)\)/([^?]+)'
    if [[ $dsn =~ $re_tcp ]]; then
        user=${BASH_REMATCH[1]}; pass=${BASH_REMATCH[2]}; addr=${BASH_REMATCH[3]}; db=${BASH_REMATCH[4]}
        if [[ $addr == *:* ]]; then
            host=${addr%:*}; port=${addr##*:}
        else
            host=$addr; port=3306
        fi
        host=${host#[}; host=${host%]}
    elif [[ $dsn =~ $re_unix ]]; then
        user=${BASH_REMATCH[1]}; pass=${BASH_REMATCH[2]}; addr=${BASH_REMATCH[3]}; db=${BASH_REMATCH[4]}
        host=""; port=""
    else
        die "无法解析 GOBOARD_DSN，无法执行备份恢复"
    fi
    tmpf=$(mktemp)
    chmod 600 "$tmpf"
    {
        echo "[client]"
        printf 'user=%s\n' "$user"
        printf 'password=%s\n' "$pass"
        if [[ -n ${host:-} ]]; then
            printf 'host=%s\n' "$host"
            printf 'port=%s\n' "$port"
        else
            printf 'socket=%s\n' "$addr"
        fi
    } >"$tmpf"
    if [[ $file == *.gz ]]; then
        if ! gunzip -c "$file" | "$client" --defaults-extra-file="$tmpf" "$db"; then
            rm -f "$tmpf"
            die "恢复数据库失败"
        fi
    else
        if ! "$client" --defaults-extra-file="$tmpf" "$db" <"$file"; then
            rm -f "$tmpf"
            die "恢复数据库失败"
        fi
    fi
    rm -f "$tmpf"
}

# Restore a dump. Prefer the new CLI (it creates a pre-restore backup); fall back
# to the mysql client for older binaries. Caller must stop the service first.
restore_db_file() {
    local file=$1 work suffix
    if runuser -u goboard -- "$BIN_DIR/goboard" restore --file "$file" --yes; then
        return 0
    fi
    if systemctl is-active --quiet "$SERVICE"; then
        die "服务正在运行，不能恢复数据库。请先停止服务。"
    fi
    echo "goboard restore 不可用或失败，改用 mysql 客户端恢复..." >&2
    suffix=.sql
    [[ $file == *.gz ]] && suffix=.sql.gz
    work=$(mktemp --suffix="$suffix")
    cp "$file" "$work"
    if ! backup_now >/dev/null; then
        rm -f "$work"
        die "恢复前备份失败，已中止恢复"
    fi
    mysql_restore_file "$work"
    rm -f "$work"
}

# rollback_to_point <point> [with_db]. with_db=0 restores only binary/web and
# preserves the current database (safe mode); with_db=1 (default) also restores the snapshot.
rollback_to_point() {
    local point=$1 with_db=${2:-1} version
    version=$(cat "$point/version" 2>/dev/null || echo unknown)
    [[ -x $point/goboard ]] || die "回滚点缺少二进制：$point"
    if ((with_db)); then
        [[ -f $point/db.sql.gz ]] || die "回滚点缺少 DB 快照：$point"
    fi
    echo "正在回滚到 $version（$( ((with_db)) && echo '二进制+Web+DB' || echo '仅二进制+Web，保留当前 DB')）..."
    stop_service
    if ((with_db)); then
        restore_db_file "$point/db.sql.gz"
    fi
    cp -a "$point/goboard" "$BIN_DIR/goboard"
    chmod 755 "$BIN_DIR/goboard"
    if [[ -d $point/web ]]; then
        rm -rf "$BIN_DIR/web"
        cp -a "$point/web" "$BIN_DIR/web"
    fi
    if [[ -f $point/goboard.service ]]; then
        install -m 644 "$point/goboard.service" "$UNIT"
    fi
    systemctl daemon-reload
    start_service || die "回滚后服务启动失败，请查看日志"
    echo "已回滚到 $version。"
}

choose_rollback_point() {
    local -a points
    mapfile -t points < <(find "$ROLLBACK_DIR" -mindepth 1 -maxdepth 1 -type d 2>/dev/null | sort -r)
    ((${#points[@]})) || die "没有可用的回滚点"
    local i choice
    echo "可用的回滚点（最新在前）："
    for i in "${!points[@]}"; do
        printf '  %d) %s 版本 %s\n' "$((i + 1))" "$(basename "${points[$i]}")" "$(cat "${points[$i]}/version" 2>/dev/null || echo unknown)"
    done
    require_tty
    read -rp "选择要回滚的点 [1]: " choice </dev/tty || die "已取消"
    choice=${choice:-1}
    [[ $choice =~ ^[0-9]+$ && $choice -ge 1 && $choice -le ${#points[@]} ]] || die "选择无效"
    rollback_point_path=${points[$((choice - 1))]}
}

choose_backup_file() {
    local -a files
    local dir i choice
    dir=$(backup_dir)
    mapfile -t files < <(find "$dir" -maxdepth 1 -type f -name '*.sql.gz' -printf '%T@ %p\n' 2>/dev/null |
        sort -nr | cut -d' ' -f2-)
    ((${#files[@]})) || die "备份目录中没有 .sql.gz 文件"
    echo "可用的备份（最新在前）："
    for i in "${!files[@]}"; do
        printf '  %d) %s\n' "$((i + 1))" "$(basename "${files[$i]}")"
    done
    require_tty
    read -rp "选择要恢复的备份 [1]: " choice </dev/tty || die "已取消"
    choice=${choice:-1}
    [[ $choice =~ ^[0-9]+$ && $choice -ge 1 && $choice -le ${#files[@]} ]] || die "选择无效"
    backup_file=${files[$((choice - 1))]}
}

domain_value() {
    if [[ -n ${DOMAIN:-} ]]; then
        printf '%s' "$DOMAIN"
    elif [[ -f $DOMAIN_FILE ]]; then
        tr -d '\r\n' <"$DOMAIN_FILE"
    else
        env_value GOBOARD_DOMAIN
    fi
}

save_domain() {
    local d=$1
    [[ -n $d ]] || return 0
    install -d -m 755 /etc/goboard
    printf '%s\n' "$d" >"$DOMAIN_FILE.tmp"
    chmod 600 "$DOMAIN_FILE.tmp"
    mv -f "$DOMAIN_FILE.tmp" "$DOMAIN_FILE"
}

panel_port() {
    local listen port
    listen=$(env_value GOBOARD_LISTEN)
    if [[ -z $listen ]]; then
        listen=127.0.0.1:8080
    fi
    if [[ $listen == *:* ]]; then
        port=${listen##*:}
        [[ $port =~ ^[0-9]+$ ]] || port=8080
    else
        port=8080
    fi
    printf '%s' "$port"
}

detect_proxy() {
    local nginx="" caddy=""
    case ${PROXY_MODE:-auto} in
        none) echo none; return 0 ;;
        nginx) if command -v nginx >/dev/null 2>&1; then echo nginx; else echo none; fi; return 0 ;;
        caddy) if command -v caddy >/dev/null 2>&1; then echo caddy; else echo none; fi; return 0 ;;
    esac
    command -v nginx >/dev/null 2>&1 && nginx=nginx
    command -v caddy >/dev/null 2>&1 && caddy=caddy
    if [[ -n $nginx && -n $caddy ]]; then
        if service_active nginx; then echo nginx; elif service_active caddy; then echo caddy; else echo nginx; fi
    elif [[ -n $nginx ]]; then
        echo nginx
    elif [[ -n $caddy ]]; then
        echo caddy
    else
        echo none
    fi
}

nginx_site_path() {
    if [[ -d /etc/nginx/conf.d ]]; then
        printf '%s' /etc/nginx/conf.d/goboard.conf
    elif [[ -d /etc/nginx/sites-available && -d /etc/nginx/sites-enabled ]]; then
        printf '%s' /etc/nginx/sites-available/goboard.conf
    else
        printf ''
    fi
}

write_nginx_site() {
    local ssl=${1:-0} domain=$2 port=$3 conf=$4
    local cert=/etc/ssl/goboard/fullchain.pem key=/etc/ssl/goboard/privkey.pem
    mkdir -p /etc/ssl/goboard 2>/dev/null || true
    if ((ssl)); then
        cat >"$conf" <<NGINX
# Managed by GoBoard-Mod installer. Backup is kept beside this file.
server {
    listen 80;
    listen [::]:80;
    server_name $domain;
    return 301 https://\$host\$request_uri;
}
server {
    listen 443 ssl;
    listen [::]:443 ssl;
    server_name $domain;
    ssl_certificate $cert;
    ssl_certificate_key $key;
    ssl_protocols TLSv1.2 TLSv1.3;
    client_max_body_size 20m;
    location / {
        proxy_pass http://127.0.0.1:$port;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_read_timeout 75s;
    }
}
NGINX
    else
        cat >"$conf" <<NGINX
# Managed by GoBoard-Mod installer. Backup is kept beside this file.
server {
    listen 80;
    listen [::]:80;
    server_name $domain;
    client_max_body_size 20m;
    location / {
        proxy_pass http://127.0.0.1:$port;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_read_timeout 75s;
    }
}
NGINX
    fi
    if [[ -d /etc/nginx/sites-enabled ]]; then
        ln -sfn "$conf" /etc/nginx/sites-enabled/goboard.conf 2>/dev/null || true
    fi
}

configure_nginx() {
    local domain=$1 email=$2 port=$3 conf backup acme
    conf=$(nginx_site_path)
    [[ -n $conf ]] || { warn "找不到 /etc/nginx/conf.d 或 sites-available，未配置 Nginx 反代"; return 1; }
    install -d -m 755 "$(dirname "$conf")"
    backup=""
    if [[ -f $conf ]]; then
        backup="$conf.bak.$(date -u +%Y%m%dT%H%M%SZ)"
        cp -a "$conf" "$backup"
    fi
    write_nginx_site 0 "$domain" "$port" "$conf"
    if ! nginx -t >/tmp/goboard-nginx-test.log 2>&1; then
        echo "Nginx 配置检查失败：" >&2
        cat /tmp/goboard-nginx-test.log >&2
        if [[ -n $backup ]]; then cp -a "$backup" "$conf"; else rm -f "$conf"; fi
        rm -f /tmp/goboard-nginx-test.log
        return 1
    fi
    rm -f /tmp/goboard-nginx-test.log
    systemctl reload nginx 2>/dev/null || nginx -s reload
    if [[ -n $email ]] && command -v certbot >/dev/null 2>&1; then
        echo "正在用 Certbot 为 $domain 申请/安装证书..." >&2
        if ! certbot --nginx -d "$domain" --non-interactive --agree-tos -m "$email" --redirect --no-eff-email; then
            warn "Certbot 未成功（可能 DNS 尚未指向本机或 80 端口未放行）；HTTP 配置已保留，可修复后运行 certbot --nginx -d $domain"
        fi
    elif [[ -n $email ]] && { command -v acme.sh >/dev/null 2>&1 || [[ -x /root/.acme.sh/acme.sh ]]; }; then
        acme=$(command -v acme.sh 2>/dev/null || echo /root/.acme.sh/acme.sh)
        if "$acme" --issue --nginx -d "$domain" --keylength ec-256; then
            install -d -m 755 /etc/ssl/goboard
            if "$acme" --install-cert -d "$domain" --ecc \
                --key-file /etc/ssl/goboard/privkey.pem \
                --fullchain-file /etc/ssl/goboard/fullchain.pem \
                --reloadcmd "systemctl reload nginx"; then
                cp -a "$conf" "$conf.http"
                write_nginx_site 1 "$domain" "$port" "$conf"
                if ! nginx -t >/tmp/goboard-nginx-test.log 2>&1; then
                    cat /tmp/goboard-nginx-test.log >&2
                    cp -a "$conf.http" "$conf"
                    rm -f /tmp/goboard-nginx-test.log
                    warn "acme.sh 证书已安装，但 Nginx TLS 配置检查失败，已恢复 HTTP 配置"
                else
                    rm -f /tmp/goboard-nginx-test.log
                    systemctl reload nginx 2>/dev/null || nginx -s reload
                fi
            fi
        else
            warn "acme.sh 申请证书失败；HTTP 配置已保留"
        fi
    elif [[ -n $email ]]; then
        warn "已配置 Nginx 反代，但未检测到 certbot / acme.sh；请安装后手动申请证书"
    fi
    return 0
}

configure_caddy() {
    local domain=$1 email=$2 port=$3 file backup="" marker_begin='# BEGIN GOBEARD-MOD' marker_end='# END GOBEARD-MOD'
    file=/etc/caddy/Caddyfile
    [[ -d /etc/caddy ]] || { warn "找不到 /etc/caddy，未配置 Caddy 反代"; return 1; }
    install -d -m 755 /etc/caddy
    if [[ -f $file ]]; then
        backup="$file.bak.$(date -u +%Y%m%dT%H%M%SZ)"
        cp -a "$file" "$backup"
    fi
    # Remove a previous managed block while preserving the rest of Caddyfile.
    if [[ -f $file ]]; then
        awk -v b="$marker_begin" -v e="$marker_end" '
            $0 == b { skip=1; next }
            $0 == e { skip=0; next }
            !skip { print }
        ' "$file" >"$file.tmp"
        mv "$file.tmp" "$file"
    else
        : >"$file"
    fi
    {
        printf '\n%s\n' "$marker_begin"
        printf '%s {\n' "$domain"
        printf '    reverse_proxy 127.0.0.1:%s\n' "$port"
        if [[ -n $email ]]; then printf '    tls %s\n' "$email"; fi
        printf '}\n%s\n' "$marker_end"
    } >>"$file"
    if ! caddy validate --config "$file" --adapter caddyfile >/tmp/goboard-caddy-test.log 2>&1; then
        cat /tmp/goboard-caddy-test.log >&2
        if [[ -n $backup ]]; then cp -a "$backup" "$file"; else rm -f "$file"; fi
        rm -f /tmp/goboard-caddy-test.log
        return 1
    fi
    rm -f /tmp/goboard-caddy-test.log
    systemctl reload caddy 2>/dev/null || systemctl restart caddy
    return 0
}

# configure_web <domain> [email]. Chooses the active proxy, stores the domain,
# writes a dedicated site and validates it before reloading. No proxy = warning, not failure.
configure_web() {
    local domain=${1:-} email=${2:-} proxy port
    [[ -n $domain ]] || domain=$(domain_value)
    [[ -n $domain ]] || return 0
    validate_domain "$domain"
    save_domain "$domain"
    port=$(panel_port)
    proxy=$(detect_proxy)
    case $proxy in
        nginx) configure_nginx "$domain" "$email" "$port" ;;
        caddy) configure_caddy "$domain" "$email" "$port" ;;
        none) warn "未检测到 Nginx/Caddy，已保存域名 $domain，但尚未创建反向代理；请安装反代或手动配置到 127.0.0.1:$port" ;;
        *) warn "无法确定反代类型" ;;
    esac
    if [[ -f $CONF ]]; then
        set_env_value "$CONF" GOBOARD_DOMAIN "'$domain'"
    fi
}


# ---------------------------------------------------------------------------
# Ubuntu/Debian one-click stack bootstrap
# ---------------------------------------------------------------------------

apt_install() {
    DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=a apt-get install -y --no-install-recommends "$@" || die "apt 安装失败：$*"
}

require_apt_bootstrap() {
    [[ $(package_manager) == apt ]] || die "一键自动安装目前仅支持 Ubuntu/Debian (apt)；当前系统不是 apt。"
}

generate_strong_secret() {
    printf 'A!%s' "$(openssl rand -hex 24)"
}

db_host_is_local() {
    case ${1:-} in
        ""|127.0.0.1|localhost|::1|"[::1]") return 0 ;;
        *) return 1 ;;
    esac
}

validate_db_inputs() {
    [[ -n ${DB_HOST:-} ]] || DB_HOST=127.0.0.1
    [[ $DB_HOST =~ ^[A-Za-z0-9._:-]+$ ]] || die "MySQL host 格式不正确：$DB_HOST"
    [[ ${DB_PORT:-} =~ ^[0-9]{1,5}$ ]] || die "MySQL 端口格式不正确：${DB_PORT:-}"
    ((10#$DB_PORT >= 1 && 10#$DB_PORT <= 65535)) || die "MySQL 端口必须在 1 到 65535 之间"
    [[ ${DB_NAME:-} =~ ^[A-Za-z0-9_-]+$ ]] || die "数据库名格式不正确：${DB_NAME:-}"
    if [[ -n ${DB_USER:-} ]]; then
        [[ $DB_USER =~ ^[A-Za-z0-9_-]+$ ]] || die "数据库用户格式不正确：$DB_USER"
    fi
    if [[ -n ${DB_PASSWORD:-} && $DB_PASSWORD == *[\'\\]* ]]; then
        die "MySQL 密码不能包含单引号或反斜杠"
    fi
}

ensure_base_packages() {
    ((BASE_PACKAGES_DONE)) && return 0
    require_apt_bootstrap
    apt-get update -qq || die "apt-get update 失败；请检查网络和 APT 源"
    apt_install curl jq gzip tar openssl ca-certificates cron gnupg util-linux
    systemctl enable --now cron >/dev/null 2>&1 || true
    BASE_PACKAGES_DONE=1
}

mysql_repo_setup() {
    local os_id codename repo_distro key_path
    [[ -r /etc/os-release ]] || die "无法读取 /etc/os-release"
    # shellcheck disable=SC1091
    . /etc/os-release
    os_id=${ID:-}
    codename=${VERSION_CODENAME:-${UBUNTU_CODENAME:-${DEBIAN_CODENAME:-}}}
    case $os_id in
        ubuntu|debian) repo_distro=$os_id ;;
        *)
            if [[ ${ID_LIKE:-} == *debian* && -n ${UBUNTU_CODENAME:-} ]]; then
                repo_distro=ubuntu
                codename=$UBUNTU_CODENAME
            else
                die "无法识别发行版（$os_id）；自动安装 MySQL 8.0 仅支持 Ubuntu/Debian"
            fi
            ;;
    esac
    [[ -n $codename ]] || die "无法识别发行版 codename"
    install -d -m 755 /usr/share/keyrings
    key_path=/usr/share/keyrings/mysql-2025.gpg
    rm -f "$key_path"
    if ! curl -fsSL https://repo.mysql.com/RPM-GPG-KEY-mysql-2025 | gpg --dearmor -o "$key_path" 2>/dev/null; then
        rm -f "$key_path"
        if ! curl -fsSL https://repo.mysql.com/RPM-GPG-KEY-mysql-2023 | gpg --dearmor -o "$key_path" 2>/dev/null; then
            rm -f "$key_path"
            die "无法获取 MySQL APT 仓库 GPG key"
        fi
    fi
    chmod 644 "$key_path"
    cat > /etc/apt/sources.list.d/goboard-mysql.list <<EOF
deb [signed-by=$key_path] https://repo.mysql.com/apt/$repo_distro $codename mysql-8.0
EOF
    cat > /etc/apt/preferences.d/goboard-mysql <<'EOF'
Package: mysql-server mysql-client mysql-common mysql-server-8.0 mysql-client-8.0 mysql-server-core-8.0 mysql-client-core-8.0
Pin: release o=MySQL
Pin-Priority: 1001
EOF
    apt-get update -qq || die "添加 MySQL 官方 APT 仓库后 apt-get update 失败"
}

mysql_version_number() {
    local v=""
    if command -v mysqld >/dev/null 2>&1; then v=$(mysqld --version 2>/dev/null || true); fi
    if [[ -z $v ]] && command -v mysql >/dev/null 2>&1; then v=$(mysql --version 2>/dev/null || true); fi
    printf '%s' "$v" | sed -nE 's/.*Ver ([0-9]+\.[0-9]+\.[0-9]+).*/\1/p' | head -n 1
}

mysql_version_supported_string() {
    local ver=${1:-}
    [[ $ver =~ ([0-9]+)\.([0-9]+)\.([0-9]+) ]] || return 1
    ver="${BASH_REMATCH[1]}.${BASH_REMATCH[2]}.${BASH_REMATCH[3]}"
    [[ $(printf '%s\n%s\n' 8.0.19 "$ver" | sort -V | head -n 1) == 8.0.19 ]]
}

mysql_version_supported() {
    mysql_version_supported_string "$(mysql_version_number)"
}

mariadb_detected() {
    package_installed mariadb-server || package_installed mariadb-client ||
        command -v mariadbd >/dev/null 2>&1 ||
        service_exists mariadb ||
        mysql_is_mariadb
}

mysql_server_present() {
    command -v mysqld >/dev/null 2>&1 ||
        package_installed mysql-server ||
        package_installed mysql-server-8.0 ||
        package_installed mysql-community-server
}

mysql_client_test() {
    local user=$1 pass=$2 host=$3 port=$4 db=$5
    [[ -n $user && -n $pass && -n $host && -n $port && -n $db ]] || return 1
    MYSQL_PWD="$pass" mysql --protocol=TCP --host="$host" --port="$port" \
        --user="$user" --database="$db" --connect-timeout=5 \
        -Nse 'SELECT 1' >/dev/null 2>&1
}

mysql_client_scalar() {
    local user=$1 pass=$2 host=$3 port=$4 db=$5 sql=$6
    MYSQL_PWD="$pass" mysql --protocol=TCP --host="$host" --port="$port" \
        --user="$user" --database="$db" --connect-timeout=5 \
        -Nse "$sql" 2>/dev/null
}

mysql_root_exec() {
    local user=$DB_ROOT_USER pass=$DB_ROOT_PASSWORD pw=""
    if [[ -z $pass ]] && mysql --protocol=socket -u"$user" -e 'SELECT 1' >/dev/null 2>&1; then
        mysql --protocol=socket -u"$user" "$@"
        return
    fi
    if [[ -z $pass ]]; then
        if [[ -r /etc/mysql/debian.cnf ]] &&
            mysql --defaults-extra-file=/etc/mysql/debian.cnf -e 'SELECT 1' >/dev/null 2>&1; then
            mysql --defaults-extra-file=/etc/mysql/debian.cnf "$@"
            return
        fi
        if [[ $user == root ]]; then
            pw=$(grep -h 'temporary password' /var/log/mysql/error.log 2>/dev/null |
                tail -n 1 | sed -nE 's/.*root@localhost: (.*)$/\1/p' || true)
            if [[ -n $pw ]] && MYSQL_PWD="$pw" mysql --protocol=socket -u"$user" -e 'SELECT 1' >/dev/null 2>&1; then
                MYSQL_PWD="$pw" mysql --protocol=socket -u"$user" "$@"
                return
            fi
        fi
        if tty_available; then
            read -rsp "MySQL root 密码：" pw </dev/tty || die "已取消"
            echo
            if [[ -n $pw ]] && MYSQL_PWD="$pw" mysql --protocol=socket -u"$user" -e 'SELECT 1' >/dev/null 2>&1; then
                MYSQL_PWD="$pw" mysql --protocol=socket -u"$user" "$@"
                return
            fi
        fi
        die "无法以 root 访问本机 MySQL；请设置 MYSQL_ROOT_PASSWORD（或确保 root 使用 auth_socket）"
    fi
    MYSQL_PWD="$pass" mysql --protocol=socket -u"$user" "$@"
}

mysql_start_service() {
    local unit waited
    unit=$(mysql_unit)
    [[ -n $unit ]] || die "找不到 MySQL systemd 服务"
    systemctl enable --now "$unit" >/dev/null 2>&1 || die "MySQL 服务启动失败：$unit"
    for ((waited = 0; waited < 60; waited++)); do
        if mysqladmin --protocol=socket ping >/dev/null 2>&1; then
            return 0
        fi
        sleep 1
    done
    journalctl -u "$unit" -n 30 --no-pager >&2 || true
    die "MySQL 60 秒内未就绪"
}

ensure_mysql_client() {
    local candidate
    if command -v mysql >/dev/null 2>&1 && command -v mysqldump >/dev/null 2>&1 &&
        ! mysql --version 2>/dev/null | grep -qi mariadb; then
        return 0
    fi
    require_apt_bootstrap
    package_refresh
    candidate=$(package_candidate mysql-client 2>/dev/null || true)
    [[ $candidate == "(none)" ]] && candidate=""
    if [[ -z $candidate || $(version_core "$candidate") != "8.0" ]]; then
        mysql_repo_setup
        package_refresh
    fi
    apt_install mysql-client
}

mysql_install_server() {
    local candidate
    require_apt_bootstrap
    package_refresh
    candidate=$(package_candidate mysql-server 2>/dev/null || true)
    [[ $candidate == "(none)" ]] && candidate=""
    if [[ -z $candidate || $(version_core "$candidate") != "8.0" ]]; then
        echo "系统仓库没有 MySQL 8.0，配置 MySQL 官方 APT 仓库..." >&2
        mysql_repo_setup
        package_refresh
    fi
    apt_install mysql-server mysql-client
    mysql_start_service
}

mysql_provision_local() {
    local desired chosen provided_password password count sql
    desired=${DB_USER:-goboard}
    chosen=$desired
    provided_password=$DB_PASSWORD
    password=""
    if [[ -n $provided_password ]]; then
        password=$provided_password
    else
        count=$(mysql_root_exec -Nse "SELECT COUNT(*) FROM mysql.user WHERE user='$desired'") ||
            die "查询 MySQL 用户失败"
        if [[ $count != "0" ]]; then
            chosen="${desired}_$(openssl rand -hex 3)"
            while :; do
                count=$(mysql_root_exec -Nse "SELECT COUNT(*) FROM mysql.user WHERE user='$chosen'") ||
                    die "查询 MySQL 用户失败"
                [[ $count == "0" ]] && break
                chosen="${desired}_$(openssl rand -hex 3)"
            done
        fi
        password=$(generate_strong_secret)
    fi
    MYSQL_PROVISIONED_USER=$chosen
    MYSQL_PROVISIONED_PASSWORD=$password
    MYSQL_PROVISIONED_DB=$DB_NAME
    sql=$(cat <<SQL
CREATE DATABASE IF NOT EXISTS \`$DB_NAME\` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER IF NOT EXISTS '$chosen'@'127.0.0.1' IDENTIFIED BY '$password';
CREATE USER IF NOT EXISTS '$chosen'@'localhost' IDENTIFIED BY '$password';
GRANT ALL PRIVILEGES ON \`$DB_NAME\`.* TO '$chosen'@'127.0.0.1';
GRANT ALL PRIVILEGES ON \`$DB_NAME\`.* TO '$chosen'@'localhost';
GRANT ALL PRIVILEGES ON \`goboard\\_import\\_%\`.* TO '$chosen'@'127.0.0.1';
GRANT ALL PRIVILEGES ON \`goboard\\_import\\_%\`.* TO '$chosen'@'localhost';
FLUSH PRIVILEGES;
SQL
)
    mysql_root_exec -e "$sql" || die "创建 Database/User 失败"
    mysql_client_test "$chosen" "$password" 127.0.0.1 "$DB_PORT" "$DB_NAME" ||
        die "新 MySQL 用户连接测试失败；如果用户名已存在，它保留了原密码，请改用新的 GOBOARD_DB_USER 或设置 GOBOARD_DB_PASSWORD"
    DB_USER=$chosen
    DB_PASSWORD=$password
}

mysql_external_check() {
    local ver
    mysql_client_test "$DB_USER" "$DB_PASSWORD" "$DB_HOST" "$DB_PORT" "$DB_NAME" ||
        die "无法连接外部 MySQL；请检查 GOBOARD_DB_HOST/PORT/NAME/USER/PASSWORD"
    ver=$(mysql_client_scalar "$DB_USER" "$DB_PASSWORD" "$DB_HOST" "$DB_PORT" "$DB_NAME" 'SELECT VERSION()') ||
        die "无法读取外部 MySQL 版本"
    if [[ $ver == *MariaDB* ]]; then die "外部 MySQL 是 MariaDB（$ver），不支持"; fi
    mysql_version_supported_string "$ver" || die "外部 MySQL 版本 $ver 低于 8.0.19"
    echo "外部 MySQL 连接正常：$ver"
}

ensure_mysql_stack() {
    if mariadb_detected; then
        die "检测到 MariaDB。GoBoard-Mod 需要 MySQL 8.0.19+；为保护数据不会自动覆盖/卸载 MariaDB，已停止安装。"
    fi
    if db_host_is_local "$DB_HOST"; then
        if mysql_server_present; then
            local ver
            ver=$(mysql_version_number)
            [[ -n $ver ]] || die "无法检测本机 MySQL 版本"
            mysql_version_supported || die "本机 MySQL 版本 $ver 低于 8.0.19；不会自动覆盖/升级旧版本"
            ensure_mysql_client
            mysql_start_service
        else
            mysql_install_server
        fi
        mysql_provision_local
    else
        ensure_mysql_client
    fi
}

ensure_rabbitmq_stack() {
    local base chosen pass existing
    if [[ $RABBITMQ_MODE == no ]]; then
        AMQP_URL=""
        echo "已按 --no-rabbitmq 跳过 RabbitMQ；流量直接写数据库。" >&2
        return 0
    fi
    if [[ $RABBITMQ_MODE == auto && -n $AMQP_URL ]]; then
        echo "使用外部/已配置的 GOBOARD_AMQP_URL；跳过本机 RabbitMQ 安装与自动建号。" >&2
        return 0
    fi
    if [[ $RABBITMQ_MODE == yes ]]; then
        AMQP_URL=""
    fi
    require_apt_bootstrap
    package_refresh
    apt_install rabbitmq-server
    systemctl enable --now rabbitmq-server >/dev/null 2>&1 || die "RabbitMQ 服务启动失败"
    for _ in {1..60}; do
        if rabbitmqctl await_startup >/dev/null 2>&1; then break; fi
        sleep 1
    done
    rabbitmqctl status >/dev/null 2>&1 || die "RabbitMQ 未就绪"
    if ! rabbitmqctl -q list_vhosts 2>/dev/null | grep -Fxq "$RABBITMQ_VHOST"; then
        rabbitmqctl add_vhost "$RABBITMQ_VHOST" || die "创建 RabbitMQ vhost 失败"
    fi
    base=${GOBOARD_RABBITMQ_USER:-goboard}
    chosen=$base
    existing=$(rabbitmqctl -q list_users 2>/dev/null | awk '{print $1}')
    if printf '%s\n' "$existing" | grep -Fxq "$chosen"; then
        chosen="${base}_$(openssl rand -hex 3)"
        until ! printf '%s\n' "$existing" | grep -Fxq "$chosen"; do
            chosen="${base}_$(openssl rand -hex 3)"
        done
    fi
    pass=$(generate_strong_secret)
    rabbitmqctl add_user "$chosen" "$pass" || die "创建 RabbitMQ 用户失败"
    rabbitmqctl set_permissions -p "$RABBITMQ_VHOST" "$chosen" ".*" ".*" ".*" ||
        die "设置 RabbitMQ 权限失败"
    RABBITMQ_USER=$chosen
    RABBITMQ_PASSWORD=$pass
    AMQP_URL="amqp://$chosen:$pass@127.0.0.1:5672/$RABBITMQ_VHOST"
}

ensure_reverse_proxy() {
    local mode=$PROXY_MODE candidate
    [[ -n $DOMAIN ]] || return 0
    [[ $mode == none ]] && return 0
    if [[ $mode == auto ]]; then
        if nginx_installed; then mode=nginx
        elif caddy_installed; then mode=caddy
        else
            candidate=$(package_candidate caddy 2>/dev/null || true)
            [[ $candidate == "(none)" ]] && candidate=""
            if [[ -n $candidate ]]; then mode=caddy; else mode=nginx; fi
        fi
    fi
    require_apt_bootstrap
    case $mode in
        caddy)
            if ! caddy_installed; then
                package_refresh
                apt_install caddy
            fi
            systemctl enable --now caddy >/dev/null 2>&1 || die "Caddy 服务启动失败"
            ;;
        nginx)
            if ! nginx_installed; then
                package_refresh
                apt_install nginx
            fi
            if [[ -n $EMAIL ]] && ! command -v certbot >/dev/null 2>&1; then
                package_refresh
                apt_install certbot python3-certbot-nginx
            fi
            systemctl enable --now nginx >/dev/null 2>&1 || die "Nginx 服务启动失败"
            ;;
        *) die "未知的 proxy 类型：$mode" ;;
    esac
}

open_ufw_if_active() {
    if command -v ufw >/dev/null 2>&1; then
        local status
        status=$(ufw status 2>/dev/null || true)
        if grep -qi '^Status: active' <<<"$status"; then
            ufw allow 80/tcp >/dev/null 2>&1 || warn "ufw 放行 80/tcp 失败"
            ufw allow 443/tcp >/dev/null 2>&1 || warn "ufw 放行 443/tcp 失败"
            echo "UFW 已开启：已放行 80/tcp、443/tcp（保留 SSH 规则不变）。" >&2
        fi
    fi
    if command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
        firewall-cmd --permanent --add-service=http >/dev/null 2>&1 || true
        firewall-cmd --permanent --add-service=https >/dev/null 2>&1 || true
        firewall-cmd --reload >/dev/null 2>&1 || true
    fi
}

resolve_db_settings() {
    if [[ -z $DB_HOST ]]; then
        if ((DOMAIN_EXPLICIT)) || ! tty_available; then
            DB_HOST=127.0.0.1
        else
            DB_HOST=127.0.0.1
            ask DB_HOST "MySQL 地址（本机直接回车；外部库填写 IP/域名）" '^[A-Za-z0-9._:-]+$'
        fi
    fi
    if ! db_host_is_local "$DB_HOST"; then
        if tty_available; then
            ask DB_PORT "MySQL 端口" '^[0-9]{1,5}$'
            ask DB_NAME "数据库名" '^[A-Za-z0-9_-]+$'
            [[ -n $DB_USER ]] || DB_USER=goboard
            ask DB_USER "MySQL 用户" '^[A-Za-z0-9_-]+$'
            if [[ -z $DB_PASSWORD ]]; then
                local db_password=""
                ask_password
                DB_PASSWORD=$db_password
            fi
        else
            [[ -n $DB_USER && -n $DB_PASSWORD ]] ||
                die "外部 MySQL 且没有 TTY：请设置 GOBOARD_DB_USER 和 GOBOARD_DB_PASSWORD"
        fi
    fi
    validate_db_inputs
}

write_fresh_conf() {
    local host=$DB_HOST jwtdb
    cp "$tmp/goboard/goboard.env" "$tmp/goboard.env"
    if [[ -n $JWT_SECRET ]]; then
        jwtdb=$JWT_SECRET
    else
        jwtdb=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
        JWT_SECRET=$jwtdb
    fi
    set_env_value "$tmp/goboard.env" GOBOARD_JWT_SECRET "'$jwtdb'"
    [[ $host == *:* ]] && host="[$host]"
    set_env_value "$tmp/goboard.env" GOBOARD_DSN "'$DB_USER:$DB_PASSWORD@tcp($host:$DB_PORT)/$DB_NAME?charset=utf8mb4&parseTime=true'"
    set_env_value "$tmp/goboard.env" GOBOARD_AMQP_URL "'$AMQP_URL'"
    set_env_value "$tmp/goboard.env" GOBOARD_LISTEN "'127.0.0.1:${PORT:-8080}'"
    set_env_value "$tmp/goboard.env" GOBOARD_WEB_DIR "'$BIN_DIR/web'"
    set_env_value "$tmp/goboard.env" GOBOARD_UPLOAD_DIR "'$BIN_DIR/data/uploads'"
    set_env_value "$tmp/goboard.env" GOBOARD_BACKUP_DIR "'$BACKUP_DEFAULT'"
    set_env_value "$tmp/goboard.env" GOBOARD_MYSQLDUMP "'mysqldump'"
    set_env_value "$tmp/goboard.env" GOBOARD_MYSQL "'mysql'"
    if [[ -n ${DOMAIN:-} ]]; then
        set_env_value "$tmp/goboard.env" GOBOARD_DOMAIN "'$DOMAIN'"
    fi
}

fresh_install() {
    local domain port admin_email output password shown_db_user shown_db_pass shown_db_name proxy_mode panel_url
    [[ ! -e $CONF ]] || die "$CONF 已存在。请使用 update/menu 或先备份配置再重装。"
    [[ ! -e $BIN_DIR/goboard && ! -e $UNIT ]] ||
        die "找不到 $CONF，但 $BIN_DIR 或 $UNIT 已存在。请恢复配置后再升级，或移走旧文件后重新安装。"

    domain=$(domain_value)
    if [[ -z $domain ]]; then
        if tty_available; then
            ask domain "面板域名（如 panel.example.com）" '^[A-Za-z0-9.-]+$'
        else
            die "全新安装需要 --domain <host>；没有 TTY 时还必须提供 --email（或 GOBOARD_ADMIN_EMAIL）"
        fi
    fi
    validate_domain "$domain"
    DOMAIN=$domain

    admin_email=${EMAIL:-${GOBOARD_ADMIN_EMAIL:-}}
    if [[ -z $admin_email ]]; then
        if tty_available; then
            ask admin_email "管理员邮箱" '^[^[:space:]@]+@[^[:space:]@]+$'
        else
            die "没有 TTY 时必须提供 --email（或 GOBOARD_ADMIN_EMAIL）"
        fi
    fi
    validate_email "$admin_email"
    EMAIL=$admin_email

    port=${PORT:-8080}
    PORT=$port
    resolve_db_settings

    echo "正在准备基础工具链..." >&2
    ensure_base_packages
    open_ufw_if_active
    download_release
    echo "正在准备运行栈（MySQL / RabbitMQ / 反向代理）..." >&2

    if db_host_is_local "$DB_HOST"; then
        ensure_mysql_stack
    else
        ensure_mysql_client
        mysql_external_check
    fi
    ensure_rabbitmq_stack
    ensure_reverse_proxy

    write_fresh_conf
    echo "正在创建数据表和管理员..." >&2
    if ! output=$(with_conf "$tmp/goboard.env" "$tmp/goboard/goboard" create-admin "$admin_email" 2>&1); then
        echo "$output" >&2
        die "数据库初始化/创建管理员失败"
    fi
    if ! password=$(grep -oE '[A-Z2-7]{26}' <<<"$output"); then
        echo "$output" >&2
        die "无法从 create-admin 输出中取得管理员密码"
    fi

    install_declared_user
    install -D -o root -g goboard -m 640 "$tmp/goboard.env" "$CONF"
    ensure_conf
    install_files
    save_domain "$domain"
    if ! start_service; then
        die "GoBoard 启动失败，请查看日志"
    fi
    proxy_mode=$(detect_proxy)
    if [[ $PROXY_MODE != none && $proxy_mode != none ]]; then
        configure_web "$domain" "$admin_email" || true
    fi
    install_self_script

    shown_db_user=${MYSQL_PROVISIONED_USER:-$DB_USER}
    shown_db_pass=${MYSQL_PROVISIONED_PASSWORD:-$DB_PASSWORD}
    shown_db_name=${MYSQL_PROVISIONED_DB:-$DB_NAME}
    if [[ -n $domain && $PROXY_MODE != none && $proxy_mode != none ]]; then
        panel_url="https://$domain/"
    else
        panel_url="http://$(env_value GOBOARD_LISTEN)/"
    fi
    echo
    echo "================ 请立即保存以下一次性信息 ================"
    echo "GoBoard-Mod 版本： $new_version"
    echo "管理员邮箱：     $admin_email"
    echo "管理员密码：     $password"
    echo "MySQL：          ${DB_HOST}:${DB_PORT} / 数据库 ${shown_db_name} / 用户 ${shown_db_user} / 密码 ${shown_db_pass}"
    if [[ -n $AMQP_URL ]]; then
        if [[ -n $RABBITMQ_USER ]]; then
            echo "RabbitMQ：       127.0.0.1:5672 / vhost ${RABBITMQ_VHOST} / 用户 ${RABBITMQ_USER} / 密码 ${RABBITMQ_PASSWORD}"
        else
            echo "RabbitMQ：       使用已配置/外部 GOBOARD_AMQP_URL"
        fi
    else
        echo "RabbitMQ：       未启用（GOBOARD_AMQP_URL 为空，流量直接写数据库）"
    fi
    echo "配置文件：       $CONF"
    echo "自动备份目录：   $(backup_dir)"
    echo "----------------------------------------------------------"
    cat <<MSG

面板地址： $panel_url
后台地址： $(run_goboard admin-path 2>/dev/null || echo "启动后执行 goboard admin-path")
监听地址： $(env_value GOBOARD_LISTEN)
反向代理： ${proxy_mode:-none}
日志：     journalctl -u goboard -f

MySQL 与 RabbitMQ 的登录信息也已写入 $CONF。
请确认域名 $domain 的 A/AAAA 记录已指向本机；Caddy/Certbot 需要它才能完成 HTTPS 证书签发。
后续可直接运行 goboard 打开管理菜单。
MSG
}

update() {
    local old_version point interact="${INTERACTIVE:-0}"
    current_installed || die "尚未安装 GoBoard-Mod，请运行安装脚本 --domain ..."
    ensure_conf
    old_version=$(current_version)
    resolve_release
    echo "当前版本：$old_version；Release 版本：$new_version" >&2
    if [[ $old_version == "$new_version" ]]; then
        if ((interact)); then
            confirm "已经是最新版本 $new_version。是否仍然重新安装？" || return 0
        else
            echo "已经是最新版本 $new_version，跳过更新。"
            return 0
        fi
    fi
    if ((interact)); then
        confirm "确认从 $old_version 升级到 $new_version？" || return 0
    fi
    download_release
    echo "正在升级 GoBoard-Mod：$old_version -> $new_version..." >&2
    make_rollback_point
    point=$rollback_point_path
    stop_service
    if [[ -n ${PORT:-} ]]; then
        set_env_value "$CONF" GOBOARD_LISTEN "'127.0.0.1:$PORT'"
    fi
    install_files
    if ! start_service; then
        echo "新版本启动失败，正在自动回滚..." >&2
        rollback_to_point "$point" 1 || die "自动回滚失败，请手动处理，回滚点：$point"
        die "已回滚到 $old_version"
    fi
    install_self_script
    if [[ -n ${DOMAIN:-} ]]; then
        configure_web "$DOMAIN" "${EMAIL:-}" || true
    fi
    echo "GoBoard-Mod $new_version 正在运行。"
}

package_manager() {
    if command -v apt-get >/dev/null 2>&1; then echo apt
    elif command -v dnf >/dev/null 2>&1; then echo dnf
    elif command -v yum >/dev/null 2>&1; then echo yum
    else echo none
    fi
}

package_refresh() {
    local pm
    pm=$(package_manager)
    case $pm in
        apt) apt-get update -qq ;;
        dnf) dnf -q makecache ;;
        yum) yum -q makecache ;;
        *) return 0 ;;
    esac
}

package_current() {
    local pkg=$1 pm
    pm=$(package_manager)
    case $pm in
        apt)
            dpkg-query -W -f='${Status}|${Version}\n' "$pkg" 2>/dev/null |
                awk -F'|' '$1 == "install ok installed" { print $2; exit }'
            ;;
        dnf|yum)
            rpm -q --qf '%{VERSION}-%{RELEASE}' "$pkg" 2>/dev/null || true
            ;;
        *) return 1 ;;
    esac
}

package_installed() {
    local pkg=$1 pm
    pm=$(package_manager)
    case $pm in
        apt) [[ -n $(package_current "$pkg") ]] ;;
        dnf|yum) rpm -q "$pkg" >/dev/null 2>&1 ;;
        *) return 1 ;;
    esac
}

package_candidate() {
    local pkg=$1 pm
    pm=$(package_manager)
    case $pm in
        apt) apt-cache policy "$pkg" 2>/dev/null | awk '/Candidate:/ { print $2; exit }' || true ;;
        dnf|yum)
            if command -v dnf >/dev/null 2>&1; then
                dnf -q repoquery --latest-limit 1 --qf '%{version}-%{release}' "$pkg" 2>/dev/null | head -n 1
            else
                yum -q repoquery --latest-limit 1 --qf '%{version}-%{release}' "$pkg" 2>/dev/null | head -n 1
            fi
            ;;
        *) true ;;
    esac
}

package_upgrade() {
    local pkg=$1 pm
    pm=$(package_manager)
    case $pm in
        apt) DEBIAN_FRONTEND=noninteractive apt-get install -y --only-upgrade "$pkg" ;;
        dnf) dnf -y upgrade "$pkg" ;;
        yum) yum -y upgrade "$pkg" ;;
        *) die "未检测到 apt / dnf，无法更新软件包" ;;
    esac
}

first_existing_unit() {
    local name
    for name in "$@"; do
        if service_exists "$name"; then printf '%s' "$name"; return 0; fi
    done
    return 1
}

mysql_unit() {
    first_existing_unit mysql mysqld mariadb || true
}

rabbitmq_installed() {
    service_exists rabbitmq-server || command -v rabbitmqctl >/dev/null 2>&1 || command -v rabbitmq-server >/dev/null 2>&1
}

nginx_installed() {
    command -v nginx >/dev/null 2>&1
}

caddy_installed() {
    command -v caddy >/dev/null 2>&1
}

mysql_current_version() {
    if command -v mysqld >/dev/null 2>&1; then
        mysqld --version 2>/dev/null | head -n 1
    elif command -v mysql >/dev/null 2>&1; then
        mysql --version 2>/dev/null | head -n 1
    else
        echo "未安装"
    fi
}

mysql_is_mariadb() {
    mysql_current_version | grep -qi mariadb
}

mysql_package() {
    local pkg
    for pkg in mysql-server mysql-server-8.0 mysql-community-server; do
        if package_installed "$pkg"; then printf '%s' "$pkg"; return 0; fi
    done
    return 1
}

rabbitmq_current_version() {
    if command -v rabbitmqctl >/dev/null 2>&1; then
        rabbitmqctl version 2>/dev/null | head -n 1
    elif command -v rabbitmq-server >/dev/null 2>&1; then
        rabbitmq-server --version 2>/dev/null | head -n 1
    else
        echo "未安装"
    fi
}

nginx_current_version() {
    if command -v nginx >/dev/null 2>&1; then nginx -v 2>&1 | head -n 1; else echo "未安装"; fi
}

caddy_current_version() {
    if command -v caddy >/dev/null 2>&1; then caddy version 2>/dev/null | head -n 1; else echo "未安装"; fi
}

certbot_current_version() {
    if command -v certbot >/dev/null 2>&1; then certbot --version 2>&1 | head -n 1; else echo "未安装"; fi
}

acme_installed() {
    command -v acme.sh >/dev/null 2>&1 || [[ -x /root/.acme.sh/acme.sh ]]
}

version_core() {
    local v=$1
    if [[ $v =~ ([0-9]+)\.([0-9]+) ]]; then
        printf '%s.%s' "${BASH_REMATCH[1]}" "${BASH_REMATCH[2]}"
    else
        printf '%s' "$v"
    fi
}

# 代理核心（mihomo / sing-box）状态探测与版本显示。
# 只读取 systemd 配置、环境文件和标准路径，不执行用户传入的任意 URL 或命令。
proxy_core_systemd_environment() {
    if ((PROXY_CORE_SYSTEMD_ENV_LOADED == 0)); then
        if command -v systemctl >/dev/null 2>&1; then
            PROXY_CORE_SYSTEMD_ENV=$(systemctl show -p Environment --value "$SERVICE" 2>/dev/null || true)
        fi
        PROXY_CORE_SYSTEMD_ENV_LOADED=1
    fi
    printf '%s' "$PROXY_CORE_SYSTEMD_ENV"
}

proxy_core_env_value() {
    local var=$1 value=""
    if command -v systemctl >/dev/null 2>&1; then
        value=$(proxy_core_systemd_environment | tr ' ' '\n' | sed -n "s/^${var}=//p" | head -n 1 || true)
        value=${value#\"}; value=${value%\"}; value=${value#\'}; value=${value%\'}
    fi
    if [[ -z $value && -f $CONF ]]; then
        value=$(env_value "$var" 2>/dev/null || true)
    fi
    if [[ -z $value && -f $UNIT ]]; then
        value=$(sed -n "s/^[[:space:]]*Environment=.*${var}=\([^[:space:]\"]*\).*$/\1/p" "$UNIT" | head -n 1 || true)
    fi
    printf '%s' "$value"
}

proxy_core_env_for_kind() {
    local kind=$1 item value base
    local -a vars
    case $kind in
        mihomo) vars=(GOBOARD_MIHOMO_BIN GVB_MIHOMO_BIN GVB_CLASH_META_BIN) ;;
        sing-box) vars=(GOBOARD_SINGBOX_BIN GVB_SINGBOX_BIN) ;;
        *) return 1 ;;
    esac
    for item in "${vars[@]}"; do
        value=$(proxy_core_env_value "$item")
        if [[ -n $value ]]; then
            printf '%s' "$value"
            return 0
        fi
    done
    for item in GOBOARD_PROXY_CORE GVB_PROXY_CORE; do
        value=$(proxy_core_env_value "$item")
        [[ -n $value ]] || continue
        base=$(basename "$value" | tr '[:upper:]' '[:lower:]')
        case $kind in
            mihomo)
                if [[ $base == *mihomo* || $base == *clash* ]]; then printf '%s' "$value"; return 0; fi
                ;;
            sing-box)
                if [[ $base == *sing-box* || $base == *singbox* ]]; then printf '%s' "$value"; return 0; fi
                ;;
        esac
    done
    return 1
}

proxy_core_executable() {
    [[ -n ${1:-} && -f $1 && -x $1 ]]
}

proxy_core_find_bin() {
    local kind=$1 path
    path=$(proxy_core_env_for_kind "$kind" || true)
    if proxy_core_executable "$path"; then
        printf '%s' "$path"
        return 0
    fi
    if path=$(command -v "$kind" 2>/dev/null) && proxy_core_executable "$path"; then
        printf '%s' "$path"
        return 0
    fi
    case $kind in
        mihomo)
            for path in /usr/local/bin/mihomo /usr/bin/mihomo /opt/mihomo/mihomo /opt/clash-meta/mihomo; do
                if proxy_core_executable "$path"; then printf '%s' "$path"; return 0; fi
            done
            ;;
        sing-box)
            for path in /usr/local/bin/sing-box /usr/bin/sing-box /opt/sing-box/sing-box; do
                if proxy_core_executable "$path"; then printf '%s' "$path"; return 0; fi
            done
            ;;
    esac
    return 1
}

proxy_core_run() {
    local path=$1
    shift
    if command -v timeout >/dev/null 2>&1; then
        timeout 5 "$path" "$@"
    else
        "$path" "$@"
    fi
}

proxy_core_check_binary() {
    local kind=$1 path=$2
    case $kind in
        mihomo) proxy_core_run "$path" -v >/dev/null 2>&1 ;;
        sing-box) proxy_core_run "$path" version >/dev/null 2>&1 ;;
        *) return 1 ;;
    esac
}

proxy_core_version() {
    local kind=$1 path=$2 out="" version
    [[ -n $path ]] || return 0
    case $kind in
        mihomo) out=$(proxy_core_run "$path" -v 2>&1 || true) ;;
        sing-box) out=$(proxy_core_run "$path" version 2>&1 || true) ;;
        *) return 0 ;;
    esac
    version=$(printf '%s\n' "$out" | grep -oE 'v?[0-9]+\.[0-9]+\.[0-9]+' | head -n 1 || true)
    if [[ -n $version && $version != v* ]]; then version="v$version"; fi
    printf '%s' "$version"
}

proxy_core_version_label() {
    local kind=$1 path version
    path=$(proxy_core_find_bin "$kind" || true)
    if [[ -z $path ]]; then
        printf '%s' "未安装"
        return 0
    fi
    version=$(proxy_core_version "$kind" "$path" || true)
    printf '%s' "${version:-已安装}"
}

proxy_core_brief() {
    printf 'mihomo(%s) / sing-box(%s)' \
        "$(proxy_core_version_label mihomo)" \
        "$(proxy_core_version_label sing-box)"
}

proxy_core_header() {
    printf 'ProxyCore: %s\n' "$(proxy_core_brief)"
}

proxy_core_status() {
    local kind var path version envval item
    echo "=== 代理核心状态 ==="
    for kind in mihomo sing-box; do
        case $kind in
            mihomo) var=GOBOARD_MIHOMO_BIN ;;
            sing-box) var=GOBOARD_SINGBOX_BIN ;;
        esac
        path=$(proxy_core_find_bin "$kind" || true)
        if [[ -n $path ]]; then
            version=$(proxy_core_version "$kind" "$path" || true)
            echo "$kind: 已安装 ${version:-（版本未知）}"
            echo "  路径: $path"
        else
            echo "$kind: 未安装"
        fi
        envval=$(proxy_core_env_value "$var")
        if [[ -n $envval ]]; then
            if proxy_core_executable "$envval"; then
                echo "  $var=$envval（可执行）"
            else
                echo "  $var=$envval（不可执行或不存在）"
            fi
        else
            echo "  $var=未设置"
        fi
    done
    for item in GVB_MIHOMO_BIN GVB_CLASH_META_BIN GVB_SINGBOX_BIN GOBOARD_PROXY_CORE GVB_PROXY_CORE; do
        envval=$(proxy_core_env_value "$item")
        if [[ -n $envval ]]; then
            if proxy_core_executable "$envval"; then
                echo "  其他变量: $item=$envval（可执行）"
            else
                echo "  其他变量: $item=$envval（不可执行或不存在）"
            fi
        fi
    done
    echo
    echo "后端优先顺序: mihomo -> sing-box；路径来源: 环境变量、PATH、/usr/local/bin、/usr/bin、/opt。"
    echo "标准安装路径: /usr/local/bin/mihomo、/usr/local/bin/sing-box"
}

latest_goboard_optional() {
    local file tag=""
    file=$(mktemp)
    if github_api_get_try "/repos/$REPO/releases/latest" "$file" 0; then
        tag=$(json_tag_name "$file")
    fi
    rm -f "$file"
    printf '%s' "${tag:-不可用}"
}

print_version_stack() {
    local gb_latest mysql_pkg mysql_cand rabbit_cand nginx_cand caddy_cand
    gb_latest=$(latest_goboard_optional)
    mysql_pkg=$(mysql_package 2>/dev/null || true)
    mysql_cand=""
    if [[ -n $mysql_pkg ]]; then mysql_cand=$(package_candidate "$mysql_pkg"); fi
    rabbit_cand=""
    if package_installed rabbitmq-server; then rabbit_cand=$(package_candidate rabbitmq-server); fi
    nginx_cand=""
    if package_installed nginx; then nginx_cand=$(package_candidate nginx); fi
    caddy_cand=""
    if package_installed caddy; then caddy_cand=$(package_candidate caddy); fi
    printf '\n%-18s %-34s %-34s\n' "组件" "当前" "可用"
    printf '%-18s %-34s %-34s\n' "GoBoard-Mod" "$(current_version)" "$gb_latest"
    printf '%-18s %-34s %-34s\n' "MySQL" "$(mysql_current_version)" "${mysql_cand:--}"
    printf '%-18s %-34s %-34s\n' "RabbitMQ" "$(rabbitmq_current_version)" "${rabbit_cand:--}"
    printf '%-18s %-34s %-34s\n' "Nginx" "$(nginx_current_version)" "${nginx_cand:--}"
    printf '%-18s %-34s %-34s\n' "Caddy" "$(caddy_current_version)" "${caddy_cand:--}"
    printf '%-18s %-34s %-34s\n' "mihomo" "$(proxy_core_version_label mihomo)" "-"
    printf '%-18s %-34s %-34s\n' "sing-box" "$(proxy_core_version_label sing-box)" "-"
    printf '%-18s %-34s %-34s\n' "Certbot" "$(certbot_current_version)" "-"
    if acme_installed; then printf '%-18s %-34s %-34s\n' "acme.sh" "已安装" "-"; else printf '%-18s %-34s %-34s\n' "acme.sh" "未安装" "-"; fi
}

all_in_one_check() {
    echo "正在检查当前栈版本（不改动任何组件）..."
    print_version_stack
    echo
    echo "选择要更新的项目请在 '系统组件更新' 子菜单中执行；不会自动 reboot VPS。"
}

mysql_update_menu() {
    local pkg current candidate unit core
    require_tty
    if mysql_is_mariadb; then
        die "检测到 MariaDB。GoBoard-Mod 需要 MySQL 8.0.19+，不会自动在 MariaDB 上升级；请先迁移。"
    fi
    if ! package_installed mysql-server && ! package_installed mysql-server-8.0 && ! package_installed mysql-community-server; then
        echo "未通过 apt/dnf 安装 MySQL 包，跳过。当前版本：$(mysql_current_version)"
        return 0
    fi
    pkg=$(mysql_package)
    current=$(mysql_current_version)
    candidate=$(package_candidate "$pkg" 2>/dev/null || true)
    [[ $candidate == "(none)" ]] && candidate=""
    echo "MySQL 当前：$current"
    echo "可升级版本：${candidate:-无}"
    if [[ -z $candidate || $candidate == "$current" ]]; then
        echo "MySQL 已是可用最新版本，无需升级。"
        return 0
    fi
    core=$(version_core "$candidate")
    if [[ $core != "8.0" ]]; then
        echo "检测到候选版本为 $candidate（$core），不是 8.0.x。为避免意外跨 major（8.4/9.x）或切换 MariaDB，本次不自动升级；请按官方文档手动处理。"
        return 0
    fi
    unit=$(mysql_unit)
    [[ -n $unit ]] || { echo "未检测到本机 MySQL systemd 服务（可能使用远程数据库），跳过。"; return 1; }
    confirm "先做完整数据库备份，再升级 MySQL 包 $pkg（$current -> $candidate）？" || return 0
    manual_backup || die "升级前数据库备份失败，已中止 MySQL 升级"
    package_refresh
    package_upgrade "$pkg" || die "MySQL 包升级失败"
    systemctl restart "$unit" || die "MySQL 重启失败"
    systemctl is-active --quiet "$unit" || die "MySQL 服务未 active"
    echo "MySQL 已重启并 active。正在重启/确认 GoBoard-Mod..."
    start_service || die "MySQL 升级后 GoBoard-Mod 未就绪，请查看 journalctl"
    echo "MySQL 与 GoBoard-Mod 均已 active。"
}

rabbitmq_update_menu() {
    local current candidate unit
    require_tty
    if ! rabbitmq_installed; then
        if [[ -n $(env_value GOBOARD_AMQP_URL) ]]; then
            echo "本机未安装 rabbitmq-server，但 GOBOARD_AMQP_URL 已配置（使用外部 RabbitMQ）。"
        else
            echo "GoBoard-Mod 当前代码支持 RabbitMQ 流量队列（GOBOARD_AMQP_URL），但本机尚未安装 rabbitmq-server；当前流量直接写数据库。如需启用，请安装 rabbitmq-server 并使用 --rabbitmq 重跑安装。"
        fi
        return 0
    fi
    current=$(rabbitmq_current_version)
    candidate=$(package_candidate rabbitmq-server 2>/dev/null || true)
    [[ $candidate == "(none)" ]] && candidate=""
    echo "RabbitMQ 当前：$current"
    echo "可升级版本：${candidate:-无}"
    if [[ -z $candidate || $candidate == "$current" ]]; then
        echo "RabbitMQ 已是可用最新版本。"
        return 0
    fi
    confirm "确认升级 RabbitMQ 包 rabbitmq-server（$current -> $candidate）？" || return 0
    package_refresh
    package_upgrade rabbitmq-server || die "RabbitMQ 升级失败"
    unit=$(first_existing_unit rabbitmq-server || true)
    [[ -n $unit ]] && systemctl restart "$unit"
    if [[ -n $unit ]] && ! systemctl is-active --quiet "$unit"; then
        die "RabbitMQ 升级后未 active，请查看 journalctl -u $unit"
    fi
    echo "RabbitMQ 已升级。"
}

update_nginx() {
    nginx_installed || { echo "Nginx 未安装，跳过。"; return 0; }
    local current candidate
    current=$(nginx_current_version)
    candidate=$(package_candidate nginx 2>/dev/null || true)
    [[ $candidate == "(none)" ]] && candidate=""
    echo "Nginx 当前：$current"
    echo "可升级版本：${candidate:-无}"
    [[ -n $candidate && $candidate != "$current" ]] || { echo "Nginx 已是可用最新版本。"; return 0; }
    confirm "升级 Nginx 并在 reload 前执行 nginx -t？" || return 0
    package_refresh
    package_upgrade nginx || die "Nginx 升级失败"
    if ! nginx -t; then
        die "nginx -t 失败，已拒绝 reload；请修复配置"
    fi
    systemctl reload nginx 2>/dev/null || nginx -s reload
    service_active nginx || die "Nginx reload 后未 active"
    echo "Nginx 已升级并通过 nginx -t。"
}

update_caddy() {
    caddy_installed || { echo "Caddy 未安装，跳过。"; return 0; }
    local current candidate
    current=$(caddy_current_version)
    candidate=$(package_candidate caddy 2>/dev/null || true)
    [[ $candidate == "(none)" ]] && candidate=""
    echo "Caddy 当前：$current"
    echo "可升级版本：${candidate:-无}"
    [[ -n $candidate && $candidate != "$current" ]] || { echo "Caddy 已是可用最新版本。"; return 0; }
    confirm "升级 Caddy 并在 reload 前执行 caddy validate？" || return 0
    package_refresh
    package_upgrade caddy || die "Caddy 升级失败"
    if ! caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile; then
        die "caddy validate 失败，已拒绝 reload；请修复配置"
    fi
    systemctl reload caddy 2>/dev/null || systemctl restart caddy
    service_active caddy || die "Caddy reload 后未 active"
    echo "Caddy 已升级并通过 validate。"
}

update_ssl_tools() {
    require_tty
    if command -v certbot >/dev/null 2>&1; then
        local current candidate
        current=$(certbot_current_version)
        candidate=$(package_candidate certbot 2>/dev/null || true)
        [[ $candidate == "(none)" ]] && candidate=""
        echo "Certbot 当前：$current；可用：${candidate:-无}"
        if [[ -n $candidate && $candidate != "$current" ]]; then
            if confirm "升级 Certbot 包？"; then
                package_refresh
                package_upgrade certbot || die "Certbot 升级失败"
            fi
        fi
    fi
    if acme_installed; then
        local acme
        acme=$(command -v acme.sh 2>/dev/null || echo /root/.acme.sh/acme.sh)
        echo "检测到 acme.sh：$acme"
        if confirm "执行 acme.sh --upgrade 更新 acme.sh？"; then
            "$acme" --upgrade || warn "acme.sh 自动更新失败，可稍后手动执行"
        fi
    fi
    if ! command -v certbot >/dev/null 2>&1 && ! acme_installed; then
        echo "未检测到 Certbot / acme.sh，跳过 SSL 工具更新。"
    fi
}

renew_certificates() {
    require_tty
    if command -v certbot >/dev/null 2>&1; then
        echo "1) certbot renew --dry-run（只验证续期流程）"
        echo "2) certbot renew（真实续期）"
        local choice
        read -rp "选择 [1]: " choice </dev/tty || die "已取消"
        choice=${choice:-1}
        case $choice in
            1) if confirm "执行 certbot renew --dry-run？"; then certbot renew --dry-run; fi ;;
            2) if confirm "立即真实续期 Certbot 证书？"; then certbot renew; fi ;;
            *) echo "已取消。" ;;
        esac
    fi
    if acme_installed; then
        local acme
        acme=$(command -v acme.sh 2>/dev/null || echo /root/.acme.sh/acme.sh)
        if confirm "执行 acme.sh --cron（续期已安装证书）？"; then
            "$acme" --cron || die "acme.sh 续期失败"
        fi
    fi
    if ! command -v certbot >/dev/null 2>&1 && ! acme_installed; then
        echo "未检测到 Certbot / acme.sh。"
    fi
}

update_essentials() {
    local pm pkg installed=()
    pm=$(package_manager)
    [[ $pm != none ]] || die "未检测到 apt / dnf"
    for pkg in ca-certificates openssl curl jq gzip tzdata systemd; do
        if package_installed "$pkg"; then installed+=("$pkg"); fi
    done
    ((${#installed[@]})) || { echo "没有检测到可更新的基础包。"; return 0; }
    echo "将只升级已安装的基础包：${installed[*]}"
    confirm "升级这些基础包（不 reboot）？" || return 0
    package_refresh
    for pkg in "${installed[@]}"; do
        package_upgrade "$pkg" || die "升级 $pkg 失败"
    done
    echo "基础包已升级；未自动 reboot。"
}

security_updates() {
    local pm
    pm=$(package_manager)
    [[ $pm != none ]] || die "未检测到 apt / dnf"
    case $pm in
        apt)
            local pkgs
            pkgs=$(apt list --upgradable 2>/dev/null | awk -F/ '/security/ { print $1 }')
            if [[ -z $pkgs ]]; then
                echo "当前没有检测到 security 源的可升级包（可先 apt-get update）。"
                return 0
            fi
            echo "将升级 security 包：$pkgs"
            confirm "执行安全更新（不 reboot）？" || return 0
            package_refresh
            # shellcheck disable=SC2086
            DEBIAN_FRONTEND=noninteractive apt-get install -y --only-upgrade $pkgs || die "安全更新失败"
            ;;
        dnf|yum)
            local cmd=$pm
            confirm "执行 $cmd update --security（不 reboot）？" || return 0
            "$cmd" -y update --security || die "安全更新失败"
            ;;
    esac
    echo "安全更新完成；未自动 reboot。"
}

update_installer_script() {
    local file
    require_tty
    file=$(fetch_main_installer)
    if ! bash -n "$file"; then
        rm -f "$file"
        die "下载的 install.sh 未通过 bash -n"
    fi
    echo "已下载 install.sh 并通过 bash -n。"
    if confirm "用仓库 main 的 install.sh 覆盖 /usr/local/bin/goboard？"; then
        install -D -m 755 "$file" /usr/local/bin/goboard
        echo "已更新 /usr/local/bin/goboard。当前菜单进程仍使用旧脚本，重新运行 goboard 生效。"
        rm -f "$file"
    else
        rm -f "$file"
    fi
}

proxy_core_api_get() {
    local repo=$1 out=$2 code rc
    require_cmd curl
    set +e
    code=$(curl -sS -L --retry 2 --connect-timeout 15 --max-time 30 \
        -H 'Accept: application/vnd.github+json' \
        -H 'X-GitHub-Api-Version: 2022-11-28' \
        -H 'User-Agent: GoBoard-Mod-Installer' \
        -w '%{http_code}' -o "$out" \
        "https://api.github.com/repos/${repo}/releases/latest")
    rc=$?
    set -e
    if ((rc != 0)); then
        die "无法连接 GitHub API（curl 退出码 $rc），请检查网络/DNS/代理"
    fi
    if [[ $code != 200 ]]; then
        case $code in
            403) die "GitHub API 返回 HTTP 403（可能触发限流），请稍后再试" ;;
            *) die "GitHub API 请求失败（HTTP $code）：$repo" ;;
        esac
    fi
}

proxy_core_download() {
    local url=$1 out=$2
    case $url in
        https://github.com/MetaCubeX/mihomo/releases/download/*|https://github.com/SagerNet/sing-box/releases/download/*) ;;
        *) die "拒绝非官方下载地址：$url" ;;
    esac
    require_cmd curl
    curl -fL --retry 3 --connect-timeout 20 --max-time 300 --max-filesize 104857600 \
        --proto '=https' --proto-redir '=https' --tlsv1.2 \
        -o "$out" "$url" || die "下载代理核心失败：$url"
}

proxy_core_install() {
    local kind=$1 repo tag version asset url archive newbin target target_tmp effective envvar arch size
    case $kind in
        mihomo) repo="MetaCubeX/mihomo"; envvar="GOBOARD_MIHOMO_BIN" ;;
        sing-box) repo="SagerNet/sing-box"; envvar="GOBOARD_SINGBOX_BIN" ;;
        *) die "未知代理核心：$kind" ;;
    esac
    require_root
    require_cmd curl
    require_cmd gzip
    if [[ $kind == sing-box ]]; then require_cmd tar; fi
    arch=$(arch_name)
    if [[ -n ${PROXY_CORE_TMP:-} && -d $PROXY_CORE_TMP ]]; then rm -rf "$PROXY_CORE_TMP"; fi
    PROXY_CORE_TMP=$(mktemp -d /usr/local/.goboard-proxycore.XXXXXX)
    chmod 700 "$PROXY_CORE_TMP"
    proxy_core_api_get "$repo" "$PROXY_CORE_TMP/release.json"
    tag=$(json_tag_name "$PROXY_CORE_TMP/release.json")
    [[ $tag =~ ^v[0-9][0-9A-Za-z._-]*$ ]] || die "GitHub Release tag 格式异常：${tag:-空}"
    version=${tag#v}
    if [[ $kind == mihomo ]]; then
        asset="mihomo-linux-${arch}-${tag}.gz"
    else
        asset="sing-box-${version}-linux-${arch}.tar.gz"
    fi
    [[ $asset =~ ^[A-Za-z0-9._-]+$ ]] || die "Release 资产名异常：$asset"
    if [[ -z $(json_asset_url "$PROXY_CORE_TMP/release.json" "$asset") ]]; then
        die "Release $tag 中没有 $asset；该版本可能尚未提供 linux-$arch 构建"
    fi
    case $kind in
        mihomo) url="https://github.com/MetaCubeX/mihomo/releases/download/${tag}/${asset}" ;;
        sing-box) url="https://github.com/SagerNet/sing-box/releases/download/${tag}/${asset}" ;;
    esac
    echo "最新稳定版: $kind $tag (linux-$arch)"
    local current_path current_version
    current_path=$(proxy_core_find_bin "$kind" || true)
    if [[ -n $current_path ]]; then
        current_version=$(proxy_core_version "$kind" "$current_path" || true)
        echo "当前已安装: ${current_version:-版本未知} ($current_path)"
    else
        echo "当前未安装 $kind"
    fi
    if ! confirm "确认下载并安装 $kind $tag？"; then
        rm -rf "$PROXY_CORE_TMP"
        PROXY_CORE_TMP=""
        return 0
    fi
    echo "正在下载 $asset..."
    archive="$PROXY_CORE_TMP/$asset"
    proxy_core_download "$url" "$archive"
    if [[ $kind == mihomo ]]; then
        newbin="$PROXY_CORE_TMP/mihomo.new"
        gzip -dc "$archive" > "$newbin" || die "解压 mihomo 失败"
    else
        local list="$PROXY_CORE_TMP/sing-box.list"
        if ! tar -tzf "$archive" > "$list" 2>/dev/null; then
            die "无法读取 sing-box 压缩包"
        fi
        if grep -Eq '(^/|(^|/)\.\.(/|$))' "$list"; then
            die "sing-box 压缩包包含不安全路径，已拒绝解压"
        fi
        if tar -tvzf "$archive" 2>/dev/null | grep -Eq '^[lh]'; then
            die "sing-box 压缩包包含符号链接，已拒绝解压"
        fi
        tar -xzf "$archive" -C "$PROXY_CORE_TMP" --no-same-owner --no-same-permissions || die "解压 sing-box 失败"
        newbin=$(find "$PROXY_CORE_TMP" -type f -name sing-box -print -quit)
        [[ -n $newbin ]] || die "sing-box 压缩包中没有找到 sing-box 二进制"
    fi
    [[ -s $newbin ]] || die "解压后的 $kind 二进制为空"
    size=$(stat -c '%s' "$newbin" 2>/dev/null || echo 0)
    if ((size > 209715200)); then die "解压后的 $kind 二进制异常过大（$size 字节）"; fi
    chmod 755 "$newbin"
    if ! proxy_core_check_binary "$kind" "$newbin"; then
        die "新下载的 $kind 无法运行（-v/version 检查失败），已保留旧版本"
    fi
    local installed_version
    installed_version=$(proxy_core_version "$kind" "$newbin" || true)
    install -d -m 755 /usr/local/bin
    target="/usr/local/bin/$kind"
    target_tmp=$(mktemp "/usr/local/bin/.${kind}.XXXXXX")
    PROXY_CORE_TARGET_TMP=$target_tmp
    install -m 755 "$newbin" "$target_tmp"
    mv -f "$target_tmp" "$target"
    PROXY_CORE_TARGET_TMP=""
    rm -rf "$PROXY_CORE_TMP"
    PROXY_CORE_TMP=""
    echo "已安装 $kind ${installed_version:-$tag} -> $target"
    effective=$(proxy_core_find_bin "$kind" || true)
    if [[ -n $effective && $effective != "$target" ]]; then
        echo "注意：当前后端会优先使用 $effective。"
        echo "      请检查 systemd 中 $envvar 或 PATH 配置；修改后需重启 goboard。"
    else
        echo "测试代理 / URL 测速可直接使用，无需重启 GoBoard。"
    fi
}

proxy_core_remove() {
    local kind=$1 target envvar effective
    case $kind in
        mihomo) envvar=GOBOARD_MIHOMO_BIN ;;
        sing-box) envvar=GOBOARD_SINGBOX_BIN ;;
        *) die "未知代理核心：$kind" ;;
    esac
    target="/usr/local/bin/$kind"
    if [[ ! -e $target ]]; then
        echo "$kind 未安装在标准路径 $target"
        return 0
    fi
    confirm "确认删除 $kind 的可执行文件 $target？" || return 0
    rm -f "$target" || die "删除失败：$target"
    echo "已删除 $target"
    effective=$(proxy_core_find_bin "$kind" || true)
    if [[ -n $effective ]]; then
        echo "提示：仍检测到另一个 $kind：$effective（可能来自环境变量或 PATH）。"
    fi
    echo "如 systemd 环境变量 $envvar 仍指向已删除路径，请同步清理后重启 goboard。"
}

proxy_core_uninstall_menu() {
    local choice
    require_tty
    while true; do
        echo
        echo "=== 卸载代理核心（仅删除 /usr/local/bin 下的标准安装）==="
        cat <<'MENU'
  1) 卸载 mihomo
  2) 卸载 sing-box
  0) 返回
MENU
        read -rp "请选择: " choice </dev/tty || return 0
        case $choice in
            1) proxy_core_remove mihomo ;;
            2) proxy_core_remove sing-box ;;
            0) return 0 ;;
            *) echo "无效选择。" ;;
        esac
    done
}

proxy_core_menu() {
    local choice back_label="返回主菜单"
    if [[ ${1:-} == system ]]; then back_label="返回上级菜单"; fi
    require_tty
    while true; do
        echo
        echo "=== 代理核心（mihomo / sing-box）==="
        proxy_core_header
        cat <<MENU
  1) 安装 / 更新 mihomo
  2) 安装 / 更新 sing-box
  3) 查看当前状态与路径
  4) 卸载 mihomo / sing-box
  0) $back_label
MENU
        read -rp "请选择: " choice </dev/tty || return 0
        case $choice in
            1) proxy_core_install mihomo ;;
            2) proxy_core_install sing-box ;;
            3) proxy_core_status ;;
            4) proxy_core_uninstall_menu ;;
            0) return 0 ;;
            *) echo "无效选择。" ;;
        esac
    done
}

auto_backup_menu() {
    local choice weekday time keep endpoint region bucket prefix access secret freq cron
    local -a schedule_args
    require_tty
    while true; do
        echo
        echo "=== 自动备份配置（每小时 / 每天 / 每周 / 自定义 Cron）==="
        run_goboard backup-settings 2>/dev/null || true
        cat <<'MENU'
  1) 修改自动备份频率与本地保留份数
  2) 配置 S3 / MinIO 上传
  3) 关闭 S3 上传
  0) 返回
MENU
        read -rp "请选择: " choice </dev/tty || return 0
        case $choice in
            1)
                weekday=$(run_goboard backup-settings --show 2>/dev/null | sed -n 's/.*"weekday": \([0-9]*\).*/\1/p' | head -n 1)
                weekday=${weekday:-0}
                time=$(run_goboard backup-settings --show 2>/dev/null | sed -n 's/.*"time": "\(.*\)".*/\1/p' | head -n 1)
                time=${time:-03:30}
                keep=$(run_goboard backup-settings --show 2>/dev/null | sed -n 's/.*"keep": \([0-9]*\).*/\1/p' | head -n 1)
                keep=${keep:-7}
                ask keep "本地保留份数（1-100）" '^[0-9]{1,3}$'
                while true; do
                    cat <<'FREQ'
  选择自动备份频率：
    1) 每 1 小时（0 * * * *）
    2) 每 3 小时（0 */3 * * *）
    3) 每 6 小时（0 */6 * * *）
    4) 每 12 小时（0 */12 * * *）
    5) 每天（指定 HH:MM，默认 03:30）
    6) 每周（指定星期与 HH:MM）
    7) 自定义 Cron 表达式
    0) 返回
FREQ
                    read -rp "请选择: " freq </dev/tty || return 0
                    schedule_args=(--keep "$keep")
                    case $freq in
                        1) schedule_args+=(--schedule hours --interval-hours 1) ;;
                        2) schedule_args+=(--schedule hours --interval-hours 3) ;;
                        3) schedule_args+=(--schedule hours --interval-hours 6) ;;
                        4) schedule_args+=(--schedule hours --interval-hours 12) ;;
                        5)
                            ask time "每天备份时间（HH:MM）" '^([01][0-9]|2[0-3]):[0-5][0-9]$'
                            schedule_args+=(--schedule daily --time "$time")
                            ;;
                        6)
                            echo "星期：0) 周日  1) 周一  2) 周二  3) 周三  4) 周四  5) 周五  6) 周六"
                            ask weekday "每周备份的星期（0=周日 … 6=周六）" '^[0-6]$'
                            ask time "每周备份时间（HH:MM）" '^([01][0-9]|2[0-3]):[0-5][0-9]$'
                            schedule_args+=(--schedule weekly --weekday "$weekday" --time "$time")
                            ;;
                        7)
                            ask cron "Cron 表达式（5 段，如 0 3 * * *）" '^[^[:cntrl:]]+$'
                            schedule_args+=(--schedule cron --cron "$cron")
                            ;;
                        0) continue 2 ;;
                        *) echo "无效选择。" >&2; continue ;;
                    esac
                    break
                done
                if ! run_goboard backup-settings "${schedule_args[@]}" >/dev/null; then
                    echo "保存备份计划失败，请检查输入。" >&2
                    continue
                fi
                start_service || die "重启服务失败"
                echo "已保存并生效。"
                ;;
            2)
                ask endpoint "S3 兼容地址（如 https://s3.example.com）" '^https?://[^[:space:]]+$'
                ask region "区域（可留空）" '^[A-Za-z0-9-]*$'
                ask bucket "存储桶" '^[A-Za-z0-9._-]{1,63}$'
                ask prefix "存储目录（可留空）" '^[A-Za-z0-9_./-]*$'
                ask access "访问密钥 ID" '^[^[:space:]]+$'
                while true; do
                    IFS= read -rsp "访问密钥 Secret（输入不回显）：" secret </dev/tty || die "已取消"
                    echo
                    [[ -n $secret ]] && break
                done
                printf '%s\n' "$secret" | run_goboard backup-settings --upload-enabled --endpoint "$endpoint" \
                    --region "$region" --bucket "$bucket" --prefix "$prefix" --access-key "$access" --secret-key-stdin >/dev/null ||
                    die "保存 S3 设置失败"
                start_service || die "重启服务失败"
                echo "已保存并生效。"
                ;;
            3)
                run_goboard backup-settings --upload-enabled=false >/dev/null || die "保存设置失败"
                start_service || die "重启服务失败"
                echo "已关闭 S3 上传。"
                ;;
            0) return 0 ;;
            *) echo "无效选择。" ;;
        esac
    done
}

backup_menu() {
    local choice
    require_tty
    while true; do
        echo
        echo "=== 数据库备份 ==="
        cat <<'MENU'
  1) 立即手动备份（mysqldump --single-transaction --routines --triggers，校验并打印路径/大小）
  2) 查看/修改自动备份配置（每小时/每天/每周/Cron、保留份数、S3/MinIO、.json 记录）
  3) 列出备份文件
  0) 返回
MENU
        read -rp "请选择: " choice </dev/tty || return 0
        case $choice in
            1) manual_backup ;;
            2) auto_backup_menu ;;
            3) list_backups ;;
            0) return 0 ;;
            *) echo "无效选择。" ;;
        esac
    done
}

validate_restore_file() {
    local file=$1
    [[ -n $file ]] || die "没有指定备份文件"
    [[ $file == /* ]] || die "请使用绝对路径：$file"
    [[ -f $file ]] || die "文件不存在：$file"
    [[ -s $file ]] || die "文件为空：$file"
    case $file in
        *.sql|*.sql.gz) ;;
        *) die "只支持 .sql 或 .sql.gz 文件：$file" ;;
    esac
    if [[ $file == *.gz ]]; then
        command -v gzip >/dev/null 2>&1 || die "缺少 gzip，无法校验 .sql.gz"
        gzip -t "$file" || die "gzip 校验失败：$file"
    fi
}

recovery_commands() {
    local backup=$1
    cat <<REC
如果恢复失败，可用导入前备份恢复：
systemctl stop goboard
runuser -u goboard -- $BIN_DIR/goboard restore --file '$backup' --yes
systemctl start goboard
# 或：goboard rollback（选择对应回滚点/恢复方式）
REC
}

restore_database_file() {
    local file=$1 pre
    validate_restore_file "$file"
    pre=$(backup_now) || die "导入前备份失败，已中止恢复"
    echo "导入前备份：$pre"
    stop_service
    RECOVERY_HINT=$(recovery_commands "$pre")
    if ! restore_db_file "$file"; then
        RECOVERY_HINT=""
        die "恢复数据库失败；可用导入前备份恢复"
    fi
    if ! start_service; then
        RECOVERY_HINT=""
        die "数据库已恢复，但服务启动/健康检查失败"
    fi
    RECOVERY_HINT=""
    echo "数据库已恢复并启动；启动过程已执行最新 schema 迁移。"
}

import_xboard() {
    local pre
    require_tty
    echo "从 Xboard / v2board 导入会先创建当前数据库备份，并停止 GoBoard-Mod 服务。"
    confirm "继续导入？" || return 0
    pre=$(backup_now) || die "导入前备份失败，已中止导入"
    echo "导入前备份：$pre"
    stop_service
    RECOVERY_HINT=$(recovery_commands "$pre")
    if run_goboard_tty import; then
        if ! start_service; then
            RECOVERY_HINT=""
            die "导入完成，但服务启动失败"
        fi
        RECOVERY_HINT=""
        echo "导入完成。"
    else
        RECOVERY_HINT=""
        echo "导入失败或已取消；正在尝试重新启动服务。" >&2
        start_service || true
        return 1
    fi
}

# The GoBoard importer runs as the unprivileged goboard user. Copy root-owned
# bundles/SQL/JSON into a private directory it can read, and clean it up on exit.
import_stage_new() {
    IMPORT_STAGE=$(mktemp -d /var/tmp/goboard-import.XXXXXX) || die "无法创建导入临时目录"
    IMPORT_STAGE_SEQ=0
    chmod 700 "$IMPORT_STAGE"
    chown goboard:goboard "$IMPORT_STAGE" 2>/dev/null || chown goboard "$IMPORT_STAGE" 2>/dev/null || true
}

clear_import_stage() {
    if [[ -n ${IMPORT_STAGE:-} && -d $IMPORT_STAGE ]]; then
        rm -rf -- "$IMPORT_STAGE"
    fi
    IMPORT_STAGE=""
    IMPORT_STAGE_SEQ=0
}

stage_import_file() {
    local source=$1 name target
    [[ $source == /* ]] || die "请使用绝对路径：$source"
    [[ -f $source ]] || die "文件不存在：$source"
    [[ -n ${IMPORT_STAGE:-} && -d $IMPORT_STAGE ]] || die "导入临时目录尚未创建"
    name=$(basename "$source")
    IMPORT_STAGE_SEQ=$((IMPORT_STAGE_SEQ + 1))
    target="$IMPORT_STAGE/${IMPORT_STAGE_SEQ}-${name}"
    cp -- "$source" "$target" || die "复制文件失败：$source"
    chown goboard:goboard "$target" 2>/dev/null || chown goboard "$target" 2>/dev/null || true
    chmod 600 "$target"
    printf '%s' "$target"
}

# Preflight is a real read-only --dry-run. Only after it succeeds does the menu
# create a backup, stop GoBoard and run the actual import with --yes.
run_import_flow() {
    local label=$1 pre
    shift
    require_tty
    echo "正在预检 $label（只读，不写目标数据库）..."
    if ! run_goboard_tty import "$@" --dry-run; then
        echo "预检失败，没有写入数据库。" >&2
        return 1
    fi
    confirm "预检通过。现在开始导入？会先自动备份数据库、停止 GoBoard，完成后启动。" || return 0
    pre=$(backup_now) || die "导入前备份失败，已中止导入"
    echo "导入前备份：$pre"
    stop_service
    RECOVERY_HINT=$(recovery_commands "$pre")
    if run_goboard_tty import "$@" --yes; then
        if ! start_service; then
            RECOVERY_HINT=""
            die "导入完成，但服务启动/健康检查失败"
        fi
        RECOVERY_HINT=""
        echo "导入完成。"
    else
        RECOVERY_HINT=""
        echo "导入失败或已取消；正在尝试重新启动服务。" >&2
        start_service || true
        return 1
    fi
}

# Best effort for installations created before the goboard_import_% grant was
# added to the installer. Without the grant the importer cannot create its
# disposable database. Only local MySQL is touched; external DBs stay manual.
ensure_import_database_grants() {
    local dsn user host addr statement re_tcp re_unix grant_remote grant_local
    dsn=$(env_value GOBOARD_DSN)
    re_tcp='^([^:]+):(.*)@tcp\(([^)]+)\)/([^?]+)'
    re_unix='^([^:]+):(.*)@unix\(([^)]+)\)/([^?]+)'
    if [[ $dsn =~ $re_tcp ]]; then
        user=${BASH_REMATCH[1]}
        addr=${BASH_REMATCH[3]}
        host=${addr%:*}
        host=${host#[}; host=${host%]}
    elif [[ $dsn =~ $re_unix ]]; then
        user=${BASH_REMATCH[1]}
        host=localhost
    else
        return 1
    fi
    [[ $user =~ ^[A-Za-z0-9_.-]+$ ]] || return 1
    case $host in
        127.0.0.1|localhost|::1) ;;
        *) return 1 ;;
    esac
    command -v mysql >/dev/null 2>&1 || return 1
    grant_remote="GRANT ALL PRIVILEGES ON \`goboard\\_import\\_%\`.* TO '$user'@'127.0.0.1'"
    grant_local="GRANT ALL PRIVILEGES ON \`goboard\\_import\\_%\`.* TO '$user'@'localhost'"
    if [[ -r /etc/mysql/debian.cnf ]] &&
        mysql --defaults-extra-file=/etc/mysql/debian.cnf -e 'SELECT 1' >/dev/null 2>&1; then
        for statement in "$grant_remote" "$grant_local"; do
            mysql --defaults-extra-file=/etc/mysql/debian.cnf -e "$statement" >/dev/null 2>&1 || true
        done
        return 0
    fi
    if mysql --protocol=socket -uroot -e 'SELECT 1' >/dev/null 2>&1; then
        for statement in "$grant_remote" "$grant_local"; do
            mysql --protocol=socket -uroot -e "$statement" >/dev/null 2>&1 || true
        done
        return 0
    fi
    return 1
}

import_bundle_flow() {
    local file staged
    require_tty
    read -rp "bundle .tar.gz 的绝对路径: " file </dev/tty || return 0
    [[ $file == /* ]] || die "请使用绝对路径：$file"
    [[ -f $file ]] || die "bundle 不存在：$file"
    case $file in
        *.tar.gz|*.tgz) ;;
        *) die "bundle 应为 .tar.gz: $file" ;;
    esac
    ensure_import_database_grants || true
    import_stage_new
    staged=$(stage_import_file "$file")
    if run_import_flow "bundle ${file##*/}" --bundle "$staged"; then
        clear_import_stage
        return 0
    fi
    clear_import_stage
    return 1
}

import_sql_flow() {
    local sql settings sessions staged_sql staged_settings staged_sessions
    local args=()
    require_tty
    read -rp "旧面板 .sql / .sql.gz 的绝对路径: " sql </dev/tty || return 0
    [[ $sql == /* ]] || die "请使用绝对路径：$sql"
    [[ -f $sql ]] || die "SQL 文件不存在：$sql"
    case $sql in
        *.sql|*.sql.gz) ;;
        *) die "只支持 .sql 或 .sql.gz：$sql" ;;
    esac
    read -rp "settings.json 绝对路径（没有则直接回车）: " settings </dev/tty || return 0
    if [[ -n $settings ]]; then
        [[ $settings == /* ]] || die "请使用绝对路径：$settings"
        [[ -f $settings ]] || die "settings.json 不存在：$settings"
        case $settings in *.json) ;; *) die "settings 文件应为 .json：$settings" ;; esac
    fi
    read -rp "sessions.json 绝对路径（没有则直接回车）: " sessions </dev/tty || return 0
    if [[ -n $sessions ]]; then
        [[ $sessions == /* ]] || die "请使用绝对路径：$sessions"
        [[ -f $sessions ]] || die "sessions.json 不存在：$sessions"
        case $sessions in *.json) ;; *) die "sessions 文件应为 .json：$sessions" ;; esac
    fi
    ensure_import_database_grants || true
    import_stage_new
    staged_sql=$(stage_import_file "$sql")
    args+=(--sql "$staged_sql")
    if [[ -n $settings ]]; then
        staged_settings=$(stage_import_file "$settings")
        args+=(--settings-json "$staged_settings")
    fi
    if [[ -n $sessions ]]; then
        staged_sessions=$(stage_import_file "$sessions")
        args+=(--sessions-json "$staged_sessions")
    fi
    if run_import_flow "散文件 ${sql##*/}" "${args[@]}"; then
        clear_import_stage
        return 0
    fi
    clear_import_stage
    return 1
}

data_menu() {
    local choice file
    require_tty
    while true; do
        echo
        echo "=== 数据导入 / 恢复 ==="
        cat <<'MENU'
  1) 从备份目录选择一个 .sql.gz 恢复
  2) 从 bundle .tar.gz 导入（V2Board/V3Board/Xboard，推荐）
  3) 从散文件导入 .sql/.sql.gz（可选 settings.json/sessions.json）
  4) 输入外部 .sql / .sql.gz 绝对路径恢复
  5) 直接连接旧面板数据库导入（交互输入 DSN）
  0) 返回
MENU
        read -rp "请选择: " choice </dev/tty || return 0
        case $choice in
            1)
                choose_backup_file
                file=$backup_file
                confirm "确认用 $(basename "$file") 覆盖当前数据库？会先自动备份。" || continue
                restore_database_file "$file"
                ;;
            2) import_bundle_flow ;;
            3) import_sql_flow ;;
            4)
                read -rp "输入 .sql / .sql.gz 的绝对路径: " file </dev/tty || continue
                validate_restore_file "$file"
                confirm "确认用 $file 覆盖当前数据库？会先自动备份。" || continue
                restore_database_file "$file"
                ;;
            5) import_xboard ;;
            0) return 0 ;;
            *) echo "无效选择。" ;;
        esac
    done
}

rollback_menu() {
    local mode
    require_tty
    choose_rollback_point
    echo "回滚方式："
    echo "  1) 仅二进制 + Web（保留当前数据库，推荐；不会丢订单/流量）"
    echo "  2) 二进制 + Web + DB 快照（红色危险：会覆盖当前数据库）"
    read -rp "选择 [1]: " mode </dev/tty || die "已取消"
    mode=${mode:-1}
    case $mode in
        1)
            confirm "确认仅回滚二进制/Web 到 $(basename "$rollback_point_path")？" || return 0
            rollback_to_point "$rollback_point_path" 0
            ;;
        2)
            echo "⚠ 危险：将把数据库恢复到该回滚点快照，升级后产生的订单/流量/会话变更会丢失。" >&2
            confirm "再次确认回滚二进制 + Web + DB？" || return 0
            rollback_to_point "$rollback_point_path" 1
            ;;
        *) echo "无效选择。"; return 1 ;;
    esac
}

service_state_label() {
    local name=$1
    if ! service_exists "$name"; then
        echo "未安装"
    elif service_active "$name"; then
        echo "active"
    else
        echo "inactive"
    fi
}

menu_banner() {
    local version svc domain mysql nginx caddy rabbit
    version=$(current_version)
    if service_active "$SERVICE"; then svc="active"; else svc="inactive"; fi
    domain=$(domain_value)
    mysql=$(mysql_current_version)
    nginx=$(service_state_label nginx)
    caddy=$(service_state_label caddy)
    rabbit=$(service_state_label rabbitmq-server)
    echo "================ GoBoard-Mod ================"
    printf '版本: %s | systemd(%s): %s\n' "$version" "$SERVICE" "$svc"
    printf '域名: %s | MySQL: %s\n' "${domain:-未设置}" "$mysql"
    printf 'Nginx: %s | Caddy: %s | RabbitMQ: %s\n' "$nginx" "$caddy" "$rabbit"
    proxy_core_header
}

show_status() {
    menu_banner
    echo
    systemctl status "$SERVICE" --no-pager -l 2>/dev/null || true
}

connection_info() {
    local domain url admin_path listen backup
    domain=$(domain_value)
    listen=$(env_value GOBOARD_LISTEN)
    backup=$(backup_dir)
    if [[ -n $domain ]]; then url="https://$domain/"; else url="http://${listen:-127.0.0.1:8080}/"; fi
    admin_path=$(run_goboard admin-path 2>/dev/null || true)
    cat <<INFO

面板 URL:       $url
后台路径:       ${admin_path:-未知（可运行 goboard admin-path）}
域名:           ${domain:-未设置}
安装目录:       $BIN_DIR
Web 目录:       $(env_value GOBOARD_WEB_DIR)
配置文件:       $CONF（内容含密钥，不在此处打印）
备份目录:       $backup
日志:           journalctl -u $SERVICE -f
服务名:         $SERVICE
监听地址:       ${listen:-127.0.0.1:8080}
菜单命令:       /usr/local/bin/goboard（或 goboard）
MySQL 版本:     $(mysql_current_version)
Nginx:          $(nginx_current_version)
Caddy:          $(caddy_current_version)
RabbitMQ:       $(rabbitmq_current_version)
ProxyCore:      $(proxy_core_brief)

提示：需要查看 DB 密码/JWT secret 时请主动打开 $CONF；菜单不会自动打印。
INFO
}

service_menu() {
    local choice
    require_tty
    while true; do
        echo
        menu_banner
        cat <<'MENU'
  1) 启动 GoBoard-Mod
  2) 停止 GoBoard-Mod
  3) 重启 GoBoard-Mod
  4) 状态（systemd + banner）
  5) 实时日志（journalctl -f）
  6) 查看全部组件版本
  0) 返回
MENU
        read -rp "请选择: " choice </dev/tty || return 0
        case $choice in
            1) start_service && echo "已启动" ;;
            2) confirm "确认停止 GoBoard-Mod？" && stop_service && echo "已停止" ;;
            3) confirm "确认重启 GoBoard-Mod？" && start_service && echo "已重启" ;;
            4) show_status ;;
            5) service_logs follow ;;
            6) print_version_stack ;;
            0) return 0 ;;
            *) echo "无效选择。" ;;
        esac
    done
}

system_menu() {
    local choice domain email
    require_tty
    while true; do
        echo
        echo "=== 系统组件更新（只处理已安装组件）==="
        cat <<'MENU'
  1) All-in-one Check（GoBoard/MySQL/RabbitMQ/Nginx/Caddy/SSL）
  2) 更新 Nginx（nginx -t 后才 reload）
  3) 更新 Caddy（caddy validate 后才 reload）
  4) 更新 SSL 工具（Certbot / acme.sh）
  5) 续期证书（dry-run 或真实续期）
  6) 升级已安装的基础包（ca-certificates/openssl/curl/jq/gzip/tzdata/systemd）
  7) 安全更新（security updates，不 reboot）
  8) 更新 /usr/local/bin/goboard（从仓库 main 下载并 bash -n）
  9) 重新配置域名/反代/SSL
 10) 安装/更新代理核心（mihomo / sing-box）
  0) 返回
MENU
        read -rp "请选择: " choice </dev/tty || return 0
        case $choice in
            1) all_in_one_check ;;
            2) update_nginx ;;
            3) update_caddy ;;
            4) update_ssl_tools ;;
            5) renew_certificates ;;
            6) update_essentials ;;
            7) security_updates ;;
            8) update_installer_script ;;
            9)
                domain=$(domain_value)
                if [[ -z $domain ]]; then
                    if tty_available; then ask domain "域名" '^[A-Za-z0-9.-]+$'; else die "未设置域名"; fi
                fi
                email=${EMAIL:-}
                if [[ -z $email ]]; then
                    if tty_available; then ask email "证书邮箱（可留空）" '^([^[:space:]@]+@[^[:space:]@]+)?$' || true; fi
                fi
                if [[ -n $email ]]; then validate_email "$email"; fi
                configure_web "$domain" "$email" || true
                ;;
            10) proxy_core_menu system ;;
            0) return 0 ;;
            *) echo "无效选择。" ;;
        esac
    done
}

# ---------------------------------------------------------------------------
# Staff / reverse-proxy domain authorization
# ---------------------------------------------------------------------------

trim_text() {
    printf '%s' "$1" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//'
}

is_valid_domain() {
    local d=$1
    [[ -n $d && ${#d} -le 253 && $d =~ $DOMAIN_RE ]] || return 1
    [[ $d =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ ]] && return 1
    return 0
}

valid_ipv4() {
    local ip=$1 a b c d part
    [[ $ip =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ ]] || return 1
    IFS=. read -r a b c d <<<"$ip"
    for part in "$a" "$b" "$c" "$d"; do
        ((10#$part <= 255)) || return 1
    done
    return 0
}

valid_ip_or_cidr() {
    local value=$1 ip prefix
    [[ -n $value && $value =~ ^[0-9A-Fa-f:.]+(/[0-9]{1,3})?$ ]] || return 1
    ip=${value%%/*}
    if command -v python3 >/dev/null 2>&1; then
        python3 - "$value" <<'PY'
import ipaddress
import sys

try:
    ipaddress.ip_network(sys.argv[1], strict=False)
except ValueError:
    raise SystemExit(1)
PY
        return $?
    fi
    if [[ $ip == *:* ]]; then
        [[ $ip =~ ^[0-9A-Fa-f:]+$ && $ip == *:* ]] || return 1
        if command -v getent >/dev/null 2>&1; then
            getent ahostsv6 "$ip" >/dev/null 2>&1 || return 1
        fi
        if [[ $value == */* ]]; then
            prefix=${value##*/}
            ((10#$prefix <= 128)) || return 1
        fi
        return 0
    fi
    valid_ipv4 "$ip" || return 1
    if [[ $value == */* ]]; then
        prefix=${value##*/}
        ((10#$prefix <= 32)) || return 1
    fi
    return 0
}

ask_domain() {
    local __var=$1 __prompt=$2 __answer
    require_tty
    while true; do
        read -rp "$__prompt: " __answer </dev/tty || die "已取消"
        __answer=$(printf '%s' "$__answer" | tr '[:upper:]' '[:lower:]')
        __answer=$(trim_text "$__answer")
        if is_valid_domain "$__answer"; then
            printf -v "$__var" %s "$__answer"
            return 0
        fi
        echo "域名格式不正确，请重试。" >&2
    done
}

backup_file() {
    local file=$1 backup
    [[ -f $file ]] || return 1
    backup="${file}.bak.$(date -u +%Y%m%dT%H%M%SZ)"
    cp -a "$file" "$backup" || return 1
    printf '%s' "$backup"
}

domain_marker_name() {
    case $1 in
        staff) printf '%s' GOBOARD_STAFF_DOMAIN ;;
        reverse_proxy) printf '%s' GOBOARD_REVERSE_PROXY_DOMAIN ;;
        *) return 1 ;;
    esac
}

domain_marker_begin() {
    printf '# BEGIN %s %s' "$(domain_marker_name "$1")" "$2"
}

domain_marker_end() {
    printf '# END %s %s' "$(domain_marker_name "$1")" "$2"
}

proxy_validate() {
    local kind=$1 log
    case $kind in
        caddy)
            require_cmd caddy
            log=/tmp/goboard-caddy-test.log
            if ! caddy validate --config "$CADDYFILE" --adapter caddyfile >"$log" 2>&1; then
                echo "Caddy 配置检查失败：" >&2
                cat "$log" >&2
                return 1
            fi
            ;;
        nginx)
            require_cmd nginx
            log=/tmp/goboard-nginx-test.log
            if ! nginx -t >"$log" 2>&1; then
                echo "Nginx 配置检查失败：" >&2
                cat "$log" >&2
                return 1
            fi
            ;;
        *) return 1 ;;
    esac
    return 0
}

proxy_reload() {
    case $1 in
        caddy) systemctl reload caddy >/dev/null 2>&1 || systemctl restart caddy >/dev/null 2>&1 ;;
        nginx) systemctl reload nginx >/dev/null 2>&1 || nginx -s reload >/dev/null 2>&1 ;;
        *) return 1 ;;
    esac
}

caddy_domain_block() {
    local type=$1 domain=$2 port=$3 email=${4:-} prefix
    prefix=$(domain_marker_name "$type") || return 1
    cat <<CADDY
# BEGIN $prefix $domain
$domain {
    reverse_proxy 127.0.0.1:$port {
        header_up Host {host}
        header_up X-Real-IP {remote_host}
        header_up X-Forwarded-For {remote_host}
        header_up X-Forwarded-Proto {scheme}
    }
CADDY
    if [[ -n $email ]]; then
        printf '    tls %s\n' "$email"
    fi
    cat <<CADDY
}
# END $prefix $domain
CADDY
}

caddy_append_domain_block() {
    local file=$1 type=$2 domain=$3 port=$4 email=$5 tmp
    [[ -f $file ]] || return 1
    tmp=$(mktemp)
    cat "$file" >"$tmp"
    printf '\n' >>"$tmp"
    caddy_domain_block "$type" "$domain" "$port" "$email" >>"$tmp"
    cat "$tmp" >"$file"
    rm -f "$tmp"
}

caddy_remove_domain_block() {
    local file=$1 type=$2 domain=$3 begin end tmp
    begin=$(domain_marker_begin "$type" "$domain")
    end=$(domain_marker_end "$type" "$domain")
    grep -Fqx -- "$begin" "$file" || return 1
    tmp=$(mktemp)
    if ! awk -v begin="$begin" -v end="$end" '
        $0 == begin { skip = 1; next }
        $0 == end { skip = 0; next }
        !skip { print }
    ' "$file" >"$tmp"; then
        rm -f "$tmp"
        return 1
    fi
    cat "$tmp" >"$file"
    rm -f "$tmp"
}

nginx_domain_path() {
    local type=$1 domain=$2
    if [[ -d /etc/nginx/conf.d ]]; then
        printf '/etc/nginx/conf.d/goboard-%s-%s.conf' "$type" "$domain"
    elif [[ -d /etc/nginx/sites-available && -d /etc/nginx/sites-enabled ]]; then
        printf '/etc/nginx/sites-available/goboard-%s-%s.conf' "$type" "$domain"
    else
        return 1
    fi
}

nginx_link_domain() {
    local file=$1
    if [[ $file == /etc/nginx/sites-available/* ]]; then
        ln -sfn "$file" "/etc/nginx/sites-enabled/$(basename "$file")"
    fi
}

nginx_unlink_domain() {
    local file=$1
    if [[ $file == /etc/nginx/sites-available/* ]]; then
        rm -f "/etc/nginx/sites-enabled/$(basename "$file")"
    fi
}

nginx_domain_block() {
    local type=$1 domain=$2 port=$3 begin end
    begin=$(domain_marker_begin "$type" "$domain")
    end=$(domain_marker_end "$type" "$domain")
    cat <<NGINX
$begin
server {
    listen 80;
    listen [::]:80;
    server_name $domain;
    client_max_body_size 20m;
    location / {
        proxy_pass http://127.0.0.1:$port;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_read_timeout 75s;
    }
}
$end
NGINX
}

nginx_install_domain_block() {
    local file=$1 type=$2 domain=$3 port=$4
    install -d -m 755 "$(dirname "$file")"
    nginx_domain_block "$type" "$domain" "$port" >"$file"
}

authorized_domain_exists() {
    local value=$1
    [[ -f $AUTHORIZED_DOMAINS_FILE ]] || return 1
    awk -F '\t' -v value="$value" '$2 == value { found = 1 } END { exit !found }' "$AUTHORIZED_DOMAINS_FILE"
}

authorized_domain_add() {
    local type=$1 domain=$2
    install -d -m 755 "$(dirname "$AUTHORIZED_DOMAINS_FILE")"
    printf '%s\t%s\t%s\n' "$type" "$domain" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >>"$AUTHORIZED_DOMAINS_FILE"
}

authorized_domain_remove() {
    local value=$1 tmp
    [[ -f $AUTHORIZED_DOMAINS_FILE ]] || return 0
    tmp=$(mktemp)
    awk -F '\t' -v value="$value" '$2 != value' "$AUTHORIZED_DOMAINS_FILE" >"$tmp"
    cat "$tmp" >"$AUTHORIZED_DOMAINS_FILE"
    rm -f "$tmp"
}

warn_domain_dns() {
    local domain=$1 addrs local_ips ip found=0
    addrs=$(getent ahosts "$domain" 2>/dev/null | awk '{print $1}' | sort -u | tr '\n' ' ' || true)
    if [[ -z $addrs ]]; then
        warn "域名 $domain 尚未解析到任何地址；DNS 生效前 Caddy/Certbot 可能无法签发证书。"
        return 0
    fi
    local_ips=$(hostname -I 2>/dev/null || true)
    for ip in $local_ips; do
        if [[ " $addrs " == *" $ip "* ]]; then found=1; fi
    done
    if ((!found)); then
        warn "域名 $domain 当前解析到：$addrs；本机地址：${local_ips:-未知}。若不是使用 CDN/反代，请先修正 DNS。"
    fi
}

trusted_proxy_list() {
    local raw entry
    raw=$(env_value GOBOARD_TRUSTED_PROXIES)
    [[ -n $raw ]] || raw="127.0.0.1,::1"
    local IFS=,
    for entry in $raw; do
        entry=$(trim_text "$entry")
        [[ -n $entry ]] && printf '%s\n' "$entry"
    done
}

trusted_proxy_merge() {
    local current=$1 value=$2 entry found=0 out=()
    [[ -n $current ]] || current="127.0.0.1,::1"
    local IFS=,
    for entry in $current; do
        entry=$(trim_text "$entry")
        [[ -n $entry ]] || continue
        [[ $entry == "$value" ]] && found=1
        out+=("$entry")
    done
    ((found)) || out+=("$value")
    printf '%s' "${out[*]}"
}

trusted_proxy_remove_value() {
    local current=$1 value=$2 entry out=()
    [[ -n $current ]] || current="127.0.0.1,::1"
    local IFS=,
    for entry in $current; do
        entry=$(trim_text "$entry")
        [[ -n $entry ]] || continue
        [[ $entry == "$value" ]] && continue
        out+=("$entry")
    done
    if ((${#out[@]} == 0)); then
        out=("127.0.0.1" "::1")
    fi
    printf '%s' "${out[*]}"
}

trusted_proxy_add() {
    local value=$1 current new backup
    require_root
    current_installed || die "尚未安装 GoBoard-Mod"
    valid_ip_or_cidr "$value" || die "IP/CIDR 格式不正确：$value"
    if grep -Fqx -- "$value" <<<"$(trusted_proxy_list)"; then
        echo "$value 已在可信代理列表中。"
        return 0
    fi
    current=$(env_value GOBOARD_TRUSTED_PROXIES)
    new=$(trusted_proxy_merge "$current" "$value")
    backup=$(backup_file "$CONF") || die "备份配置失败"
    set_env_value "$CONF" GOBOARD_TRUSTED_PROXIES "'$new'"
    if ! restart_service; then
        cp -a "$backup" "$CONF"
        restart_service >/dev/null 2>&1 || true
        warn "重启失败，已恢复原 GOBOARD_TRUSTED_PROXIES 配置"
        return 1
    fi
    echo "已添加可信代理 $value；当前配置：$new"
}

trusted_proxy_remove() {
    local value=$1 current new backup
    require_root
    current_installed || die "尚未安装 GoBoard-Mod"
    valid_ip_or_cidr "$value" || die "IP/CIDR 格式不正确：$value"
    if ! grep -Fqx -- "$value" <<<"$(trusted_proxy_list)"; then
        echo "$value 不在可信代理列表中。"
        return 0
    fi
    current=$(env_value GOBOARD_TRUSTED_PROXIES)
    new=$(trusted_proxy_remove_value "$current" "$value")
    backup=$(backup_file "$CONF") || die "备份配置失败"
    set_env_value "$CONF" GOBOARD_TRUSTED_PROXIES "'$new'"
    if ! restart_service; then
        cp -a "$backup" "$CONF"
        restart_service >/dev/null 2>&1 || true
        warn "重启失败，已恢复原 GOBOARD_TRUSTED_PROXIES 配置"
        return 1
    fi
    echo "已移除可信代理 $value；当前配置：$new"
}

domain_config_add() {
    local type=$1 domain=$2 proxy=$3 email=$4 backup conf
    local port
    port=$(panel_port)
    case $proxy in
        caddy)
            [[ -f $CADDYFILE ]] || { warn "找不到 Caddyfile：$CADDYFILE"; return 1; }
            if grep -Fqx -- "$(domain_marker_begin "$type" "$domain")" "$CADDYFILE"; then
                warn "Caddy 中已存在该域名的授权块。"
                return 1
            fi
            backup=$(backup_file "$CADDYFILE") || return 1
            if ! caddy_append_domain_block "$CADDYFILE" "$type" "$domain" "$port" "$email"; then
                cp -a "$backup" "$CADDYFILE" 2>/dev/null || true
                warn "写入 Caddyfile 失败，已保留备份：$backup"
                return 1
            fi
            if ! proxy_validate caddy; then
                cp -a "$backup" "$CADDYFILE"
                warn "已恢复 Caddyfile 备份：$backup"
                return 1
            fi
            if ! proxy_reload caddy; then
                cp -a "$backup" "$CADDYFILE"
                proxy_reload caddy >/dev/null 2>&1 || true
                warn "Caddy reload 失败；已恢复备份 $backup"
                return 1
            fi
            ;;
        nginx)
            conf=$(nginx_domain_path "$type" "$domain") || { warn "找不到 Nginx 配置目录"; return 1; }
            if [[ -e $conf ]]; then
                warn "Nginx 中已存在该域名的授权文件：$conf"
                return 1
            fi
            if ! nginx_install_domain_block "$conf" "$type" "$domain" "$port"; then
                rm -f "$conf"
                warn "写入 Nginx 配置失败。"
                return 1
            fi
            nginx_link_domain "$conf" || true
            if ! proxy_validate nginx; then
                rm -f "$conf"
                nginx_unlink_domain "$conf"
                warn "Nginx 配置检查失败，已移除新文件。"
                return 1
            fi
            if ! proxy_reload nginx; then
                rm -f "$conf"
                nginx_unlink_domain "$conf"
                proxy_reload nginx >/dev/null 2>&1 || true
                warn "Nginx reload 失败，已移除新文件。"
                return 1
            fi
            if command -v certbot >/dev/null 2>&1; then
                local -a args=(-d "$domain" --non-interactive --agree-tos --redirect --no-eff-email)
                if [[ -n $email ]]; then
                    args+=(-m "$email")
                else
                    args+=(--register-unsafely-without-email)
                fi
                if ! certbot --nginx "${args[@]}"; then
                    warn "Certbot 未成功（可能 DNS 尚未指向本机或 80 端口未放行）；HTTP 反代已保留，可稍后重试：certbot --nginx -d $domain"
                fi
            else
                warn "未检测到 certbot；已配置 Nginx HTTP 反代但未申请 SSL；请安装 certbot 后重试。"
            fi
            ;;
        *)
            warn "未检测到运行中的 Caddy/Nginx，无法写入反代配置。"
            return 1
            ;;
    esac
    authorized_domain_add "$type" "$domain"
    echo "已授权 $domain（$type），反代目标 127.0.0.1:$port。"
}

domain_config_proxy() {
    local type=$1 domain=$2 conf
    if [[ -f $CADDYFILE ]] && grep -Fqx -- "$(domain_marker_begin "$type" "$domain")" "$CADDYFILE"; then
        printf caddy
        return 0
    fi
    if conf=$(nginx_domain_path "$type" "$domain" 2>/dev/null) && [[ -f $conf ]]; then
        printf nginx
        return 0
    fi
    detect_proxy
}

domain_config_remove() {
    local type=$1 domain=$2 proxy=$3 backup conf
    proxy=$(domain_config_proxy "$type" "$domain")
    case $proxy in
        caddy)
            backup=$(backup_file "$CADDYFILE") || { warn "找不到 Caddyfile 或无法备份"; return 1; }
            if ! caddy_remove_domain_block "$CADDYFILE" "$type" "$domain"; then
                warn "Caddyfile 中找不到该域名的授权块。"
                return 1
            fi
            if ! proxy_validate caddy; then
                cp -a "$backup" "$CADDYFILE"
                warn "已恢复 Caddyfile 备份：$backup"
                return 1
            fi
            if ! proxy_reload caddy; then
                cp -a "$backup" "$CADDYFILE"
                proxy_reload caddy >/dev/null 2>&1 || true
                warn "Caddy reload 失败；已恢复备份 $backup"
                return 1
            fi
            ;;
        nginx)
            conf=$(nginx_domain_path "$type" "$domain") || { warn "找不到 Nginx 配置目录"; return 1; }
            if [[ -f $conf ]]; then
                backup=$(backup_file "$conf") || return 1
                rm -f "$conf"
                nginx_unlink_domain "$conf"
                if ! proxy_validate nginx; then
                    cp -a "$backup" "$conf"
                    nginx_link_domain "$conf" || true
                    warn "已恢复 Nginx 配置备份：$backup"
                    return 1
                fi
                if ! proxy_reload nginx; then
                    cp -a "$backup" "$conf"
                    nginx_link_domain "$conf" || true
                    proxy_reload nginx >/dev/null 2>&1 || true
                    warn "Nginx reload 失败；已恢复备份 $backup"
                    return 1
                fi
            else
                warn "Nginx 中找不到该域名的授权文件；仅移除授权记录。"
            fi
            ;;
        *)
            warn "未检测到运行中的 Caddy/Nginx。"
            return 1
            ;;
    esac
    authorized_domain_remove "$domain"
    echo "已移除域名授权：$domain"
}

domain_add_flow() {
    local type=$1 label domain main_domain proxy email
    require_root
    case $type in
        staff) label="Staff 域名（如 staff1.example.com）" ;;
        reverse_proxy) label="Reverse Proxy 域名（如 panel2.example.com）" ;;
        *) die "未知域名类型：$type" ;;
    esac
    ask_domain domain "$label"
    main_domain=$(domain_value)
    if [[ -n $main_domain && $(printf '%s' "$domain" | tr '[:upper:]' '[:lower:]') == $(printf '%s' "$main_domain" | tr '[:upper:]' '[:lower:]') ]]; then
        warn "不能授权主域名 $main_domain；请使用独立子域名。"
        return 1
    fi
    if authorized_domain_exists "$domain"; then
        warn "域名 $domain 已在授权列表中。"
        return 1
    fi
    proxy=$(detect_proxy)
    if [[ $proxy == none ]]; then
        warn "未检测到运行中的 Caddy/Nginx，请先安装并启动其中之一。"
        return 1
    fi
    email=${EMAIL:-}
    if tty_available; then
        read -rp "证书邮箱（可留空；Caddy 自动申请，Nginx 使用 Certbot）: " email </dev/tty || email=""
        email=$(trim_text "$email")
    fi
    if [[ -n $email && ! $email =~ ^[^[:space:]@]+@[^[:space:]@]+$ ]]; then
        warn "证书邮箱格式不正确：$email"
        return 1
    fi
    warn_domain_dns "$domain"
    domain_config_add "$type" "$domain" "$proxy" "$email"
}

domain_list() {
    local type domain created found=0
    if [[ -f $AUTHORIZED_DOMAINS_FILE ]]; then
        while IFS=$'\t' read -r type domain created; do
            [[ -n $domain ]] || continue
            printf '  [%s] %s  (%s)\n' "$type" "$domain" "${created:-未知时间}"
            found=1
        done < <(sort -t $'\t' -k1,1 -k2,2 "$AUTHORIZED_DOMAINS_FILE")
    fi
    if ((!found)); then
        echo "没有通过本菜单授权的域名。"
    fi
    echo
    echo "可信代理 IP/CIDR（GOBOARD_TRUSTED_PROXIES）："
    local proxy_found=0 entry
    while IFS= read -r entry; do
        [[ -n $entry ]] || continue
        printf '  %s\n' "$entry"
        proxy_found=1
    done < <(trusted_proxy_list)
    if ((!proxy_found)); then echo "  （空）"; fi
}

domain_remove_menu() {
    local -a types=() domains=() created=()
    local type domain stamp choice i
    require_root
    require_tty
    if [[ ! -f $AUTHORIZED_DOMAINS_FILE ]]; then
        echo "没有通过本菜单授权的域名。"
        return 0
    fi
    while IFS=$'\t' read -r type domain stamp; do
        [[ -n $domain ]] || continue
        types+=("$type")
        domains+=("$domain")
        created+=("${stamp:-}")
    done < <(sort -t $'\t' -k1,1 -k2,2 "$AUTHORIZED_DOMAINS_FILE")
    if ((${#domains[@]} == 0)); then
        echo "没有通过本菜单授权的域名。"
        return 0
    fi
    echo "已授权域名："
    for i in "${!domains[@]}"; do
        printf '  %d) [%s] %s\n' "$((i + 1))" "${types[$i]}" "${domains[$i]}"
    done
    read -rp "选择要移除的域名编号: " choice </dev/tty || return 0
    [[ $choice =~ ^[0-9]+$ && $choice -ge 1 && $choice -le ${#domains[@]} ]] || { warn "选择无效"; return 1; }
    i=$((choice - 1))
    domain_config_remove "${types[$i]}" "${domains[$i]}"
}

trusted_proxy_remove_menu() {
    local -a values=()
    local value choice i
    require_root
    require_tty
    while IFS= read -r value; do
        [[ -n $value ]] && values+=("$value")
    done < <(trusted_proxy_list)
    if ((${#values[@]} == 0)); then
        echo "可信代理列表为空。"
        return 0
    fi
    echo "可信代理 IP/CIDR："
    for i in "${!values[@]}"; do
        printf '  %d) %s\n' "$((i + 1))" "${values[$i]}"
    done
    read -rp "选择要移除的编号: " choice </dev/tty || return 0
    [[ $choice =~ ^[0-9]+$ && $choice -ge 1 && $choice -le ${#values[@]} ]] || { warn "选择无效"; return 1; }
    i=$((choice - 1))
    trusted_proxy_remove "${values[$i]}"
}

trusted_proxy_add_menu() {
    local value
    require_tty
    while true; do
        read -rp "可信代理 IP 或 CIDR（如 127.0.0.1、10.0.0.0/8、2001:db8::/32）: " value </dev/tty || return 0
        value=$(trim_text "$value")
        if valid_ip_or_cidr "$value"; then
            break
        fi
        echo "IP/CIDR 格式不正确，请重试。" >&2
    done
    trusted_proxy_add "$value"
}

domain_proxy_menu() {
    local choice
    require_tty
    while true; do
        echo
        echo "=== Reverse Proxy 域名 / 可信代理 ==="
        cat <<'MENU'
  1) 添加 Reverse Proxy 域名（自动反代 + SSL）
  2) 添加可信代理 IP/CIDR（更新 GOBOARD_TRUSTED_PROXIES）
  3) 移除可信代理 IP/CIDR
  0) 返回
MENU
        read -rp "请选择: " choice </dev/tty || return 0
        case $choice in
            1) domain_add_flow reverse_proxy || true ;;
            2) trusted_proxy_add_menu || true ;;
            3) trusted_proxy_remove_menu || true ;;
            0) return 0 ;;
            *) echo "无效选择。" ;;
        esac
    done
}

domain_authorization_menu() {
    local choice
    require_tty
    while true; do
        echo
        echo "=== 域名授权 / 反向代理（Staff / Reverse Proxy）==="
        cat <<'MENU'
  1) 添加 / 授权 Staff 域名（自动配置反向代理 + SSL）
  2) 添加 / 授权 Reverse Proxy 域名 / 可信代理 IP
  3) 查看已授权域名列表
  4) 移除已授权域名
  5) 重载 Caddy / Nginx 配置
  0) 返回主菜单
MENU
        read -rp "请选择: " choice </dev/tty || return 0
        case $choice in
            1) domain_add_flow staff || true ;;
            2) domain_proxy_menu ;;
            3) domain_list ;;
            4) domain_remove_menu || true ;;
            5)
                case $(detect_proxy) in
                    caddy)
                        if proxy_validate caddy && proxy_reload caddy; then echo "Caddy 已重载。"; fi
                        ;;
                    nginx)
                        if proxy_validate nginx && proxy_reload nginx; then echo "Nginx 已重载。"; fi
                        ;;
                    *)
                        warn "未检测到运行中的 Caddy/Nginx。"
                        ;;
                esac
                ;;
            0) return 0 ;;
            *) echo "无效选择。" ;;
        esac
    done
}

menu() {
    local choice
    require_tty
    install_declared_user
    ensure_conf
    INTERACTIVE=1
    while true; do
        echo
        menu_banner
        cat <<'MENU'
  1) 更新 GoBoard-Mod 到最新版/指定标签（SHA-256 + 回滚点 + 自动回滚）
  2) 回滚（可选保留当前 DB 或连同 DB 快照）
  3) 数据库备份（手动/自动计划：每小时/每天/每周/Cron/保留份数/S3/列表）
  4) 数据库导入/恢复 (备份列表/外部路径/V2Board/V3Board/Xboard)
  5) 更新 MySQL 8.0（检查版本 + 备份后升级）
  6) 更新 RabbitMQ（仅已安装）
  7) 更新其他系统组件（Nginx/Caddy/SSL/OS/脚本/All-in-one）
  8) 服务管理（启动/停止/重启/状态/日志/版本）
  9) 连接信息与路径
 10) 安装/更新代理核心（mihomo / sing-box）
 11) 域名授权 / 反向代理（Staff / Reverse Proxy）
  0) 退出
MENU
        read -rp "请选择: " choice </dev/tty || return 0
        case $choice in
            1) update ;;
            2) rollback_menu ;;
            3) backup_menu ;;
            4) data_menu ;;
            5) mysql_update_menu ;;
            6) rabbitmq_update_menu ;;
            7) system_menu ;;
            8) service_menu ;;
            9) connection_info ;;
            10) proxy_core_menu ;;
            11) domain_authorization_menu ;;
            0) return 0 ;;
            *) echo "无效选择。" ;;
        esac
    done
}

usage() {
    cat <<'USAGE'
用法：sudo bash install.sh [选项] [命令]
      curl -fsSL <install.sh-url> | sudo bash -s -- --domain panel.example.com --email you@example.com

命令：
  install                全新安装（已安装时拒绝）
  update                 更新（最新 Release 或 --version 指定标签）
  rollback               回滚（交互选择；无 TTY 时恢复最新回滚点含 DB）
  backup                 立即手动备份数据库（--single-transaction --routines --triggers）
  import [file]          有 file 时恢复 .sql/.sql.gz；无 file 时进入数据导入/恢复菜单
  restore [file]         恢复 .sql/.sql.gz；无 file 时进入数据导入/恢复菜单
  import-xboard          直接运行 Xboard/v2board 导入器
  backup-settings [参数] 透传给 GoBoard-Mod 的 backup-settings（如 --show/--schedule/--cron/--keep/S3）
  status                 状态
  logs [follow]          日志
  lock-status            查看安装菜单锁当前被哪个进程占用
  start|stop|restart     systemd 服务控制
  admin-path             查看后台路径
  service                打开服务菜单（需要 TTY）
  menu                   打开管理菜单（需要 TTY）

选项：
  --domain <host>        面板域名；全新安装必须提供（或 TTY 交互输入）
  --port <port>          全新安装监听端口，默认 8080
  --email <email>        管理员邮箱；有 Certbot/acme.sh 时也用于 SSL
  --repo <owner/repo>    默认 g9m2bf684v-ai/GoBoard-Mod
  --token <pat>          GitHub token；也可用 GITHUB_TOKEN
  --version <tag>        指定 Release tag；默认 latest
  --db-host <host>       MySQL 地址；空/127.0.0.1/localhost 时自动本机安装并创建 DB/用户
  --db-port <port>       MySQL 端口，默认 3306
  --db-name <name>       数据库名，默认 goboard
  --db-user <user>       MySQL 用户名，默认 goboard（已存在时自动改用 goboard_xxxxxx，保留原账号）
  --db-password <pass>   使用指定 MySQL 密码；不传则本机自动生成强密码
  --mysql-root-password <pw>  本机 MySQL root 密码；默认尝试 auth_socket / debian.cnf
  --rabbitmq             强制安装并配置本机 RabbitMQ（默认行为）
  --no-rabbitmq          跳过 RabbitMQ；GOBOARD_AMQP_URL 留空，流量直接写数据库
  --proxy <mode>         auto / caddy / nginx / none；auto 优先已有代理，否则安装 Caddy
  -h, --help             显示帮助

环境变量：
  GOBOARD_REPO / GOBOARD_VERSION / GITHUB_TOKEN
  GOBOARD_DOMAIN / GOBOARD_ADMIN_EMAIL
  GOBOARD_DB_HOST / GOBOARD_DB_PORT / GOBOARD_DB_NAME / GOBOARD_DB_USER / GOBOARD_DB_PASSWORD
  MYSQL_ROOT_PASSWORD / MYSQL_ROOT_USER
  GOBOARD_AMQP_URL / GOBOARD_JWT_SECRET / GOBOARD_RABBITMQ_USER

注意：
  - 在 Ubuntu/Debian 空 VPS 上，--domain + --email 会自动安装 MySQL 8.0、创建数据库/用户、安装并配置 RabbitMQ、安装 Caddy（或 Nginx+Certbot）、放行 UFW 80/443（仅当 UFW 已启用）。
  - MariaDB 会被检测并安全停止；MySQL 8.0.19 以下不会被自动覆盖。外部 MySQL 用 --db-host/--db-* 或 GOBOARD_DB_*。
  - RabbitMQ 在代码中是可选的流量队列（GOBOARD_AMQP_URL）；默认自动安装，--no-rabbitmq 可关闭。Redis 未在代码中使用，不会安装。
  - curl | bash 时不会从 stdin 读取交互输入，所有交互统一读 /dev/tty；--domain 自动安装且无 TTY 时使用本机 MySQL 默认值并生成密码。
  - private repo 需要 --token 或 GITHUB_TOKEN；public repo 可直接下载 Release asset。
  - 传 --token / --db-password / --mysql-root-password 会出现在进程参数中；生产优先用环境变量或交互输入。
  - 新手 MySQL/RabbitMQ 密码会打印一次并写入 /etc/goboard/goboard.env；请立即保存。
  - 更新/回滚/恢复/导入/系统组件升级会在菜单中要求 [y/N] 确认。
USAGE
}

main() {
    parse_args "$@"
    if [[ ${COMMAND:-} == help ]]; then
        usage
        return 0
    fi
    validate_cli
    require_root
    require_systemd
    init_github_auth
    case ${COMMAND:-} in
        ""|install|menu|update|rollback|backup|import|restore|import-xboard|backup-settings|start|stop|restart|service)
            acquire_lock
            ;;
        status|logs|admin-path|lock-status) ;;
        *) die "未知命令：${COMMAND:-}" ;;
    esac
    case ${COMMAND:-} in
        "")
            if current_installed; then
                require_tty
                menu
            else
                fresh_install
            fi
            ;;
        install)
            current_installed && die "GoBoard-Mod 已安装。请运行 update 或 menu"
            fresh_install
            ;;
        menu)
            require_tty
            menu
            ;;
        update)
            update
            ;;
        rollback)
            if tty_available; then
                rollback_menu
            else
                local latest
                latest=$(find "$ROLLBACK_DIR" -mindepth 1 -maxdepth 1 -type d 2>/dev/null | sort -r | head -n 1)
                [[ -n $latest ]] || die "没有可用的回滚点"
                rollback_to_point "$latest" 1
            fi
            ;;
        backup)
            manual_backup
            ;;
        import)
            if [[ -n ${COMMAND_ARG:-} ]]; then
                restore_database_file "$COMMAND_ARG"
            else
                require_tty
                data_menu
            fi
            ;;
        restore)
            if [[ -n ${COMMAND_ARG:-} ]]; then
                restore_database_file "$COMMAND_ARG"
            else
                require_tty
                data_menu
            fi
            ;;
        import-xboard)
            import_xboard
            ;;
        backup-settings)
            current_installed || die "尚未安装 GoBoard-Mod"
            runuser -u goboard -- "$BIN_DIR/goboard" backup-settings "${REST_ARGS[@]}"
            ;;
        status)
            show_status
            ;;
        logs)
            service_logs "${COMMAND_ARG:-}"
            ;;
        start)
            start_service && echo "已启动"
            ;;
        stop)
            stop_service && echo "已停止"
            ;;
        restart)
            start_service && echo "已重启"
            ;;
        admin-path)
            run_goboard admin-path
            ;;
        lock-status)
            lock_status
            ;;
        service)
            if tty_available; then service_menu; else show_status; fi
            ;;
        help)
            usage
            ;;
        *)
            usage
            exit 2
            ;;
    esac
}

if [[ ${GOBOARD_INSTALL_LIBRARY:-0} != 1 ]]; then
    main "$@"
fi
