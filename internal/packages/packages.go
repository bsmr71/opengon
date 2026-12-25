package packages

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"opengon/internal/cmdutil"
	"opengon/internal/config"
)

// PackageItem describes an installable portable Quick-Add package.
type PackageItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Category    string `json:"category"` // "runtime", "web", "database", "tool"
	Description string `json:"description"`
	URL         string `json:"url"`
	DestSubdir  string `json:"destSubdir"`
	FileType    string `json:"fileType"` // "php-file", "phar", "zip"
	Installed   bool   `json:"installed"`
}

// DownloadProgress reports real-time download & extract status to the UI.
type DownloadProgress struct {
	PackageID string `json:"packageId"`
	Name      string `json:"name"`
	Percent   int    `json:"percent"`
	Stage     string `json:"stage"`
	Done      bool   `json:"done"`
	Error     string `json:"error,omitempty"`
}

// Manager handles Quick-Add downloads, Stack setup, and Quick-Create scaffolding.
type Manager struct {
	mu            sync.RWMutex
	cfgMgr        *config.Manager
	logFn         func(source, level, msg string)
	progressFn    func(DownloadProgress)
	cachedCatalog []PackageItem
}

func NewManager(cfgMgr *config.Manager, logFn func(source, level, msg string)) *Manager {
	return &Manager{cfgMgr: cfgMgr, logFn: logFn}
}

func (m *Manager) SetProgressCallback(fn func(DownloadProgress)) {
	m.progressFn = fn
}

func (m *Manager) log(level, msg string) {
	if m.logFn != nil {
		m.logFn("packages", level, msg)
	}
}

func (m *Manager) emitProgress(p DownloadProgress) {
	if m.progressFn != nil {
		m.progressFn(p)
	}
}

// Catalog returns the cached live catalog (or built-in defaults) with up-to-date Installed status.
func (m *Manager) Catalog() []PackageItem {
	m.mu.RLock()
	cached := m.cachedCatalog
	m.mu.RUnlock()

	var items []PackageItem
	if len(cached) > 0 {
		items = make([]PackageItem, len(cached))
		copy(items, cached)
	} else {
		items = m.defaultCatalog()
	}

	m.markInstalled(items)
	return items
}

