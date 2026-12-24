package webserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opengon/internal/config"
)

func TestGenerateNginxAndApacheConfigs(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.RootDir = tmp
	cfg.WWWDir = filepath.Join(tmp, "www")
	cfg.HTTPPort = 80
	_ = os.MkdirAll(cfg.WWWDir, 0o755)

	fakeNginx := filepath.Join(tmp, "bin", "nginx", "nginx.exe")
	nginxConfPath, err := GenerateNginxConfig(cfg, fakeNginx)
	if err != nil {
		t.Fatalf("GenerateNginxConfig failed: %v", err)
	}

	raw, err := os.ReadFile(nginxConfPath)
	if err != nil {
		t.Fatal(err)
	}
	txt := string(raw)
	for _, want := range []string{"upstream php_upstream", "127.0.0.1:9001", "127.0.0.1:9004", "listen 80 default_server;", "client_body_temp_path"} {
		if !strings.Contains(txt, want) {
			t.Fatalf("nginx config missing %q", want)
		}
	}

	// Verify fastcgi_params was auto-created
	if _, err := os.Stat(filepath.Join(tmp, "etc", "nginx", "fastcgi_params")); err != nil {
		t.Fatalf("expected auto-created fastcgi_params: %v", err)
	}

	fakeApache := filepath.Join(tmp, "bin", "apache", "bin", "httpd.exe")
	apacheConfPath, err := GenerateApacheConfig(cfg, fakeApache, "")
	if err != nil {
		t.Fatalf("GenerateApacheConfig failed: %v", err)
	}
	rawA, err := os.ReadFile(apacheConfPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawA), "AllowOverride All") || !strings.Contains(string(rawA), "Listen 80") {
		t.Fatalf("apache config missing expected directives:\n%s", string(rawA))
	}
}
