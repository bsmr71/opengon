package vhost

import (
	"fmt"
	"hash/fnv"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"opengon/internal/cmdutil"
	"opengon/internal/config"
)

const hostsMarker = "# OpenGon Magic!"

// Site represents a local project discovered in www/.
type Site struct {
	Name       string `json:"name"`
	Domain     string `json:"domain"`
	URL        string `json:"url"`
	Path       string `json:"path"`
	DocRoot    string `json:"docRoot"`
	Framework  string `json:"framework"` // "Laravel", "WordPress", "Next.js", "Vite", "Node.js", "Python", "Go", "Rust", "Ruby", "Java", "PHP", "Static"
	HasSSL     bool   `json:"hasSSL"`
	PHPBin     string `json:"phpBin"`     // Optional per-project PHP binary override (.opengon-php)
	ProxyPort  int    `json:"proxyPort"`  // Optional reverse proxy target port (.opengon-proxy) for Node/Python/Go/etc.
	DevCommand string `json:"devCommand"` // Auto-detected dev server command (e.g. "npm run dev", "go run .")
	DevRunning bool   `json:"devRunning"` // Populated at runtime by App
	HasEnv     bool   `json:"hasEnv"`
}

// SyncResult reports the outcome of syncing VirtualHosts and hosts entries.
type SyncResult struct {
	SitesCount   int      `json:"sitesCount"`
	NginxWritten int      `json:"nginxWritten"`
	ApacheWritten int     `json:"apacheWritten"`
	HostsUpdated bool     `json:"hostsUpdated"`
	HostsMessage string   `json:"hostsMessage"`
	Warnings     []string `json:"warnings,omitempty"`
}

// Manager manages automatic virtual host discovery, generation, and hosts syncing.
type Manager struct {
	cfgMgr *config.Manager
}

// NewManager creates a new vhost manager.
func NewManager(cfgMgr *config.Manager) *Manager {
	return &Manager{cfgMgr: cfgMgr}
}

// ListSites scans the www directory and returns all discovered project sites.
func (m *Manager) ListSites() ([]Site, error) {
	cfg := m.cfgMgr.Get()
	entries, err := os.ReadDir(cfg.WWWDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Site{}, nil
		}
		return nil, err
	}

	suffix := cfg.DomainSuffix
	if suffix == "" {
		suffix = ".test"
	}
	if !strings.HasPrefix(suffix, ".") {
		suffix = "." + suffix
	}

	scheme := "http"
	portSuffix := ""
	if cfg.SSLEnabled {
		scheme = "https"
		if cfg.HTTPSPort != 443 && cfg.HTTPSPort != 0 {
			portSuffix = fmt.Sprintf(":%d", cfg.HTTPSPort)
		}
	} else if cfg.HTTPPort != 80 && cfg.HTTPPort != 0 {
		portSuffix = fmt.Sprintf(":%d", cfg.HTTPPort)
	}

	sites := make([]Site, 0)
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		name := entry.Name()
		fullPath := filepath.Join(cfg.WWWDir, name)
		docRoot, framework := detectProject(fullPath)
		domain := strings.ToLower(sanitizeDomain(name)) + suffix
		url := fmt.Sprintf("%s://%s%s", scheme, domain, portSuffix)

		phpBin := ""
		if raw, err := os.ReadFile(filepath.Join(fullPath, ".opengon-php")); err == nil {
			phpBin = strings.TrimSpace(string(raw))
		}
		proxyPort := 0
		if raw, err := os.ReadFile(filepath.Join(fullPath, ".opengon-proxy")); err == nil {
			fmt.Sscanf(strings.TrimSpace(string(raw)), "%d", &proxyPort)
		}

		sites = append(sites, Site{
			Name:       name,
			Domain:     domain,
			URL:        url,
			Path:       fullPath,
			DocRoot:    docRoot,
			Framework:  framework,
			HasSSL:     cfg.SSLEnabled,
			PHPBin:     phpBin,
			ProxyPort:  proxyPort,
			DevCommand: detectDevCommand(fullPath, framework, proxyPort),
			HasEnv:     fileExists(filepath.Join(fullPath, ".env")),
		})
	}

	sort.Slice(sites, func(i, j int) bool {
		return strings.ToLower(sites[i].Name) < strings.ToLower(sites[j].Name)
	})

	return sites, nil
}

