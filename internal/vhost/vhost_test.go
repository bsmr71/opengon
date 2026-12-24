package vhost

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opengon/internal/config"
)

func TestVHostDetectionAndGeneration(t *testing.T) {
	tmp := t.TempDir()
	www := filepath.Join(tmp, "www")

	// Create Laravel project structure
	laravelDir := filepath.Join(www, "absensi")
	_ = os.MkdirAll(filepath.Join(laravelDir, "public"), 0o755)
	_ = os.WriteFile(filepath.Join(laravelDir, "artisan"), []byte("#!/usr/bin/env php"), 0o644)

	// Create WordPress project structure
	wpDir := filepath.Join(www, "blog")
	_ = os.MkdirAll(filepath.Join(wpDir, "wp-includes"), 0o755)

	cfg := config.DefaultConfig()
	cfg.RootDir = tmp
	cfg.WWWDir = www
	cfg.HTTPPort = 80
	cfg.AutoVirtualHosts = false

	cfgMgr, err := config.NewManager()
	if err != nil {
		t.Fatal(err)
	}
	// Use isolated temp config manager via Save to temp? Better: test renderers + detectProject directly
	docRoot, fw := detectProject(laravelDir)
	if fw != "Laravel" || !strings.HasSuffix(docRoot, "public") {
		t.Fatalf("expected Laravel with public docRoot, got %s (%s)", fw, docRoot)
	}
	_, fwWP := detectProject(wpDir)
	if fwWP != "WordPress" {
		t.Fatalf("expected WordPress, got %s", fwWP)
	}

	site := Site{
		Name:      "absensi",
		Domain:    "absensi.test",
		DocRoot:   docRoot,
		Framework: "Laravel",
	}

	nginxConf := renderNginxVHost(site, cfg)
	if !strings.Contains(nginxConf, "fastcgi_pass php_upstream;") || !strings.Contains(nginxConf, "listen 80;") {
		t.Fatalf("unexpected nginx vhost:\n%s", nginxConf)
	}

	apacheConf := renderApacheVHost(site, cfg)
	if !strings.Contains(apacheConf, "AllowOverride All") || !strings.Contains(apacheConf, "ServerName absensi.test") {
		t.Fatalf("unexpected apache vhost:\n%s", apacheConf)
	}

	_ = cfgMgr
	if got := sanitizeDomain("My Cool App!@#"); got != "my-cool-app" {
		t.Fatalf("sanitizeDomain failed: got %q", got)
	}

	// Verify per-project PHP FastCGI port assignment
	port := SiteFastCGIPort(`C:\laragon\bin\php\php-8.4.6\php.exe`)
	if port < 9100 || port >= 9500 {
		t.Fatalf("expected SiteFastCGIPort in [9100,9500), got %d", port)
	}
	site.PHPBin = `C:\laragon\bin\php\php-8.4.6\php.exe`
	nginxCustom := renderNginxVHost(site, cfg)
	if !strings.Contains(nginxCustom, "fastcgi_pass 127.0.0.1:") {
		t.Fatalf("expected dedicated fastcgi_pass port for custom PHP, got:\n%s", nginxCustom)
	}

	// Verify Universal Reverse Proxy (Node/Python/Go) generates proxy_pass + WebSocket Upgrade
	proxySite := Site{Name: "pyapi", Domain: "pyapi.test", ProxyPort: 8000}
	nginxProxy := renderNginxVHost(proxySite, cfg)
	if !strings.Contains(nginxProxy, "proxy_pass http://127.0.0.1:8000;") || !strings.Contains(nginxProxy, "Upgrade $http_upgrade;") {
		t.Fatalf("expected Nginx reverse proxy with WebSocket support, got:\n%s", nginxProxy)
	}
}
