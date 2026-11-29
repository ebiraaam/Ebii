#!/usr/bin/env bash
set -Eeuo pipefail

readonly APP_NAME="tunnelhub"
readonly SERVICE_USER="tunnelhub"
readonly DATA_DIR="/var/lib/tunnelhub"
readonly BINARY_PATH="/usr/local/bin/tunnelhub"
readonly UNIT_PATH="/etc/systemd/system/tunnelhub.service"
readonly SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
readonly PROJECT_ROOT="$(cd -- "${SCRIPT_DIR}/.." && pwd)"

log() { printf '[tunnelhub-installer] %s\n' "$*"; }
die() { printf '[tunnelhub-installer] ERROR: %s\n' "$*" >&2; exit 1; }

if [[ "$(id -u)" -ne 0 ]]; then
  die "اجرا باید با دسترسی root باشد؛ دستور: sudo ${BASH_SOURCE[0]}"
fi

if [[ ! -r /etc/os-release ]]; then
  die "تشخیص سیستم‌عامل ممکن نیست؛ این نصب‌کننده برای Ubuntu 22.04 است."
fi
# shellcheck disable=SC1091
. /etc/os-release
if [[ "${ID:-}" != "ubuntu" || "${VERSION_ID:-}" != "22.04" ]]; then
  die "سیستم‌عامل پشتیبانی‌شده Ubuntu 22.04 است؛ سیستم فعلی: ${PRETTY_NAME:-ناشناخته}"
fi

if [[ ! -f "${SCRIPT_DIR}/tunnelhub.service" ]]; then
  die "فایل سرویس کنار نصب‌کننده پیدا نشد: ${SCRIPT_DIR}/tunnelhub.service"
fi
if ! command -v systemctl >/dev/null 2>&1; then
  die "systemd/systemctl در دسترس نیست؛ این سرور باید Ubuntu Server با systemd باشد."
fi
for tool in id getent groupadd useradd install sha256sum awk; do
  command -v "$tool" >/dev/null 2>&1 || die "ابزار پایهٔ لازم پیدا نشد: $tool"
done

case "$(uname -m)" in
  x86_64|amd64) GOARCH="amd64" ;;
  aarch64|arm64) GOARCH="arm64" ;;
  *) die "معماری پشتیبانی نمی‌شود: $(uname -m)؛ فقط amd64 و arm64 پشتیبانی می‌شوند." ;;
esac

WORK_DIR="$(mktemp -d -t tunnelhub-install.XXXXXX)"
TEMP_BINARY="/usr/local/bin/.tunnelhub.install.$$"
cleanup() {
  rm -f "$TEMP_BINARY"
  rm -rf "$WORK_DIR"
}
trap cleanup EXIT

