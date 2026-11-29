#!/usr/bin/env bash
set -Eeuo pipefail
umask 077

readonly XRAY_VERSION="v26.11.9"
readonly XRAY_INSTALL_COMMIT="9d3ad49a3294d4c1d042f1fb6a16360b4d1befd1"
readonly XRAY_INSTALL_SHA256="91fd40e9b6f222b5819f3ba91f0bfb4bb8c4d425a7c0ffe9d8b155d25ed79609"
readonly XRAY_BIN="/usr/local/bin/xray"
readonly XRAY_CONFIG_DIR="/usr/local/etc/xray"
readonly XRAY_CONFIG="${XRAY_CONFIG_DIR}/config.json"
readonly XRAY_SERVICE_UNIT="/etc/systemd/system/xray.service"
readonly MANAGEMENT_DIR="/etc/tunnelhub"
readonly MANAGEMENT_MARKER="${MANAGEMENT_DIR}/xray-managed"
readonly CLIENT_INFO="${MANAGEMENT_DIR}/xray-client-info.txt"

log() { printf '[tunnelhub-xray] %s\n' "$*"; }
die() { printf '[tunnelhub-xray] ERROR: %s\n' "$*" >&2; exit 1; }

[[ "$(id -u)" -eq 0 ]] || die "این بخش باید با دسترسی root اجرا شود."
[[ -r /etc/os-release ]] || die "تشخیص سیستم‌عامل ممکن نیست."
# shellcheck disable=SC1091
. /etc/os-release
[[ "${ID:-}" == "ubuntu" && "${VERSION_ID:-}" == "22.04" ]] \
  || die "نصب خودکار Xray فقط برای Ubuntu 22.04 پشتیبانی می‌شود؛ سیستم فعلی: ${PRETTY_NAME:-ناشناخته}"

for tool in curl sha256sum python3 systemctl install stat flock getent; do
  command -v "$tool" >/dev/null 2>&1 || die "ابزار لازم پیدا نشد: $tool"
done

exec 9>/run/lock/tunnelhub-xray-install.lock
flock -n 9 || die "نصب‌کنندهٔ دیگری در حال اجراست؛ کمی بعد دوباره تلاش کنید."

if [[ -e "$MANAGEMENT_DIR" && ! -d "$MANAGEMENT_DIR" ]]; then
  die "مسیر مدیریت Xray وجود دارد اما دایرکتوری نیست: $MANAGEMENT_DIR"
fi
if [[ -e "$MANAGEMENT_MARKER" ]]; then
  [[ -f "$MANAGEMENT_MARKER" && ! -L "$MANAGEMENT_MARKER" ]] \
    || die "marker مدیریت Xray فایل عادی و امن نیست؛ بررسی دستی لازم است."
  [[ "$(stat -c '%U:%a' "$MANAGEMENT_MARKER")" == "root:600" ]] \
    || die "مالکیت یا مجوز marker نادرست است؛ فایل باید root:600 باشد."
  [[ "$(stat -c '%U:%a' "$MANAGEMENT_DIR")" == "root:750" ]] \
    || die "دایرکتوری مدیریت Xray باید root:750 باشد؛ برای جلوگیری از دست‌کاری marker متوقف شد."
  [[ "$(sed -n 's/^format=//p' "$MANAGEMENT_MARKER" | head -n 1)" == "tunnelhub-xray-v1" ]] \
    || die "فرمت marker مدیریت Xray ناشناخته است؛ config را دستی بررسی کنید."
  MANAGEMENT_STATE="$(sed -n 's/^state=//p' "$MANAGEMENT_MARKER" | head -n 1)"
  [[ "$MANAGEMENT_STATE" == "installing" || "$MANAGEMENT_STATE" == "ready" ]] \
    || die "وضعیت marker مدیریت Xray معتبر نیست."
else
  for path in /usr/local/bin/xray /usr/bin/xray /usr/local/etc/xray \
      /etc/systemd/system/xray.service /etc/systemd/system/xray@.service \
      /lib/systemd/system/xray.service /usr/lib/systemd/system/xray.service; do
    [[ ! -e "$path" ]] || die "نصب یا config موجود Xray پیدا شد ($path) و marker TunnelHub ندارد؛ برای جلوگیری از overwrite متوقف شد."
  done
  if command -v xray >/dev/null 2>&1; then
    die "باینری Xray خارج از مسیرهای استاندارد پیدا شد و marker TunnelHub ندارد؛ برای جلوگیری از overwrite متوقف شد."
  fi
  MANAGEMENT_STATE="new"