// RefreshCatalog queries official upstream APIs concurrently to fetch the latest versions & download URLs.
func (m *Manager) RefreshCatalog() []PackageItem {
	items := m.defaultCatalog()
	client := &http.Client{Timeout: 6 * time.Second}

	var wg sync.WaitGroup
	var mu sync.Mutex

	var livePHP []PackageItem
	var nginxVer, nginxURL string
	var mariadbVer, mariadbURL string
	var nodeVer, nodeURL string
	var heidiVer, heidiURL string
	var composerVer string
	var pmaVer, pmaURL string
	var adminerVer, adminerURL string
	var mailpitVer, mailpitURL string
	var redisVer, redisURL string

	// 1. Official PHP Windows releases.json
	if runtime.GOOS == "windows" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fetched := fetchLatestPHPWindows(client)
			if len(fetched) > 0 {
				mu.Lock()
				livePHP = fetched
				mu.Unlock()
			}
		}()

		// 2. Official Node.js dist/index.json (Latest LTS)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v, u := fetchLatestNodeLTS(client); v != "" {
				mu.Lock()
				nodeVer, nodeURL = v, u
				mu.Unlock()
			}
		}()

		// 2b. Official Nginx download page (Stable Windows zip)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v, u := fetchLatestNginxWindows(client); v != "" {
				mu.Lock()
				nginxVer, nginxURL = v, u
				mu.Unlock()
			}
		}()

		// 2c. Official MariaDB REST API (Latest LTS Windows zip)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v, u := fetchLatestMariaDBWindows(client); v != "" {
				mu.Lock()
				mariadbVer, mariadbURL = v, u
				mu.Unlock()
			}
		}()

		// 3. Official Mailpit GitHub latest release
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v, u := fetchGitHubLatestAsset(client, "axllent/mailpit", "mailpit-windows-amd64.zip"); v != "" {
				mu.Lock()
				mailpitVer, mailpitURL = v, u
				mu.Unlock()
			}
		}()

		// 3b. Official HeidiSQL download page
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v, u := fetchLatestHeidiSQL(client); v != "" {
				mu.Lock()
				heidiVer, heidiURL = v, u
				mu.Unlock()
			}
		}()

		// 3c. Official Redis for Windows (tporadowski/redis GitHub latest)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v, u := fetchGitHubLatestAsset(client, "tporadowski/redis", "x64.zip"); v != "" {
				mu.Lock()
				redisVer, redisURL = v, u
				mu.Unlock()
			}
		}()
	}

	// 4. Official phpMyAdmin version.json
	wg.Add(1)
	go func() {
		defer wg.Done()
		if v, u := fetchLatestPhpMyAdmin(client); v != "" {
			mu.Lock()
			pmaVer, pmaURL = v, u
			mu.Unlock()
		}
	}()

	// 4b. Official Composer versions JSON
	wg.Add(1)
	go func() {
		defer wg.Done()
		if v := fetchLatestComposer(client); v != "" {
			mu.Lock()
			composerVer = v
			mu.Unlock()
		}
	}()

	// 5. Official Adminer GitHub latest release
	wg.Add(1)
	go func() {
		defer wg.Done()
		if v, u := fetchGitHubLatestAsset(client, "vrana/adminer", ".php"); v != "" {
			mu.Lock()
			adminerVer, adminerURL = v, u
			mu.Unlock()
		}
	}()

	wg.Wait()

	// Merge fetched PHP versions (replacing default php-* entries)
	if len(livePHP) > 0 {
		merged := make([]PackageItem, 0, len(items)+len(livePHP))
		merged = append(merged, livePHP...)
		for _, it := range items {
			if !strings.HasPrefix(it.ID, "php-") {
				merged = append(merged, it)
			}
		}
		items = merged
	}

	for i := range items {
		switch items[i].ID {
		case "nginx-win":
			if nginxVer != "" {
				items[i].Name = fmt.Sprintf("Nginx %s (Portable)", nginxVer)
				items[i].Version = nginxVer
				items[i].URL = nginxURL
			}
		case "mariadb-win":
			if mariadbVer != "" {
				items[i].Name = fmt.Sprintf("MariaDB %s (Portable)", mariadbVer)
				items[i].Version = mariadbVer
				items[i].URL = mariadbURL
			}
		case "node-22-win":
			if nodeVer != "" {
				items[i].Name = fmt.Sprintf("Node.js %s LTS (Portable)", nodeVer)
				items[i].Version = nodeVer
				items[i].Description = fmt.Sprintf("Portable Node.js %s LTS + npm for Windows.", nodeVer)
				items[i].URL = nodeURL
			}
		case "heidisql-win":
			if heidiVer != "" {
				items[i].Name = fmt.Sprintf("HeidiSQL %s (Portable)", heidiVer)
				items[i].Version = heidiVer
				items[i].URL = heidiURL
			}
		case "composer":
			if composerVer != "" {
				items[i].Name = fmt.Sprintf("Composer %s", composerVer)
				items[i].Version = composerVer
			}
		case "phpmyadmin":
			if pmaVer != "" {
				items[i].Name = fmt.Sprintf("phpMyAdmin %s", pmaVer)
				items[i].Version = pmaVer
				items[i].URL = pmaURL
			}
		case "adminer":
			if adminerVer != "" {
				items[i].Name = fmt.Sprintf("Adminer %s (Web DB)", adminerVer)
				items[i].Version = adminerVer
				items[i].URL = adminerURL
			}
		case "mailpit-win":
			if mailpitVer != "" {
				items[i].Name = fmt.Sprintf("Mailpit %s (Mail Catcher)", mailpitVer)
				items[i].Version = mailpitVer
				items[i].URL = mailpitURL
			}
		case "redis-win":
			if redisVer != "" {
				items[i].Name = fmt.Sprintf("Redis %s (Portable)", redisVer)
				items[i].Version = redisVer
				items[i].URL = redisURL
			}
		}
	}

	m.markInstalled(items)
	m.mu.Lock()
	m.cachedCatalog = items
	m.mu.Unlock()

	m.log("info", "Checked official upstream sources for latest package versions")
	return items
}

func (m *Manager) markInstalled(items []PackageItem) {
	cfg := m.cfgMgr.Get()
	for i := range items {
		dest := filepath.Join(cfg.RootDir, items[i].DestSubdir)
		items[i].Installed = false
		switch items[i].FileType {
		case "php-file":
			if _, err := os.Stat(filepath.Join(dest, "index.php")); err == nil {
				items[i].Installed = true
			}
		case "phar":
			if _, err := os.Stat(filepath.Join(dest, "composer.phar")); err == nil {
				items[i].Installed = true
			}
		default:
			if entries, err := os.ReadDir(dest); err == nil && len(entries) > 0 {
				items[i].Installed = true
			}
		}
	}
}

func fetchLatestPHPWindows(client *http.Client) []PackageItem {
	req, _ := http.NewRequest("GET", "https://windows.php.net/downloads/releases/releases.json", nil)
	req.Header.Set("User-Agent", "OpenGon/0.2")
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		return nil
	}
	defer resp.Body.Close()

	var data map[string]map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil
	}

	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))

	out := make([]PackageItem, 0)
	for _, majorMinor := range keys {
		rel := data[majorMinor]
		ver, _ := rel["version"].(string)
		// Find the NTS x64 zip entry (e.g. nts-vs17-x64, nts-vs16-x64, nts-vs18-x64)
		var zipPath string
		for k, v := range rel {
			if strings.HasPrefix(k, "nts-") && strings.HasSuffix(k, "-x64") {
				if m, ok := v.(map[string]interface{}); ok {
					if z, ok := m["zip"].(map[string]interface{}); ok {
						if p, ok := z["path"].(string); ok && p != "" {
							zipPath = p
							break
						}
					}
				}
			}
		}
		if ver == "" || zipPath == "" {
			continue
		}
		out = append(out, PackageItem{
			ID:          "php-" + majorMinor,
			Name:        fmt.Sprintf("PHP %s (Portable x64)", ver),
			Version:     ver,
			Category:    "runtime",
			Description: fmt.Sprintf("Official PHP %s NTS for Windows with auto-configured php.ini.", ver),
			URL:         "https://windows.php.net/downloads/releases/" + zipPath,
			DestSubdir:  filepath.Join("bin", "php", "php-"+ver),
			FileType:    "zip",
		})
	}
	return out
}

