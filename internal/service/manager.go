package service

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"opengon/internal/config"
	"opengon/internal/proxy"
	"opengon/internal/vhost"
	"opengon/internal/webserver"
)

// Status represents the runtime state of a service.
type Status string

const (
	StatusRunning      Status = "running"
	StatusStopped      Status = "stopped"
	StatusError        Status = "error"
	StatusNotInstalled Status = "not_installed"
)

// ServiceInfo describes a managed or discovered service.
type ServiceInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"` // "web", "database", "cache", "runtime"
	Version     string `json:"version"`
	BinaryPath  string `json:"binaryPath"`
	Status      Status `json:"status"`
	PID         int    `json:"pid"`
	Port        int    `json:"port"`
	Enabled     bool   `json:"enabled"`
	LastError   string `json:"lastError,omitempty"`
	StartedAt   string `json:"startedAt,omitempty"`
}

// LogEntry represents a single service or system log line.
type LogEntry struct {
	Timestamp string `json:"timestamp"`
	Source    string `json:"source"`
	Level     string `json:"level"` // "info", "warn", "error"
	Message   string `json:"message"`
}

type managedProcess struct {
	cmd    *exec.Cmd
	cancel func()
}

// Manager orchestrates local development services across Windows & Linux.
type Manager struct {
	mu       sync.RWMutex
	cfgMgr   *config.Manager
	router   *proxy.Router
	phpCGIs  []*exec.Cmd
	services map[string]*ServiceInfo
	procs    map[string]*managedProcess
	logs     []LogEntry
	onUpdate func()
	onLog    func(LogEntry)
}

// NewManager creates a new cross-platform service manager.
func NewManager(cfgMgr *config.Manager) *Manager {
	m := &Manager{
		cfgMgr:   cfgMgr,
		services: make(map[string]*ServiceInfo),
		procs:    make(map[string]*managedProcess),
		logs:     make([]LogEntry, 0, 200),
	}
	m.router = proxy.NewRouter(cfgMgr, m.AppendLog)
	m.Discover()
	return m
}

// SetCallbacks registers UI event callbacks.
func (m *Manager) SetCallbacks(onUpdate func(), onLog func(LogEntry)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onUpdate = onUpdate
	m.onLog = onLog
}

// AppendLog adds a log line to the ring buffer and notifies listeners.
func (m *Manager) AppendLog(source, level, msg string) {
	entry := LogEntry{
		Timestamp: time.Now().Format("15:04:05"),
		Source:    source,
		Level:     level,
		Message:   strings.TrimSpace(msg),
	}
	if entry.Message == "" {
		return
	}

	m.mu.Lock()
	m.logs = append(m.logs, entry)
	if len(m.logs) > 300 {
		m.logs = m.logs[len(m.logs)-300:]
	}
	cb := m.onLog
	m.mu.Unlock()

	if cb != nil {
		cb(entry)
	}
}

// GetLogs returns recent log entries.
func (m *Manager) GetLogs() []LogEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]LogEntry, len(m.logs))
	copy(out, m.logs)
	return out
}

// ClearLogs empties the in-memory log buffer.
func (m *Manager) ClearLogs() {
	m.mu.Lock()
	m.logs = m.logs[:0]
	m.mu.Unlock()
}

