package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengon/internal/cmdutil"
	"opengon/internal/config"
	"opengon/internal/dbstudio"
	mailmgr "opengon/internal/mail"
	"opengon/internal/packages"
	rtmgr "opengon/internal/runtime"
	"opengon/internal/service"
	"opengon/internal/ssl"
	"opengon/internal/supporter"
	"opengon/internal/system"
	"opengon/internal/tools"
	"opengon/internal/tray"
	"opengon/internal/updater"
	"opengon/internal/vhost"
	"opengon/internal/watcher"
)

// PHPExtResult bundles the active php.ini path and its extensions list.
type PHPExtResult struct {
	IniPath    string               `json:"iniPath"`
	Extensions []rtmgr.PHPExtension `json:"extensions"`
}

// App binds the full OpenGon engine to the Wails desktop UI.
type App struct {
	ctx      context.Context
	cfgMgr   *config.Manager
	svcMgr   *service.Manager
	vhostMgr *vhost.Manager
	rtMgr    *rtmgr.Manager
	pkgMgr   *packages.Manager
	toolsMgr     *tools.Manager
	dbMgr        *dbstudio.Manager
	supporterMgr *supporter.Manager
	mailMgr      *mailmgr.Manager
	wwwWatch     *watcher.Watcher
}

// NewApp initializes all core managers.
func NewApp() *App {
	cfgMgr, err := config.NewManager()
	if err != nil {
		panic(fmt.Errorf("init config: %w", err))
	}
	svcMgr := service.NewManager(cfgMgr)
	vhostMgr := vhost.NewManager(cfgMgr)
	rtMgr := rtmgr.NewManager(cfgMgr)
	pkgMgr := packages.NewManager(cfgMgr, svcMgr.AppendLog)
	toolsMgr := tools.NewManager(cfgMgr, pkgMgr, svcMgr.AppendLog)
	dbMgr := dbstudio.NewManager(cfgMgr.Get().RootDir)
	supporterMgr := supporter.NewManager(cfgMgr.Get().RootDir)
	mailMgr := mailmgr.NewManager(cfgMgr.Get().RootDir)

	app := &App{
		cfgMgr:       cfgMgr,
		svcMgr:       svcMgr,
		vhostMgr:     vhostMgr,
		rtMgr:        rtMgr,
		pkgMgr:       pkgMgr,
		toolsMgr:     toolsMgr,
		dbMgr:        dbMgr,
		supporterMgr: supporterMgr,
		mailMgr:      mailMgr,
	}

	app.wwwWatch = watcher.NewWatcher(cfgMgr, func() {
		// Only regenerate local vhost config files in background — never pop up surprise UAC prompts!
		if res, err := app.vhostMgr.SyncConfigsOnly(); err == nil {
			app.svcMgr.AppendLog("watcher", "info", fmt.Sprintf("Detected www/ change — updated %d site config(s)", res.SitesCount))
		}
		if app.ctx != nil {
			sites, _ := app.GetSites()
			wailsRuntime.EventsEmit(app.ctx, "sites:updated", sites)
		}
	})

	return app
}

func (a *App) onSecondInstanceLaunch(_ options.SecondInstanceData) {
	if a.ctx != nil {
		wailsRuntime.WindowUnminimise(a.ctx)
		wailsRuntime.WindowShow(a.ctx)
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	a.svcMgr.SetCallbacks(
		func() {
			if a.ctx != nil {
				wailsRuntime.EventsEmit(a.ctx, "services:updated", a.svcMgr.List())
			}
		},
		func(entry service.LogEntry) {
			if a.ctx != nil {
				wailsRuntime.EventsEmit(a.ctx, "services:log", entry)
			}
		},
	)

	a.pkgMgr.SetProgressCallback(func(p packages.DownloadProgress) {
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "packages:progress", p)
		}
	})

	a.wwwWatch.Start()
	tray.Start(tray.Callbacks{
		OnShow: func() {
			if a.ctx != nil {
				wailsRuntime.WindowShow(a.ctx)
				wailsRuntime.WindowUnminimise(a.ctx)
			}
		},
		OnStartAll: func() {
			a.StartAllServices()
		},
		OnStopAll: func() {
			a.StopAllServices()
		},
		OnQuit: func() {
			if a.ctx != nil {
				wailsRuntime.Quit(a.ctx)
			}
		},
	})

	a.svcMgr.AppendLog("opengon", "info", "OpenGon v1.0 ready (100% Free & Open-Source • MIT)")
	if a.cfgMgr.Get().AutoStartAll {
		a.svcMgr.StartAll()
	}
}

