#!/bin/bash
# GoBoard one-click installer and operations menu.
# Install:  bash <(curl -fsSL https://github.com/<owner>/<repo>/releases/latest/download/install.sh)
# The release asset replaces REPO with the publishing repository automatically.
set -euo pipefail

REPO=${GOBOARD_REPO:-vaxilu/GoBoard}
BIN_DIR=/usr/local/goboard
CONF=/etc/goboard/goboard.env
UNIT=/etc/systemd/system/goboard.service
BACKUP_DEFAULT=/usr/local/goboard/backups
ROLLBACK_DIR=/usr/local/goboard/.rollback
ROLLBACK_KEEP=5
SERVICE=goboard
tmp=""

cleanup() {
    [[ -n ${tmp:-} && -d $tmp ]] && rm -rf "$tmp"
}
trap cleanup EXIT

die() {
    echo "错误：$*" >&2
    exit 1
}

confirm() {
    local answer
    read -rp "$1 [y/N]: " answer || return 1
    [[ $answer == [yY] || $answer == [yY][eE][sS] ]]
}

# ask <variable> <prompt> <pattern>: the current value of the variable is the default
ask() {
    local answer
    while true; do
        read -rp "$2${!1:+ [${!1}]}: " answer || die "已取消"
        answer=${answer:-${!1}}
        [[ $answer =~ $3 ]] && break
        echo "输入不正确，请重试。"
    done
    printf -v "$1" %s "$answer"
}

ask_password() {
    while true; do
        IFS= read -rsp "MySQL 密码：" db_password || die "已取消"
        echo
        # The configuration file is sourced by sh and systemd; these two characters behave differently there.
        [[ $db_password && $db_password != *[\'\\]* ]] && break
        echo "密码不能为空，也不能包含 ' 或 \\。"
    done
}

require_root() {
    [[ $EUID -eq 0 ]] || die "请使用 root 运行：sudo bash install.sh"
}

require_systemd() {
    [[ -d /run/systemd/system ]] || die "仅支持使用 systemd 的 Linux 系统"
}

require_tty() {
    [[ -t 0 ]] || die "请通过终端运行（使用 bash <(curl ...)，不要用 curl | bash）"
}

arch_name() {
    case $(uname -m) in
        x86_64 | amd64) echo amd64 ;;
        aarch64 | arm64) echo arm64 ;;
        *) die "不支持的架构 $(uname -m)，仅支持 amd64 和 arm64" ;;
    esac
}

# Download and verify the release, unpack next to the target (some servers mount /tmp noexec).
download() {
    local arch base tar checksums expected actual
    arch=$(arch_name)
    if [[ -n ${GOBOARD_VERSION:-} ]]; then
        base="$REPO/releases/download/$GOBOARD_VERSION"
    else
        base="$REPO/releases/latest/download"
    fi
    tmp=$(mktemp -d /usr/local/.goboard.XXXXXX)
    chmod 755 "$tmp"
    tar="goboard-linux-$arch.tar.gz"
    echo "正在下载 GoBoard ($arch)..."
    curl -fsSL --retry 3 -o "$tmp/$tar" "$base/$tar" ||
        die "下载失败，请检查服务器是否能访问 GitHub"
    curl -fsSL --retry 3 -o "$tmp/checksums.txt" "$base/checksums.txt" ||
        die "下载校验文件失败"
    expected=$(awk -v f="$tar" '$2 == f { print $1; exit }' "$tmp/checksums.txt")
    [[ -n $expected ]] || die "校验文件中没有 $tar"
    if command -v sha256sum >/dev/null 2>&1; then
        actual=$(sha256sum "$tmp/$tar" | awk '{ print $1 }')
    else
        actual=$(shasum -a 256 "$tmp/$tar" | awk '{ print $1 }')
    fi
    [[ $actual == "$expected" ]] || die "安装包校验失败"
    tar -xzf "$tmp/$tar" -C "$tmp"
    [[ -x $tmp/goboard/goboard ]] || die "安装包中没有 goboard 程序"
    new_version=$("$tmp/goboard/goboard" version 2>/dev/null || true)
    [[ -n $new_version ]] || new_version=unknown
}