// SetSitePHP saves (or clears) a per-project PHP binary override in <project>/.opengon-php.
func (m *Manager) SetSitePHP(siteName, phpBin string) error {
	cfg := m.cfgMgr.Get()
	overridePath := filepath.Join(cfg.WWWDir, siteName, ".opengon-php")
	if strings.TrimSpace(phpBin) == "" {
		_ = os.Remove(overridePath)
		return nil
	}
	return os.WriteFile(overridePath, []byte(strings.TrimSpace(phpBin)+"\n"), 0o644)
}

// SetSiteProxyPort saves (or clears) a reverse proxy port in <project>/.opengon-proxy for Node/Python/Go/Ruby/Java apps.
func (m *Manager) SetSiteProxyPort(siteName string, port int) error {
	cfg := m.cfgMgr.Get()
	proxyPath := filepath.Join(cfg.WWWDir, siteName, ".opengon-proxy")
	if port <= 0 || port > 65535 {
		_ = os.Remove(proxyPath)
		return nil
	}
	return os.WriteFile(proxyPath, []byte(fmt.Sprintf("%d\n", port)), 0o644)
}

// CreateQuickSite scaffolds a new local project in www/<name>.
func (m *Manager) CreateQuickSite(name, template string) (Site, error) {
	clean := sanitizeDomain(name)
	if clean == "" {
		return Site{}, fmt.Errorf("invalid project name")
	}

	cfg := m.cfgMgr.Get()
	projectDir := filepath.Join(cfg.WWWDir, clean)
	if _, err := os.Stat(projectDir); err == nil {
		return Site{}, fmt.Errorf("project %q already exists", clean)
	}

	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		return Site{}, err
	}

	switch template {
	case "html":
		content := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <title>%s — OpenGon</title>
  <style>body{font-family:system-ui,sans-serif;background:#0f172a;color:#f8fafc;display:grid;place-items:center;min-height:100vh;margin:0}h1{color:#38bdf8}</style>
</head>
<body>
  <div><h1>%s</h1><p>Static HTML site created with OpenGon.</p></div>
</body>
</html>
`, clean, clean)
		if err := os.WriteFile(filepath.Join(projectDir, "index.html"), []byte(content), 0o644); err != nil {
			return Site{}, err
		}
	case "python":
		content := fmt.Sprintf(`from http.server import HTTPServer, BaseHTTPRequestHandler
import json

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        body = json.dumps({"app": %q, "language": "Python", "powered_by": "OpenGon"}, indent=2)
        self.wfile.write(body.encode())

if __name__ == "__main__":
    print("Running %s on http://127.0.0.1:8000")
    HTTPServer(("127.0.0.1", 8000), Handler).serve_forever()
`, clean, clean)
		if err := os.WriteFile(filepath.Join(projectDir, "app.py"), []byte(content), 0o644); err != nil {
			return Site{}, err
		}
		_ = os.WriteFile(filepath.Join(projectDir, ".opengon-proxy"), []byte("8000\n"), 0o644)
	case "go":
		mod := fmt.Sprintf("module %s\n\ngo 1.22\n", clean)
		mainGo := fmt.Sprintf(`package main

import (
	"fmt"
	"net/http"
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, "<h1>%s</h1><p>Go web server running via OpenGon Reverse Proxy!</p>")
	})
	fmt.Println("Listening on http://127.0.0.1:8080")
	http.ListenAndServe("127.0.0.1:8080", nil)
}
`, clean)
		if err := os.WriteFile(filepath.Join(projectDir, "go.mod"), []byte(mod), 0o644); err != nil {
			return Site{}, err
		}
		if err := os.WriteFile(filepath.Join(projectDir, "main.go"), []byte(mainGo), 0o644); err != nil {
			return Site{}, err
		}
		_ = os.WriteFile(filepath.Join(projectDir, ".opengon-proxy"), []byte("8080\n"), 0o644)
	case "api":
		content := fmt.Sprintf(`<?php