func (a *App) shutdown(ctx context.Context) {
	tray.Stop()
	if a.wwwWatch != nil {
		a.wwwWatch.Stop()
	}
	a.toolsMgr.StopAll()
	a.svcMgr.StopAll()
}

// --- Config ---

func (a *App) GetConfig() config.Config {
	return a.cfgMgr.Get()
}

func (a *App) SaveConfig(cfg config.Config) (config.Config, error) {
	if err := a.cfgMgr.Save(cfg); err != nil {
		return a.cfgMgr.Get(), err
	}
	a.svcMgr.Discover()
	a.svcMgr.AppendLog("opengon", "info", "Configuration saved")
	return a.cfgMgr.Get(), nil
}

// --- Services ---

func (a *App) GetServices() []service.ServiceInfo {
	return a.svcMgr.List()
}

func (a *App) RescanServices() []service.ServiceInfo {
	list := a.svcMgr.Discover()
	a.svcMgr.AppendLog("opengon", "info", "Rescanned local services & runtimes")
	return list
}

func (a *App) StartService(id string) error   { return a.svcMgr.Start(id) }
func (a *App) StopService(id string) error    { return a.svcMgr.Stop(id) }
func (a *App) RestartService(id string) error { return a.svcMgr.Restart(id) }
func (a *App) StartAllServices() []string {
	if a.cfgMgr.Get().AutoVirtualHosts {
		_, _ = a.vhostMgr.SyncAll()
	}
	return a.svcMgr.StartAll()
}
func (a *App) StopAllServices()               { a.svcMgr.StopAll() }

// --- Logs ---

func (a *App) GetLogs() []service.LogEntry { return a.svcMgr.GetLogs() }
func (a *App) ClearLogs()                  { a.svcMgr.ClearLogs() }

// --- Sites, Quick-Create & VHosts ---

func (a *App) GetSites() ([]vhost.Site, error) {
	sites, err := a.vhostMgr.ListSites()
	if err != nil {
		return nil, err
	}
	for i := range sites {
		sites[i].DevRunning = a.toolsMgr.IsSiteDevRunning(sites[i].Name)
	}
	return sites, nil
}

func (a *App) SetSiteProxyPort(siteName string, port int) error {
	if err := a.vhostMgr.SetSiteProxyPort(siteName, port); err != nil {
		return err
	}
	_, _ = a.vhostMgr.SyncAll()
	for _, s := range a.svcMgr.List() {
		if s.ID == "nginx" && s.Status == service.StatusRunning {
			_ = a.svcMgr.Restart("nginx")
			break
		}
	}
	a.svcMgr.AppendLog("vhost", "info", fmt.Sprintf("Set proxy port for %s -> %d", siteName, port))
	return nil
}

func (a *App) StartSiteDev(siteName, projectDir, command string) error {
	return a.toolsMgr.StartSiteDev(siteName, projectDir, command)
}

func (a *App) StopSiteDev(siteName string) {
	a.toolsMgr.StopSiteDev(siteName)
}

