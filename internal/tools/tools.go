package tools

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"opengon/internal/cmdutil"
	"opengon/internal/config"
	"opengon/internal/packages"
	"opengon/internal/system"
)

// ProcEntry represents one line in usr/Procfile.
type ProcEntry struct {
	Name    string `json:"name"`
	Command string `json:"command"`
	Running bool   `json:"running"`
	PID     int    `json:"pid"`
}

// Manager provides Laragon Full power tools: Procfile, Database UI, Add to PATH, Share Tunnel, Config Editor.
type Manager struct {
	mu       sync.Mutex
	cfgMgr   *config.Manager
	pkgMgr   *packages.Manager
	logFn    func(source, level, msg string)
	procs    map[string]*exec.Cmd
	siteDevs map[string]*exec.Cmd
	adminer  *exec.Cmd
	tunnel   *exec.Cmd
}

func NewManager(cfgMgr *config.Manager, pkgMgr *packages.Manager, logFn func(source, level, msg string)) *Manager {
	m := &Manager{
		cfgMgr:   cfgMgr,
		pkgMgr:   pkgMgr,
		logFn:    logFn,
		procs:    make(map[string]*exec.Cmd),
		siteDevs: make(map[string]*exec.Cmd),
	}
	m.ensureProcfile()
	return m
}

func (m *Manager) log(source, level, msg string) {
	if m.logFn != nil {
		m.logFn(source, level, msg)
	}
}

// --- Procfile ---

func (m *Manager) ProcfilePath() string {
	return filepath.Join(m.cfgMgr.Get().RootDir, "usr", "Procfile")
}

func (m *Manager) ensureProcfile() {
	p := m.ProcfilePath()
	if _, err := os.Stat(p); os.IsNotExist(err) {
		sample := `# OpenGon Procfile — Define background dev tasks (like Laragon Procfile)
# Format: name: command
# Example:
# queue: php artisan queue:work
# vite: npm run dev
`
		_ = os.WriteFile(p, []byte(sample), 0o644)
	}
}

func (m *Manager) GetProcfileText() (string, error) {
	m.ensureProcfile()
	raw, err := os.ReadFile(m.ProcfilePath())
	return string(raw), err
}

func (m *Manager) SaveProcfileText(content string) error {
	return os.WriteFile(m.ProcfilePath(), []byte(content), 0o644)
}

func (m *Manager) ListProcfile() []ProcEntry {
	m.ensureProcfile()
	raw, err := os.ReadFile(m.ProcfilePath())
	if err != nil {
		return []ProcEntry{}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	entries := make([]ProcEntry, 0)
	scanner := bufio.NewScanner(strings.NewReader(string(raw)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		command := strings.TrimSpace(parts[1])
		if name == "" || command == "" {
			continue
		}
		entry := ProcEntry{Name: name, Command: command}
		if cmd, ok := m.procs[name]; ok && cmd.Process != nil {
			entry.Running = true
			entry.PID = cmd.Process.Pid
		}
		entries = append(entries, entry)
	}
	return entries
}

func (m *Manager) StartProc(name string) error {
	entries := m.ListProcfile()
	var command string
	for _, e := range entries {
		if e.Name == name {
			command = e.Command
			break
		}
	}
	if command == "" {
		return fmt.Errorf("procfile entry %q not found", name)
	}

	m.mu.Lock()
	if _, exists := m.procs[name]; exists {
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/C", command)
	} else {
		cmd = exec.Command("sh", "-c", command)
	}
	cmd.Dir = m.cfgMgr.Get().WWWDir
	cmdutil.HideWindow(cmd)

	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()

	if err := cmd.Start(); err != nil {
		return err
	}

	m.mu.Lock()
	m.procs[name] = cmd
	m.mu.Unlock()

	m.log("proc:"+name, "info", fmt.Sprintf("Started: %s (PID %d)", command, cmd.Process.Pid))

	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			m.log("proc:"+name, "info", sc.Text())
		}
	}()
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			m.log("proc:"+name, "warn", sc.Text())
		}
	}()
	go func() {
		_ = cmd.Wait()
		m.mu.Lock()
		delete(m.procs, name)
		m.mu.Unlock()
		m.log("proc:"+name, "info", "Process exited")
	}()
	return nil
}

func (m *Manager) StopProc(name string) error {
	m.mu.Lock()
	cmd := m.procs[name]
	delete(m.procs, name)
	m.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		m.log("proc:"+name, "info", "Stopped")
	}
	return nil
}

// --- Database UI (Adminer) & Quick Create Database ---

