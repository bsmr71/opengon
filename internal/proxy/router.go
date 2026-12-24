package proxy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"opengon/internal/cmdutil"
	"opengon/internal/config"
	"opengon/internal/vhost"
)

type phpWorker struct {
	docRoot string
	phpBin  string
	port    int
	cmd     *exec.Cmd
	proxy   *httputil.ReverseProxy
}

// Router is OpenGon's built-in VirtualHost HTTP server that routes *.test domains
// directly to each project's detected DocRoot (e.g. Laravel public/, WordPress, PHP).
type Router struct {
	mu           sync.Mutex
	cfgMgr       *config.Manager
	vhostMgr     *vhost.Manager
	logFn        func(source, level, msg string)
	server       *http.Server
	workers      map[string]*phpWorker
	phpBin       string
	routerScript string
	running      bool
	port         int
}

func NewRouter(cfgMgr *config.Manager, logFn func(source, level, msg string)) *Router {
	return &Router{
		cfgMgr:   cfgMgr,
		vhostMgr: vhost.NewManager(cfgMgr),
		logFn:    logFn,
		workers:  make(map[string]*phpWorker),
	}
}

func (r *Router) log(level, msg string) {
	if r.logFn != nil {
		r.logFn("web-router", level, msg)
	}
}

func (r *Router) IsRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

// Start launches the VirtualHost HTTP router on the configured HTTPPort.
func (r *Router) Start(phpBin string) error {
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return nil
	}
	cfg := r.cfgMgr.Get()
	port := cfg.HTTPPort
	if port == 0 {
		port = 80
	}
	r.phpBin = phpBin
	r.port = port

	// Write universal PHP front-controller router script (handles Laravel/WP/CI clean URLs)
	scriptPath := filepath.Join(cfg.RootDir, "etc", "opengon-router.php")
	script := `<?php
$uri = urldecode(parse_url($_SERVER['REQUEST_URI'], PHP_URL_PATH));
$docRoot = $_SERVER['DOCUMENT_ROOT'];
$fullPath = $docRoot . $uri;

// Serve existing static files directly
if ($uri !== '/' && is_file($fullPath)) {
    return false;
}

// Serve directory index if exists
if (is_dir($fullPath)) {
    if (is_file(rtrim($fullPath, '/\\') . DIRECTORY_SEPARATOR . 'index.php')) {
        require rtrim($fullPath, '/\\') . DIRECTORY_SEPARATOR . 'index.php';
        return true;
    }
    if (is_file(rtrim($fullPath, '/\\') . DIRECTORY_SEPARATOR . 'index.html')) {
        readfile(rtrim($fullPath, '/\\') . DIRECTORY_SEPARATOR . 'index.html');
        return true;
    }
}

// Fallback to front controller index.php (Laravel, WordPress, Symfony, CodeIgniter)
if (is_file($docRoot . DIRECTORY_SEPARATOR . 'index.php')) {
    $_SERVER['SCRIPT_FILENAME'] = $docRoot . DIRECTORY_SEPARATOR . 'index.php';
    $_SERVER['SCRIPT_NAME'] = '/index.php';
    require $docRoot . DIRECTORY_SEPARATOR . 'index.php';
    return true;
}

http_response_code(404);
echo "<h1>404 Not Found</h1><p>OpenGon could not find index.php in " . htmlspecialchars($docRoot) . "</p>";
`
	_ = os.MkdirAll(filepath.Dir(scriptPath), 0o755)
	_ = os.WriteFile(scriptPath, []byte(script), 0o644)
	r.routerScript = scriptPath

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		r.mu.Unlock()
		return fmt.Errorf("port %d is already in use (%w)", port, err)
	}

	srv := &http.Server{Handler: http.HandlerFunc(r.handleHTTP)}
	r.server = srv
	r.running = true
	r.mu.Unlock()

	r.log("info", fmt.Sprintf("VirtualHost Router listening on http://127.0.0.1:%d (supports *.test & Laravel public/)", port))

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			r.log("error", fmt.Sprintf("Router error: %v", err))
		}
		r.mu.Lock()
		r.running = false
		r.mu.Unlock()
	}()

	return nil
}

// Stop shuts down the HTTP router and all spawned PHP site workers.
func (r *Router) Stop() {
	r.mu.Lock()
	srv := r.server
	r.server = nil
	r.running = false
	workers := r.workers
	r.workers = make(map[string]*phpWorker)
	r.mu.Unlock()

	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}

	for _, w := range workers {
		if w.cmd != nil && w.cmd.Process != nil {
			_ = w.cmd.Process.Kill()
		}
	}
	r.log("info", "VirtualHost Router stopped")
}