// Discover scans portable bin/ folders and system PATH for available services.
func (m *Manager) Discover() []ServiceInfo {
	cfg := m.cfgMgr.Get()
	binDir := filepath.Join(cfg.RootDir, "bin")

	defs := []struct {
		id       string
		name     string
		category string
		port     int
		enabled  bool
		binaries []string
		verArgs  []string
	}{
		{
			id:       "php-server",
			name:     "PHP Web Server",
			category: "web",
			port:     cfg.HTTPPort,
			enabled:  true,
			binaries: []string{"php"},
			verArgs:  []string{"-v"},
		},
		{
			id:       "nginx",
			name:     "Nginx",
			category: "web",
			port:     cfg.HTTPPort,
			enabled:  false,
			binaries: []string{"nginx"},
			verArgs:  []string{"-v"},
		},
		{
			id:       "apache",
			name:     "Apache HTTP",
			category: "web",
			port:     cfg.HTTPPort,
			enabled:  false,
			binaries: []string{"httpd", "apache2"},
			verArgs:  []string{"-v"},
		},
		{
			id:       "mysql",
			name:     "MySQL / MariaDB",
			category: "database",
			port:     cfg.MySQLPort,
			enabled:  true,
			binaries: []string{"mariadbd", "mysqld"},
			verArgs:  []string{"--version"},
		},
		{
			id:       "postgres",
			name:     "PostgreSQL",
			category: "database",
			port:     cfg.PostgresPort,
			enabled:  false,
			binaries: []string{"postgres"},
			verArgs:  []string{"--version"},
		},
		{
			id:       "mongodb",
			name:     "MongoDB",
			category: "database",
			port:     cfg.MongoPort,
			enabled:  false,
			binaries: []string{"mongod"},
			verArgs:  []string{"--version"},
		},
		{
			id:       "redis",
			name:     "Redis",
			category: "cache",
			port:     cfg.RedisPort,
			enabled:  false,
			binaries: []string{"redis-server"},
			verArgs:  []string{"--version"},
		},
		{
			id:       "memcached",
			name:     "Memcached",
			category: "cache",
			port:     11211,
			enabled:  false,
			binaries: []string{"memcached"},
			verArgs:  []string{"-h"},
		},
		{
			id:       "mailpit",
			name:     "Mailpit (Mail Catcher)",
			category: "mail",
			port:     cfg.MailpitPort,
			enabled:  false,
			binaries: []string{"mailpit"},
			verArgs:  []string{"version"},
		},
	}

	m.mu.Lock()
	for _, d := range defs {
		existing, exists := m.services[d.id]
		if exists && existing.Status == StatusRunning {
			existing.Port = d.port
			continue
		}

		binPath := findBinary(binDir, d.binaries, cfg.IsolatedMode)
		if d.id == "php-server" && cfg.ActivePHP != "" {
			if _, err := os.Stat(cfg.ActivePHP); err == nil {
				binPath = cfg.ActivePHP
			}
		}
		status := StatusNotInstalled
		ver := ""
		if binPath != "" {
			status = StatusStopped
			ver = detectVersion(binPath, d.verArgs)
		}

		// Also check if port is already listening externally for DB/cache
		if status == StatusStopped && d.category != "web" && isPortOpen(d.port) {
			status = StatusRunning
		}

		m.services[d.id] = &ServiceInfo{
			ID:         d.id,
			Name:       d.name,
			Category:   d.category,
			Version:    ver,
			BinaryPath: binPath,
			Status:     status,
			Port:       d.port,
			Enabled:    d.enabled && binPath != "",
		}
	}
	m.mu.Unlock()

	return m.List()
}

// List returns services in a deterministic order.
func (m *Manager) List() []ServiceInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	order := []string{"php-server", "nginx", "apache", "mysql", "postgres", "mongodb", "redis", "memcached", "mailpit"}
	out := make([]ServiceInfo, 0, len(order))
	for _, id := range order {
		if svc, ok := m.services[id]; ok {
			out = append(out, *svc)
		}
	}
	return out
}

