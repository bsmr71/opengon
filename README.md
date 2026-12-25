<p align="center">
  <img src="build/appicon.png" alt="OpenGon Logo" width="84" height="84" />
</p>

<h1 align="center">OpenGon</h1>

<p align="center">
  <strong>100% Free &amp; Open-Source Universal Local Development Environment for Windows &amp; Linux</strong><br />
  Lightweight, portable, multi-language, and built with Go + Wails.
</p>

<p align="center">
  <strong>English</strong> &middot; <a href="README.id.md">Bahasa Indonesia</a>
</p>

<p align="center">
  <a href="https://github.com/bsmr71/opengone/releases"><img src="https://img.shields.io/github/v/release/bsmr71/opengone?include_prereleases&style=flat-square&label=release" alt="Release" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue?style=flat-square" alt="MIT License" /></a>
  <img src="https://img.shields.io/badge/platform-Windows%20%7C%20Linux-lightgrey?style=flat-square" alt="Platforms" />
  <a href="https://github.com/sponsors/bsmr71"><img src="https://img.shields.io/badge/sponsor-GitHub%20Sponsors-ea4aaa?style=flat-square" alt="GitHub Sponsors" /></a>
</p>

---

**OpenGon** is a fast, modern, **MIT-licensed** local development environment designed to deliver the complete **Laragon Full** experience—plus native multi-language reverse proxy support—across **Windows** and **Linux**, free forever with zero paid paywalls.

## Highlights

- **Service Orchestrator** — Start, stop, and restart **Nginx** (4-worker PHP-CGI pool + dedicated per-project PHP FastCGI ports), **Apache HTTP** (`.htaccess` & `mod_rewrite`), **PHP Built-in Router**, **MySQL / MariaDB**, **PostgreSQL**, **MongoDB**, **Redis**, **Memcached**, and **Mailpit** (local SMTP mail catcher).
- **Universal Multi-Language Support** — Automatically detects **Laravel, WordPress, Next.js, Vite, Node.js, Django, Python, Go, Rust, Ruby, Java, PHP, and Static** projects. Any non-PHP app can bind to `http://<project>.test` via `.opengon-proxy` (with full WebSocket support) and run directly from the **Sites** tab.
- **Per-Project PHP Versions** — Run different PHP versions simultaneously across projects (e.g. PHP 8.4 for Project A and PHP 8.6 for Project B) with 1-click switching and a built-in `php.ini` extension manager.
- **Built-in Database Studio** — Native HeidiSQL-style manager for **MySQL/MariaDB** and **PostgreSQL** with persistent sessions, data browser, table structure viewer, SQL editor, and safe SQL export/import—plus 1-click **Adminer** and **HeidiSQL Portable**.
- **Portable & Self-Contained** — Lives cleanly inside `C:\opengon` (Windows) or `~/opengon` (Linux). Fresh machine? Use the **1-Click Recommended Stack Installer** or **Quick-Add Packages** with live upstream version fetching (PHP, Nginx, Apache, MariaDB, PostgreSQL, Node.js, Python, Go, Redis, Composer, Mailpit, phpMyAdmin).
- **Auto VirtualHosts & Pure-Go SSL** — Zero-config `*.test` domains on port `80` and 1-click local **HTTPS** powered by a pure-Go Root CA & SAN certificate generator (no OpenSSL required).
- **Swiss Editorial `http://localhost`** — Clean, fast local project index with keyboard filtering (`/`) and Light/Dark OS theme sync.
- **Desktop GUI + Standalone CLI** — Lightweight native desktop app (with Windows System Tray & EN/ID interface) paired with `opengon-cli`.

## Download & Install