INSTALL_BINARY=""
if [[ $# -gt 1 ]]; then
  die "نحو: sudo $0 [مسیر-اختیاری-به-باینری]"
fi

if [[ $# -eq 1 ]]; then
  INSTALL_BINARY="$1"
  if [[ "$INSTALL_BINARY" != /* ]]; then
    INSTALL_BINARY="${PROJECT_ROOT}/${INSTALL_BINARY}"
  fi
  [[ -f "$INSTALL_BINARY" && -x "$INSTALL_BINARY" ]] || die "باینری اجرایی پیدا نشد: $INSTALL_BINARY"
  log "از باینری صریح داده‌شده استفاده می‌شود."
else
  PREBUILT_BINARY="${PROJECT_ROOT}/dist/tunnelhub-linux-${GOARCH}"
  if [[ -f "$PREBUILT_BINARY" && -x "$PREBUILT_BINARY" ]]; then
    if [[ -f "${PROJECT_ROOT}/dist/SHA256SUMS" ]]; then
      (cd "$PROJECT_ROOT" && sha256sum --check --status dist/SHA256SUMS) \
        || die "بررسی SHA-256 باینری بسته موفق نبود؛ فایل‌ها را از بستهٔ اصلی استخراج کنید."
      log "باینری ${GOARCH} همراه بسته با SHA-256 بررسی شد."
    else
      log "هشدار: فایل manifest هش وجود ندارد؛ باینری همراه بسته بررسی نشد."
    fi
    INSTALL_BINARY="$PREBUILT_BINARY"
  else
    [[ -f "${PROJECT_ROOT}/go.mod" && -f "${PROJECT_ROOT}/cmd/panel/main.go" ]] \
      || die "باینری ${GOARCH} یا سورس Go در بسته پیدا نشد. کل بستهٔ نصب را استخراج کنید."

    REQUIRED_GO="$(awk '$1 == "go" { print $2; exit }' "${PROJECT_ROOT}/go.mod")"
    [[ "$REQUIRED_GO" =~ ^[0-9]+\.[0-9]+$ ]] || die "نسخهٔ Go لازم از go.mod خوانده نشد."
    if ! command -v go >/dev/null 2>&1; then
      die "باینری ازپیش‌ساخته برای ${GOARCH} در بسته نیست و Go هم نصب نشده است. بستهٔ کامل release را استفاده کنید یا Go >= ${REQUIRED_GO} نصب کنید."
    fi

    GO_VERSION="$(go env GOVERSION 2>/dev/null || go version | awk '{print $3}')"
    if [[ "$GO_VERSION" =~ ^go([0-9]+)\.([0-9]+)(\.|$) ]]; then
      GO_MAJOR="${BASH_REMATCH[1]}"
      GO_MINOR="${BASH_REMATCH[2]}"
    else
      die "نسخهٔ Go قابل تشخیص نیست: ${GO_VERSION}"
    fi
    REQUIRED_MAJOR="${REQUIRED_GO%%.*}"
    REQUIRED_MINOR="${REQUIRED_GO#*.}"
    if ! (( GO_MAJOR > REQUIRED_MAJOR || (GO_MAJOR == REQUIRED_MAJOR && GO_MINOR >= REQUIRED_MINOR) )); then
      die "Go ${GO_VERSION} از نسخهٔ لازم ${REQUIRED_GO} قدیمی‌تر است؛ Go سیستم تغییر داده نمی‌شود. از بستهٔ کامل release یا Go سازگار استفاده کنید."
    fi

    log "باینری همراه بسته موجود نیست؛ آزمون و build از سورس با ${GO_VERSION} انجام می‌شود."
    (
      cd "$PROJECT_ROOT"
      go mod download
      go test ./...
      CGO_ENABLED=0 GOOS=linux GOARCH="$GOARCH" go build \
        -trimpath -ldflags='-s -w' -o "${WORK_DIR}/tunnelhub" ./cmd/panel
    )
    INSTALL_BINARY="${WORK_DIR}/tunnelhub"
  fi
fi

if [[ ! -f "${SCRIPT_DIR}/install-xray.sh" ]]; then
  die "helper نصب Xray کنار نصب‌کننده پیدا نشد: ${SCRIPT_DIR}/install-xray.sh"
fi
bash "${SCRIPT_DIR}/install-xray.sh"

if ! getent group "$SERVICE_USER" >/dev/null 2>&1; then
  groupadd --system "$SERVICE_USER"
fi
if getent passwd "$SERVICE_USER" >/dev/null 2>&1; then
  PRIMARY_GROUP="$(id -gn "$SERVICE_USER")"
  LOGIN_SHELL="$(getent passwd "$SERVICE_USER" | awk -F: '{print $7}')"
  [[ "$PRIMARY_GROUP" == "$SERVICE_USER" ]] \
    || die "حساب ${SERVICE_USER} از قبل وجود دارد اما گروه اصلی‌اش متفاوت است؛ آن را دستی بررسی کنید."
  [[ "$LOGIN_SHELL" == "/usr/sbin/nologin" || "$LOGIN_SHELL" == "/sbin/nologin" ]] \
    || die "حساب ${SERVICE_USER} از قبل با shell تعاملی وجود دارد؛ نصب برای جلوگیری از تغییر حساب متوقف شد."
else
  useradd --system --gid "$SERVICE_USER" --home-dir /nonexistent \
    --shell /usr/sbin/nologin "$SERVICE_USER"
fi

if [[ -e "$DATA_DIR" && ! -d "$DATA_DIR" ]]; then
  die "مسیر داده وجود دارد اما دایرکتوری نیست: $DATA_DIR"
fi
install -d -o "$SERVICE_USER" -g "$SERVICE_USER" -m 0700 "$DATA_DIR"

install -o root -g root -m 0755 "$INSTALL_BINARY" "$TEMP_BINARY"
mv -f "$TEMP_BINARY" "$BINARY_PATH"
install -o root -g root -m 0644 "${SCRIPT_DIR}/tunnelhub.service" "$UNIT_PATH"
systemctl daemon-reload
systemctl enable tunnelhub.service >/dev/null
if systemctl is-active --quiet tunnelhub.service; then
  systemctl restart tunnelhub.service
else
  systemctl start tunnelhub.service
fi

if ! systemctl is-active --quiet tunnelhub.service; then
  systemctl --no-pager --full status tunnelhub.service || true
  die "سرویس شروع نشد؛ لاگ را با journalctl -u tunnelhub بررسی کنید."
fi
if command -v curl >/dev/null 2>&1; then
  curl --fail --silent --show-error --location --max-time 8 \
    http://127.0.0.1:8080/login -o /dev/null \
    || die "سرویس فعال است اما آزمون HTTP روی loopback موفق نشد. لاگ systemd را بررسی کنید."
fi

log "نصب کامل شد؛ سرویس فقط روی 127.0.0.1:8080 گوش می‌دهد."
log "هیچ پورت firewall یا listener عمومی تغییر نکرده است. برای HTTPS، reverse proxy را جداگانه تنظیم کنید."
if [[ -f "${DATA_DIR}/bootstrap-token" ]]; then
  log "برای راه‌اندازی نخستین مدیر، توکن یک‌بارمصرف را فقط روی سرور بخوانید: sudo cat ${DATA_DIR}/bootstrap-token"
  log "صفحهٔ /setup را از طریق HTTPS یا SSH port-forwarding باز کنید؛ توکن را در پیام یا ترمینال عمومی منتشر نکنید."
else
  log "پیکربندی مدیر از قبل وجود دارد؛ برای ورود به /login بروید."
fi
log "Xray با دو inbound REALITY مستقل نصب شد؛ هیچ UUID یا کاربر پنل با Xray sync نشده است."
log "این نسخه حساب SSH تونلی نمی‌سازد و quota/انقضا/تعداد اتصال پنل را روی ترافیک اعمال نمی‌کند؛ firewall نیز تغییر نکرده است."