func (m *Manager) OpenDatabaseUI() (string, error) {
	cfg := m.cfgMgr.Get()
	adminerDir := filepath.Join(cfg.RootDir, "etc", "apps", "adminer")
	adminerIndex := filepath.Join(adminerDir, "index.php")

	if _, err := os.Stat(adminerIndex); os.IsNotExist(err) {
		m.log("database", "info", "Adminer not installed yet — downloading automatically...")
		if err := m.pkgMgr.InstallPackage("adminer"); err != nil {
			return "", fmt.Errorf("failed to download Adminer: %w", err)
		}
	}

	phpBin := cfg.ActivePHP
	if phpBin == "" {
		if p, err := exec.LookPath("php"); err == nil {
			phpBin = p
		}
	}
	if phpBin == "" {
		return "", fmt.Errorf("PHP binary not found to serve Adminer")
	}

	m.mu.Lock()
	if m.adminer == nil || m.adminer.Process == nil {
		cmd := exec.Command(phpBin, "-S", "127.0.0.1:8088", "-t", adminerDir)
		cmd.Dir = adminerDir
		cmdutil.HideWindow(cmd)
		if err := cmd.Start(); err != nil {
			m.mu.Unlock()
			return "", err
		}
		m.adminer = cmd
		m.log("database", "info", "Started Adminer UI on http://127.0.0.1:8088")
	}
	m.mu.Unlock()

	url := "http://127.0.0.1:8088"
	_ = system.OpenBrowser(url)
	return url, nil
}

// LaunchHeidiSQL opens HeidiSQL Portable if available (auto-detects OpenGon/bin or C:\laragon\bin, or installs it on Windows).
func (m *Manager) LaunchHeidiSQL() (string, error) {
	if runtime.GOOS != "windows" {
		return "", fmt.Errorf("HeidiSQL is Windows-only — use OpenGon's built-in Database Studio on Linux")
	}

	cfg := m.cfgMgr.Get()
	candidates := []string{
		filepath.Join(cfg.RootDir, "bin", "heidisql", "heidisql.exe"),
	}
	if !cfg.IsolatedMode {
		candidates = append(candidates, `C:\laragon\bin\heidisql\heidisql.exe`)
	}

	var exePath string
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			exePath = c
			break
		}
	}

	if exePath == "" {
		m.log("database", "info", "HeidiSQL not found — downloading HeidiSQL Portable...")
		if err := m.pkgMgr.InstallPackage("heidisql-win"); err != nil {
			return "", fmt.Errorf("failed downloading HeidiSQL: %w", err)
		}
		exePath = filepath.Join(cfg.RootDir, "bin", "heidisql", "heidisql.exe")
	}

	cmd := exec.Command(exePath)
	cmd.Dir = filepath.Dir(exePath)
	if err := cmd.Start(); err != nil {
		return "", err
	}
	m.log("database", "info", fmt.Sprintf("Launched HeidiSQL (%s)", exePath))
	return exePath, nil
}

func (m *Manager) CreateDatabase(dbName, user, password string) error {
	clean := strings.TrimSpace(dbName)
	if clean == "" {
		return fmt.Errorf("database name is required")
	}
	mysqlBin, err := exec.LookPath("mysql")
	if err != nil {
		return fmt.Errorf("mysql CLI client not found in PATH")
	}
	if user == "" {
		user = "root"
	}
	args := []string{
		"-h", "127.0.0.1",
		"-P", fmt.Sprintf("%d", m.cfgMgr.Get().MySQLPort),
		"-u", user,
	}
	if password != "" {
		args = append(args, "-p"+password)
	}
	args = append(args, "-e", fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;", clean))

	dbCmd := exec.Command(mysqlBin, args...)
	cmdutil.HideWindow(dbCmd)
	out, err := dbCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("create database failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	m.log("database", "info", fmt.Sprintf("Created database %q", clean))
	return nil
}

// --- Add to User PATH ---

func (m *Manager) AddToPath() (string, error) {
	cfg := m.cfgMgr.Get()
	dirsToAdd := []string{}
	if cfg.ActivePHP != "" {
		dirsToAdd = append(dirsToAdd, filepath.Dir(cfg.ActivePHP))
	}
	if cfg.ActiveNode != "" {
		dirsToAdd = append(dirsToAdd, filepath.Dir(cfg.ActiveNode))
	}
	if exe, err := os.Executable(); err == nil {
		dirsToAdd = append(dirsToAdd, filepath.Dir(exe))
	}
	if len(dirsToAdd) == 0 {
		return "", fmt.Errorf("no runtime paths to add")
	}

	if runtime.GOOS == "windows" {
		joined := strings.Join(dirsToAdd, ";")
		ps := fmt.Sprintf(`$cur = [Environment]::GetEnvironmentVariable('Path', 'User'); $add = '%s' -split ';'; foreach ($d in $add) { if ($d -and ($cur -notlike "*$d*")) { $cur = "$d;$cur" } }; [Environment]::SetEnvironmentVariable('Path', $cur, 'User')`, strings.ReplaceAll(joined, "'", "''"))
		psCmd := exec.Command("powershell", "-NoProfile", "-Command", ps)
		cmdutil.HideWindow(psCmd)
		if out, err := psCmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("failed updating User PATH: %s (%w)", string(out), err)
		}
		msg := "Added OpenGon runtimes to Windows User PATH (reopen terminals to apply)"
		m.log("tools", "info", msg)
		return msg, nil
	}

	// Linux / macOS: append to ~/.bashrc if not already present
	home, _ := os.UserHomeDir()
	rcPath := filepath.Join(home, ".bashrc")
	exportLine := fmt.Sprintf("\n# OpenGon PATH\nexport PATH=\"%s:$PATH\"\n", strings.Join(dirsToAdd, ":"))
	raw, _ := os.ReadFile(rcPath)
	if !strings.Contains(string(raw), "# OpenGon PATH") {
		f, err := os.OpenFile(rcPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return "", err
		}
		_, _ = f.WriteString(exportLine)
		f.Close()
	}
	msg := "Added OpenGon runtimes to ~/.bashrc (run 'source ~/.bashrc' to apply)"
	m.log("tools", "info", msg)
	return msg, nil
}

// --- Share Local Site (Cloudflared / Ngrok) ---

func (m *Manager) StartShareTunnel() (string, error) {
	m.mu.Lock()
	if m.tunnel != nil && m.tunnel.Process != nil {
		m.mu.Unlock()
		return "Tunnel already running (check Logs tab for public URL)", nil
	}
	m.mu.Unlock()

	port := m.cfgMgr.Get().HTTPPort
	targetURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	var cmd *exec.Cmd
	var toolName string

	if p, err := exec.LookPath("cloudflared"); err == nil {
		toolName = "cloudflared"
		cmd = exec.Command(p, "tunnel", "--url", targetURL)
	} else if p, err := exec.LookPath("ngrok"); err == nil {
		toolName = "ngrok"
		cmd = exec.Command(p, "http", fmt.Sprintf("%d", port))
	} else {
		return "", fmt.Errorf("neither 'cloudflared' nor 'ngrok' found in PATH — install one to share local sites")
	}

	cmdutil.HideWindow(cmd)
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		return "", err
	}

	m.mu.Lock()
	m.tunnel = cmd
	m.mu.Unlock()

	m.log("share", "info", fmt.Sprintf("Started %s tunnel for %s — watch logs for your public URL", toolName, targetURL))
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			m.log("share", "info", sc.Text())
		}
	}()
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			m.log("share", "info", sc.Text())
		}
	}()
	go func() {
		_ = cmd.Wait()
		m.mu.Lock()
		m.tunnel = nil
		m.mu.Unlock()
		m.log("share", "info", "Share tunnel stopped")
	}()

	return fmt.Sprintf("Started %s tunnel — check Logs tab for public URL", toolName), nil
}