# with_conf <file> <command...>: run a command with the settings in the file
with_conf() (
    set -a
    . "$1"
    shift
    "$@"
)

env_value() {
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
    for pair in "GOBOARD_WEB_DIR=$BIN_DIR/web" "GOBOARD_BACKUP_DIR=$BACKUP_DEFAULT" "GOBOARD_MYSQLDUMP=mysqldump" "GOBOARD_MYSQL=mysql"; do
        key=${pair%%=*}; value=${pair#*=}
        if [[ -z $(env_value "$key") ]]; then
            set_env_value "$CONF" "$key" "'$value'"
        fi
    done
    install -d -o goboard -g goboard -m 700 "$(env_value GOBOARD_BACKUP_DIR)" 2>/dev/null || true
}

install_declared_user() {
    id goboard >/dev/null 2>&1 || useradd --system --shell /usr/sbin/nologin --home-dir /usr/local/goboard goboard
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
    [[ -e $UNIT ]] || install -m 644 "$BIN_DIR/goboard.service" "$UNIT"
    systemctl daemon-reload
}

start_service() {
    local listen
    listen=$(env_value GOBOARD_LISTEN)
    [[ -n $listen ]] || listen=127.0.0.1:8080
    [[ $listen == :* ]] && listen=127.0.0.1$listen
    systemctl daemon-reload
    systemctl enable --quiet "$SERVICE"
    systemctl restart "$SERVICE"
    echo "正在等待 GoBoard 启动..."
    for _ in {1..60}; do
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
    echo "GoBoard 运行中，但尚未就绪；可执行 journalctl -u $SERVICE -f 查看日志。" >&2
    return 1
}

stop_service() {
    systemctl stop "$SERVICE" 2>/dev/null || true
}

service_logs() {
    if [[ ${1:-} == follow ]]; then
        journalctl -u "$SERVICE" -n 100 --no-pager -f
    else
        journalctl -u "$SERVICE" -n 100 --no-pager
    fi
}

run_goboard() {
    runuser -u goboard -- "$BIN_DIR/goboard" "$@"
}

backup_dir() {
    env_value GOBOARD_BACKUP_DIR
}

# Create a backup and print its absolute path. Upload failure is reported but the
# local file still counts as a usable backup and rollback point.
backup_now() {
    local out rc file dir
    [[ -x $BIN_DIR/goboard ]] || die "GoBoard 尚未安装"
    dir=$(backup_dir)
    [[ -n $dir ]] || die "尚未设置 GOBOARD_BACKUP_DIR"
    set +e
    out=$(run_goboard backup 2>&1)
    rc=$?
    set -e
    [[ -n $out ]] && echo "$out" >&2
    file=$(printf '%s\n' "$out" | sed -n 's/^已保存到 \(.*\)（.*$/\1/p' | tail -1)
    if [[ -z $file || ! -f $file ]]; then
        file=$(find "$dir" -maxdepth 1 -type f -name 'goboard-*.sql.gz' -printf '%T@ %p\n' 2>/dev/null |
            sort -nr | head -1 | cut -d' ' -f2-)
    fi
    [[ -n $file && -f $file ]] || return 1
    [[ $rc -eq 0 ]] || echo "备份已保存，但上传或其他步骤报告了错误；更新仍可使用本地备份。" >&2
    printf '%s\n' "$file"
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

# Restore a dump. Prefer the new CLI (it creates the mandatory pre-restore backup);
# fall back to the mysql client for older binaries that do not have it yet.
restore_db_file() {
    local file=$1 work
    if runuser -u goboard -- "$BIN_DIR/goboard" restore --file "$file" --yes; then
        return 0
    fi
    if systemctl is-active --quiet "$SERVICE"; then
        die "服务正在运行，不能恢复数据库。请先停止服务。"
    fi
    echo "goboard restore 不可用或失败，改用 mysql 客户端恢复..." >&2
    local suffix=.sql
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

rollback_to_point() {
    local point=$1
    [[ -x $point/goboard && -f $point/db.sql.gz ]] || die "回滚点不完整：$point"
    echo "正在回滚到 $(cat "$point/version" 2>/dev/null || echo unknown)..."
    stop_service
    restore_db_file "$point/db.sql.gz"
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
    echo "已回滚到 $(cat "$point/version" 2>/dev/null || echo unknown)。"
}

choose_rollback_point() {
    local -a points
    mapfile -t points < <(find "$ROLLBACK_DIR" -mindepth 1 -maxdepth 1 -type d 2>/dev/null | sort -r)
    ((${#points[@]})) || die "没有可用的回滚点"
    local i choice
    echo "可用的回滚点："
    for i in "${!points[@]}"; do
        printf '  %d) %s 版本 %s\n' "$((i + 1))" "$(basename "${points[$i]}")" "$(cat "${points[$i]}/version" 2>/dev/null || echo unknown)"
    done
    read -rp "选择要回滚的点 [1]: " choice || die "已取消"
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
    echo "可用的备份："
    for i in "${!files[@]}"; do
        printf '  %d) %s\n' "$((i + 1))" "$(basename "${files[$i]}")"
    done
    read -rp "选择要恢复的备份 [1]: " choice || die "已取消"
    choice=${choice:-1}
    [[ $choice =~ ^[0-9]+$ && $choice -ge 1 && $choice -le ${#files[@]} ]] || die "选择无效"
    backup_file=${files[$((choice - 1))]}
}

# write the initial configuration from the release template
write_fresh_conf() {
    cp "$tmp/goboard/goboard.env" "$tmp/goboard.env"
    set_env_value "$tmp/goboard.env" GOBOARD_JWT_SECRET "'$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')'"
    local host=$db_host
    [[ $host == *:* ]] && host="[$host]"
    set_env_value "$tmp/goboard.env" GOBOARD_DSN "'$db_user:$db_password@tcp($host:$db_port)/$db_name'"
    set_env_value "$tmp/goboard.env" GOBOARD_WEB_DIR "'$BIN_DIR/web'"
    set_env_value "$tmp/goboard.env" GOBOARD_BACKUP_DIR "'$BACKUP_DEFAULT'"
    set_env_value "$tmp/goboard.env" GOBOARD_MYSQLDUMP "'mysqldump'"
    set_env_value "$tmp/goboard.env" GOBOARD_MYSQL "'mysql'"
}

fresh_install() {
    local db_host=127.0.0.1 db_port=3306 db_name=goboard db_user=goboard db_password='' email='' output password
    [[ ! -e $BIN_DIR/goboard && ! -e $UNIT ]] ||
        die "找不到 $CONF，但 $BIN_DIR 或 $UNIT 已存在。请恢复配置后再升级，或移走旧文件后重新安装。"
    download
    echo "GoBoard 需要 MySQL 8.0.19 或更高版本（不支持 MariaDB），请提前创建数据库和用户。"
    while true; do
        echo
        ask db_host "MySQL 地址" '^[A-Za-z0-9.:_-]+$'
        ask db_port "MySQL 端口" '^[0-9]{1,5}$'
        ask db_name "数据库名" '^[A-Za-z0-9_-]+$'
        ask db_user "MySQL 用户" "^[^[:space:]:'\\\\]+\$"
        ask_password
        ask email "管理员邮箱" '^[^[:space:]@]+@[^[:space:]@]+$'
        echo
        write_fresh_conf
        echo "正在创建数据表和管理员..."
        if output=$(with_conf "$tmp/goboard.env" "$tmp/goboard/goboard" create-admin "$email") &&
            password=$(grep -oE '[A-Z2-7]{26}' <<<"$output"); then
            break
        fi
        echo "数据库初始化失败，请检查上面的信息后重试。"
    done
    echo
    echo "管理员邮箱： $email"
    echo "管理员密码： $password"
    echo "请立即保存该密码，之后不会再次显示。"
    echo
    install_declared_user
    install -D -o root -g goboard -m 640 "$tmp/goboard.env" "$CONF"
    ensure_conf
    install_files
    if ! start_service; then
        die "GoBoard 启动失败，请查看日志"
    fi
    cat <<MSG

GoBoard $new_version 已安装并运行。

后台地址： $(run_goboard admin-path 2>/dev/null || echo "启动后执行 goboard admin-path")
监听地址： $(env_value GOBOARD_LISTEN)
配置文件： $CONF
自动备份： $(backup_dir)（默认每天 03:30，保留 7 份）
日志：     journalctl -u goboard -f

请配置 HTTPS 反向代理后使用。
MSG
}

update() {
    local old_version point
    [[ -e $CONF ]] || die "尚未安装 GoBoard，请直接运行安装脚本"
    old_version=$("$BIN_DIR/goboard" version 2>/dev/null) || old_version=unknown
    download
    echo "正在升级 GoBoard：$old_version -> $new_version"
    ensure_conf
    make_rollback_point
    point=$rollback_point_path
    stop_service
    install_files
    if ! start_service; then
        echo "新版本启动失败，正在自动回滚..." >&2
        rollback_to_point "$point" || die "自动回滚失败，请手动处理，回滚点：$point"
        die "已回滚到 $old_version"
    fi
    echo "GoBoard $new_version 正在运行。"
}

manual_backup() {
    local file
    [[ -e $CONF ]] || die "尚未安装 GoBoard"
    ensure_conf
    file=$(backup_now) || die "备份失败"
    echo "备份文件：$file"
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

backup_menu() {
    local choice time keep endpoint region bucket prefix access secret
    require_tty
    while true; do
        echo
        echo "=== 自动备份设置 ==="
        run_goboard backup-settings 2>/dev/null || true
        cat <<'MENU'
  1) 修改备份时间与保留份数
  2) 配置 S3 / MinIO 上传
  3) 关闭 S3 上传
  4) 查看备份列表
  5) 立即手动备份
  0) 返回
MENU
        read -rp "请选择: " choice || return 0
        case $choice in
            1)
                time=$(with_conf "$CONF" runuser -u goboard -- "$BIN_DIR/goboard" backup-settings --show 2>/dev/null | sed -n 's/.*"time": "\(.*\)".*/\1/p' | head -1)
                time=${time:-03:30}
                ask time "每天备份时间（HH:MM）" '^([01][0-9]|2[0-3]):[0-5][0-9]$'
                keep=$(with_conf "$CONF" runuser -u goboard -- "$BIN_DIR/goboard" backup-settings --show 2>/dev/null | sed -n 's/.*"keep": \([0-9]*\).*/\1/p' | head -1)
                ask keep "本地保留份数" '^[0-9]{1,3}$'
                run_goboard backup-settings --time "$time" --keep "$keep" >/dev/null ||
                    die "保存备份设置失败"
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
                    read -rsp "访问密钥 Secret（输入不回显）：" secret || die "已取消"
                    echo
                    [[ -n $secret ]] && break
                done
                printf '%s\n' "$secret" | run_goboard backup-settings --upload-enabled --endpoint "$endpoint" --region "$region" --bucket "$bucket" --prefix "$prefix" --access-key "$access" --secret-key-stdin >/dev/null ||
                    die "保存 S3 设置失败"
                start_service || die "重启服务失败"
                echo "已保存并生效。"
                ;;
            3)
                run_goboard backup-settings --upload-enabled=false >/dev/null || die "保存设置失败"
                start_service || die "重启服务失败"
                echo "已关闭 S3 上传。"
                ;;
            4)
                list_backups
                ;;
            5)
                manual_backup
                ;;
            0) return 0 ;;
            *) echo "无效选择。" ;;
        esac
    done
}