var nginxZipRe = regexp.MustCompile(`href="/download/(nginx-([0-9]+\.[0-9]+\.[0-9]+)\.zip)"`)

func fetchLatestNginxWindows(client *http.Client) (string, string) {
	req, _ := http.NewRequest("GET", "https://nginx.org/en/download.html", nil)
	req.Header.Set("User-Agent", "OpenGon/0.2")
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		return "", ""
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", ""
	}
	matches := nginxZipRe.FindAllStringSubmatch(string(body), -1)
	if len(matches) == 0 {
		return "", ""
	}
	// matches[0] is Mainline, matches[1] is Stable (prefer Stable if present, else first)
	pick := matches[0]
	if len(matches) >= 2 {
		pick = matches[1]
	}
	return pick[2], "https://nginx.org/download/" + pick[1]
}

func fetchLatestMariaDBWindows(client *http.Client) (string, string) {
	req, _ := http.NewRequest("GET", "https://downloads.mariadb.org/rest-api/mariadb/", nil)
	req.Header.Set("User-Agent", "OpenGon/0.2")
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		return "", ""
	}
	defer resp.Body.Close()

	var data struct {
		MajorReleases []struct {
			ReleaseID     string `json:"release_id"`
			ReleaseStatus string `json:"release_status"`
		} `json:"major_releases"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", ""
	}

	var series string
	for _, r := range data.MajorReleases {
		if strings.EqualFold(r.ReleaseStatus, "Stable") {
			series = r.ReleaseID
			break
		}
	}
	if series == "" {
		return "", ""
	}

	req2, _ := http.NewRequest("GET", "https://downloads.mariadb.org/rest-api/mariadb/"+series+"/", nil)
	req2.Header.Set("User-Agent", "OpenGon/0.2")
	resp2, err := client.Do(req2)
	if err != nil || resp2.StatusCode != 200 {
		return "", ""
	}
	defer resp2.Body.Close()

	var detail struct {
		Releases map[string]struct {
			Files []struct {
				FileName string `json:"file_name"`
				FileURL  string `json:"file_download_url"`
			} `json:"files"`
		} `json:"releases"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&detail); err != nil {
		return "", ""
	}
	for ver, rel := range detail.Releases {
		for _, f := range rel.Files {
			if strings.HasSuffix(strings.ToLower(f.FileName), "-winx64.zip") && !strings.Contains(strings.ToLower(f.FileName), "debug") {
				return ver, f.FileURL
			}
		}
	}
	return "", ""
}

func fetchLatestNodeLTS(client *http.Client) (string, string) {
	resp, err := client.Get("https://nodejs.org/dist/index.json")
	if err != nil || resp.StatusCode != 200 {
		return "", ""
	}
	defer resp.Body.Close()

	var list []struct {
		Version string      `json:"version"`
		LTS     interface{} `json:"lts"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return "", ""
	}
	for _, item := range list {
		if ltsName, ok := item.LTS.(string); ok && ltsName != "" {
			url := fmt.Sprintf("https://nodejs.org/dist/%s/node-%s-win-x64.zip", item.Version, item.Version)
			return item.Version, url
		}
	}
	return "", ""
}

var heidiZipRe = regexp.MustCompile(`(HeidiSQL_([0-9]+\.[0-9]+)_64_Portable\.zip)`)

func fetchLatestHeidiSQL(client *http.Client) (string, string) {
	req, _ := http.NewRequest("GET", "https://www.heidisql.com/download.php", nil)
	req.Header.Set("User-Agent", "OpenGon/0.2")
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		return "", ""
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", ""
	}
	m := heidiZipRe.FindStringSubmatch(string(body))
	if len(m) < 3 {
		return "", ""
	}
	return m[2], "https://www.heidisql.com/downloads/releases/" + m[1]
}

func fetchLatestComposer(client *http.Client) string {
	resp, err := client.Get("https://getcomposer.org/versions")
	if err != nil || resp.StatusCode != 200 {
		return ""
	}
	defer resp.Body.Close()

	var data struct {
		Stable []struct {
			Version string `json:"version"`
		} `json:"stable"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil || len(data.Stable) == 0 {
		return ""
	}
	return data.Stable[0].Version
}

func fetchLatestPhpMyAdmin(client *http.Client) (string, string) {
	resp, err := client.Get("https://www.phpmyadmin.net/home_page/version.json")
	if err != nil || resp.StatusCode != 200 {
		return "", ""
	}
	defer resp.Body.Close()

	var v struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil || v.Version == "" {
		return "", ""
	}
	url := fmt.Sprintf("https://files.phpmyadmin.net/phpMyAdmin/%s/phpMyAdmin-%s-all-languages.zip", v.Version, v.Version)
	return v.Version, url
}

func fetchGitHubLatestAsset(client *http.Client, repo, suffix string) (string, string) {
	req, _ := http.NewRequest("GET", "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	req.Header.Set("User-Agent", "OpenGon/0.2")
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		return "", ""
	}
	defer resp.Body.Close()

	var rel struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return "", ""
	}
	for _, a := range rel.Assets {
		if strings.HasSuffix(strings.ToLower(a.Name), strings.ToLower(suffix)) && !strings.Contains(strings.ToLower(a.Name), "mysql") && !strings.Contains(strings.ToLower(a.Name), "en.php") {
			return rel.TagName, a.URL
		}
	}
	return "", ""
}

