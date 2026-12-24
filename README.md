# OpenGon — Free & Open-Source Universal Dev Environment

**OpenGon** is a **100% Free & Open-Source (MIT)**, lightweight, cross-platform (**Windows & Linux**) local development environment built with **Go + Wails**, designed to deliver the **Laragon Full** developer experience without paid licenses.

## Features (Laragon Full Parity)
- **Service Orchestrator**: Start, stop, and restart **PHP Built-in Server**, **Nginx**, **Apache**, **MySQL/MariaDB**, **PostgreSQL**, **MongoDB**, **Redis**, and **Mailpit** (Mail Catcher).
- **Multi-Version Runtime Switcher**: Switch active **PHP** and **Node.js** versions in 1 click.
- **PHP Extensions Manager**: Search and toggle `php.ini` extensions with checkboxes + built-in `php.ini` editor.
- **Quick Create App**: Scaffold **Laravel**, **WordPress**, **CodeIgniter 4**, **Symfony**, **Vite**, **PHP**, **Static HTML5**, or **PHP JSON API** projects in seconds.
- **Quick Add Packages**: One-click download & install **Adminer**, **phpMyAdmin**, **Nginx**, and **Mailpit**.
- **Database Tools**: One-click **Database UI** (auto-installs & launches Adminer on `127.0.0.1:8088`) + **Quick Create Database**.
- **Auto VirtualHosts & Pure-Go SSL**: Generates Nginx/Apache vhost configs, syncs `*.test` domains to `hosts`, and generates local Root CA + SAN SSL certs with zero OpenSSL dependency.
- **Procfile Runner**: Edit `usr/Procfile` and manage background dev workers (`queue`, `vite`, etc.).
- **Power Tools**: One-click **Add to System PATH**, **Share Local Site** (`cloudflared`/`ngrok`), **Edit `hosts`**, **Live Logs**, and **CLI (`opengon-cli`)**.

## Build from Source
```bash
# Desktop App (Windows or Linux)
wails build

# Standalone CLI
go build -o build/bin/opengon-cli ./cmd/opengon-cli
```

## CLI Quick Reference
```bash
opengon-cli status
opengon-cli sites
opengon-cli create my-shop laravel
opengon-cli php-ext
opengon-cli php-ext enable intl
opengon-cli packages
opengon-cli packages install adminer
opengon-cli db create my_app_db
opengon-cli path-add
opengon-cli vhost
opengon-cli ssl
opengon-cli doctor
```

## License
MIT License — see [LICENSE](LICENSE).