func (r *Router) handleHTTP(w http.ResponseWriter, req *http.Request) {
	host := req.Host
	if idx := strings.Index(host, ":"); idx != -1 {
		host = host[:idx]
	}
	host = strings.ToLower(strings.TrimSpace(host))

	sites, _ := r.vhostMgr.ListSites()
	cfg := r.cfgMgr.Get()

	// 1. Match by VirtualHost domain (e.g. absensi.test or sub.absensi.test)
	var matched *vhost.Site
	for i := range sites {
		d := strings.ToLower(sites[i].Domain)
		if host == d || strings.HasSuffix(host, "."+d) {
			matched = &sites[i]
			break
		}
	}

	// 2. If accessed via localhost/127.0.0.1/<project>/..., redirect to pretty domain or serve its DocRoot!
	if matched == nil && (host == "localhost" || host == "127.0.0.1") {
		trimmed := strings.TrimPrefix(req.URL.Path, "/")
		seg := strings.SplitN(trimmed, "/", 2)[0]
		if seg != "" {
			for i := range sites {
				if strings.EqualFold(sites[i].Name, seg) {
					matched = &sites[i]
					// Strip /<project> prefix so the site's router sees /...
					rest := strings.TrimPrefix(req.URL.Path, "/"+seg)
					if rest == "" {
						rest = "/"
					}
					req.URL.Path = rest
					break
				}
			}
		}
	}

	// Universal Reverse Proxy for Node.js, Python, Go, Rust, Ruby, Java sites (.opengon-proxy)
	if matched != nil && matched.ProxyPort > 0 {
		target, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", matched.ProxyPort))
		if err == nil {
			rp := httputil.NewSingleHostReverseProxy(target)
			orig := rp.Director
			rp.Director = func(outReq *http.Request) {
				origHost := outReq.Host
				orig(outReq)
				outReq.Host = origHost
				outReq.Header.Set("X-Forwarded-Host", origHost)
			}
			rp.ServeHTTP(w, req)
			return
		}
	}

	docRoot := cfg.WWWDir
	siteKey := "__root__"
	sitePHP := ""
	if matched != nil {
		docRoot = matched.DocRoot
		siteKey = strings.ToLower(matched.Name)
		sitePHP = matched.PHPBin
	}

	worker, err := r.getOrSpawnWorker(siteKey, docRoot, sitePHP)
	if err != nil {
		http.Error(w, "OpenGon Worker Error: "+err.Error(), http.StatusBadGateway)
		return
	}

	worker.proxy.ServeHTTP(w, req)
}

func (r *Router) getOrSpawnWorker(siteKey, docRoot, overridePHP string) (*phpWorker, error) {
	r.mu.Lock()
	phpBin := r.phpBin
	if overridePHP != "" {
		if _, err := os.Stat(overridePHP); err == nil {
			phpBin = overridePHP
		}
	}
	if w, ok := r.workers[siteKey]; ok && w.docRoot == docRoot && w.phpBin == phpBin && w.cmd != nil && w.cmd.Process != nil {
		r.mu.Unlock()
		return w, nil
	}
	// If PHP version changed for this site, stop the old worker first
	if old, ok := r.workers[siteKey]; ok && old.cmd != nil && old.cmd.Process != nil {
		_ = old.cmd.Process.Kill()
		delete(r.workers, siteKey)
	}
	routerScript := r.routerScript
	r.mu.Unlock()

	if phpBin == "" {
		return nil, fmt.Errorf("PHP binary not configured")
	}

	freePort, err := pickFreePort()
	if err != nil {
		return nil, err
	}

	addr := fmt.Sprintf("127.0.0.1:%d", freePort)
	cmd := exec.Command(phpBin, "-S", addr, "-t", docRoot, routerScript)
	cmd.Dir = docRoot
	cmdutil.HideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	// Wait briefly until PHP worker accepts connections
	for i := 0; i < 30; i++ {
		conn, err := net.DialTimeout("tcp", addr, 80*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	targetURL, _ := url.Parse("http://" + addr)
	rp := httputil.NewSingleHostReverseProxy(targetURL)
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		origHost := req.Host
		origDirector(req)
		req.Host = origHost
		req.Header.Set("X-Forwarded-Host", origHost)
	}

	w := &phpWorker{
		docRoot: docRoot,
		phpBin:  phpBin,
		port:    freePort,
		cmd:     cmd,
		proxy:   rp,
	}

	r.mu.Lock()
	r.workers[siteKey] = w
	r.mu.Unlock()

	r.log("info", fmt.Sprintf("Spawned PHP worker for %s (%s) on :%d", siteKey, docRoot, freePort))

	go func() {
		_ = cmd.Wait()
		r.mu.Lock()
		if cur, ok := r.workers[siteKey]; ok && cur == w {
			delete(r.workers, siteKey)
		}
		r.mu.Unlock()
	}()

	return w, nil
}

func pickFreePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}
