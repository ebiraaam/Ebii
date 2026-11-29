# راهبر — پنل مدیریتی خودمیزبان

راهبر یک پنل وب فارسی برای ثبت دستی کاربران روی Ubuntu 22.04 است. نصب‌کنندهٔ واحد، پنل و سرویس مستقل Xray را راه‌اندازی می‌کند. پنل کاربران Xray را مدیریت یا همگام نمی‌کند.

> **محدودیت مهم:** نصب‌کننده دو inbound واقعی VLESS+REALITY می‌سازد، اما آرایهٔ `users` در هر دو خالی می‌ماند؛ در نتیجه هیچ کاربر VPN از این نصب مجاز نیست تا مدیر، UUID را جداگانه و دستی به config Xray اضافه کند. ثبت کاربر در پنل به Xray منتقل نمی‌شود. پنل حساب SSH تونلی نمی‌سازد و سهمیه، انقضا یا تعداد اتصال هم‌زمان ثبت‌شده در پنل را روی ترافیک اعمال نمی‌کند.
>
> **هشدارهای فنی:** مستند و باینری Xray فعلی gRPC را deprecated و غیرتوصیه‌شده معرفی می‌کنند و مهاجرت به XHTTP را پیشنهاد می‌دهند؛ gRPC همچنین در معرض active probing است. آزمون config نسخهٔ نصب‌شده برای gRPC روی پورت غیر از 443 هشدار می‌دهد. REALITY درخواست‌هایی را که احراز نمی‌شوند به `target` می‌فرستد؛ انتخاب target نامناسب، به‌ویژه یک CDN، می‌تواند سرور را به forwarder قابل‌سوءاستفاده تبدیل کند. دامنهٔ خود سرور را به‌عنوان target انتخاب نکنید، چون ممکن است حلقهٔ اتصال بسازد. این تنظیمات هیچ تضمینی برای ناشناس‌ماندن یا دورزدن انسداد نمی‌دهند.

## ساخت پنل

برای build دستی به Go 1.22 یا جدیدتر نیاز است. معماری سرور را با `uname -m` بررسی کنید؛ برای `x86_64` مقدار `GOARCH=amd64` و برای `aarch64` مقدار `GOARCH=arm64` به‌کار ببرید:

```sh
go mod download
go test ./...
mkdir -p dist
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o dist/tunnelhub ./cmd/panel
```

## اجرای محلی آزمایشی

```sh
DATA_DIR=./data LISTEN_ADDR=127.0.0.1:8080 ./dist/tunnelhub
```

در راه‌اندازی نخست، توکن یک‌بارمصرف در log چاپ می‌شود. آن را محلی بخوانید و در صفحهٔ `/setup` وارد کنید. رمز مدیر باید حداقل ۱۲ نویسه باشد. روی همان رایانه پنل در `http://127.0.0.1:8080` در دسترس است؛ برای دسترسی راه دور از HTTPS یا SSH port forwarding استفاده کنید.

## نصب روی Ubuntu 22.04

بستهٔ کامل release را استخراج کنید و نصب‌کننده را با root اجرا کنید:

```sh
tar -xzf tunnelhub-ubuntu22.04.tar.gz
cd tunnelhub
sudo ./deploy/install.sh
```

در نصب تازه، اسکریپت دامنهٔ REALITY target/SNI را از شما می‌پرسد. فقط hostname وارد کنید؛ scheme، مسیر و پورت را ننویسید. مقدار پیش‌فرض پورت VLESS+REALITY TCP/RAW برابر `443` و پورت gRPC برابر `8443` است. پورت‌ها باید آزاد و متفاوت باشند. برای نصب Xray، سرور باید به اینترنت دسترسی داشته باشد و `curl` و `python3` در دسترس باشند. نصب‌کننده firewall را تغییر نمی‌دهد یا پورت‌ها را باز نمی‌کند؛ پس پس از نصب، در صورت نیاز قواعد firewall و دسترسی شبکه را جداگانه تنظیم کنید.

نصب‌کننده نسخهٔ رسمی Xray `v26.11.9` را با installer رسمی از commit ثابت و SHA-256 بررسی‌شده نصب می‌کند. config تولیدشده پیش از جایگزینی با باینری واقعی Xray و فرمان `xray run -test` آزموده می‌شود. سرویس Xray با کاربر محدود `xray` اجرا می‌شود. فایل خصوصی config در `/usr/local/etc/xray/config.json` با مجوز root و گروه `xray` نگهداری می‌شود.

