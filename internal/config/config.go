package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// Config holds all persistent OpenGon settings.
type Config struct {
	RootDir          string `json:"rootDir"`
	WWWDir           string `json:"wwwDir"`
	DomainSuffix     string `json:"domainSuffix"`
	AutoVirtualHosts bool   `json:"autoVirtualHosts"`
	SSLEnabled       bool   `json:"sslEnabled"`
	WebServer        string `json:"webServer"` // "php-server", "nginx", "apache"
	HTTPPort         int    `json:"httpPort"`
	HTTPSPort        int    `json:"httpsPort"`
	MySQLPort        int    `json:"mysqlPort"`
	PostgresPort     int    `json:"postgresPort"`
	MongoPort        int    `json:"mongoPort"`
	RedisPort        int    `json:"redisPort"`
	MailpitPort      int    `json:"mailpitPort"`
	ActivePHP        string `json:"activePHP"`
	ActiveNode       string `json:"activeNode"`
	IsolatedMode     bool   `json:"isolatedMode"`
	StartMinimized   bool   `json:"startMinimized"`
	AutoStartAll     bool   `json:"autoStartAll"`
	Theme            string `json:"theme"` // "dark", "light"
}

// Manager manages loading and saving Config safely.
type Manager struct {
	mu       sync.RWMutex
	cfg      Config
	filePath string
}

// DefaultRootDir returns the default portable root directory for OpenGon (C:\opengon on Windows, ~/opengon on Linux).
func DefaultRootDir() string {
	if runtime.GOOS == "windows" {
		return `C:\opengon`
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", "opengon")
	}
	return filepath.Join(home, "opengon")
}

// DefaultConfig returns sensible cross-platform defaults.
func DefaultConfig() Config {
	root := DefaultRootDir()
	return Config{
		RootDir:          root,
		WWWDir:           filepath.Join(root, "www"),
		DomainSuffix:     ".test",
		AutoVirtualHosts: true,
		SSLEnabled:       false,
		WebServer:        "nginx",
		HTTPPort:         80,
		HTTPSPort:        443,
		MySQLPort:        3306,
		PostgresPort:     5432,
		MongoPort:        27017,
		RedisPort:        6379,
		MailpitPort:      8025,
		StartMinimized:   false,
		AutoStartAll:     false,
		Theme:            "dark",
	}
}

// NewManager initializes the config manager, creating directories and defaults if needed.
func NewManager() (*Manager, error) {
	def := DefaultConfig()
	cfgDir := filepath.Join(def.RootDir, "usr")
	cfgPath := filepath.Join(cfgDir, "opengon.json")

	m := &Manager{
		cfg:      def,
		filePath: cfgPath,
	}

	if err := m.Load(); err != nil && !os.IsNotExist(err) {
		return nil, err
	}

	if err := m.EnsureDirs(); err != nil {
		return nil, err
	}

	// Save initial config if not yet written
	if _, err := os.Stat(m.filePath); os.IsNotExist(err) {
		_ = m.Save(m.cfg)
	}

	return m, nil
}

// EnsureDirs creates the portable folder hierarchy and starter index.php.
func (m *Manager) EnsureDirs() error {
	m.mu.RLock()
	cfg := m.cfg
	m.mu.RUnlock()

	dirs := []string{
		cfg.RootDir,
		cfg.WWWDir,
		filepath.Join(cfg.RootDir, "bin"),
		filepath.Join(cfg.RootDir, "etc", "nginx", "sites-enabled"),
		filepath.Join(cfg.RootDir, "etc", "apache2", "sites-enabled"),
		filepath.Join(cfg.RootDir, "etc", "ssl"),
		filepath.Join(cfg.RootDir, "data", "logs"),
		filepath.Join(cfg.RootDir, "usr"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}

	// Create a friendly default index.php if www/index.php does not exist
	indexPHP := filepath.Join(cfg.WWWDir, "index.php")
	if _, err := os.Stat(indexPHP); os.IsNotExist(err) {
		welcome := `<?php
$phpVersion = phpversion();
$os = PHP_OS_FAMILY;
?>
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>OpenGon — Local Dev Environment</title>
  <style>
    body { font-family: system-ui, -apple-system, sans-serif; background: #0f172a; color: #e2e8f0; display: flex; align-items: center; justify-content: center; min-height: 100vh; margin: 0; }
    .card { background: #1e293b; border: 1px solid #334155; border-radius: 16px; padding: 36px 44px; max-width: 540px; text-align: center; box-shadow: 0 20px 50px rgba(0,0,0,0.4); }
    h1 { margin: 0 0 8px; font-size: 2rem; color: #38bdf8; }
    p { color: #94a3b8; line-height: 1.6; }
    .meta { margin-top: 20px; display: flex; justify-content: center; gap: 12px; flex-wrap: wrap; }
    .pill { background: #0f172a; border: 1px solid #334155; padding: 6px 14px; border-radius: 999px; font-size: 0.85rem; color: #cbd5e1; }
  </style>
</head>
<body>
  <div class="card">
    <h1>OpenGon</h1>
    <p>Free &amp; Open-Source Universal Dev Environment is running!</p>
    <div class="meta">
      <span class="pill">PHP <?= htmlspecialchars($phpVersion) ?></span>
      <span class="pill">OS: <?= htmlspecialchars($os) ?></span>
      <span class="pill"><a href="?info=1" style="color:#38bdf8;text-decoration:none;">phpinfo()</a></span>
    </div>
  </div>
</body>
</html>
<?php if (isset($_GET['info'])) { phpinfo(); } ?>
`
		_ = os.WriteFile(indexPHP, []byte(welcome), 0o644)
	}
	return nil
}

// Get returns a copy of the current configuration.
func (m *Manager) Get() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

// Load reads configuration from disk.
func (m *Manager) Load() error {
	data, err := os.ReadFile(m.filePath)
	if err != nil {
		return err
	}
	// Strip UTF-8 BOM if present
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := json.Unmarshal(data, &m.cfg); err != nil {
		return err
	}
	return nil
}

// Save updates and persists configuration to disk.
func (m *Manager) Save(cfg Config) error {
	m.mu.Lock()
	m.cfg = cfg
	m.mu.Unlock()

	if err := m.EnsureDirs(); err != nil {
		return err
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.filePath, data, 0o644)
}

// LogsDir returns the logs directory path.
func (m *Manager) LogsDir() string {
	return filepath.Join(m.Get().RootDir, "data", "logs")
}

// SSLDir returns the SSL certificates directory path.
func (m *Manager) SSLDir() string {
	return filepath.Join(m.Get().RootDir, "etc", "ssl")
}

// NginxSitesDir returns the nginx sites-enabled directory path.
func (m *Manager) NginxSitesDir() string {
	return filepath.Join(m.Get().RootDir, "etc", "nginx", "sites-enabled")
}

// ApacheSitesDir returns the apache sites-enabled directory path.
func (m *Manager) ApacheSitesDir() string {
	return filepath.Join(m.Get().RootDir, "etc", "apache2", "sites-enabled")
}