fi

write_marker() {
  local state="$1" tmp="${MANAGEMENT_MARKER}.tmp.$$"
  printf 'format=tunnelhub-xray-v1\nstate=%s\nxray_version=%s\n' \
    "$state" "$XRAY_VERSION" > "$tmp"
  chown root:root "$tmp"
  chmod 0600 "$tmp"
  mv -f -- "$tmp" "$MANAGEMENT_MARKER"
}

if [[ "$MANAGEMENT_STATE" == "ready" ]]; then
  [[ -x "$XRAY_BIN" && -f "$XRAY_CONFIG" && -f "$XRAY_SERVICE_UNIT" ]] \
    || die "نصب مدیریت‌شدهٔ Xray ناقص است؛ فایل‌ها را دستی بررسی کنید."
  "$XRAY_BIN" run -test -config "$XRAY_CONFIG" \
    || die "config مدیریت‌شدهٔ موجود معتبر نیست؛ آن را تغییر ندادم."
  if ! systemctl is-active --quiet xray.service; then
    systemctl start xray.service || die "config موجود سالم است اما سرویس Xray شروع نشد."
  fi
  systemctl is-active --quiet xray.service || die "سرویس Xray فعال نیست."
  log "Xray از قبل توسط TunnelHub مدیریت می‌شود؛ config و کلیدها بدون تغییر حفظ شدند."
  exit 0
fi

# Resume only a marked, interrupted first installation. A generated config is
# preserved and started; a foreign non-empty config is never replaced.
if [[ -f "$XRAY_CONFIG" ]]; then
  CONFIG_COMPACT="$(tr -d '[:space:]' < "$XRAY_CONFIG")"
  if [[ "$CONFIG_COMPACT" != "{}" ]]; then
    if grep -Fq '"tag": "tunnelhub-vless-reality-raw"' "$XRAY_CONFIG" \
        && grep -Fq '"tag": "tunnelhub-vless-reality-grpc"' "$XRAY_CONFIG"; then
      [[ -x "$XRAY_BIN" && -f "$XRAY_SERVICE_UNIT" ]] \
        || die "config ایجادشده پیدا شد اما باینری یا unit رسمی Xray موجود نیست."
      "$XRAY_BIN" run -test -config "$XRAY_CONFIG" \
        || die "config ایجادشده در اجرای قبلی معتبر نیست؛ آن را تغییر ندادم."
      systemctl enable xray.service >/dev/null
      systemctl restart xray.service || die "راه‌اندازی مجدد config ایجادشده ناموفق بود."
      systemctl is-active --quiet xray.service || die "سرویس Xray فعال نشد."
      write_marker ready
      log "نصب نیمه‌تمام بازیابی شد؛ config قبلیِ ایجادشده حفظ شد."
      exit 0
    fi
    die "marker نصب نیمه‌تمام است اما config خالی یا config شناخته‌شدهٔ TunnelHub نیست؛ برای جلوگیری از overwrite متوقف شد."
  fi
fi

[[ -t 0 ]] || die "برای ساخت config باید نصب‌کننده را در ترمینال تعاملی اجرا کنید تا دامنهٔ REALITY target/SNI پرسیده شود."
printf '%s\n' "REALITY درخواست‌های تأییدنشده را به target می‌فرستد؛ از دامنه‌ای مجاز و مناسب استفاده کنید. انتخاب یک CDN یا دامنهٔ خود سرور می‌تواند خطر سوءاستفاده یا حلقهٔ اتصال ایجاد کند."
read -r -p "دامنهٔ REALITY target/SNI (فقط hostname، بدون https و مسیر): " TARGET_DOMAIN
read -r -p "پورت VLESS+REALITY TCP/RAW [443]: " TCP_PORT
read -r -p "پورت VLESS+REALITY gRPC [8443]: " GRPC_PORT
TCP_PORT="${TCP_PORT:-443}"
GRPC_PORT="${GRPC_PORT:-8443}"