// Start launches a service by ID.
func (m *Manager) Start(id string) error {
	m.mu.Lock()
	svc, ok := m.services[id]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("service %q not found", id)
	}
	if svc.Status == StatusRunning {
		m.mu.Unlock()
		return nil
	}
	if svc.BinaryPath == "" {
		m.mu.Unlock()
		return fmt.Errorf("%s binary not found in PATH or %s/bin", svc.Name, m.cfgMgr.Get().RootDir)
	}
	binPath := svc.BinaryPath
	m.mu.Unlock()

	cfg := m.cfgMgr.Get()
	var cmd *exec.Cmd

	switch id {
	case "php-server":
		if err := m.router.Start(binPath); err != nil {
			m.mu.Lock()
			svc.Status = StatusError
			svc.LastError = err.Error()
			m.mu.Unlock()
			m.AppendLog(id, "error", fmt.Sprintf("Failed to start %s: %v", svc.Name, err))
			m.notifyUpdate()
			return err
		}
		m.mu.Lock()
		svc.Status = StatusRunning
		svc.PID = os.Getpid()
		svc.LastError = ""
		svc.StartedAt = time.Now().Format("15:04:05")
		m.mu.Unlock()
		m.notifyUpdate()
		return nil
	case "nginx":
		// Clean up any orphaned nginx / php-cgi processes so stale configs never steal port 80
		killExternalByBinary(binPath)
		if runtime.GOOS == "windows" {
			killExternalByBinary("php-cgi.exe")
		} else {
			killExternalByBinary("php-cgi")
		}
		confPath, err := webserver.GenerateNginxConfig(cfg, binPath)
		if err != nil {
			return fmt.Errorf("generate nginx config: %w", err)
		}
		// Start php-cgi FastCGI worker pool alongside Nginx
		if err := m.startPHPCGI(cfg); err != nil {
			m.mu.Lock()
			svc.Status = StatusError
			svc.LastError = err.Error()
			m.mu.Unlock()
			m.AppendLog(id, "error", err.Error())
			m.notifyUpdate()
			return err
		}
		cmd = exec.Command(binPath, "-c", confPath, "-g", "daemon off;")
		cmd.Dir = filepath.Dir(binPath)
	case "apache":
		phpBin := m.resolveActivePHP(cfg)
		confPath, err := webserver.GenerateApacheConfig(cfg, binPath, phpBin)
		if err != nil {
			return fmt.Errorf("generate apache config: %w", err)
		}
		cmd = exec.Command(binPath, "-f", confPath, "-DFOREGROUND")
		cmd.Dir = filepath.Dir(binPath)
	case "mysql":
		mysqlRoot := filepath.Dir(filepath.Dir(binPath))
		var args []string
		// MySQL/MariaDB requires --defaults-file to be the very first argument if present
		for _, iniName := range []string{"my.ini", "my.cnf"} {
			iniPath := filepath.Join(mysqlRoot, iniName)
			if _, err := os.Stat(iniPath); err == nil {
				args = append(args, "--defaults-file="+iniPath)
				break
			}
		}
		if len(args) == 0 {
			// Portable install without my.ini: use its own data/ folder if present, else OpenGon data/mysql
			dataDir := filepath.Join(mysqlRoot, "data")
			if _, err := os.Stat(dataDir); err != nil {
				dataDir = filepath.Join(cfg.RootDir, "data", "mysql")
				_ = os.MkdirAll(dataDir, 0o755)
			}
			args = append(args, "--datadir="+dataDir)
		}
		args = append(args, fmt.Sprintf("--port=%d", cfg.MySQLPort))
		cmd = exec.Command(binPath, args...)
		cmd.Dir = filepath.Dir(binPath)
	case "postgres":
		dataDir := filepath.Join(cfg.RootDir, "data", "postgres")
		_ = os.MkdirAll(dataDir, 0o755)
		cmd = exec.Command(binPath, "-D", dataDir, "-p", fmt.Sprintf("%d", cfg.PostgresPort))
		cmd.Dir = filepath.Dir(binPath)
	case "mongodb":
		dataDir := filepath.Join(cfg.RootDir, "data", "mongodb")
		_ = os.MkdirAll(dataDir, 0o755)
		cmd = exec.Command(binPath, "--dbpath", dataDir, "--port", fmt.Sprintf("%d", cfg.MongoPort))
		cmd.Dir = filepath.Dir(binPath)
	case "redis":
		cmd = exec.Command(binPath, "--port", fmt.Sprintf("%d", cfg.RedisPort))
		cmd.Dir = filepath.Dir(binPath)
	case "memcached":
		cmd = exec.Command(binPath, "-p", "11211")
		cmd.Dir = filepath.Dir(binPath)
	case "mailpit":
		cmd = exec.Command(binPath, "--listen", fmt.Sprintf("127.0.0.1:%d", cfg.MailpitPort))
		cmd.Dir = filepath.Dir(binPath)
	default:
		return fmt.Errorf("unsupported service: %s", id)
	}

	configureCmd(cmd)

	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()

	if err := cmd.Start(); err != nil {
		m.mu.Lock()
		svc.Status = StatusError
		svc.LastError = err.Error()
		m.mu.Unlock()
		m.AppendLog(id, "error", fmt.Sprintf("Failed to start %s: %v", svc.Name, err))
		m.notifyUpdate()
		return err
	}

	m.mu.Lock()
	svc.Status = StatusRunning
	svc.PID = cmd.Process.Pid
	svc.LastError = ""
	svc.StartedAt = time.Now().Format("15:04:05")
	m.procs[id] = &managedProcess{cmd: cmd}
	m.mu.Unlock()

	m.AppendLog(id, "info", fmt.Sprintf("Started %s (PID %d, port %d)", svc.Name, cmd.Process.Pid, svc.Port))
	m.notifyUpdate()

	go m.streamLogs(id, "info", stdout)
	go m.streamLogs(id, "warn", stderr)
	go m.watchProcess(id, cmd)

	return nil
}

