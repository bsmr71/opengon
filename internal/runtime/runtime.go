package runtime

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"opengon/internal/cmdutil"
	"opengon/internal/config"
)

// VersionItem represents a discovered runtime version (e.g. PHP 8.4.6, Node 22.12.0).
type VersionItem struct {
	Kind    string `json:"kind"` // "php", "node", "nginx", "apache", "mysql"
	Name    string `json:"name"`
	Version string `json:"version"`
	Path    string `json:"path"`
	Active  bool   `json:"active"`
}

// PHPExtension represents an extension entry in php.ini.
type PHPExtension struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	RawLine string `json:"rawLine"`
}

// Manager discovers multi-version runtimes and manages php.ini extensions.
type Manager struct {
	cfgMgr *config.Manager
}

func NewManager(cfgMgr *config.Manager) *Manager {
	return &Manager{cfgMgr: cfgMgr}
}

// DiscoverVersions finds all installed versions for a runtime kind across OpenGon bin/, system PATH, and common directories.
func (m *Manager) DiscoverVersions(kind string) []VersionItem {
	cfg := m.cfgMgr.Get()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}

	var binNames []string
	var verArgs []string
	var activePath string

	switch kind {
	case "php":
		binNames = []string{"php"}
		verArgs = []string{"-v"}
		activePath = cfg.ActivePHP
	case "node":
		binNames = []string{"node"}
		verArgs = []string{"-v"}
		activePath = cfg.ActiveNode
	case "nginx":
		binNames = []string{"nginx"}
		verArgs = []string{"-v"}
	case "apache":
		binNames = []string{"httpd", "apache2"}
		verArgs = []string{"-v"}
	case "mysql":
		binNames = []string{"mariadbd", "mysqld"}
		verArgs = []string{"--version"}
	default:
		return []VersionItem{}
	}

	searchRoots := []string{
		filepath.Join(cfg.RootDir, "bin", kind),
	}
	if !cfg.IsolatedMode {
		if runtime.GOOS == "windows" {
			searchRoots = append(searchRoots, filepath.Join(`C:\laragon\bin`, kind))
			if kind == "node" {
				searchRoots = append(searchRoots, filepath.Join(`C:\laragon\bin`, "nodejs"))
			}
		} else {
			searchRoots = append(searchRoots, "/usr/bin", "/usr/local/bin")
		}
	}

	seen := map[string]bool{}
	items := make([]VersionItem, 0)

	addPath := func(p string) {
		clean := filepath.Clean(p)
		key := strings.ToLower(clean)
		if seen[key] {
			return
		}
		if st, err := os.Stat(clean); err != nil || st.IsDir() {
			return
		}
		seen[key] = true
		ver := readVersion(clean, verArgs)
		parent := filepath.Base(filepath.Dir(clean))
		if strings.EqualFold(parent, "bin") {
			parent = filepath.Base(filepath.Dir(filepath.Dir(clean)))
		}
		items = append(items, VersionItem{
			Kind:    kind,
			Name:    parent,
			Version: ver,
			Path:    clean,
			Active:  strings.EqualFold(clean, filepath.Clean(activePath)),
		})
	}

	// 1. Scan searchRoots (up to depth 3 for portable dirs, depth 1 for /usr/bin)
	for _, root := range searchRoots {
		if _, err := os.Stat(root); err != nil {
			continue
		}
		if root == "/usr/bin" || root == "/usr/local/bin" {
			for _, bn := range binNames {
				addPath(filepath.Join(root, bn+ext))
			}
			continue
		}
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				rel, _ := filepath.Rel(root, path)
				if strings.Count(rel, string(os.PathSeparator)) > 2 {
					return filepath.SkipDir
				}
				return nil
			}
			for _, bn := range binNames {
				if strings.EqualFold(d.Name(), bn+ext) {
					addPath(path)
				}
			}
			return nil
		})
	}

	// 2. Check PATH (skipped in Strict Isolated Mode)
	if !cfg.IsolatedMode {
		for _, bn := range binNames {
			if p, err := exec.LookPath(bn); err == nil {
				addPath(p)
			}
		}
	}

	// Mark first as active if none explicitly set
	hasActive := false
	for _, it := range items {
		if it.Active {
			hasActive = true
			break
		}
	}
	if !hasActive && len(items) > 0 {
		items[0].Active = true
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].Name < items[j].Name
	})
	return items
}

// GetActivePHPIni locates the loaded php.ini file for the active PHP binary.
func (m *Manager) GetActivePHPIni() (string, error) {
	phpBin := m.resolvePHPBin()
	if phpBin == "" {
		return "", fmt.Errorf("PHP binary not found")
	}

	// Check php.ini next to php.exe first (portable Windows layout)
	siblingIni := filepath.Join(filepath.Dir(phpBin), "php.ini")
	if _, err := os.Stat(siblingIni); err == nil {
		return siblingIni, nil
	}

	// Ask PHP itself for loaded configuration file
	iniCmd := exec.Command(phpBin, "--ini")
	cmdutil.HideWindow(iniCmd)
	out, err := iniCmd.CombinedOutput()
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, "Loaded Configuration File:") {
				parts := strings.SplitN(line, ":", 2)
				if len(parts) == 2 {
					p := strings.TrimSpace(parts[1])
					if p != "" && p != "(none)" {
						return p, nil
					}
				}
			}
		}
	}

	// Linux distro fallbacks (Arch/CachyOS /etc/php/php.ini, Fedora /etc/php.ini)
	if runtime.GOOS != "windows" {
		for _, p := range []string{"/etc/php/php.ini", "/etc/php.ini"} {
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}

	// Fallback: copy php.ini-development if present
	devIni := filepath.Join(filepath.Dir(phpBin), "php.ini-development")
	if data, err := os.ReadFile(devIni); err == nil {
		if err := os.WriteFile(siblingIni, data, 0o644); err == nil {
			return siblingIni, nil
		}
	}

	return "", fmt.Errorf("php.ini not found for %s", phpBin)
}