> **Current Status**: Public Beta (`v1.0.0-beta.1`). Bug reports and feedback are very welcome via [GitHub Issues](https://github.com/bsmr71/opengone/issues).

Download the latest build from [GitHub Releases](https://github.com/bsmr71/opengone/releases):

| Platform / Distro | Package | Install Command / Notes |
| --- | --- | --- |
| **Windows (x64)** | `opengon-amd64-installer.exe` | Standard NSIS installer |
| **Windows (x64)** | `opengon.exe` + `opengon-cli.exe` | Portable binaries (no install required) |
| **Debian / Ubuntu / Mint / Pop!_OS** | `opengon-linux-amd64.deb` | `sudo apt install ./opengon-linux-amd64.deb` |
| **Fedora / RHEL / Rocky / openSUSE** | `opengon-linux-amd64.rpm` | `sudo dnf install ./opengon-linux-amd64.rpm` |
| **Arch / Manjaro / EndeavourOS** | `opengon-linux-amd64.pkg.tar.zst` | `sudo pacman -U ./opengon-linux-amd64.pkg.tar.zst` |
| **Any Linux Distro (Universal)** | `opengon-linux-amd64.tar.gz` | `curl -fsSL https://raw.githubusercontent.com/bsmr71/opengone/master/packaging/install.sh \| sh` |

### First-Run Setup
1. Launch **OpenGon**.
2. If your machine does not have PHP, Nginx, or MariaDB yet, click **Install Recommended Stack** on the Home banner.
3. Click **Start All** and open `http://localhost` (or create your first app with **+ New App**).

## Portable Directory Layout

```text
C:\opengon\ (Windows)  /  ~/opengon/ (Linux)
├── bin\       # Portable runtimes (PHP, Nginx, Apache, MariaDB, Node.js, Redis, Mailpit, ...)
├── www\       # Your local projects (each folder automatically maps to <folder>.test)
├── etc\       # Auto-generated Nginx, Apache, and SSL Root CA configs
├── data\      # Database data directories and service logs
└── usr\       # opengon.json, Procfile, db-sessions.json, and supporter.json
```

## CLI Quick Reference

```bash
opengon-cli status                  # Show service status
opengon-cli sites                   # List detected local sites
opengon-cli create my-app laravel   # Scaffold a new project (laravel, php, html, api, python, go, ...)
opengon-cli php-ext                 # List PHP extensions
opengon-cli php-ext enable intl     # Enable a PHP extension in php.ini
opengon-cli packages                # List available portable packages
opengon-cli packages install adminer
opengon-cli db create my_app_db     # Create a local MySQL database
opengon-cli vhost                   # Regenerate vhost configs & sync hosts
opengon-cli ssl                     # Generate local Root CA & SAN certificates
opengon-cli path-add                # Add active runtimes to system PATH
opengon-cli doctor                  # Run environment diagnostics
```

## Build from Source

### Prerequisites
- **Go 1.26+**
- **Node.js 22+**
- **Wails CLI v2** (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- On Linux: `libgtk-3-dev` and `libwebkit2gtk-4.1-dev`

### Commands
```bash
# Run unit tests
go test -count=1 ./...

# Build Desktop App (Windows)
wails build

# Build Desktop App (Linux)
wails build -tags webkit2_41

# Build Standalone CLI
go build -o build/bin/opengon-cli ./cmd/opengon-cli
```

## Support OpenGon

OpenGon's core features are **100% free and open-source forever** under the MIT License. If OpenGon saves you time in your daily workflow, consider supporting its development:

- **GitHub Sponsors (Global)**: [github.com/sponsors/bsmr71](https://github.com/sponsors/bsmr71)
- **Supporter Tiers**:
  - **Supporter** (One-time) — Official `Supporter` badge in the OpenGon app
  - **Sponsor** (Monthly) — Official `Sponsor` badge + priority issue triage
  - **Backer** (Company) — Official `Backer` badge + logo in README & release notes

Supporters receive a cryptographic key (`OG-...`) or Lemon Squeezy license key that activates offline inside **Tools → Support OpenGon & Supporter Badge**.

## License

MIT License — see [LICENSE](LICENSE) for details.