// Stop terminates a running managed service.
func (m *Manager) Stop(id string) error {
	m.mu.Lock()
	svc, ok := m.services[id]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("service %q not found", id)
	}
	proc := m.procs[id]
	delete(m.procs, id)
	m.mu.Unlock()

	if id == "php-server" {
		m.router.Stop()
	} else {
		if id == "nginx" {
			m.stopPHPCGI()
		}
		if proc != nil && proc.cmd != nil && proc.cmd.Process != nil {
			if err := terminateProcess(proc.cmd); err != nil {
				m.AppendLog(id, "warn", fmt.Sprintf("Stop warning: %v", err))
			}
		} else if svc.BinaryPath != "" {
			// External process running on this service's port (e.g. from Laragon or earlier session)
			killExternalByBinary(svc.BinaryPath)
		}
	}

	m.mu.Lock()
	svc.Status = StatusStopped
	svc.PID = 0
	svc.StartedAt = ""
	m.mu.Unlock()

	m.AppendLog(id, "info", fmt.Sprintf("Stopped %s", svc.Name))
	m.notifyUpdate()
	return nil
}

// Restart stops and starts a service.
func (m *Manager) Restart(id string) error {
	_ = m.Stop(id)
	time.Sleep(250 * time.Millisecond)
	return m.Start(id)
}

// StartAll starts the active web server and enabled database/cache services.
func (m *Manager) StartAll() []string {
	cfg := m.cfgMgr.Get()
	var errs []string

	// Start preferred web server (fallback to php-server if available)
	webID := cfg.WebServer
	if webID == "" {
		webID = "php-server"
	}
	if err := m.Start(webID); err != nil {
		if webID != "php-server" {
			if err2 := m.Start("php-server"); err2 != nil {
				errs = append(errs, err.Error())
			}
		} else {
			errs = append(errs, err.Error())
		}
	}

	// Start other enabled installed services
	for _, svc := range m.List() {
		if svc.Category == "web" {
			continue
		}
		if svc.Enabled && svc.Status == StatusStopped {
			if err := m.Start(svc.ID); err != nil {
				errs = append(errs, err.Error())
			}
		}
	}
	return errs
}

