# یافته‌های پژوهشی برای تصمیم‌های طراحی

یادداشت‌ها بر مبنای بررسی منابع وب، مقاله‌ها، یک پست X و یک ویدئوی چینی تهیه شده‌اند. محتوای شبکه‌های اجتماعی و ادعاهای سازندگان را شاهد مستقل تلقی نکنید.

- پژوهش USENIX Security 2023 دربارهٔ Great Firewall چین، شناسایی غیرفعال برخی ترافیک‌های کاملاً رمزگذاری‌شده را از طریق heuristicهای مربوط به ویژگی‌های بسته و امضای پروتکل بررسی می‌کند و رابطهٔ آن را با active probing توضیح می‌دهد. یافته‌های آن محدود به سناریوها و اندازه‌گیری‌های همان پژوهش است: https://gfw.report/publications/usenixsecurity23/zh/
- گزارش OONI دربارهٔ روسیه، داده‌های اندازه‌گیری‌شده از محدودسازی سایت‌ها، مداخله در TLS و گزارش‌های مسدودسازی برخی پروتکل‌های VPN را گردآوری کرده است: https://ooni.org/ru/post/2024-russia-report/
- پژوهش روسی در «Вопросы кибербезопасности» در 2024 ویژگی‌هایی چون اثرانگشت TLS و توالی/اندازه/زمان‌بندی بسته‌ها را برای تشخیص برخی تونل‌ها می‌سنجد؛ نتیجهٔ آن به نمونهٔ محدود آزمایش‌شده وابسته است: https://cyberrus.info/wp-content/uploads/2024/05/vokib-2024-3-st09-s076-084.pdf
- پژوهش ارائه‌شده در USENIX Security 2022 دربارهٔ اثرانگشت‌گیری OpenVPN از fingerprint غیرفعال و active probing استفاده می‌کند و در مطالعهٔ خود بیش از 85٪ جریان‌ها را شناسایی کرده است؛ عدد، نتیجهٔ همان آزمایش است و نه نرخ عمومی برای همهٔ شبکه‌ها: https://arxiv.org/abs/2403.03998
- مستند رسمی AmneziaWG دربارهٔ تغییر برخی الگوهای WireGuard و نسخهٔ 3.1 است؛ این منبع مستندات پروژه است و ادعای مستقل دربارهٔ دوام در برابر فیلترینگ محسوب نمی‌شود: https://docs.amnezia.org/documentation/amnezia-wg/
- اطلاعیهٔ رسمی سازندهٔ AmneziaWG 3.1 از تغییرات پس از رویدادهای مسدودسازی 2026 و نیاز به نسخهٔ جدید/تنظیمات سرور و کلاینت می‌گوید. این نمونه نشان می‌دهد سازگاری نسخه‌ها باید قبل از فعال‌کردن adapter در محصول بررسی شود: https://amnezia.org/ru/blog/amneziawg-3-1-is-here
- پست بلند روسی در X دربارهٔ VPN و مسدودسازی، حاوی تجربه‌ها و جزئیات فنیِ تأییدنشده است؛ به‌عنوان شاهد مستقل یا مشخصات اجرایی استفاده نشود: https://x.com/kobzevvv/status/2036413681706078696
- ویدئوی چینی در YouTube دربارهٔ DPI/active probing کم‌مخاطب و تبلیغاتی است؛ محتوایش صرفاً توضیح ثانویه محسوب می‌شود: https://www.youtube.com/watch?v=-B6jma2IRJE

نتیجهٔ پیاده‌سازی: ماژول رمزنگاری/تونل از صفر اختراع نمی‌شود؛ نصب‌کننده Xray نگهداری‌شده را با دو inbound REALITY نصب می‌کند، اما فهرست `users` خالی می‌ماند و پنل آن را مدیریت یا sync نمی‌کند. نصب و config واقعی با باینری رسمی در sandbox آزموده شده، ولی روی Ubuntu واقعی کاربر اجرا نشده است. رمزنگاری محتوا به معنی پنهان‌بودن IP یا غیرقابل‌شناسایی بودن traffic metadata نیست.


## منابع برای انتخاب transportهای REALITY در پنل