func (m *Manager) defaultCatalog() []PackageItem {
	items := []PackageItem{}

	if runtime.GOOS == "windows" {
		items = append(items,
			PackageItem{
				ID:          "php-8.4",
				Name:        "PHP 8.4 (Portable x64)",
				Category:    "runtime",
				Description: "Portable PHP 8.4 NTS for Windows with auto-configured php.ini.",
				URL:         "https://windows.php.net/downloads/releases/latest/php-8.4-nts-Win32-vs17-x64-latest.zip",
				DestSubdir:  filepath.Join("bin", "php", "php-8.4"),
				FileType:    "zip",
			},
			PackageItem{
				ID:          "php-8.3",
				Name:        "PHP 8.3 (Portable x64)",
				Category:    "runtime",
				Description: "Portable PHP 8.3 NTS for Windows with auto-configured php.ini.",
				URL:         "https://windows.php.net/downloads/releases/latest/php-8.3-nts-Win32-vs17-x64-latest.zip",
				DestSubdir:  filepath.Join("bin", "php", "php-8.3"),
				FileType:    "zip",
			},
			PackageItem{
				ID:          "nginx-win",
				Name:        "Nginx 1.26 (Portable)",
				Category:    "web",
				Description: "Fast, lightweight portable Nginx web server.",
				URL:         "https://nginx.org/download/nginx-1.26.3.zip",
				DestSubdir:  filepath.Join("bin", "nginx"),
				FileType:    "zip",
			},
			PackageItem{
				ID:          "apache-win",
				Name:        "Apache 2.4 (Portable x64)",
				Version:     "2.4",
				Category:    "web",
				Description: "Portable Apache HTTP Server for Windows (Apache Lounge VS17) with full .htaccess support.",
				URL:         "https://www.apachelounge.com/download/VS17/binaries/httpd-2.4.63-250207-win64-VS17.zip",
				DestSubdir:  filepath.Join("bin", "apache"),
				FileType:    "zip",
			},
			PackageItem{
				ID:          "mariadb-win",
				Name:        "MariaDB 11.4 LTS (Portable)",
				Category:    "database",
				Description: "Portable MariaDB SQL server (MySQL drop-in) with auto-init data dir.",
				URL:         "https://archive.mariadb.org/mariadb-11.4.4/winx64-packages/mariadb-11.4.4-winx64.zip",
				DestSubdir:  filepath.Join("bin", "mysql"),
				FileType:    "zip",
			},
			PackageItem{
				ID:          "postgres-win",
				Name:        "PostgreSQL 17 (Portable x64)",
				Version:     "17.4",
				Category:    "database",
				Description: "Official portable PostgreSQL 17 binaries for Windows with auto-initialized data directory.",
				URL:         "https://get.enterprisedb.com/postgresql/postgresql-17.4-1-windows-x64-binaries.zip",
				DestSubdir:  filepath.Join("bin", "postgres"),
				FileType:    "zip",
			},
			PackageItem{
				ID:          "node-22-win",
				Name:        "Node.js 22 LTS (Portable)",
				Category:    "runtime",
				Description: "Portable Node.js 22 LTS + npm for Windows.",
				URL:         "https://nodejs.org/dist/v22.14.0/node-v22.14.0-win-x64.zip",
				DestSubdir:  filepath.Join("bin", "node"),
				FileType:    "zip",
			},
			PackageItem{
				ID:          "heidisql-win",
				Name:        "HeidiSQL (Portable Desktop DB)",
				Category:    "tool",
				Description: "Classic lightweight Windows SQL client (bundled in Laragon).",
				URL:         "https://www.heidisql.com/downloads/releases/HeidiSQL_12.8_64_Portable.zip",
				DestSubdir:  filepath.Join("bin", "heidisql"),
				FileType:    "zip",
			},
			PackageItem{
				ID:          "redis-win",
				Name:        "Redis 5.0 (Portable)",
				Category:    "database",
				Description: "Portable Redis in-memory cache & queue server for Windows.",
				URL:         "https://github.com/tporadowski/redis/releases/download/v5.0.14.1/Redis-x64-5.0.14.1.zip",
				DestSubdir:  filepath.Join("bin", "redis"),
				FileType:    "zip",
			},
			PackageItem{
				ID:          "python-win",
				Name:        "Python 3.13 (Portable x64)",
				Category:    "runtime",
				Description: "Official embeddable portable Python 3.13 for Windows.",
				URL:         "https://www.python.org/ftp/python/3.13.2/python-3.13.2-embed-amd64.zip",
				DestSubdir:  filepath.Join("bin", "python", "python-3.13"),
				FileType:    "zip",
			},
			PackageItem{
				ID:          "go-win",
				Name:        "Go 1.24 (Portable x64)",
				Version:     "1.24.2",
				Category:    "runtime",
				Description: "Official portable Go programming language toolchain for Windows.",
				URL:         "https://go.dev/dl/go1.24.2.windows-amd64.zip",
				DestSubdir:  filepath.Join("bin", "go"),
				FileType:    "zip",
			},
			PackageItem{
				ID:          "mailpit-win",
				Name:        "Mailpit (Local Mail Catcher)",
				Category:    "tool",
				Description: "Captures local SMTP emails (port 1025) with web UI on port 8025.",
				URL:         "https://github.com/axllent/mailpit/releases/latest/download/mailpit-windows-amd64.zip",
				DestSubdir:  filepath.Join("bin", "mailpit"),
				FileType:    "zip",
			},
		)
	}

	// Cross-platform tools
	items = append(items,
		PackageItem{
			ID:          "composer",
			Name:        "Composer (PHP Package Manager)",
			Category:    "tool",
			Description: "Installs composer.phar into OpenGon bin/composer.",
			URL:         "https://getcomposer.org/download/latest-stable/composer.phar",
			DestSubdir:  filepath.Join("bin", "composer"),
			FileType:    "phar",
		},
		PackageItem{
			ID:          "adminer",
			Name:        "Adminer (Web DB Manager)",
			Category:    "tool",
			Description: "Single-file web UI for MySQL, PostgreSQL, SQLite & MongoDB.",
			URL:         "https://github.com/vrana/adminer/releases/download/v4.8.1/adminer-4.8.1.php",
			DestSubdir:  filepath.Join("etc", "apps", "adminer"),
			FileType:    "php-file",
		},
		PackageItem{
			ID:          "phpmyadmin",
			Name:        "phpMyAdmin 5.2 (All Languages)",
			Category:    "tool",
			Description: "Multilingual MySQL/MariaDB web administration interface.",
			URL:         "https://files.phpmyadmin.net/phpMyAdmin/5.2.2/phpMyAdmin-5.2.2-all-languages.zip",
			DestSubdir:  filepath.Join("etc", "apps", "phpmyadmin"),
			FileType:    "zip",
		},
		PackageItem{
			ID:          "phpmyadmin6",
			Name:        "phpMyAdmin 6 (PHP 8.4+)",
			Version:     "6.0-dev",
			Category:    "tool",
			Description: "Multilingual phpMyAdmin 6 snapshot compatible with PHP 8.4+ / 8.5 / 8.6.",
			URL:         "https://files.phpmyadmin.net/snapshots/phpMyAdmin-6.0+snapshot-all-languages.zip",
			DestSubdir:  filepath.Join("etc", "apps", "phpmyadmin6"),
			FileType:    "zip",
		},
	)

	return items
}