// SmartOpenSite ensures the site's hosts entry, web server, and (if non-PHP) dev server are all running, then opens the site in the browser.
func (a *App) SmartOpenSite(siteName string) error {
	sites, err := a.GetSites()
	if err != nil {
		return err
	}
	var target *vhost.Site
	for i := range sites {
		if strings.EqualFold(sites[i].Name, siteName) {
			target = &sites[i]
			break
		}
	}
	if target == nil {
		return fmt.Errorf("site %q not found", siteName)
	}

	// 1. Sync vhosts & hosts (only triggers UAC if domain is missing)
	if a.cfgMgr.Get().AutoVirtualHosts {
		_, _ = a.vhostMgr.SyncAll()
	}

	// 2. Ensure a web server is running
	webRunning := false
	for _, s := range a.svcMgr.List() {
		if s.Category == "web" && s.Status == service.StatusRunning {
			webRunning = true
			break
		}
	}
	if !webRunning {
		a.svcMgr.StartAll()
	}

	// 3. If it's a Node/Python/Go/Ruby/Rust site with a dev server, auto-start it!
	if target.DevCommand != "" && !a.toolsMgr.IsSiteDevRunning(target.Name) {
		if err := a.toolsMgr.StartSiteDev(target.Name, target.Path, target.DevCommand); err != nil {
			return err
		}
		if target.ProxyPort > 0 {
			for i := 0; i < 20; i++ {
				conn, derr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", target.ProxyPort), 80*time.Millisecond)
				if derr == nil {
					_ = conn.Close()
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
		}
	}

	return system.OpenBrowser(target.URL)
}

func (a *App) SetSitePHP(siteName, phpBin string) error {
	if err := a.vhostMgr.SetSitePHP(siteName, phpBin); err != nil {
		return err
	}
	_, _ = a.vhostMgr.SyncAll()
	for _, s := range a.svcMgr.List() {
		if s.ID == "nginx" && s.Status == service.StatusRunning {
			_ = a.svcMgr.Restart("nginx")
			break
		}
	}
	a.svcMgr.AppendLog("vhost", "info", fmt.Sprintf("Set PHP for %s -> %s", siteName, phpBin))
	return nil
}

func (a *App) OpenInEditor(projectPath string) error {
	for _, bin := range []string{"code", "cursor", "windsurf"} {
		if p, err := exec.LookPath(bin); err == nil {
			cmd := exec.Command(p, projectPath)
			cmdutil.HideWindow(cmd)
			return cmd.Start()
		}
	}
	return fmt.Errorf("VS Code ('code') not found in PATH")
}

func (a *App) ReadSiteEnv(projectPath string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(projectPath, ".env"))
	return string(raw), err
}

func (a *App) SaveSiteEnv(projectPath, content string) error {
	if err := os.WriteFile(filepath.Join(projectPath, ".env"), []byte(content), 0o644); err != nil {
		return err
	}
	a.svcMgr.AppendLog("vhost", "info", fmt.Sprintf("Saved .env for %s", filepath.Base(projectPath)))
	return nil
}

func (a *App) RunArtisan(projectPath, action string) (string, error) {
	phpBin := a.cfgMgr.Get().ActivePHP
	if raw, err := os.ReadFile(filepath.Join(projectPath, ".opengon-php")); err == nil && strings.TrimSpace(string(raw)) != "" {
		phpBin = strings.TrimSpace(string(raw))
	}
	if phpBin == "" {
		if p, err := exec.LookPath("php"); err == nil {
			phpBin = p
		}
	}
	if phpBin == "" {
		return "", fmt.Errorf("PHP binary not found")
	}

	var args []string
	switch action {
	case "migrate":
		args = []string{"artisan", "migrate", "--force"}
	case "clear":
		args = []string{"artisan", "optimize:clear"}
	default:
		return "", fmt.Errorf("unsupported artisan action: %s", action)
	}

	cmd := exec.Command(phpBin, args...)
	cmd.Dir = projectPath
	cmdutil.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		a.svcMgr.AppendLog("artisan", "error", text)
		return text, fmt.Errorf("artisan %s failed: %s", action, text)
	}
	a.svcMgr.AppendLog("artisan", "info", fmt.Sprintf("[%s] artisan %s: OK", filepath.Base(projectPath), action))
	return text, nil
}