// StopAll stops all currently running services (both managed and externally detected).
func (m *Manager) StopAll() {
	m.stopPHPCGI()
	if m.router != nil && m.router.IsRunning() {
		_ = m.Stop("php-server")
	}
	m.mu.RLock()
	ids := make([]string, 0, len(m.services))
	for id, svc := range m.services {
		if svc.Status == StatusRunning {
			ids = append(ids, id)
		}
	}
	m.mu.RUnlock()

	for _, id := range ids {
		_ = m.Stop(id)
	}
}

func (m *Manager) streamLogs(source, level string, r io.Reader) {
	if r == nil {
		return
	}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		m.AppendLog(source, level, scanner.Text())
	}
}

func (m *Manager) watchProcess(id string, cmd *exec.Cmd) {
	err := cmd.Wait()

	m.mu.Lock()
	svc, ok := m.services[id]
	_, stillTracked := m.procs[id]
	delete(m.procs, id)
	if ok && stillTracked {
		if err != nil {
			svc.Status = StatusError
			svc.LastError = err.Error()
		} else {
			svc.Status = StatusStopped
		}
		svc.PID = 0
		svc.StartedAt = ""
	}
	m.mu.Unlock()

	if stillTracked {
		if err != nil {
			m.AppendLog(id, "error", fmt.Sprintf("Process exited: %v", err))
		} else {
			m.AppendLog(id, "info", "Process exited cleanly")
		}
		m.notifyUpdate()
	}
}

func (m *Manager) notifyUpdate() {
	m.mu.RLock()
	cb := m.onUpdate
	m.mu.RUnlock()
	if cb != nil {
		cb()
	}
}