// InstallRecommendedStack installs a complete dev stack in 1 click (skipping already-installed packages).
func (m *Manager) InstallRecommendedStack() error {
	var ids []string
	if runtime.GOOS == "windows" {
		ids = []string{"php-8.4", "nginx-win", "mariadb-win", "composer", "adminer"}
	} else {
		if err := m.installLinuxSystemStack(); err != nil {
			return err
		}
		ids = []string{"composer", "adminer"}
	}

	catalog := m.Catalog()
	installedMap := map[string]bool{}
	for _, c := range catalog {
		if c.Installed {
			installedMap[c.ID] = true
		}
	}

	for _, id := range ids {
		if installedMap[id] {
			m.log("info", fmt.Sprintf("Skipping %s (already installed)", id))
			continue
		}
		if err := m.InstallPackage(id); err != nil {
			return fmt.Errorf("failed installing %s: %w", id, err)
		}
	}
	m.log("info", "Recommended stack installed successfully!")
	return nil
}

// UninstallPackage removes a portable package directory inside OpenGon RootDir (preserving user data/).
func (m *Manager) UninstallPackage(id string) error {
	var target *PackageItem
	for _, p := range m.Catalog() {
		if p.ID == id {
			cp := p
			target = &cp
			break
		}
	}
	if target == nil {
		return fmt.Errorf("package %q not found", id)
	}
	if strings.TrimSpace(target.DestSubdir) == "" {
		return fmt.Errorf("package %q has no target directory", id)
	}

	cfg := m.cfgMgr.Get()
	rootClean := filepath.Clean(cfg.RootDir)
	destDir := filepath.Clean(filepath.Join(rootClean, target.DestSubdir))

	// Safety guard: ensure destDir is strictly inside RootDir and not a top-level root/bin/etc/data folder
	if !strings.HasPrefix(strings.ToLower(destDir), strings.ToLower(rootClean)+string(os.PathSeparator)) {
		return fmt.Errorf("refusing to remove directory outside OpenGon root: %s", destDir)
	}
	rel, err := filepath.Rel(rootClean, destDir)
	if err != nil || rel == "." || rel == "bin" || rel == "etc" || rel == "www" || rel == "data" || rel == "usr" {
		return fmt.Errorf("refusing to remove protected directory: %s", destDir)
	}

	if _, err := os.Stat(destDir); os.IsNotExist(err) {
		return nil
	}
	if err := os.RemoveAll(destDir); err != nil {
		return fmt.Errorf("failed to remove %s (make sure no process is using it): %w", destDir, err)
	}
	m.log("info", fmt.Sprintf("Uninstalled %s (%s)", target.Name, destDir))
	return nil
}