func (a *App) CreateSite(name, template string) (vhost.Site, error) {
	switch template {
	case "wordpress", "laravel", "codeigniter", "symfony", "vite":
		dir, err := a.pkgMgr.CreateFrameworkProject(name, template)
		if err != nil {
			return vhost.Site{}, err
		}
		sites, _ := a.vhostMgr.ListSites()
		for _, s := range sites {
			if filepath.Clean(s.Path) == filepath.Clean(dir) {
				return s, nil
			}
		}
		return vhost.Site{Name: name, Path: dir, DocRoot: dir}, nil
	default:
		site, err := a.vhostMgr.CreateQuickSite(name, template)
		if err != nil {
			return vhost.Site{}, err
		}
		a.svcMgr.AppendLog("vhost", "info", fmt.Sprintf("Created %s project %q at %s", template, site.Name, site.Path))
		return site, nil
	}
}

func (a *App) SyncVHosts() (vhost.SyncResult, error) {
	res, err := a.vhostMgr.SyncAll()
	if err != nil {
		return res, err
	}
	a.svcMgr.AppendLog("vhost", "info", fmt.Sprintf("Synced %d site(s) — %s", res.SitesCount, res.HostsMessage))
	return res, nil
}

func (a *App) BackupSite(name string) (string, error) {
	outPath, err := a.vhostMgr.BackupSite(name)
	if err != nil {
		return "", err
	}
	a.svcMgr.AppendLog("vhost", "info", fmt.Sprintf("Created snapshot for %s -> %s", name, outPath))
	return outPath, nil
}

// --- Multi-Version Runtime Switcher & PHP Extensions ---

func (a *App) GetVersions(kind string) []rtmgr.VersionItem {
	return a.rtMgr.DiscoverVersions(kind)
}

func (a *App) SetActiveRuntime(kind, binPath string) (config.Config, error) {
	cfg := a.cfgMgr.Get()
	switch kind {
	case "php":
		cfg.ActivePHP = binPath
	case "node":
		cfg.ActiveNode = binPath
	default:
		return cfg, fmt.Errorf("unsupported runtime kind: %s", kind)
	}
	if err := a.cfgMgr.Save(cfg); err != nil {
		return cfg, err
	}
	a.svcMgr.Discover()
	a.svcMgr.AppendLog("runtime", "info", fmt.Sprintf("Switched active %s to %s", kind, binPath))
	return a.cfgMgr.Get(), nil
}

func (a *App) GetPHPExtensions() (PHPExtResult, error) {
	exts, iniPath, err := a.rtMgr.ListPHPExtensions()
	if err != nil {
		return PHPExtResult{IniPath: iniPath}, err
	}
	return PHPExtResult{IniPath: iniPath, Extensions: exts}, nil
}

func (a *App) TogglePHPExtension(extName string, enable bool) error {
	if err := a.rtMgr.TogglePHPExtension(extName, enable); err != nil {
		return err
	}
	state := "disabled"
	if enable {
		state = "enabled"
	}
	a.svcMgr.AppendLog("php", "info", fmt.Sprintf("PHP extension '%s' %s in php.ini", extName, state))
	return nil
}

func (a *App) ReadPHPIni() (string, error) {
	p, err := a.rtMgr.GetActivePHPIni()
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(p)
	return string(raw), err
}

func (a *App) SavePHPIni(content string) error {
	p, err := a.rtMgr.GetActivePHPIni()
	if err != nil {
		return err
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		return err
	}
	a.svcMgr.AppendLog("php", "info", "Saved php.ini")
	return nil
}

// --- Quick-Add Packages ---

func (a *App) GetPackageCatalog() []packages.PackageItem {
	return a.pkgMgr.Catalog()
}

