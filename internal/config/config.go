package config

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

//go:embed default_index.php
var defaultIndexPHP string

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
	return NewManagerWithRoot(DefaultRootDir())
}

// NewManagerWithRoot initializes a config manager rooted at a specific directory.
func NewManagerWithRoot(rootDir string) (*Manager, error) {
	def := DefaultConfig()
	def.RootDir = rootDir
	def.WWWDir = filepath.Join(rootDir, "www")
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

	// Create the Swiss Editorial localhost dashboard if www/index.php does not exist
	indexPHP := filepath.Join(cfg.WWWDir, "index.php")
	if _, err := os.Stat(indexPHP); os.IsNotExist(err) {
		_ = os.WriteFile(indexPHP, []byte(defaultIndexPHP), 0o644)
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