func findBinary(portableBinDir string, names []string, isolated bool) string {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}

	// 1. Search portable bin/ directory first (e.g. bin/php/php-8.4/php.exe)
	for _, name := range names {
		target := name + ext
		var found string
		_ = filepath.WalkDir(portableBinDir, func(path string, d os.DirEntry, err error) error {
			if err != nil || found != "" {
				return nil
			}
			if !d.IsDir() && strings.EqualFold(d.Name(), target) {
				found = path
				return filepath.SkipAll
			}
			return nil
		})
		if found != "" {
			return found
		}
	}

	// In Strict Isolated Mode, never fallback to system PATH or XAMPP
	if isolated {
		return ""
	}

	// 2. Fallback to system PATH
	for _, name := range names {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func detectVersion(binPath string, args []string) string {
	cmd := exec.Command(binPath, args...)
	configureCmd(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return "installed"
	}
	firstLine := strings.Split(strings.TrimSpace(string(out)), "\n")[0]
	if len(firstLine) > 48 {
		firstLine = firstLine[:48] + "..."
	}
	return strings.TrimSpace(firstLine)
}

func killExternalByBinary(binPath string) {
	base := filepath.Base(binPath)
	if base == "" {
		return
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("taskkill", "/F", "/IM", base)
	} else {
		cmd = exec.Command("pkill", "-x", base)
	}
	configureCmd(cmd)
	_ = cmd.Run()
}

func isPortOpen(port int) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 150*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func (m *Manager) resolveActivePHP(cfg config.Config) string {
	if cfg.ActivePHP != "" {
		if _, err := os.Stat(cfg.ActivePHP); err == nil {
			return cfg.ActivePHP
		}
	}
	if svc, ok := m.services["php-server"]; ok && svc.BinaryPath != "" {
		return svc.BinaryPath
	}
	return ""
}

func (m *Manager) startPHPCGI(cfg config.Config) error {
	m.stopPHPCGI()
	phpBin := m.resolveActivePHP(cfg)
	if phpBin == "" {
		return fmt.Errorf("PHP binary not found — install PHP first (click Install Recommended Stack)")
	}
	cgiName := "php-cgi"
	if runtime.GOOS == "windows" {
		cgiName = "php-cgi.exe"
	}
	cgiPath := filepath.Join(filepath.Dir(phpBin), cgiName)
	if _, err := os.Stat(cgiPath); err != nil {
		found := ""
		for _, candidate := range []string{"php-cgi", "php-cgi8.4", "php-cgi8.3", "php-cgi8.2", "php-cgi8.1"} {
			if p, err2 := exec.LookPath(candidate); err2 == nil {
				found = p
				break
			}
		}
		if found == "" {
			if runtime.GOOS == "linux" {
				if _, err := exec.LookPath("pacman"); err == nil {
					return fmt.Errorf("php-cgi not found (causes 502 Bad Gateway) — run: sudo pacman -S php-cgi (or click Install Recommended Stack)")
				}
				if _, err := exec.LookPath("apt-get"); err == nil {
					return fmt.Errorf("php-cgi not found (causes 502 Bad Gateway) — run: sudo apt install php-cgi (or click Install Recommended Stack)")
				}
			}
			return fmt.Errorf("php-cgi binary not found next to %s or in PATH (required for Nginx FastCGI)", phpBin)
		}
		cgiPath = found
	}

	// Spawn 4 concurrent php-cgi workers (ports 9001..9004) to prevent multi-tab blocking (Laragon #1458)
	ports := []int{9001, 9002, 9003, 9004}
	started := make([]*exec.Cmd, 0, len(ports)+4)
	for _, p := range ports {
		cmd := exec.Command(cgiPath, "-b", fmt.Sprintf("127.0.0.1:%d", p))
		cmd.Dir = filepath.Dir(cgiPath)
		cmd.Env = append(os.Environ(), "PHP_FCGI_MAX_REQUESTS=0")
		configureCmd(cmd)
		if err := cmd.Start(); err == nil {
			started = append(started, cmd)
		}
	}
	if len(started) == 0 {
		return fmt.Errorf("failed to start any php-cgi FastCGI workers from %s", cgiPath)
	}

	// Also spawn dedicated php-cgi workers for any site with a custom Per-Project PHP override (.opengon-php)
	if sites, err := vhost.NewManager(m.cfgMgr).ListSites(); err == nil {
		spawnedPorts := map[int]bool{}
		for _, s := range sites {
			if s.PHPBin == "" {
				continue
			}
			sitePort := vhost.SiteFastCGIPort(s.PHPBin)
			if sitePort == 0 || spawnedPorts[sitePort] {
				continue
			}
			siteCGI := filepath.Join(filepath.Dir(s.PHPBin), cgiName)
			if _, err := os.Stat(siteCGI); err != nil {
				continue
			}
			cmd := exec.Command(siteCGI, "-b", fmt.Sprintf("127.0.0.1:%d", sitePort))
			cmd.Dir = filepath.Dir(siteCGI)
			cmd.Env = append(os.Environ(), "PHP_FCGI_MAX_REQUESTS=0")
			configureCmd(cmd)
			if err := cmd.Start(); err == nil {
				started = append(started, cmd)
				spawnedPorts[sitePort] = true
				m.AppendLog("nginx", "info", fmt.Sprintf("Started per-site php-cgi for %s on 127.0.0.1:%d (%s)", s.Name, sitePort, filepath.Base(filepath.Dir(s.PHPBin))))
			}
		}
	}

	m.mu.Lock()
	m.phpCGIs = started
	m.mu.Unlock()

	// Wait briefly for first worker to accept connections
	for i := 0; i < 20; i++ {
		if isPortOpen(9001) {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	m.AppendLog("nginx", "info", fmt.Sprintf("Started %d php-cgi FastCGI workers (127.0.0.1:9001-9004)", len(started)))
	return nil
}

func (m *Manager) stopPHPCGI() {
	m.mu.Lock()
	procs := m.phpCGIs
	m.phpCGIs = nil
	m.mu.Unlock()
	for _, cmd := range procs {
		if cmd != nil && cmd.Process != nil {
			_ = terminateProcess(cmd)
		}
	}
}
