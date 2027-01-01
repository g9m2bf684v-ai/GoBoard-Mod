#!/usr/bin/env bash
# =============================================================================
#  migrate-v3board.sh — wrapper an toàn quanh `goboard import` cho V3Board → GoBoard-Mod
#
#  - --dry-run : chỉ đọc nguồn, KHÔNG chạy migrations, KHÔNG ghi DB đích
#  - --yes     : chạy thật; mặc định gọi `goboard backup` trước (trừ --skip-backup)
#  - --from    : SQLite path hoặc MySQL DSN của V3Board (khuyến nghị dùng env
#                GOBOARD_IMPORT_FROM để không lộ DSN trên command line)
#  - --v3board-env : .env của V3Board; in compat.legacy_session_db/prefixes
#  - --settings-json : config/settings.json xuất từ v2board.php
#
#  Script không tự stop/start service và không tự sửa config.yaml.
# =============================================================================
set -euo pipefail

usage() {
  cat <<'USAGE'
Cách dùng:
  sudo -u goboard scripts/migrate-v3board.sh --dry-run \
    --from 'user:pass@tcp(127.0.0.1:3306)/v3board' \
    --v3board-env /path/to/v3board/.env \
    --settings-json /path/to/settings.json

  # chạy thật (mặc định backup target trước):
  sudo -u goboard scripts/migrate-v3board.sh --yes \
    --from 'user:pass@tcp(127.0.0.1:3306)/v3board' \
    --v3board-env /path/to/v3board/.env \
    --settings-json /path/to/settings.json

Tùy chọn:
  --from <DSN|sqlite>     Bắt buộc nếu GOBOARD_IMPORT_FROM chưa đặt
  --v3board-env <file>    In gợi ý compat + kiểm tra Redis read-only
  --settings-json <file>  Import cấu hình V3Board đã xuất từ config/v2board.php
  --dry-run               Chỉ kiểm tra, không ghi DB đích
  --yes                   Xác nhận chạy thật
  --skip-backup           Bỏ qua bước goboard backup (chỉ dùng khi đã tự backup)
  --binary <path>         Đường dẫn goboard (mặc định: goboard trong PATH hoặc /usr/local/goboard/goboard)
  -h, --help              In trợ giúp

Lưu ý:
  - Nên stop service goboard trước khi --yes, và backup DB đích trước.
  - Với site đang chạy, dùng user goboard/root phù hợp để backup dir đọc/ghi được.
  - Không truyền DSN có mật khẩu trên command line nếu có thể:
      export GOBOARD_IMPORT_FROM='user:pass@tcp(host:3306)/db'
      scripts/migrate-v3board.sh --dry-run ...
    Khi dùng sudo, dùng `sudo -E -u goboard ...` để giữ biến môi trường,
    hoặc truyền --from (DSN chỉ nằm ở argv của wrapper, không vào binary con).
USAGE
}

FROM="${GOBOARD_IMPORT_FROM:-}"
V3ENV=""
SETTINGS=""
DRY_RUN=0
YES=0
SKIP_BACKUP=0
BINARY="${GOBOARD_BIN:-}"

while (($#)); do
  case "$1" in
    --from) FROM="${2:?missing value for --from}"; shift 2 ;;
    --v3board-env) V3ENV="${2:?missing value for --v3board-env}"; shift 2 ;;
    --settings-json) SETTINGS="${2:?missing value for --settings-json}"; shift 2 ;;
    --dry-run) DRY_RUN=1; shift ;;
    --yes) YES=1; shift ;;
    --skip-backup) SKIP_BACKUP=1; shift ;;
    --binary) BINARY="${2:?missing value for --binary}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Tùy chọn không hợp lệ: $1" >&2; usage >&2; exit 2 ;;
  esac
done

if [[ -z "$BINARY" ]]; then
  if command -v goboard >/dev/null 2>&1; then
    BINARY="$(command -v goboard)"
  elif [[ -x /usr/local/goboard/goboard ]]; then
    BINARY=/usr/local/goboard/goboard
  else
    echo "Không tìm thấy binary goboard. Dùng --binary hoặc đặt GOBOARD_BIN." >&2
    exit 1
  fi
fi
[[ -x "$BINARY" ]] || { echo "Binary không thực thi được: $BINARY" >&2; exit 1; }
[[ -n "$FROM" ]] || { echo "Thiếu --from hoặc GOBOARD_IMPORT_FROM." >&2; usage >&2; exit 2; }
if ((DRY_RUN && YES)); then
  echo "--dry-run và --yes không thể dùng cùng lúc." >&2
  exit 2
fi
if ((!DRY_RUN && !YES)); then
  echo "Hãy chọn --dry-run hoặc --yes." >&2
  usage >&2
  exit 2
fi

if ((YES && !SKIP_BACKUP)); then
  echo "==> Backup DB đích bằng: $BINARY backup"
  if ! "$BINARY" backup; then
    echo >&2
    echo "Backup thất bại. Hãy backup thủ công (mysqldump/goboard backup bằng user goboard)," >&2
    echo "sau đó chạy lại với --skip-backup nếu muốn tiếp tục." >&2
    exit 1
  fi
fi

args=(import)
[[ -n "$V3ENV" ]] && args+=(--v3board-env "$V3ENV")
[[ -n "$SETTINGS" ]] && args+=(--settings-json "$SETTINGS")
if ((DRY_RUN)); then
  args+=(--dry-run)
else
  args+=(--yes)
  echo "CẢNH BÁO: hãy chắc chắn service goboard (và V3Board) đã dừng trước khi ghi DB đích."
fi

# DSN không đưa vào argv của binary; binary đọc từ GOBOARD_IMPORT_FROM.
export GOBOARD_IMPORT_FROM="$FROM"
"$BINARY" "${args[@]}"