func (a *App) RefreshPackageCatalog() []packages.PackageItem {
	return a.pkgMgr.RefreshCatalog()
}

func (a *App) InstallPackage(id string) error {
	if err := a.pkgMgr.InstallPackage(id); err != nil {
		return err
	}
	a.svcMgr.Discover()
	return nil
}

func (a *App) UninstallPackage(id string) error {
	// Stop related running services first so Windows/Linux doesn't lock binaries during removal
	switch {
	case strings.HasPrefix(id, "php-"):
		_ = a.svcMgr.Stop("php-server")
		_ = a.svcMgr.Stop("nginx")
	case id == "nginx-win":
		_ = a.svcMgr.Stop("nginx")
	case id == "apache-win":
		_ = a.svcMgr.Stop("apache")
	case id == "mariadb-win":
		_ = a.svcMgr.Stop("mysql")
	case id == "postgres-win":
		_ = a.svcMgr.Stop("postgres")
	case id == "redis-win":
		_ = a.svcMgr.Stop("redis")
	case id == "mailpit-win":
		_ = a.svcMgr.Stop("mailpit")
	}

	if err := a.pkgMgr.UninstallPackage(id); err != nil {
		return err
	}

	// Clear ActivePHP / ActiveNode if the removed binary no longer exists
	cfg := a.cfgMgr.Get()
	changed := false
	if cfg.ActivePHP != "" {
		if _, err := os.Stat(cfg.ActivePHP); os.IsNotExist(err) {
			cfg.ActivePHP = ""
			changed = true
		}
	}
	if cfg.ActiveNode != "" {
		if _, err := os.Stat(cfg.ActiveNode); os.IsNotExist(err) {
			cfg.ActiveNode = ""
			changed = true
		}
	}
	if changed {
		_ = a.cfgMgr.Save(cfg)
	}

	a.svcMgr.Discover()
	return nil
}

func (a *App) InstallRecommendedStack() error {
	if err := a.pkgMgr.InstallRecommendedStack(); err != nil {
		return err
	}
	a.svcMgr.Discover()
	return nil
}

// --- Built-in Database Studio (HeidiSQL-style Sessions + MySQL & PostgreSQL) ---

func (a *App) DBListSessions() []dbstudio.Session {
	return a.dbMgr.ListSessions()
}

func (a *App) DBSaveSession(s dbstudio.Session) ([]dbstudio.Session, error) {
	return a.dbMgr.SaveSession(s)
}

func (a *App) DBDeleteSession(id string) ([]dbstudio.Session, error) {
	return a.dbMgr.DeleteSession(id)
}

func (a *App) LaunchHeidiSQL() (string, error) {
	return a.toolsMgr.LaunchHeidiSQL()
}

func (a *App) DBTestConnection(c dbstudio.ConnConfig) (string, error) {
	return a.dbMgr.TestConnection(c)
}

func (a *App) DBListDatabases(c dbstudio.ConnConfig) ([]dbstudio.DatabaseOverview, error) {
	return a.dbMgr.ListDatabasesOverview(c)
}

func (a *App) DBCreateDatabase(c dbstudio.ConnConfig, name string) error {
	if err := a.dbMgr.CreateDatabase(c, name); err != nil {
		return err
	}
	a.svcMgr.AppendLog("dbstudio", "info", fmt.Sprintf("Created database %q", name))
	return nil
}

func (a *App) DBDropDatabase(c dbstudio.ConnConfig, name string) error {
	if err := a.dbMgr.DropDatabase(c, name); err != nil {
		return err
	}
	a.svcMgr.AppendLog("dbstudio", "warn", fmt.Sprintf("Dropped database %q", name))
	return nil
}

func (a *App) DBListTables(c dbstudio.ConnConfig) ([]dbstudio.TableInfo, error) {
	return a.dbMgr.ListTables(c)
}