python3 - "$TARGET_DOMAIN" "$TCP_PORT" "$GRPC_PORT" <<'PY'
import ipaddress
import re
import socket
import sys

host, raw_tcp, raw_grpc = sys.argv[1:]
if not host or host != host.strip() or any(c in host for c in '/:@?#[]'):
    raise SystemExit('دامنه باید hostname تنها باشد؛ scheme، مسیر، پورت و IP پذیرفته نیست.')
try:
    ascii_host = host.rstrip('.').encode('idna').decode('ascii').lower()
    ipaddress.ip_address(ascii_host)
except ValueError:
    pass
except UnicodeError as exc:
    raise SystemExit(f'دامنهٔ IDN معتبر نیست: {exc}')
else:
    raise SystemExit('REALITY target باید hostname باشد، نه IP literal.')
if len(ascii_host) > 253 or not re.fullmatch(r'(?=.{1,253}$)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)(?:\.(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?))*', ascii_host):
    raise SystemExit('قالب hostname معتبر نیست.')
ports = []
for label, value in [('TCP/RAW', raw_tcp), ('gRPC', raw_grpc)]:
    if not value.isascii() or not value.isdecimal():
        raise SystemExit(f'پورت {label} باید عددی باشد.')
    port = int(value, 10)
    if not 1 <= port <= 65535:
        raise SystemExit(f'پورت {label} باید بین 1 و 65535 باشد.')
    ports.append(port)
if ports[0] == ports[1]:
    raise SystemExit('پورت‌های TCP/RAW و gRPC باید متفاوت باشند.')
try:
    resolved = socket.getaddrinfo(ascii_host, 443, type=socket.SOCK_STREAM)
except OSError as exc:
    raise SystemExit(f'دامنه resolve نمی‌شود؛ DNS و دسترسی اینترنت را بررسی کنید: {exc}')
addresses = {ipaddress.ip_address(item[4][0].split('%', 1)[0]) for item in resolved}
if not addresses or any(not address.is_global for address in addresses):
    raise SystemExit('REALITY target باید فقط به نشانی‌های عمومی DNS resolve شود؛ دامنه‌های localhost/private پذیرفته نیستند.')
for port in ports:
    sock = None
    try:
        sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        sock.bind(('0.0.0.0', port))
    except OSError as exc:
        raise SystemExit(f'پورت {port} روی 0.0.0.0 آزاد نیست یا قابل bind نیست: {exc}')
    finally:
        if sock is not None:
            sock.close()
print(f'پیش‌بررسی دامنه و پورت‌ها موفق بود: {ascii_host}, {ports[0]}, {ports[1]}')
PY

TARGET_DOMAIN="$(python3 - "$TARGET_DOMAIN" <<'PY'
import sys
print(sys.argv[1].rstrip('.').encode('idna').decode('ascii').lower())
PY
)"

install -d -o root -g root -m 0750 "$MANAGEMENT_DIR"
write_marker installing

WORK_DIR="$(mktemp -d -t tunnelhub-xray.XXXXXX)"
CONFIG_CHANGED=0
INFO_CHANGED=0
READY=0
HAD_PREVIOUS_CONFIG=0
HAD_PREVIOUS_INFO=0
if [[ -f "$XRAY_CONFIG" ]]; then
  cp -a -- "$XRAY_CONFIG" "$WORK_DIR/config.previous"
  HAD_PREVIOUS_CONFIG=1
fi
if [[ -f "$CLIENT_INFO" ]]; then
  cp -a -- "$CLIENT_INFO" "$WORK_DIR/client-info.previous"
  HAD_PREVIOUS_INFO=1
fi

cleanup() {
  local status=$?
  trap - EXIT
  if [[ "$READY" -ne 1 ]]; then
    if [[ "$CONFIG_CHANGED" -eq 1 ]]; then
      if [[ "$HAD_PREVIOUS_CONFIG" -eq 1 ]]; then
        cp -a -- "$WORK_DIR/config.previous" "$XRAY_CONFIG" || true
      else
        rm -f -- "$XRAY_CONFIG"
      fi
    fi
    if [[ "$INFO_CHANGED" -eq 1 ]]; then
      if [[ "$HAD_PREVIOUS_INFO" -eq 1 ]]; then
        cp -a -- "$WORK_DIR/client-info.previous" "$CLIENT_INFO" || true
      else
        rm -f -- "$CLIENT_INFO"
      fi
    fi
    # This trap is active only after the management marker is written as
    # "installing". Never leave a partially installed first-run service enabled.
    systemctl stop xray.service >/dev/null 2>&1 || true
    systemctl disable xray.service >/dev/null 2>&1 || true
  fi
  rm -rf -- "$WORK_DIR"
  exit "$status"
}
trap cleanup EXIT