header('Content-Type: application/json');
echo json_encode([
    'app' => %q,
    'status' => 'ok',
    'powered_by' => 'OpenGon',
    'php' => phpversion(),
    'time' => date(DATE_ATOM),
], JSON_PRETTY_PRINT);
`, clean)
		if err := os.WriteFile(filepath.Join(projectDir, "index.php"), []byte(content), 0o644); err != nil {
			return Site{}, err
		}
	default: // "php"
		content := fmt.Sprintf(`<?php
$app = %q;
?>
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <title><?= htmlspecialchars($app) ?> — OpenGon</title>
  <style>body{font-family:system-ui,sans-serif;background:#0f172a;color:#e2e8f0;display:grid;place-items:center;min-height:100vh;margin:0}.box{background:#1e293b;padding:32px 40px;border-radius:14px;border:1px solid #334155;text-align:center}h1{color:#38bdf8;margin-top:0}</style>
</head>
<body>
  <div class="box">
    <h1><?= htmlspecialchars($app) ?></h1>
    <p>PHP <?= phpversion() ?> project created with OpenGon.</p>
  </div>
</body>
</html>
`, clean)
		if err := os.WriteFile(filepath.Join(projectDir, "index.php"), []byte(content), 0o644); err != nil {
			return Site{}, err
		}
	}

	sites, _ := m.ListSites()
	for _, s := range sites {
		if s.Name == clean {
			return s, nil
		}
	}
	return Site{Name: clean, Path: projectDir, DocRoot: projectDir}, nil
}

// SyncConfigsOnly generates Nginx & Apache vhost config files without touching the OS hosts file (never triggers UAC).
func (m *Manager) SyncConfigsOnly() (SyncResult, error) {
	sites, err := m.ListSites()
	if err != nil {
		return SyncResult{}, err
	}

	cfg := m.cfgMgr.Get()
	res := SyncResult{SitesCount: len(sites)}

	nginxDir := m.cfgMgr.NginxSitesDir()
	apacheDir := m.cfgMgr.ApacheSitesDir()
	_ = os.MkdirAll(nginxDir, 0o755)
	_ = os.MkdirAll(apacheDir, 0o755)

	cleanAutoFiles(nginxDir, "auto.")
	cleanAutoFiles(apacheDir, "auto.")

	for _, s := range sites {
		nginxConf := renderNginxVHost(s, cfg)
		if err := os.WriteFile(filepath.Join(nginxDir, fmt.Sprintf("auto.%s.conf", s.Domain)), []byte(nginxConf), 0o644); err == nil {
			res.NginxWritten++
		}

		apacheConf := renderApacheVHost(s, cfg)
		if err := os.WriteFile(filepath.Join(apacheDir, fmt.Sprintf("auto.%s.conf", s.Domain)), []byte(apacheConf), 0o644); err == nil {
			res.ApacheWritten++
		}
	}
	return res, nil
}

// SyncAll generates Nginx & Apache vhost files and attempts to sync the OS hosts file.
func (m *Manager) SyncAll() (SyncResult, error) {
	res, err := m.SyncConfigsOnly()
	if err != nil {
		return SyncResult{}, err
	}

	sites, _ := m.ListSites()
	cfg := m.cfgMgr.Get()

	if cfg.AutoVirtualHosts {
		if err := syncHostsFile(sites); err != nil {
			res.HostsUpdated = false
			res.HostsMessage = fmt.Sprintf("Hosts file requires elevated privileges (%v)", err)
			res.Warnings = append(res.Warnings, res.HostsMessage)
		} else {
			res.HostsUpdated = true
			res.HostsMessage = fmt.Sprintf("Synced %d domain(s) to system hosts file", len(sites))
		}
	} else {
		res.HostsMessage = "Auto VirtualHosts disabled in settings"
	}

	return res, nil
}

// HostsFilePath returns the OS-specific hosts file path.
func HostsFilePath() string {
	if runtime.GOOS == "windows" {
		return `C:\Windows\System32\drivers\etc\hosts`
	}
	return "/etc/hosts"
}

func syncHostsFile(sites []Site) error {
	hostsPath := HostsFilePath()
	raw, err := os.ReadFile(hostsPath)
	if err != nil {
		return err
	}

	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.Contains(line, hostsMarker) {
			continue
		}
		kept = append(kept, line)
	}

	// Trim trailing empty lines
	for len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
		kept = kept[:len(kept)-1]
	}

	for _, s := range sites {
		kept = append(kept, fmt.Sprintf("127.0.0.1      %s %s", s.Domain, hostsMarker))
	}

	sep := "\n"
	if runtime.GOOS == "windows" {
		sep = "\r\n"
	}
	out := strings.Join(kept, sep) + sep
	// Skip writing (and avoid unnecessary UAC prompt) if hosts file is already up to date
	if string(raw) == out {
		return nil
	}
	return WriteHostsFile(out)
}

// WriteHostsFile writes the OS hosts file, automatically requesting Windows UAC elevation if needed.
func WriteHostsFile(content string) error {
	hostsPath := HostsFilePath()
	if err := os.WriteFile(hostsPath, []byte(content), 0o644); err != nil {
		if runtime.GOOS == "windows" {
			tmpFile, terr := os.CreateTemp("", "opengon-hosts-*.txt")
			if terr != nil {
				return err
			}
			tmpPath := tmpFile.Name()
			_, _ = tmpFile.WriteString(content)
			tmpFile.Close()
			defer os.Remove(tmpPath)

			psScript := fmt.Sprintf(`Copy-Item -Force -Path '%s' -Destination '%s'`, tmpPath, hostsPath)
			cmd := exec.Command("powershell", "-NoProfile", "-Command",
				fmt.Sprintf(`Start-Process powershell -Verb RunAs -WindowStyle Hidden -Wait -ArgumentList '-NoProfile','-Command',"%s"`, psScript))
			cmdutil.HideWindow(cmd)
			if elevErr := cmd.Run(); elevErr == nil {
				return nil
			}
		}
		return err
	}
	return nil
}

func detectProject(dir string) (string, string) {
	publicDir := filepath.Join(dir, "public")
	if fileExists(filepath.Join(dir, "artisan")) && dirExists(publicDir) {
		return publicDir, "Laravel"
	}
	if fileExists(filepath.Join(dir, "wp-config.php")) || dirExists(filepath.Join(dir, "wp-includes")) {
		return dir, "WordPress"
	}
	if fileExists(filepath.Join(dir, "go.mod")) {
		return dir, "Go"
	}
	if fileExists(filepath.Join(dir, "Cargo.toml")) {
		return dir, "Rust"
	}
	if fileExists(filepath.Join(dir, "manage.py")) {
		return dir, "Django"
	}
	if fileExists(filepath.Join(dir, "requirements.txt")) || fileExists(filepath.Join(dir, "pyproject.toml")) || fileExists(filepath.Join(dir, "app.py")) || fileExists(filepath.Join(dir, "main.py")) {
		return dir, "Python"
	}
	if fileExists(filepath.Join(dir, "Gemfile")) {
		return dir, "Ruby"
	}
	if fileExists(filepath.Join(dir, "pom.xml")) || fileExists(filepath.Join(dir, "build.gradle")) {
		return dir, "Java"
	}
	if fileExists(filepath.Join(dir, "package.json")) {
		if fileExists(filepath.Join(dir, "next.config.js")) || fileExists(filepath.Join(dir, "next.config.mjs")) || fileExists(filepath.Join(dir, "next.config.ts")) {
			return dir, "Next.js"
		}
		if fileExists(filepath.Join(dir, "vite.config.js")) || fileExists(filepath.Join(dir, "vite.config.ts")) {
			return dir, "Vite"
		}
		return dir, "Node.js"
	}
	if fileExists(filepath.Join(dir, "index.php")) {
		return dir, "PHP"
	}
	if dirExists(publicDir) {
		return publicDir, "PHP"
	}
	return dir, "Static"
}

func detectDevCommand(dir, framework string, port int) string {
	switch framework {
	case "Next.js", "Vite", "Node.js":
		return "npm run dev"
	case "Django":
		p := port
		if p == 0 {
			p = 8000
		}
		return fmt.Sprintf("python manage.py runserver 127.0.0.1:%d", p)
	case "Python":
		if fileExists(filepath.Join(dir, "app.py")) {
			return "python app.py"
		}
		if fileExists(filepath.Join(dir, "main.py")) {
			return "python main.py"
		}
		return "python -m http.server 8000"
	case "Go":
		return "go run ."
	case "Rust":
		return "cargo run"
	case "Ruby":
		return "bundle exec rails server"
	default:
		return ""
	}
}

// SiteFastCGIPort returns a deterministic local FastCGI port (9100..9499) for a custom per-site PHP binary.
func SiteFastCGIPort(phpBin string) int {
	clean := strings.ToLower(filepath.Clean(strings.TrimSpace(phpBin)))
	if clean == "" || clean == "." {
		return 0
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(clean))
	return 9100 + int(h.Sum32()%400)
}

func renderNginxVHost(s Site, cfg config.Config) string {
	docRoot := filepath.ToSlash(s.DocRoot)
	sslBlock := ""
	if cfg.SSLEnabled {
		certPath := filepath.ToSlash(filepath.Join(cfg.RootDir, "etc", "ssl", "opengon.crt"))
		keyPath := filepath.ToSlash(filepath.Join(cfg.RootDir, "etc", "ssl", "opengon.key"))
		if fileExists(filepath.Join(cfg.RootDir, "etc", "ssl", "opengon.crt")) {
			httpsPort := cfg.HTTPSPort
			if httpsPort == 0 {
				httpsPort = 443
			}
			sslBlock = fmt.Sprintf(`    listen %d ssl;
    ssl_certificate "%s";
    ssl_certificate_key "%s";
`, httpsPort, certPath, keyPath)
		}
	}

	// Universal Reverse Proxy mode for Node.js, Python, Go, Rust, Ruby, Java apps!
	if s.ProxyPort > 0 {
		return fmt.Sprintf(`# Auto-generated by OpenGon (Universal Reverse Proxy -> 127.0.0.1:%d)
server {
    listen %d;
%s    server_name %s *.%s;

    location / {
        proxy_pass http://127.0.0.1:%d;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
`, s.ProxyPort, cfg.HTTPPort, sslBlock, s.Domain, s.Domain, s.ProxyPort)
	}

	fastcgiTarget := "php_upstream"
	if s.PHPBin != "" {
		if p := SiteFastCGIPort(s.PHPBin); p > 0 {
			fastcgiTarget = fmt.Sprintf("127.0.0.1:%d", p)
		}
	}
	return fmt.Sprintf(`# Auto-generated by OpenGon
server {
    listen %d;
%s    server_name %s *.%s;
    root "%s";

    index index.php index.html index.htm;

    location / {
        try_files $uri $uri/ /index.php?$query_string;
    }

    location ~ \.php$ {
        fastcgi_pass %s;
        fastcgi_index index.php;
        fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;
        include fastcgi_params;
    }

    charset utf-8;
}
`, cfg.HTTPPort, sslBlock, s.Domain, s.Domain, docRoot, fastcgiTarget)
}

func renderApacheVHost(s Site, cfg config.Config) string {
	docRoot := filepath.ToSlash(s.DocRoot)
	httpBlock := fmt.Sprintf(`# Auto-generated by OpenGon
<VirtualHost *:%d>
    DocumentRoot "%s"
    ServerName %s
    ServerAlias *.%s
    <Directory "%s">
        AllowOverride All
        Require all granted
    </Directory>
</VirtualHost>
`, cfg.HTTPPort, docRoot, s.Domain, s.Domain, docRoot)

	if cfg.SSLEnabled && fileExists(filepath.Join(cfg.RootDir, "etc", "ssl", "opengon.crt")) {
		httpsPort := cfg.HTTPSPort
		if httpsPort == 0 {
			httpsPort = 443
		}
		certPath := filepath.ToSlash(filepath.Join(cfg.RootDir, "etc", "ssl", "opengon.crt"))
		keyPath := filepath.ToSlash(filepath.Join(cfg.RootDir, "etc", "ssl", "opengon.key"))
		httpBlock += fmt.Sprintf(`
<VirtualHost *:%d>
    DocumentRoot "%s"
    ServerName %s
    ServerAlias *.%s
    SSLEngine on
    SSLCertificateFile "%s"
    SSLCertificateKeyFile "%s"
    <Directory "%s">
        AllowOverride All
        Require all granted
    </Directory>
</VirtualHost>
`, httpsPort, docRoot, s.Domain, s.Domain, certPath, keyPath, docRoot)
	}
	return httpBlock
}

func cleanAutoFiles(dir, prefix string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func sanitizeDomain(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