func (a *App) DBBrowseTable(c dbstudio.ConnConfig, table string) (dbstudio.QueryResult, error) {
	return a.dbMgr.BrowseTable(c, table, 100)
}

func (a *App) DBDescribeTable(c dbstudio.ConnConfig, table string) (dbstudio.QueryResult, error) {
	return a.dbMgr.DescribeTable(c, table)
}

func (a *App) DBExecuteQuery(c dbstudio.ConnConfig, query string) (dbstudio.QueryResult, error) {
	return a.dbMgr.ExecuteQuery(c, query)
}

func (a *App) DBExportDatabase(c dbstudio.ConnConfig) (string, error) {
	backupsDir := filepath.Join(a.cfgMgr.Get().RootDir, "data", "backups")
	outPath, err := a.dbMgr.ExportDatabase(c, backupsDir)
	if err != nil {
		return "", err
	}
	a.svcMgr.AppendLog("dbstudio", "info", fmt.Sprintf("Exported %s to %s", c.Database, outPath))
	return outPath, nil
}

func (a *App) DBImportSQL(c dbstudio.ConnConfig) (dbstudio.QueryResult, error) {
	if a.ctx == nil {
		return dbstudio.QueryResult{}, fmt.Errorf("app context unavailable")
	}
	sqlPath, err := wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title: "Select SQL File to Import",
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "SQL Files (*.sql)", Pattern: "*.sql"},
		},
	})
	if err != nil || sqlPath == "" {
		return dbstudio.QueryResult{}, fmt.Errorf("import cancelled")
	}
	res, err := a.dbMgr.ImportSQLFile(c, sqlPath)
	if err != nil {
		return res, err
	}
	a.svcMgr.AppendLog("dbstudio", "info", fmt.Sprintf("Imported %s into %s", filepath.Base(sqlPath), c.Database))
	return res, nil
}

// --- Database, Procfile, PATH & Share Tunnel ---

func (a *App) OpenDatabaseUI() (string, error) {
	return a.toolsMgr.OpenDatabaseUI()
}

func (a *App) CreateDatabase(dbName, user, password string) error {
	return a.toolsMgr.CreateDatabase(dbName, user, password)
}

func (a *App) GetProcfileText() (string, error)  { return a.toolsMgr.GetProcfileText() }
func (a *App) SaveProcfileText(c string) error   { return a.toolsMgr.SaveProcfileText(c) }
func (a *App) ListProcfile() []tools.ProcEntry   { return a.toolsMgr.ListProcfile() }
func (a *App) StartProc(name string) error       { return a.toolsMgr.StartProc(name) }
func (a *App) StopProc(name string) error        { return a.toolsMgr.StopProc(name) }

func (a *App) AddToPath() (string, error)        { return a.toolsMgr.AddToPath() }
func (a *App) StartShareTunnel() (string, error) { return a.toolsMgr.StartShareTunnel() }
func (a *App) StopShareTunnel()                  { a.toolsMgr.StopShareTunnel() }

func (a *App) ReadHostsFile() (string, error) {
	raw, err := os.ReadFile(vhost.HostsFilePath())
	return string(raw), err
}

func (a *App) SaveHostsFile(content string) error {
	if err := vhost.WriteHostsFile(content); err != nil {
		return err
	}
	a.svcMgr.AppendLog("tools", "info", "Saved system hosts file")
	return nil
}

// --- SSL ---

func (a *App) GetSSLStatus() ssl.CertInfo {
	return ssl.GetStatus(a.cfgMgr.SSLDir())
}

func (a *App) GenerateSSL() (ssl.CertInfo, error) {
	sites, _ := a.vhostMgr.ListSites()
	domains := make([]string, 0, len(sites))
	for _, s := range sites {
		domains = append(domains, s.Domain)
	}
	info, err := ssl.GenerateLocalCerts(a.cfgMgr.SSLDir(), domains)
	if err != nil {
		return info, err
	}
	a.svcMgr.AppendLog("ssl", "info", fmt.Sprintf("Generated local SSL certs in %s", a.cfgMgr.SSLDir()))
	return info, nil
}