اگر Xray یا config آن از قبل وجود داشته باشد و marker مدیریت TunnelHub نداشته باشد، نصب‌کننده برای جلوگیری از overwrite متوقف می‌شود. اجرای مجدد پس از نصب موفق، config و کلیدها را بدون تغییر حفظ می‌کند. اگر سرویس در راه‌اندازی config جدید شکست بخورد، config قبلی بازگردانده می‌شود؛ در نصب تازه سرویس ناموفق متوقف و غیرفعال می‌شود تا پس از رفع مشکل دوباره نصب را اجرا کنید.

پس از نصب، وضعیت دو سرویس را بررسی کنید:

```sh
sudo systemctl status xray
sudo systemctl status tunnelhub
sudo journalctl -u xray -n 50 --no-pager
```

پنل فقط روی `127.0.0.1:8080` گوش می‌دهد و firewall یا Caddy را نصب/پیکربندی نمی‌کند. برای نخستین راه‌اندازی پنل، توکن را فقط روی سرور بخوانید:

```sh
sudo cat /var/lib/tunnelhub/bootstrap-token
```

اطلاعات عمومی لازم برای تکمیل دستی client در فایل root-only ذخیره می‌شود:

```sh
sudo cat /etc/tunnelhub/xray-client-info.txt
```

این فایل شامل private key سرور یا UUID کاربر نیست. نصب‌کننده هیچ UUID یا کاربر اولیه‌ای نمی‌سازد. برای اضافه‌کردن کاربر باید config را دستی ویرایش کنید؛ برای نمونه، در بخش `settings.users` inbound موردنظر یک شناسهٔ UUID قرار دهید، سپس config را بررسی و سرویس را restart کنید:

```sh
sudoedit /usr/local/etc/xray/config.json
sudo /usr/local/bin/xray run -test -config /usr/local/etc/xray/config.json
sudo systemctl restart xray
```

پس از آن هم رکوردهای پنل به Xray همگام نمی‌شوند و تغییر یا حذف کاربر در پنل اثری روی Xray ندارد. پیش از ویرایش دستی از config پشتیبان بگیرید.

## دسترسی امن به پنل

برای HTTPS، DNS دامنه را به IP سرور تنظیم و Caddy را جداگانه نصب/پیکربندی کنید. نمونه در `deploy/Caddyfile.example` است. پنل روی loopback باقی می‌ماند و پورت 8080 عمومی نمی‌شود. اگر دامنه ندارید، از رایانهٔ خود SSH port forwarding برقرار کنید:

```sh
ssh -L 8080:127.0.0.1:8080 <admin-user>@<server>
```

سپس `http://127.0.0.1:8080/setup` را باز کنید. کوکی‌ها با `Secure` علامت‌گذاری می‌شوند؛ HTTP غیرمحلی پشتیبانی نمی‌شود.

## داده و امنیت

داده‌های پنل و توکن bootstrap در `/var/lib/tunnelhub` با مجوز محدود ذخیره می‌شوند. کلیدهای خصوصی REALITY فقط در config خواندنی برای کاربر/گروه Xray هستند؛ اطلاعات عمومی client در `/etc/tunnelhub/xray-client-info.txt` فقط برای root خواندنی است. برنامهٔ پنل خودش فرمان سیستمی از ورودی وب اجرا نمی‌کند و دسترسی sudo ندارد.

برای پشتیبان‌گیری از داده‌های پنل، سرویس را موقتاً متوقف کنید تا فایل WAL با پایگاه‌داده هماهنگ باشد:

```sh
sudo systemctl stop tunnelhub
sudo tar -czf tunnelhub-backup.tgz -C /var/lib tunnelhub
sudo systemctl start tunnelhub
```

## ساختار پروژه

- `cmd/panel`: نقطهٔ ورود و تنظیم listener.
- `internal/store`: SQLite، hash رمز مدیر، نشست‌ها و رکوردهای کاربران پنل.
- `internal/web`: handlerها، کنترل ورود/CSRF، قالب‌ها و CSS فارسی.
- `internal/users`: interfaceهای backend پنل؛ adapter مدیریت کاربران Xray غیرفعال است.
- `deploy/install.sh`: نصب پنل و اجرای helper Xray.
- `deploy/install-xray.sh`: نصب Xray رسمی، تولید config دو inbound و نگهداری اطلاعات public client.
- `deploy`: unit سرویس پنل و نمونهٔ reverse proxy.

منابع و hashها در `research-notes.md` ثبت شده‌اند. نصب روی سرور واقعی کاربر در این محیط انجام نمی‌شود.