// installLinuxSystemStack installs core runtimes (php, php-cgi, nginx, mariadb) using the distro package manager via pkexec.
func (m *Manager) installLinuxSystemStack() error {
	needPHP := !hasCommand("php")
	needCGI := !hasCommand("php-cgi")
	needNginx := !hasCommand("nginx")
	needDB := !hasCommand("mariadbd") && !hasCommand("mysqld")

	if !needPHP && !needCGI && !needNginx && !needDB {
		m.log("info", "Core Linux runtimes (php, php-cgi, nginx, mariadb) are already installed")
		return nil
	}

	var mgrName string
	var args []string
	switch {
	case hasCommand("pacman"):
		mgrName = "pacman"
		pkgs := []string{}
		if needPHP {
			pkgs = append(pkgs, "php")
		}
		if needCGI {
			pkgs = append(pkgs, "php-cgi")
		}
		if needNginx {
			pkgs = append(pkgs, "nginx")
		}
		if needDB {
			pkgs = append(pkgs, "mariadb")
		}
		args = append([]string{"pacman", "-S", "--noconfirm", "--needed"}, pkgs...)
	case hasCommand("apt-get"):
		mgrName = "apt-get"
		pkgs := []string{}
		if needPHP {
			pkgs = append(pkgs, "php", "php-mysql")
		}
		if needCGI {
			pkgs = append(pkgs, "php-cgi")
		}
		if needNginx {
			pkgs = append(pkgs, "nginx")
		}
		if needDB {
			pkgs = append(pkgs, "mariadb-server")
		}
		args = []string{"sh", "-c", "apt-get update && apt-get install -y " + strings.Join(pkgs, " ")}
	case hasCommand("dnf"):
		mgrName = "dnf"
		pkgs := []string{}
		if needPHP || needCGI {
			pkgs = append(pkgs, "php", "php-cli", "php-mysqlnd")
		}
		if needNginx {
			pkgs = append(pkgs, "nginx")
		}
		if needDB {
			pkgs = append(pkgs, "mariadb-server")
		}
		args = append([]string{"dnf", "install", "-y"}, pkgs...)
	case hasCommand("zypper"):
		mgrName = "zypper"
		pkgs := []string{}
		if needPHP {
			pkgs = append(pkgs, "php8")
		}
		if needCGI {
			pkgs = append(pkgs, "php8-fastcgi")
		}
		if needNginx {
			pkgs = append(pkgs, "nginx")
		}
		if needDB {
			pkgs = append(pkgs, "mariadb")
		}
		args = append([]string{"zypper", "--non-interactive", "install"}, pkgs...)
	default:
		return fmt.Errorf("no supported Linux package manager found (pacman, apt-get, dnf, zypper); please install php, php-cgi, nginx, and mariadb manually")
	}

	m.log("info", fmt.Sprintf("Installing Linux stack via %s (polkit authorization required)...", mgrName))
	m.emitProgress(DownloadProgress{
		PackageID: "linux-stack",
		Name:      fmt.Sprintf("System Stack (%s)", mgrName),
		Percent:   25,
		Stage:     "Installing php, php-cgi, nginx, mariadb...",
	})

	var cmd *exec.Cmd
	if os.Geteuid() == 0 {
		cmd = exec.Command(args[0], args[1:]...)
	} else if hasCommand("pkexec") {
		cmd = exec.Command("pkexec", args...)
	} else {
		return fmt.Errorf("pkexec not found; please run in terminal: sudo %s", strings.Join(args, " "))
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 260 {
			msg = msg[len(msg)-260:]
		}
		m.emitProgress(DownloadProgress{PackageID: "linux-stack", Name: "System Stack", Error: err.Error(), Done: true})
		return fmt.Errorf("%s install failed: %v (%s)", mgrName, err, msg)
	}

	// Initialize user-owned MariaDB data dir inside ~/opengon/data/mysql so it runs without root
	if hasCommand("mariadb-install-db") {
		dataDir := filepath.Join(m.cfgMgr.Get().RootDir, "data", "mysql")
		if _, err := os.Stat(filepath.Join(dataDir, "mysql")); os.IsNotExist(err) {
			_ = os.MkdirAll(dataDir, 0o755)
			initCmd := exec.Command("mariadb-install-db", "--datadir="+dataDir, "--auth-root-authentication-method=normal")
			_ = initCmd.Run()
		}
	}

	m.emitProgress(DownloadProgress{PackageID: "linux-stack", Name: "System Stack", Percent: 100, Stage: "Installed", Done: true})
	m.log("info", "Linux system stack installed successfully")
	return nil
}