func (a *App) TrustSSLCA() (string, error) {
	msg, err := ssl.TrustRootCA(a.cfgMgr.SSLDir())
	if err != nil {
		return "", err
	}
	a.svcMgr.AppendLog("ssl", "info", msg)
	return msg, nil
}

// EnableHTTPS performs 1-click HTTPS setup: generates certs, trusts Root CA, enables SSL, syncs vhosts, and reloads active web server.
func (a *App) EnableHTTPS() (string, error) {
	if _, err := a.GenerateSSL(); err != nil {
		return "", err
	}
	trustMsg, trustErr := ssl.TrustRootCA(a.cfgMgr.SSLDir())
	if trustErr != nil {
		a.svcMgr.AppendLog("ssl", "warn", trustErr.Error())
		trustMsg = trustErr.Error()
	} else {
		a.svcMgr.AppendLog("ssl", "info", trustMsg)
	}

	cfg := a.cfgMgr.Get()
	cfg.SSLEnabled = true
	if err := a.cfgMgr.Save(cfg); err != nil {
		return "", err
	}
	_, _ = a.vhostMgr.SyncAll()

	for _, s := range a.svcMgr.List() {
		if (s.ID == "nginx" || s.ID == "apache") && s.Status == service.StatusRunning {
			_ = a.svcMgr.Restart(s.ID)
		}
	}

	a.svcMgr.AppendLog("ssl", "info", "HTTPS enabled for all local *.test sites")
	return "HTTPS enabled! " + trustMsg, nil
}

func (a *App) CheckAppUpdate() updater.ReleaseInfo {
	return updater.CheckLatest(updater.DefaultRepo)
}

func (a *App) InstallAppUpdate(assetURL, assetName string) (string, error) {
	a.svcMgr.AppendLog("updater", "info", fmt.Sprintf("Downloading update %s...", assetName))
	msg, err := updater.DownloadAndInstall(assetURL, assetName)
	if err != nil {
		a.svcMgr.AppendLog("updater", "error", err.Error())
		return msg, err
	}
	a.svcMgr.AppendLog("updater", "info", msg)
	// On Windows, close the running instance so the NSIS installer can cleanly overwrite OpenGon.exe
	if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(assetName), ".exe") {
		go func() {
			time.Sleep(700 * time.Millisecond)
			a.svcMgr.StopAll()
			tray.Stop()
			if a.ctx != nil {
				wailsRuntime.Quit(a.ctx)
			}
		}()
	}
	return msg, nil
}

func (a *App) GetAppVersion() string {
	return updater.CurrentVersion
}

func (a *App) SetAutorun(enable bool) (string, error) {
	msg, err := system.SetAutorun(enable)
	if err != nil {
		return "", err
	}
	a.svcMgr.AppendLog("system", "info", msg)
	return msg, nil
}

// --- Supporter & Donation ---

func (a *App) GetSupporterStatus() supporter.Status {
	return a.supporterMgr.Status()
}

func (a *App) ActivateSupporterKey(key string) (supporter.Status, error) {
	st, err := a.supporterMgr.Activate(key)
	if err != nil {
		return st, err
	}
	a.svcMgr.AppendLog("supporter", "info", fmt.Sprintf("Activated %s badge for %s", st.TierLabel, st.Name))
	return st, nil
}

func (a *App) DeactivateSupporterKey() error {
	if err := a.supporterMgr.Deactivate(); err != nil {
		return err
	}
	a.svcMgr.AppendLog("supporter", "info", "Supporter key deactivated")
	return nil
}

func (a *App) GetDonationLinks() supporter.DonationLinks {
	return supporter.GetDonationLinks()
}

// --- Mail Catcher & Mail Sender ---