restore_menu() {
    local file confirm_text
    require_tty
    choose_backup_file
    file=$backup_file
    echo "恢复会覆盖当前数据库；恢复前会自动创建备份。"
    confirm "确认用 $(basename "$file") 恢复？" || return 0
    stop_service
    if ! restore_db_file "$file"; then
        die "恢复失败；请查看错误信息并使用恢复前备份"
    fi
    if ! start_service; then
        die "数据库已恢复，但服务启动失败，请查看日志"
    fi
    echo "数据库已恢复。"
}

rollback_menu() {
    require_tty
    choose_rollback_point
    echo "回滚会恢复旧二进制、页面和数据库；回滚前会先备份当前状态。"
    confirm "确认回滚到 $(basename "$rollback_point_path")？" || return 0
    rollback_to_point "$rollback_point_path"
}

import_menu() {
    local backup
    require_tty
    echo "从 Xboard / v2board 导入会先创建当前数据库备份，并停止 GoBoard 服务。"
    confirm "继续导入？" || return 0
    backup=$(backup_now) || die "导入前备份失败，已中止导入"
    echo "导入前备份：$backup"
    stop_service
    if runuser -u goboard -- "$BIN_DIR/goboard" import; then
        if ! start_service; then
            die "导入完成，但服务启动失败，请查看日志"
        fi
        echo "导入完成。"
    else
        echo "导入失败或已取消；正在尝试重新启动服务。" >&2
        start_service || true
        return 1
    fi
}