if [[ ! -x "$XRAY_BIN" || ! -f "$XRAY_SERVICE_UNIT" ]]; then
  log "دریافت installer رسمی Xray از commit ثابت و بررسی SHA-256..."
  curl --fail --silent --show-error --location --retry 3 --max-time 180 \
    "https://raw.githubusercontent.com/XTLS/Xray-install/${XRAY_INSTALL_COMMIT}/install-release.sh" \
    -o "${WORK_DIR}/install-release.sh" \
    || die "دریافت installer رسمی Xray ناموفق بود؛ اینترنت سرور را بررسی کنید."
  printf '%s  %s\n' "$XRAY_INSTALL_SHA256" "${WORK_DIR}/install-release.sh" \
    | sha256sum --check --status \
    || die "SHA-256 installer رسمی Xray مطابقت ندارد؛ اجرا متوقف شد."
  log "نصب Xray ${XRAY_VERSION} با installer رسمی؛ این مرحله به اینترنت نیاز دارد."
  bash "${WORK_DIR}/install-release.sh" install --version "$XRAY_VERSION" --without-logfiles \
    || die "installer رسمی Xray موفق نشد؛ برای جزئیات خروجی بالا را ببینید."
fi

[[ -x "$XRAY_BIN" ]] || die "installer رسمی فایل باینری Xray را نصب نکرد."
[[ -f "$XRAY_SERVICE_UNIT" ]] || die "installer رسمی unit سرویس xray.service را نساخت."
getent group xray >/dev/null 2>&1 || die "گروه سیستمی xray پس از نصب رسمی پیدا نشد."
install -d -o root -g xray -m 0750 "$XRAY_CONFIG_DIR"
chown root:xray "$XRAY_CONFIG_DIR"
chmod 0750 "$XRAY_CONFIG_DIR"

if [[ -f "$XRAY_CONFIG" ]]; then
  CONFIG_COMPACT="$(tr -d '[:space:]' < "$XRAY_CONFIG")"
  [[ "$CONFIG_COMPACT" == "{}" ]] \
    || die "config Xray پس از نصب، خالی نیست؛ برای جلوگیری از overwrite متوقف شد."
fi

TMP_CONFIG="${WORK_DIR}/config.json"
TMP_INFO="${WORK_DIR}/xray-client-info.txt"
XRAY_BIN="$XRAY_BIN" TARGET_DOMAIN="$TARGET_DOMAIN" TCP_PORT="$TCP_PORT" \
  GRPC_PORT="$GRPC_PORT" TMP_CONFIG="$TMP_CONFIG" TMP_INFO="$TMP_INFO" \
  python3 - <<'PY'
import json
import os
import re
import secrets
import subprocess

xray = os.environ['XRAY_BIN']
target = os.environ['TARGET_DOMAIN']
tcp_port = int(os.environ['TCP_PORT'])
grpc_port = int(os.environ['GRPC_PORT'])

def make_keypair():
    result = subprocess.run([xray, 'x25519'], check=True, capture_output=True, text=True)
    private = re.search(r'^PrivateKey:\s*(\S+)', result.stdout, re.MULTILINE)
    public = re.search(r'^Password \(PublicKey\):\s*(\S+)', result.stdout, re.MULTILINE)
    if private is None or public is None:
        raise SystemExit('قالب خروجی xray x25519 ناشناخته است؛ هیچ کلیدی چاپ یا ذخیره نشد.')
    return private.group(1), public.group(1)

raw_private, raw_public = make_keypair()
grpc_private, grpc_public = make_keypair()
raw_short = secrets.token_hex(8)
grpc_short = secrets.token_hex(8)
grpc_service = 'thub-' + secrets.token_hex(8)