func (a *App) GetMailConfig() mailmgr.Config {
	return a.mailMgr.Get()
}

func (a *App) SaveMailConfig(cfg mailmgr.Config) (mailmgr.Config, error) {
	saved, err := a.mailMgr.Save(cfg)
	if err != nil {
		return saved, err
	}
	// Wire php.ini sendmail_path (when enabled) or Mailpit (when disabled)
	if iniPath, err := a.rtMgr.GetActivePHPIni(); err == nil && iniPath != "" {
		cliPath := resolveOpenGonCLIPath(a.cfgMgr.Get().RootDir)
		_ = mailmgr.ApplyToPHPIni(iniPath, saved.Enabled, cliPath)
	}
	mode := "Mail Catcher (Mailpit 127.0.0.1:1025)"
	if saved.Enabled {
		mode = fmt.Sprintf("Mail Sender (%s:%d)", saved.Host, saved.Port)
	}
	a.svcMgr.AppendLog("mail", "info", "Saved mail config — active mode: "+mode)
	return saved, nil
}

func (a *App) SendTestMail(to string) error {
	if err := a.mailMgr.SendTestEmail(to); err != nil {
		a.svcMgr.AppendLog("mail", "error", "Test mail failed: "+err.Error())
		return err
	}
	a.svcMgr.AppendLog("mail", "info", "Test email sent successfully to "+to)
	return nil
}

func (a *App) GetMailLaravelEnv() string {
	return a.mailMgr.LaravelEnvSnippet()
}

func resolveOpenGonCLIPath(rootDir string) string {
	name := "opengon-cli"
	if runtime.GOOS == "windows" {
		name = "opengon-cli.exe"
	}
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), name)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return filepath.Join(rootDir, name)
}

// --- System Actions ---

func (a *App) GetSystemInfo() system.SystemInfo { return system.GetSystemInfo() }

func (a *App) InspectDefaultPorts() []system.PortStatus {
	cfg := a.cfgMgr.Get()
	ports := []system.PortStatus{
		{Port: cfg.HTTPPort, Label: "HTTP (Web)"},
		{Port: cfg.HTTPSPort, Label: "HTTPS (SSL)"},
		{Port: cfg.MySQLPort, Label: "MySQL / MariaDB"},
		{Port: cfg.PostgresPort, Label: "PostgreSQL"},
		{Port: cfg.RedisPort, Label: "Redis"},
		{Port: cfg.MailpitPort, Label: "Mailpit UI"},
	}
	return system.InspectPorts(ports)
}

func (a *App) InspectPort(port int) system.PortStatus {
	return system.InspectPort(port, fmt.Sprintf("Port %d", port))
}

func (a *App) KillPortPID(pid int) error {
	if err := system.KillPID(pid); err != nil {
		return err
	}
	a.svcMgr.AppendLog("ports", "info", fmt.Sprintf("Terminated process PID %d", pid))
	a.svcMgr.Discover()
	return nil
}

func (a *App) OpenWeb() error {
	cfg := a.cfgMgr.Get()
	return system.OpenBrowser(fmt.Sprintf("http://127.0.0.1:%d", cfg.HTTPPort))
}

func (a *App) OpenURL(url string) error     { return system.OpenBrowser(url) }
func (a *App) OpenRootFolder() error        { return system.OpenFolder(a.cfgMgr.Get().WWWDir) }
func (a *App) OpenFolder(path string) error { return system.OpenFolder(path) }
func (a *App) OpenSSLFolder() error         { return system.OpenFolder(a.cfgMgr.SSLDir()) }
func (a *App) OpenEtcFolder() error         { return system.OpenFolder(filepath.Join(a.cfgMgr.Get().RootDir, "etc")) }
func (a *App) OpenTerminal() error             { return system.OpenTerminal(a.cfgMgr.Get().WWWDir) }
func (a *App) OpenTerminalAt(path string) error { return system.OpenTerminal(path) }
