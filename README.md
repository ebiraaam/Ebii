# راهبر (TunnelHub)

پنل مدیریتی فارسی و خودمیزبان برای Ubuntu 22.04 است. این مخزن شامل پنل، نصب‌کنندهٔ Ubuntu و Xray رسمی با دو inbound مجزای VLESS+REALITY برای TCP/RAW و gRPC است.

> **محدودیت مهم:** نصب‌کننده هر دو inbound را با `users: []` می‌سازد. کاربران پنل به Xray همگام نمی‌شوند؛ برای اتصال، مدیر باید UUID را جداگانه و دستی در config Xray اضافه کند. پنل فعلاً SSH تونلی، اعمال سهمیه/انقضا، یا محدودسازی تعداد اتصال واقعی را انجام نمی‌دهد.

## دریافت و نصب روی Ubuntu 22.04

- [دانلود بستهٔ نصب Ubuntu 22.04](https://github.com/ebiraaam/Ebii/releases/download/v0.1.0-test.1/tunnelhub-ubuntu22.04.tar.gz)
- [دانلود checksum بسته](https://github.com/ebiraaam/Ebii/releases/download/v0.1.0-test.1/tunnelhub-ubuntu22.04.tar.gz.sha256)
- [صفحهٔ انتشار آزمایشی و فایل منبع](https://github.com/ebiraaam/Ebii/releases/tag/v0.1.0-test.1)

برای نصب مستقیم از سرور Ubuntu 22.04، این دستورها را اجرا کنید:

```sh
curl -fLO https://github.com/ebiraaam/Ebii/releases/download/v0.1.0-test.1/tunnelhub-ubuntu22.04.tar.gz
curl -fLO https://github.com/ebiraaam/Ebii/releases/download/v0.1.0-test.1/tunnelhub-ubuntu22.04.tar.gz.sha256
sha256sum --check tunnelhub-ubuntu22.04.tar.gz.sha256
tar -xzf tunnelhub-ubuntu22.04.tar.gz
cd tunnelhub
sudo ./deploy/install.sh
```

این بسته برای Ubuntu 22.04 و معماری‌های `amd64` و `arm64` آماده شده است. نصب‌کننده نام دامنهٔ عمومی REALITY target/SNI را از شما می‌پرسد؛ پورت‌های پیش‌فرض TCP/RAW برابر `443` و gRPC برابر `8443` هستند و باید آزاد باشند. نصب‌کننده firewall را تغییر نمی‌دهد یا پورت‌ها را باز نمی‌کند.

## آنچه نصب می‌شود

- پنل مدیریتی که به‌صورت پیش‌فرض فقط روی `127.0.0.1:8080` گوش می‌دهد.
- Xray رسمی `v26.11.9` با دو inbound مستقل VLESS+REALITY، یکی TCP/RAW و دیگری gRPC.
- فایل اطلاعات عمومی client با دسترسی محدود به root؛ private key سرور و UUID کاربر در آن قرار نمی‌گیرد.

برای دسترسی امن به پنل از HTTPS با reverse proxy یا SSH port forwarding استفاده کنید. ثبت کاربر در پنل، کاربر Xray ایجاد نمی‌کند و حذف/غیرفعال‌کردن حساب پنل نیز config Xray را تغییر نمی‌دهد.

> **هشدار transport:** Xray در این نسخه gRPC را deprecated و غیرتوصیه‌شده اعلام می‌کند و XHTTP را پیشنهاد می‌دهد. همچنین REALITY درخواست‌های تأییدنشده را به target می‌فرستد؛ target را با دقت انتخاب کنید. این روش تضمین ناشناس‌ماندن یا دورزدن محدودیت شبکه نمی‌دهد.

این یک انتشار آزمایشی است. مالک پروژه اعلام کرده فایل نصب تست شده و بدون ایراد کار می‌کند؛ آزمون مستقل end-to-end روی سرور مالک در این محیط انجام نشده است.

راهنمای کامل‌تر فارسی در [`README.fa.md`](README.fa.md) و منابع فنی در [`research-notes.md`](research-notes.md) قرار دارند.
