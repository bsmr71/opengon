<p align="center">
  <img src="build/appicon.png" alt="Logo OpenGon" width="84" height="84" />
</p>

<h1 align="center">OpenGon</h1>

<p align="center">
  <strong>Lingkungan Pengembangan Lokal Universal 100% Gratis &amp; Open-Source untuk Windows &amp; Linux</strong><br />
  Ringan, portabel, multi-bahasa pemrograman, dan dibangun dengan Go + Wails.
</p>

<p align="center">
  <a href="README.md">English</a> &middot; <strong>Bahasa Indonesia</strong>
</p>

<p align="center">
  <a href="https://github.com/bsmr71/opengone/releases"><img src="https://img.shields.io/github/v/release/bsmr71/opengone?include_prereleases&style=flat-square&label=release" alt="Rilis" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue?style=flat-square" alt="Lisensi MIT" /></a>
  <img src="https://img.shields.io/badge/platform-Windows%20%7C%20Linux-lightgrey?style=flat-square" alt="Platform" />
  <a href="https://github.com/sponsors/bsmr71"><img src="https://img.shields.io/badge/sponsor-GitHub%20Sponsors-ea4aaa?style=flat-square" alt="GitHub Sponsors" /></a>
</p>

---

**OpenGon** adalah lingkungan pengembangan lokal (local dev environment) yang cepat, modern, dan berlisensi **MIT**, dirancang untuk menghadirkan pengalaman lengkap ala **Laragon Full**—ditambah dukungan reverse proxy multi-bahasa—untuk **Windows** dan **Linux**, gratis selamanya tanpa paywall.

## Fitur Utama

- **Service Orchestrator** — Jalankan, hentikan, dan restart **Nginx** (pool 4 worker PHP-CGI + port FastCGI khusus per proyek), **Apache HTTP** (`.htaccess` & `mod_rewrite`), **PHP Built-in Router**, **MySQL / MariaDB**, **PostgreSQL**, **MongoDB**, **Redis**, **Memcached**, dan **Mailpit** (penangkap email SMTP lokal).
- **Dukungan Multi-Bahasa Universal** — Otomatis mendeteksi proyek **Laravel, WordPress, Next.js, Vite, Node.js, Django, Python, Go, Rust, Ruby, Java, PHP, dan Static**. Aplikasi non-PHP dapat terhubung ke `http://<proyek>.test` melalui `.opengon-proxy` (mendukung WebSocket) dan dijalankan langsung dari tab **Sites**.
- **Versi PHP Per Proyek** — Jalankan versi PHP berbeda secara bersamaan untuk tiap proyek (misal PHP 8.4 untuk Proyek A dan PHP 8.6 untuk Proyek B) dengan pergantian 1 klik serta manajer ekstensi `php.ini` bawaan.
- **Database Studio Bawaan** — Manajer database ala HeidiSQL untuk **MySQL/MariaDB** dan **PostgreSQL** lengkap dengan penyimpanan sesi, penjelajah data, struktur tabel, editor SQL, dan ekspor/impor SQL aman—plus pintasan 1 klik ke **Adminer** dan **HeidiSQL Portable**.
- **Portabel & Mandiri** — Semua file tertata rapi di `C:\opengon` (Windows) atau `~/opengon` (Linux). Baru instal di PC kosong? Gunakan **Install Recommended Stack (1-Klik)** atau **Quick-Add Packages** yang mengambil versi terbaru langsung dari sumber resmi (PHP, Nginx, Apache, MariaDB, PostgreSQL, Node.js, Python, Go, Redis, Composer, Mailpit, phpMyAdmin).
- **Auto VirtualHosts & SSL Pure-Go** — Domain `*.test` otomatis di port `80` tanpa konfigurasi manual, serta **HTTPS lokal 1-klik** menggunakan generator Root CA & sertifikat SAN murni Go (tanpa perlu instal OpenSSL).
- **Dashboard `http://localhost` Swiss Editorial** — Indeks proyek lokal yang bersih dan cepat dengan pencarian keyboard (`/`) serta tema Light/Dark otomatis mengikuti OS.
- **Aplikasi Desktop + CLI Mandiri** — Aplikasi desktop ringan (dilengkapi Windows System Tray & antarmuka EN/ID) beserta `opengon-cli`.

## Unduh & Instalasi

