<div dir="rtl" lang="fa">

# پالس

<p align="center"><strong>فارسی</strong> · <a href="README.en.md">English</a></p>

[نصب](#install) · [شروع کار](#start) · [به‌روزرسانی و پشتیبان‌گیری](#maintenance) · [دانلودها](https://github.com/AmiwrM/Pulse/releases/latest)

پالس روی سرور خودتان اجرا می‌شود و وضعیت سایت‌ها، سرورها، DNS، گواهی‌های TLS و کانفیگ‌های پروکسی را در یک داشبورد نشان می‌دهد. برای قطعی و بازگشت سرویس می‌توانید از تلگرام، اعلان مرورگر یا وب‌هوک خبر بگیرید. رابط کاربری فارسی و انگلیسی است.

![داشبورد پالس با شش مانیتور نمونه](docs/dashboard.webp)

<a name="install"></a>

## نصب

### روی VPS

روی Ubuntu 20.04، 22.04 و 24.04 یا Debian 11 و 12 با دسترسی `sudo`:

```bash
curl -fsSL https://github.com/AmiwrM/Pulse/releases/latest/download/install.sh -o /tmp/pulse-install.sh
sudo bash /tmp/pulse-install.sh
```

آدرس پنل در پایان نصب نمایش داده می‌شود. نصب‌کننده می‌تواند برای دامنهٔ شما HTTPS را با Caddy تنظیم کند. اگر از قبل پروکسی معکوس دارید، پس از دانلود، دستور زیر را به‌جای اجرای معمول نصب‌کننده بزنید. پالس روی `127.0.0.1:8080` گوش می‌دهد و نصب‌کننده به Caddy، پورت 443 و فایروال دست نمی‌زند. پروکسی‌تان را به همین آدرس داخلی وصل کنید.

```bash
sudo bash /tmp/pulse-install.sh --behind-proxy https://status.example.com --port 8080 --yes
```

اگر نصب‌کننده حساب مدیر را ساخته، اطلاعات ورود در `/root/pulse-admin-credentials.txt` است. در حالت `--no-admin` کد راه‌اندازی را از `/var/lib/pulse/pulse.db.setup-token` بخوانید و در پنل حساب مدیر بسازید.

### با Docker

[فایل‌های پروژه](https://github.com/AmiwrM/Pulse/archive/refs/heads/main.zip) را دانلود و از حالت فشرده خارج کنید. با Docker Compose، از همان پوشه اجرا کنید:

```bash
docker compose up -d --build --wait
docker compose exec pulse cat /data/pulse.db.setup-token
```

پنل را روی پورت `8080` باز کنید و در اولین اجرا با کد راه‌اندازی حساب مدیر بسازید. داده‌ها در volume به نام `pulse-data` می‌مانند. برای دسترسی از اینترنت از HTTPS استفاده کنید.

<a name="start"></a>

## شروع کار

1. در داشبورد **مانیتور جدید** را بزنید و مقصد و نوع بررسی را مشخص کنید؛ برای یک سایت، با HTTP شروع کنید.
2. در **اعلان‌ها** کانال دلخواه را وصل کنید و یک پیام آزمایشی بفرستید. Web Push روی iPhone پس از افزودن پنل به صفحهٔ اصلی در دسترس است.
3. برای دیدن مصرف CPU، حافظه و دیسک یک VPS، از **سرورها ← افزودن سرور** فرمان نصب ایجنت را بگیرید و روی همان VPS اجرا کنید.

برای سوییچ خودکار DNS می‌توانید Cloudflare را در پنل وصل کنید و برای رکورد `A` یا `AAAA` نشانی پشتیبان تعیین کنید. تست کامل کانفیگ‌های پروکسی به Xray نیاز دارد؛ نصب معمول VPS و Docker آن را فراهم می‌کند.

<a name="maintenance"></a>

## به‌روزرسانی و پشتیبان‌گیری

- **نصب روی VPS:** برای پنل `sudo pulse update` و روی سرورِ ایجنت `sudo pulse-a update` را اجرا کنید. برای دیدن لاگ‌ها از `sudo pulse logs` یا `sudo pulse-a logs` استفاده کنید.
- **Docker:** نسخهٔ جدید پروژه را بگیرید و دوباره `docker compose up -d --build` را اجرا کنید. برای دیدن لاگ‌ها: `docker compose logs -f pulse`.
- **پشتیبان کامل:** سرویس را متوقف کنید و از `/var/lib/pulse` و `/etc/pulse` نسخه بگیرید. در Docker، از volume به نام `pulse-data` و فایل `.env` (در صورت وجود) پشتیبان بگیرید. خروجی JSON پنل شامل همهٔ تاریخچه و تنظیمات محرمانه نیست و جای پشتیبان کامل را نمی‌گیرد.

ارتقای نسخه‌های پیش از `1.11.0` ممکن است به ورود دوباره نیاز داشته باشد. [فایل‌های نصب و یادداشت‌های انتشار](https://github.com/AmiwrM/Pulse/releases/latest) در GitHub در دسترس‌اند. برای گزارش مشکل از [Issues](https://github.com/AmiwrM/Pulse/issues) استفاده کنید.

فونت رابط: [وزیرمتن](https://github.com/rastikerdar/vazirmatn) با [مجوز SIL OFL](web/fonts/OFL.txt).

</div>