func hasCommand(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// InstallPackage downloads, extracts, and post-configures a Quick-Add package by ID.
func (m *Manager) InstallPackage(id string) error {
	var target *PackageItem
	for _, p := range m.Catalog() {
		if p.ID == id {
			cp := p
			target = &cp
			break
		}
	}
	if target == nil {
		return fmt.Errorf("package %q not found", id)
	}

	cfg := m.cfgMgr.Get()
	destDir := filepath.Join(cfg.RootDir, target.DestSubdir)

	m.log("info", fmt.Sprintf("Downloading %s...", target.Name))
	m.emitProgress(DownloadProgress{PackageID: id, Name: target.Name, Percent: 5, Stage: "Downloading..."})

	req, err := http.NewRequest("GET", target.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "OpenGon/0.3")

	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		m.emitProgress(DownloadProgress{PackageID: id, Name: target.Name, Error: err.Error(), Done: true})
		m.log("error", fmt.Sprintf("Download failed: %v", err))
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		err := fmt.Errorf("download returned HTTP %d", resp.StatusCode)
		m.emitProgress(DownloadProgress{PackageID: id, Name: target.Name, Error: err.Error(), Done: true})
		return err
	}

	// Only create destDir AFTER download succeeds (prevents empty dirs on failure — Laragon #1460)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}

	switch target.FileType {
	case "php-file":
		outPath := filepath.Join(destDir, "index.php")
		if err := m.copyWithProgress(resp.Body, resp.ContentLength, outPath, id, target.Name); err != nil {
			return err
		}
	case "phar":
		outPath := filepath.Join(destDir, "composer.phar")
		if err := m.copyWithProgress(resp.Body, resp.ContentLength, outPath, id, target.Name); err != nil {
			return err
		}
		if runtime.GOOS == "windows" {
			_ = os.WriteFile(filepath.Join(destDir, "composer.bat"), []byte("@php \"%~dp0composer.phar\" %*\r\n"), 0o644)
		} else {
			_ = os.WriteFile(filepath.Join(destDir, "composer"), []byte("#!/bin/sh\nphp \"$(dirname \"$0\")/composer.phar\" \"$@\"\n"), 0o755)
		}
	default:
		tmpFile, err := os.CreateTemp("", "opengon-pkg-*.zip")
		if err != nil {
			return err
		}
		tmpPath := tmpFile.Name()
		tmpFile.Close()
		defer os.Remove(tmpPath)

		if err := m.copyWithProgress(resp.Body, resp.ContentLength, tmpPath, id, target.Name); err != nil {
			return err
		}

		m.emitProgress(DownloadProgress{PackageID: id, Name: target.Name, Percent: 90, Stage: "Extracting..."})
		m.log("info", fmt.Sprintf("Extracting %s...", target.Name))
		if err := unzip(tmpPath, destDir); err != nil {
			m.emitProgress(DownloadProgress{PackageID: id, Name: target.Name, Error: err.Error(), Done: true})
			return err
		}

		// Post-install auto-configuration (like Laragon!)
		m.postInstall(id, destDir)
	}

	m.emitProgress(DownloadProgress{PackageID: id, Name: target.Name, Percent: 100, Stage: "Installed", Done: true})
	m.log("info", fmt.Sprintf("Installed %s successfully!", target.Name))
	return nil
}

func (m *Manager) postInstall(id, destDir string) {
	// Auto-configure php.ini with essential extensions enabled
	if strings.HasPrefix(id, "php-") {
		devIni := filepath.Join(destDir, "php.ini-development")
		iniPath := filepath.Join(destDir, "php.ini")
		if raw, err := os.ReadFile(devIni); err == nil {
			content := string(raw)
			content = strings.ReplaceAll(content, ";extension_dir = \"ext\"", "extension_dir = \"ext\"")
			// Route PHP mail() to local Mailpit SMTP (fixes Laragon #1092)
			content = strings.ReplaceAll(content, "SMTP = localhost", "SMTP = 127.0.0.1")
			content = strings.ReplaceAll(content, "smtp_port = 25", "smtp_port = 1025")
			for _, ext := range []string{"curl", "fileinfo", "gd", "intl", "mbstring", "mysqli", "openssl", "pdo_mysql", "pdo_sqlite", "zip"} {
				content = strings.ReplaceAll(content, ";extension="+ext, "extension="+ext)
			}
			_ = os.WriteFile(iniPath, []byte(content), 0o644)
			m.log("info", "Auto-configured php.ini with common extensions enabled")
		}
	}

	// Auto-initialize MariaDB data directory on Windows
	if id == "mariadb-win" {
		_ = filepath.WalkDir(destDir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.EqualFold(d.Name(), "mariadb-install-db.exe") {
				dataDir := filepath.Join(filepath.Dir(filepath.Dir(path)), "data")
				if _, err := os.Stat(dataDir); os.IsNotExist(err) {
					m.log("info", "Initializing MariaDB data directory...")
					cmd := exec.Command(path, "--datadir="+dataDir)
					cmdutil.HideWindow(cmd)
					_ = cmd.Run()
				}
				return filepath.SkipAll
			}
			return nil
		})
	}

	// Auto-initialize PostgreSQL data directory (user: postgres, trust local)
	if id == "postgres-win" {
		_ = filepath.WalkDir(destDir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.EqualFold(d.Name(), "initdb.exe") {
				dataDir := filepath.Join(m.cfgMgr.Get().RootDir, "data", "postgres")
				if _, err := os.Stat(filepath.Join(dataDir, "PG_VERSION")); os.IsNotExist(err) {
					_ = os.MkdirAll(dataDir, 0o755)
					m.log("info", "Initializing PostgreSQL data directory (user: postgres)...")
					cmd := exec.Command(path, "-D", dataDir, "-U", "postgres", "-A", "trust", "-E", "UTF8")
					cmdutil.HideWindow(cmd)
					_ = cmd.Run()
				}
				return filepath.SkipAll
			}
			return nil
		})
	}
}