show_status() {
    echo "GoBoard $("$BIN_DIR/goboard" version 2>/dev/null || echo unknown)"
    systemctl is-active --quiet "$SERVICE" && echo "服务状态：运行中" || echo "服务状态：已停止"
    if systemctl is-active --quiet "$SERVICE"; then
        echo "后台地址： $(run_goboard admin-path 2>/dev/null || echo 未知)"
        echo "监听地址： $(env_value GOBOARD_LISTEN)"
    fi
    echo "配置文件： $CONF"
    echo "自动备份： $(backup_dir)"
}

menu() {
    local choice
    require_tty
    install_declared_user
    ensure_conf
    while true; do
        echo
        echo "================ GoBoard ================"
        show_status
        cat <<'MENU'
  1) 更新（自动创建二进制+数据库回滚点）
  2) 手动备份数据库
  3) 管理自动备份（03:30 / 保留份数 / S3）
  4) 从备份恢复数据库
  5) 从 Xboard / v2board 导入
  6) 启动服务
  7) 停止服务
  8) 重启服务
  9) 查看日志
 10) 版本回滚
 11) 查看后台地址
  0) 退出
MENU
        read -rp "请选择: " choice || return 0
        case $choice in
            1) update ;;
            2) manual_backup ;;
            3) backup_menu ;;
            4) restore_menu ;;
            5) import_menu ;;
            6) start_service && echo "已启动" ;;
            7) stop_service && echo "已停止" ;;
            8) start_service && echo "已重启" ;;
            9) service_logs follow ;;
            10) rollback_menu ;;
            11) run_goboard admin-path ;;
            0) return 0 ;;
            *) echo "无效选择。" ;;
        esac
    done
}