> **Status Saat Ini**: Public Beta (`v1.0.0-beta.1`). Laporan bug dan masukan sangat membantu pengembangan melalui [GitHub Issues](https://github.com/bsmr71/opengone/issues).

Unduh versi terbaru di halaman [GitHub Releases](https://github.com/bsmr71/opengone/releases):

| Platform / Distro | Paket | Cara Instal / Keterangan |
| --- | --- | --- |
| **Windows (x64)** | `opengon-amd64-installer.exe` | Installer standar NSIS |
| **Windows (x64)** | `opengon.exe` + `opengon-cli.exe` | Versi portabel (langsung jalan tanpa instal) |
| **Debian / Ubuntu / Mint / Pop!_OS** | `opengon-linux-amd64.deb` | `sudo apt install ./opengon-linux-amd64.deb` |
| **Fedora / RHEL / Rocky / openSUSE** | `opengon-linux-amd64.rpm` | `sudo dnf install ./opengon-linux-amd64.rpm` |
| **Arch / Manjaro / EndeavourOS** | `opengon-linux-amd64.pkg.tar.zst` | `sudo pacman -U ./opengon-linux-amd64.pkg.tar.zst` |
| **Semua Distro Linux (Universal)** | `opengon-linux-amd64.tar.gz` | `curl -fsSL https://raw.githubusercontent.com/bsmr71/opengone/master/packaging/install.sh \| sh` |

### Langkah Awal Pemakaian
1. Jalankan **OpenGon**.
2. Jika di komputer belum terpasang PHP, Nginx, atau MariaDB, klik **Install Recommended Stack** pada banner di tab Home.
3. Klik **Start All**, lalu buka `http://localhost` (atau buat proyek pertama lewat **+ New App**).

## Struktur Folder Portabel

```text
C:\opengon\ (Windows)  /  ~/opengon/ (Linux)
├── bin\       # Runtime portabel (PHP, Nginx, Apache, MariaDB, Node.js, Redis, Mailpit, ...)
├── www\       # Folder proyek kamu (tiap folder otomatis menjadi <folder>.test)
├── etc\       # Konfigurasi otomatis Nginx, Apache, dan sertifikat SSL Root CA
├── data\      # Direktori data database dan log layanan
└── usr\       # opengon.json, Procfile, db-sessions.json, dan supporter.json
```

## Referensi Cepat CLI

```bash
opengon-cli status                  # Cek status seluruh layanan
opengon-cli sites                   # Lihat daftar situs lokal
opengon-cli create my-app laravel   # Buat proyek baru (laravel, php, html, api, python, go, ...)
opengon-cli php-ext                 # Lihat daftar ekstensi PHP
opengon-cli php-ext enable intl     # Aktifkan ekstensi PHP di php.ini
opengon-cli packages                # Lihat katalog paket portabel
opengon-cli packages install adminer
opengon-cli db create my_app_db     # Buat database MySQL baru
opengon-cli vhost                   # Sinkronkan vhost & file hosts
opengon-cli ssl                     # Buat Root CA & sertifikat SAN lokal
opengon-cli path-add                # Tambahkan runtime aktif ke System PATH
opengon-cli doctor                  # Jalankan diagnostik lingkungan
```

## Build dari Source Code

### Prasyarat
- **Go 1.26+**
- **Node.js 22+**
- **Wails CLI v2** (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- Khusus Linux: `libgtk-3-dev` dan `libwebkit2gtk-4.1-dev`

### Perintah Build
```bash
# Jalankan unit test
go test -count=1 ./...

# Build Aplikasi Desktop (Windows)
wails build

# Build Aplikasi Desktop (Linux)
wails build -tags webkit2_41

# Build CLI Mandiri
go build -o build/bin/opengon-cli ./cmd/opengon-cli
```

## Dukung Pengembangan OpenGon

Seluruh fitur inti OpenGon **100% gratis dan open-source selamanya** di bawah Lisensi MIT. Jika OpenGon membantu pekerjaan kamu sehari-hari, kamu bisa mendukung pengembangannya:

- **GitHub Sponsors (Global)**: [github.com/sponsors/bsmr71](https://github.com/sponsors/bsmr71)
- **Tier Donatur**:
  - **Supporter** (Sekali donasi) — Badge resmi `Supporter` di aplikasi OpenGon
  - **Sponsor** (Bulanan) — Badge resmi `Sponsor` + prioritas penanganan issue
  - **Backer** (Perusahaan) — Badge resmi `Backer` + logo di README & catatan rilis

Donatur akan menerima kunci kriptografi (`OG-...`) atau lisensi Lemon Squeezy yang dapat diaktifkan secara offline di menu **Tools → Support OpenGon & Supporter Badge**.

## Lisensi

Lisensi MIT — lihat [LICENSE](LICENSE) untuk detail lengkap.