- مستند رسمی Xray می‌گوید REALITY در نسخهٔ مستندشده با RAW، XHTTP و gRPC استفاده می‌شود؛ در جدول سازگاری، RAW+REALITY و gRPC+REALITY پشتیبانی‌شده‌اند: https://xtls.github.io/en/config/transports/reality.html و https://xtls.github.io/en/config/transport.html
- مستند رسمی RAW می‌گوید این نام جایگزین نام مبهم TCP شده و transport جریان TCP را مستقیم درون پروتکل proxy حمل می‌کند؛ بنابراین برچسب پنل «TCP/RAW» هم واژهٔ رایج کاربر را دارد و هم نام فعلی تنظیم Xray را: https://xtls.github.io/en/config/transports/raw.html
- مستند رسمی gRPC آن را transport مبتنی بر HTTP/2 توصیف می‌کند، خطر active probing را یادآور می‌شود و توصیه می‌کند XHTTP هم بررسی شود. پس رابط gRPC را بدون تضمین پنهان‌کاری نمایش می‌دهد: https://xtls.github.io/en/config/transports/grpc.html
- آزمون نسخهٔ رسمی Xray `v26.11.9` در sandbox، تولید کلید `xray x25519` و config دو inbound VLESS+REALITY با `users: []` و transportهای `raw` و `grpc` را با `xray run -test` تأیید کرد. این آزمون config/runtime-local است و نصب روی Ubuntu سرور کاربر یا کارکرد end-to-end client را ثابت نمی‌کند.


## منابع و آزمون‌های نصب Xray

- README رسمی installer تغییرات permission از 2026-10-18 را مستند می‌کند: سرویس با کاربر اختصاصی `xray` اجرا می‌شود؛ دایرکتوری config با `root:xray` و mode `0750` و JSONها با `root:xray` و mode `0640` هستند. unit رسمی قابلیت bind پورت‌های privileged را هم اعطا می‌کند. گزینهٔ `--without-logfiles` در installer رسمی وجود دارد: https://github.com/XTLS/Xray-install/blob/main/README.md
- برای نصب، اسکریپت رسمی `install-release.sh` از commit ثابت `9d3ad49a3294d4c1d042f1fb6a16360b4d1befd1` استفاده می‌شود؛ SHA-256 فایل دریافت‌شده در بررسی این پروژه `91fd40e9b6f222b5819f3ba91f0bfb4bb8c4d425a7c0ffe9d8b155d25ed79609` است. منبع commit: https://github.com/XTLS/Xray-install/commit/9d3ad49a3294d4c1d042f1fb6a16360b4d1befd1
- Xray-core release رسمی `v26.11.9` در باینری Linux/arm64 اجرا شد. دستور `xray x25519` در این نسخه `PrivateKey` و `Password (PublicKey)` چاپ می‌کند؛ بخش client در این طرح فقط public key/password را در فایل root-only نگه می‌دارد: https://github.com/XTLS/Xray-core/releases/tag/v26.11.9
- مستند VLESS برای inbound از آرایهٔ `settings.users` و مقدار الزامی `decryption: "none"` استفاده می‌کند؛ نام آن `clients` نیست: https://xtls.github.io/en/config/inbounds/vless.html
- schema transport جاری از `streamSettings.method` با مقدار `raw` یا `grpc` استفاده می‌کند؛ مستند سازگاری REALITY را با RAW و gRPC پشتیبانی‌شده نشان می‌دهد. RAW نام جایگزین TCP سابق است: https://xtls.github.io/en/config/transport.html و https://xtls.github.io/en/config/transports/raw.html
- REALITY server به `target`, `serverNames`, `privateKey` و `shortIds` نیاز دارد. مستند رسمی تصریح می‌کند که ترافیک احرازنشده مستقیم به target فرستاده می‌شود و targetهایی مانند CDN می‌توانند سرور را به forwarder قابل‌سوءاستفاده تبدیل کنند. fallback rate limit هم به‌عنوان fingerprint نامطلوب توصیف شده، بنابراین در config پیش‌فرض اضافه نشده است: https://xtls.github.io/en/config/transports/reality.html
- مستند رسمی gRPC آن را مبتنی بر HTTP/2 معرفی می‌کند، خطر active probing را گوشزد می‌کند و مهاجرت به XHTTP را توصیه می‌کند. باینری `v26.11.9` در `xray run -test` نیز gRPC را deprecated/non-recommended اعلام کرد و روی پورت REALITY غیر از 443 هشدار چاپ کرد؛ با این حال پورت 8443 به‌دلیل درخواست دو inbound مجزا به‌عنوان پیش‌فرض نگه داشته شده است: https://xtls.github.io/en/config/transports/grpc.html

مرز آزمون: config واقعی با دو VLESS inbound، کلیدهای جدا، `users: []`، `method: raw/grpc` و security=`reality` توسط باینری رسمی arm64 و `xray run -test` با پیام `Configuration OK` پذیرفته شد. این کار نصب روی Ubuntu سرور کاربر، دسترسی firewall، سازگاری client ثالث یا انتقال end-to-end را تأیید نمی‌کند.