def inbound(tag, port, method, private, short_id, service_name=None):
    stream = {
        'method': method,
        'security': 'reality',
        'realitySettings': {
            'show': False,
            'target': f'{target}:443',
            'serverNames': [target],
            'privateKey': private,
            'shortIds': [short_id],
        },
    }
    if service_name is not None:
        stream['grpcSettings'] = {'serviceName': service_name}
    return {
        'tag': tag,
        'listen': '0.0.0.0',
        'port': port,
        'protocol': 'vless',
        'settings': {'users': [], 'decryption': 'none'},
        'streamSettings': stream,
    }

config = {
    'log': {'loglevel': 'warning'},
    'inbounds': [
        inbound('tunnelhub-vless-reality-raw', tcp_port, 'raw', raw_private, raw_short),
        inbound('tunnelhub-vless-reality-grpc', grpc_port, 'grpc', grpc_private, grpc_short, grpc_service),
    ],
    'outbounds': [{'tag': 'direct', 'protocol': 'freedom'}],
}
with open(os.environ['TMP_CONFIG'], 'w', encoding='utf-8') as stream:
    json.dump(config, stream, ensure_ascii=False, indent=2)
    stream.write('\n')
os.chmod(os.environ['TMP_CONFIG'], 0o600)

info = f'''TunnelHub — اطلاعات عمومی اتصال Xray (برای تکمیل دستی client)

وضعیت: هیچ کاربری ساخته نشده است؛ آرایهٔ users در هر دو inbound خالی است.
آدرس این سرور: جایگزین کنید با IP یا دامنهٔ عمومی همین سرور.
REALITY target/SNI: {target}

VLESS + REALITY + TCP/RAW
پورت: {tcp_port}
Transport method: raw
Client serverName: {target}
Client password (REALITY public key): {raw_public}
Client shortId: {raw_short}

VLESS + REALITY + gRPC
پورت: {grpc_port}
Transport method: grpc
Client serverName: {target}
Client password (REALITY public key): {grpc_public}
Client shortId: {grpc_short}
Client serviceName: {grpc_service}

برای استفاده باید UUID را جداگانه و دستی به users در config اضافه کنید؛ پنل TunnelHub کاربران را با Xray همگام نمی‌کند.
این فایل هیچ private key سرور یا UUID کاربر ندارد.
'''
with open(os.environ['TMP_INFO'], 'w', encoding='utf-8') as stream:
    stream.write(info)
os.chmod(os.environ['TMP_INFO'], 0o600)
PY

log "اعتبارسنجی config تولیدشده با باینری واقعی Xray..."
"$XRAY_BIN" run -test -config "$TMP_CONFIG"

install -o root -g xray -m 0640 "$TMP_CONFIG" "${XRAY_CONFIG}.new.$$"
mv -f -- "${XRAY_CONFIG}.new.$$" "$XRAY_CONFIG"
CONFIG_CHANGED=1
install -o root -g root -m 0600 "$TMP_INFO" "${CLIENT_INFO}.new.$$"
mv -f -- "${CLIENT_INFO}.new.$$" "$CLIENT_INFO"
INFO_CHANGED=1

systemctl enable xray.service >/dev/null
if systemctl is-active --quiet xray.service; then
  systemctl restart xray.service || die "Xray نتوانست config جدید را بارگذاری کند؛ rollback خودکار انجام می‌شود."
else
  systemctl start xray.service || die "Xray نتوانست شروع شود؛ rollback خودکار انجام می‌شود."
fi
systemctl is-active --quiet xray.service || die "سرویس Xray فعال نشد؛ rollback خودکار انجام می‌شود."
write_marker ready
READY=1

log "دو inbound REALITY فعال شدند: TCP/RAW روی ${TCP_PORT} و gRPC روی ${GRPC_PORT}."
log "فهرست users هر دو inbound خالی است؛ هیچ کاربر پنل به Xray منتقل نشده است."
log "اطلاعات عمومی client (بدون private key و UUID) فقط root می‌تواند بخواند: sudo cat ${CLIENT_INFO}"
log "هیچ قانون firewall یا پورت مدیریتی تغییر نکرده است؛ در صورت نیاز firewall را جداگانه تنظیم کنید."
log "هشدار: نسخهٔ نصب‌شده، gRPC را deprecated/non-recommended اعلام می‌کند؛ پورت REALITY غیر از 443 نیز هشدار upstream می‌گیرد."