usage() {
    cat <<'USAGE'
用法：sudo bash install.sh [命令]
  不带参数       未安装时交互安装；已安装时打开管理菜单
  menu           打开管理菜单
  update         更新（下载发布包、创建回滚点、失败自动回滚）
  backup         立即备份数据库
  backup-settings [参数]
                 查看或修改备份设置，参数同 goboard backup-settings --help
  restore        从备份恢复数据库（恢复前强制备份）
  rollback       回滚到之前的版本
  import         从 Xboard / v2board 导入数据（导入前强制备份）
  start|stop|restart|status|logs
  admin-path     查看后台地址
  -h, --help     显示帮助

环境变量：
  GOBOARD_REPO     发布仓库，默认 vaxilu/GoBoard
  GOBOARD_VERSION  指定要安装的版本标签，默认 latest
USAGE
}

main() {
    require_root
    if [[ ${1:-} == "-h" || ${1:-} == "--help" ]]; then
        usage
        return 0
    fi
    require_systemd
    case ${1:-} in
        "")
            if [[ -e $CONF ]]; then
                require_tty
                menu
            else
                require_tty
                fresh_install
            fi
            ;;
        menu) menu ;;
        update) update ;;
        backup) manual_backup ;;
        backup-settings)
            shift
            [[ -e $CONF ]] || die "尚未安装 GoBoard"
            runuser -u goboard -- "$BIN_DIR/goboard" backup-settings "$@"
            ;;
        restore) restore_menu ;;
        rollback) rollback_menu ;;
        import) import_menu ;;
        start) start_service && echo "已启动" ;;
        stop) stop_service && echo "已停止" ;;
        restart) start_service && echo "已重启" ;;
        status) show_status ;;
        logs) service_logs "${2:-}" ;;
        admin-path) run_goboard admin-path ;;
        *) usage; exit 2 ;;
    esac
}

main "$@"