func (m *Manager) StopShareTunnel() {
	m.mu.Lock()
	cmd := m.tunnel
	m.tunnel = nil
	m.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		m.log("share", "info", "Stopped share tunnel")
	}
}

// --- Per-Site Dev Server Runner (Node.js, Python, Go, Rust, Ruby) ---

func (m *Manager) IsSiteDevRunning(siteName string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	cmd, ok := m.siteDevs[siteName]
	return ok && cmd != nil && cmd.Process != nil
}

func (m *Manager) StartSiteDev(siteName, projectDir, command string) error {
	if strings.TrimSpace(command) == "" {
		return fmt.Errorf("no dev command configured for %s", siteName)
	}
	m.mu.Lock()
	if _, exists := m.siteDevs[siteName]; exists {
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/C", command)
	} else {
		cmd = exec.Command("sh", "-c", command)
	}
	cmd.Dir = projectDir
	cmdutil.HideWindow(cmd)

	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		return err
	}

	m.mu.Lock()
	m.siteDevs[siteName] = cmd
	m.mu.Unlock()

	m.log("dev:"+siteName, "info", fmt.Sprintf("Started `%s` (PID %d)", command, cmd.Process.Pid))

	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			m.log("dev:"+siteName, "info", sc.Text())
		}
	}()
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			m.log("dev:"+siteName, "warn", sc.Text())
		}
	}()
	go func() {
		_ = cmd.Wait()
		m.mu.Lock()
		delete(m.siteDevs, siteName)
		m.mu.Unlock()
		m.log("dev:"+siteName, "info", "Dev server stopped")
	}()
	return nil
}

func (m *Manager) StopSiteDev(siteName string) {
	m.mu.Lock()
	cmd := m.siteDevs[siteName]
	delete(m.siteDevs, siteName)
	m.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		if runtime.GOOS == "windows" {
			kill := exec.Command("taskkill", "/T", "/F", "/PID", fmt.Sprintf("%d", cmd.Process.Pid))
			cmdutil.HideWindow(kill)
			_ = kill.Run()
		} else {
			_ = cmd.Process.Kill()
		}
		m.log("dev:"+siteName, "info", "Stopped dev server")
	}
}

// StopAll terminates Adminer, Tunnel, all Site Dev servers, and all Procfile processes on app exit.
func (m *Manager) StopAll() {
	m.StopShareTunnel()
	m.mu.Lock()
	if m.adminer != nil && m.adminer.Process != nil {
		_ = m.adminer.Process.Kill()
		m.adminer = nil
	}
	for name, cmd := range m.procs {
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		delete(m.procs, name)
	}
	for name, cmd := range m.siteDevs {
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		delete(m.siteDevs, name)
	}
	m.mu.Unlock()
}