var extLineRe = regexp.MustCompile(`^\s*(;?)\s*(?:zend_)?extension\s*=\s*["']?([^"'\s;]+)["']?`)

// ListPHPExtensions parses extension lines from the active php.ini (plus conf.d & php -m fallback on Linux).
func (m *Manager) ListPHPExtensions() ([]PHPExtension, string, error) {
	iniPath, err := m.GetActivePHPIni()
	if err != nil {
		return nil, "", err
	}

	exts := make([]PHPExtension, 0)
	seen := map[string]bool{}

	scanFile := func(path string) {
		f, err := os.Open(path)
		if err != nil {
			return
		}
		defer f.Close()
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := scanner.Text()
			matches := extLineRe.FindStringSubmatch(line)
			if len(matches) == 3 {
				commented := matches[1] == ";"
				rawName := matches[2]
				cleanName := strings.TrimPrefix(rawName, "php_")
				cleanName = strings.TrimSuffix(cleanName, ".dll")
				cleanName = strings.TrimSuffix(cleanName, ".so")
				if cleanName == "" || strings.Contains(cleanName, "/") || strings.Contains(cleanName, `\`) {
					continue
				}
				key := strings.ToLower(cleanName)
				if seen[key] {
					continue
				}
				seen[key] = true
				exts = append(exts, PHPExtension{
					Name:    cleanName,
					Enabled: !commented,
					RawLine: strings.TrimSpace(line),
				})
			}
		}
	}

	scanFile(iniPath)

	// On Linux distros (Ubuntu/Debian/Fedora/Arch), also scan sibling conf.d/*.ini
	if runtime.GOOS != "windows" {
		confDir := filepath.Join(filepath.Dir(iniPath), "conf.d")
		if entries, err := os.ReadDir(confDir); err == nil {
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".ini") {
					scanFile(filepath.Join(confDir, e.Name()))
				}
			}
		}
	}

	// Fallback: if no extension lines found in ini files, list loaded modules via `php -m`
	if len(exts) == 0 {
		if phpBin := m.resolvePHPBin(); phpBin != "" {
			cmd := exec.Command(phpBin, "-m")
			cmdutil.HideWindow(cmd)
			if out, err := cmd.Output(); err == nil {
				for _, line := range strings.Split(string(out), "\n") {
					name := strings.TrimSpace(line)
					if name == "" || strings.HasPrefix(name, "[") {
						continue
					}
					key := strings.ToLower(name)
					if seen[key] {
						continue
					}
					seen[key] = true
					exts = append(exts, PHPExtension{
						Name:    name,
						Enabled: true,
						RawLine: "extension=" + name,
					})
				}
			}
		}
	}

	sort.Slice(exts, func(i, j int) bool {
		return strings.ToLower(exts[i].Name) < strings.ToLower(exts[j].Name)
	})
	return exts, iniPath, nil
}

// TogglePHPExtension enables or disables a specific extension in php.ini.
func (m *Manager) TogglePHPExtension(extName string, enable bool) error {
	iniPath, err := m.GetActivePHPIni()
	if err != nil {
		return err
	}

	raw, err := os.ReadFile(iniPath)
	if err != nil {
		return err
	}

	sep := "\n"
	if strings.Contains(string(raw), "\r\n") {
		sep = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	updated := false

	for i, line := range lines {
		matches := extLineRe.FindStringSubmatch(line)
		if len(matches) == 3 {
			rawName := matches[2]
			cleanName := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(rawName, "php_"), ".dll"), ".so")
			if strings.EqualFold(cleanName, extName) {
				trimmed := strings.TrimLeft(line, " \t")
				if enable {
					lines[i] = strings.TrimLeft(trimmed, "; \t")
				} else if !strings.HasPrefix(trimmed, ";") {
					lines[i] = ";" + trimmed
				}
				updated = true
				break
			}
		}
	}

	if !updated {
		if enable {
			lines = append(lines, fmt.Sprintf("extension=%s", extName))
		} else {
			return fmt.Errorf("extension %q not found in php.ini", extName)
		}
	}

	content := []byte(strings.Join(lines, sep))
	if err := os.WriteFile(iniPath, content, 0o644); err != nil {
		if runtime.GOOS != "windows" && os.IsPermission(err) {
			if pk, pkErr := exec.LookPath("pkexec"); pkErr == nil {
				cmd := exec.Command(pk, "tee", iniPath)
				cmd.Stdin = strings.NewReader(string(content))
				if out, runErr := cmd.CombinedOutput(); runErr != nil {
					return fmt.Errorf("failed saving %s with pkexec: %v (%s)", iniPath, runErr, strings.TrimSpace(string(out)))
				}
				return nil
			}
		}
		return err
	}
	return nil
}

func (m *Manager) resolvePHPBin() string {
	cfg := m.cfgMgr.Get()
	if cfg.ActivePHP != "" {
		if _, err := os.Stat(cfg.ActivePHP); err == nil {
			return cfg.ActivePHP
		}
	}
	versions := m.DiscoverVersions("php")
	if len(versions) > 0 {
		return versions[0].Path
	}
	return ""
}

func readVersion(binPath string, args []string) string {
	cmd := exec.Command(binPath, args...)
	cmdutil.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return "installed"
	}
	first := strings.TrimSpace(strings.Split(string(out), "\n")[0])
	if len(first) > 46 {
		first = first[:46] + "..."
	}
	return first
}