func (m *Manager) copyWithProgress(r io.Reader, total int64, outPath, id, name string) error {
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	buf := make([]byte, 32*1024)
	var written int64
	lastPct := 0
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			written += int64(n)
			if total > 0 {
				pct := int(float64(written) / float64(total) * 85)
				if pct > lastPct+4 {
					lastPct = pct
					m.emitProgress(DownloadProgress{
						PackageID: id,
						Name:      name,
						Percent:   pct,
						Stage:     fmt.Sprintf("Downloading (%d%%)...", pct),
					})
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// CreateFrameworkProject runs full Laragon-style Quick-Create (WordPress, Laravel, CodeIgniter, Symfony, Vite).
func (m *Manager) CreateFrameworkProject(name, framework string) (string, error) {
	clean := sanitizeName(name)
	if clean == "" {
		return "", fmt.Errorf("invalid project name")
	}

	cfg := m.cfgMgr.Get()
	projectDir := filepath.Join(cfg.WWWDir, clean)
	if _, err := os.Stat(projectDir); err == nil {
		return "", fmt.Errorf("project %q already exists", clean)
	}

	switch framework {
	case "wordpress":
		m.log("info", fmt.Sprintf("Downloading latest WordPress for %q...", clean))
		client := &http.Client{Timeout: 5 * time.Minute}
		resp, err := client.Get("https://wordpress.org/latest.zip")
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()

		tmpFile, err := os.CreateTemp("", "opengon-wp-*.zip")
		if err != nil {
			return "", err
		}
		tmpPath := tmpFile.Name()
		defer os.Remove(tmpPath)

		if _, err := io.Copy(tmpFile, resp.Body); err != nil {
			tmpFile.Close()
			return "", err
		}
		tmpFile.Close()

		m.log("info", "Extracting WordPress...")
		if err := unzipStripTopDir(tmpPath, projectDir); err != nil {
			return "", err
		}
		m.log("info", fmt.Sprintf("WordPress project %q created at %s", clean, projectDir))
		return projectDir, nil

	case "laravel":
		return m.runComposerCreate(cfg.WWWDir, clean, "laravel/laravel")
	case "codeigniter":
		return m.runComposerCreate(cfg.WWWDir, clean, "codeigniter4/appstarter")
	case "symfony":
		return m.runComposerCreate(cfg.WWWDir, clean, "symfony/skeleton")
	case "vite":
		npmBin, err := exec.LookPath("npm")
		if err != nil {
			return "", fmt.Errorf("npm not found in PATH")
		}
		m.log("info", fmt.Sprintf("Creating Vite project %q...", clean))
		cmd := exec.Command(npmBin, "create", "vite@latest", clean, "--", "--template", "vanilla")
		cmd.Dir = cfg.WWWDir
		cmdutil.HideWindow(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil {
			m.log("error", string(out))
			return "", fmt.Errorf("vite create failed: %w", err)
		}
		m.log("info", fmt.Sprintf("Vite project %q created at %s", clean, projectDir))
		return projectDir, nil
	default:
		return "", fmt.Errorf("unsupported framework: %s", framework)
	}
}

func (m *Manager) runComposerCreate(wwwDir, name, pkg string) (string, error) {
	composerBin, err := exec.LookPath("composer")
	if err != nil {
		// Check OpenGon's portable composer.bat / composer
		portable := filepath.Join(m.cfgMgr.Get().RootDir, "bin", "composer", "composer.bat")
		if runtime.GOOS != "windows" {
			portable = filepath.Join(m.cfgMgr.Get().RootDir, "bin", "composer", "composer")
		}
		if _, serr := os.Stat(portable); serr == nil {
			composerBin = portable
		} else {
			return "", fmt.Errorf("composer not found — install Composer from Tools → Quick Add")
		}
	}
	m.log("info", fmt.Sprintf("Running composer create-project %s %s...", pkg, name))
	cmd := exec.Command(composerBin, "create-project", "--prefer-dist", pkg, name)
	cmd.Dir = wwwDir
	cmdutil.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		m.log("error", string(out))
		return "", fmt.Errorf("composer create-project failed: %w", err)
	}
	projectDir := filepath.Join(wwwDir, name)
	m.log("info", fmt.Sprintf("Created %s project at %s", pkg, projectDir))
	return projectDir, nil
}

func unzip(src, dest string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		fpath := filepath.Join(dest, f.Name)
		if !strings.HasPrefix(filepath.Clean(fpath), filepath.Clean(dest)+string(os.PathSeparator)) {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(fpath, 0o755)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(fpath), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		outFile, err := os.OpenFile(fpath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(outFile, rc)
		outFile.Close()
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func unzipStripTopDir(src, dest string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	for _, f := range r.File {
		parts := strings.SplitN(filepath.ToSlash(f.Name), "/", 2)
		if len(parts) < 2 || parts[1] == "" {
			continue
		}
		fpath := filepath.Join(dest, filepath.FromSlash(parts[1]))
		if !strings.HasPrefix(filepath.Clean(fpath), filepath.Clean(dest)+string(os.PathSeparator)) {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(fpath, 0o755)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(fpath), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		outFile, err := os.OpenFile(fpath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(outFile, rc)
		outFile.Close()
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func sanitizeName(name string) string {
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
