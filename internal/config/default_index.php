<?php
if (isset($_GET['info'])) {
    phpinfo();
    exit;
}

$phpVersion = phpversion();
$osFamily   = PHP_OS_FAMILY;
$serverSoft = $_SERVER['SERVER_SOFTWARE'] ?? 'OpenGon Server';
$docRoot    = __DIR__;

// Detect domain suffix from usr/opengon.json if available
$suffix = '.test';
$cfgFile = dirname($docRoot) . DIRECTORY_SEPARATOR . 'usr' . DIRECTORY_SEPARATOR . 'opengon.json';
if (is_file($cfgFile)) {
    $cfg = json_decode((string) file_get_contents($cfgFile), true);
    if (!empty($cfg['domainSuffix'])) {
        $suffix = $cfg['domainSuffix'];
    }
}

function detectFramework(string $dir): array {
    if (is_file($dir . '/artisan') && is_dir($dir . '/public')) return ['Laravel', '#f43f5e'];
    if (is_file($dir . '/wp-config.php') || is_dir($dir . '/wp-includes')) return ['WordPress', '#38bdf8'];
    if (is_file($dir . '/go.mod')) return ['Go', '#22d3ee'];
    if (is_file($dir . '/Cargo.toml')) return ['Rust', '#fb923c'];
    if (is_file($dir . '/manage.py')) return ['Django', '#34d399'];
    if (is_file($dir . '/app.py') || is_file($dir . '/main.py') || is_file($dir . '/requirements.txt') || is_file($dir . '/pyproject.toml')) return ['Python', '#facc15'];
    if (is_file($dir . '/Gemfile')) return ['Ruby', '#fb7185'];
    if (is_file($dir . '/pom.xml') || is_file($dir . '/build.gradle')) return ['Java', '#f97316'];
    if (is_file($dir . '/package.json')) {
        if (is_file($dir . '/next.config.js') || is_file($dir . '/next.config.mjs') || is_file($dir . '/next.config.ts')) return ['Next.js', '#e4e4e7'];
        if (is_file($dir . '/vite.config.js') || is_file($dir . '/vite.config.ts')) return ['Vite', '#a78bfa'];
        return ['Node.js', '#4ade80'];
    }
    if (is_file($dir . '/index.php') || is_dir($dir . '/public')) return ['PHP', '#818cf8'];
    return ['Static', '#94a3b8'];
}

$sites = [];
foreach (scandir($docRoot) ?: [] as $entry) {
    if ($entry === '.' || $entry === '..' || str_starts_with($entry, '.')) continue;
    $full = $docRoot . DIRECTORY_SEPARATOR . $entry;
    if (!is_dir($full)) continue;
    [$fw, $color] = detectFramework($full);
    $proxyPort = '';
    if (is_file($full . '/.opengon-proxy')) {
        $proxyPort = trim((string) file_get_contents($full . '/.opengon-proxy'));
    }
    $domain = strtolower(preg_replace('/[^a-zA-Z0-9_-]/', '-', $entry)) . $suffix;
    $sites[] = [
        'name'      => $entry,
        'domain'    => $domain,
        'url'       => 'http://' . $domain,
        'framework' => $fw,
        'color'     => $color,
        'proxyPort' => $proxyPort,
        'modified'  => date('M d, H:i', filemtime($full) ?: time()),
    ];
}
usort($sites, fn($a, $b) => strcasecmp($a['name'], $b['name']));
$extCount = count(get_loaded_extensions());
?>
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>OpenGon — Localhost Command Center</title>
  <style>
    :root {
      --bg: #09090b;
      --surface: rgba(255, 255, 255, 0.03);
      --surface-hover: rgba(255, 255, 255, 0.06);
      --border: rgba(255, 255, 255, 0.08);
      --border-strong: rgba(255, 255, 255, 0.16);
      --text: #fafafa;
      --text-soft: #a1a1aa;
      --muted: #71717a;
      --accent: #38bdf8;
      --green: #34d399;
      --font-sans: "Segoe UI", -apple-system, BlinkMacSystemFont, Inter, system-ui, sans-serif;
      --font-mono: "Cascadia Code", "SF Mono", ui-monospace, Consolas, monospace;
    }

    * { box-sizing: border-box; }

    body {
      margin: 0;
      min-height: 100vh;
      font-family: var(--font-sans);
      background-color: var(--bg);
      color: var(--text);
      -webkit-font-smoothing: antialiased;
      background-image:
        radial-gradient(ellipse 75% 45% at 50% -12%, rgba(56, 189, 248, 0.14), transparent 70%),
        linear-gradient(rgba(255, 255, 255, 0.028) 1px, transparent 1px),
        linear-gradient(90deg, rgba(255, 255, 255, 0.028) 1px, transparent 1px);
      background-size: 100% 100%, 40px 40px, 40px 40px;
    }

    .wrap {
      max-width: 1020px;
      margin: 0 auto;
      padding: 40px 24px 64px;
    }

    /* Top Bar */
    .topbar {
      display: flex;
      align-items: center;
      justify-content: space-between;
      flex-wrap: wrap;
      gap: 16px;
      padding-bottom: 24px;
      border-bottom: 1px solid var(--border);
    }

    .brand {
      display: flex;
      align-items: center;
      gap: 12px;
    }

    .brand-icon {
      width: 38px;
      height: 38px;
      border-radius: 10px;
      background: linear-gradient(145deg, #0ea5e9, #0969da);
      display: grid;
      place-items: center;
      box-shadow: 0 0 0 1px rgba(255,255,255,0.16), 0 8px 24px rgba(14, 165, 233, 0.28);
    }

    .brand-title {
      font-size: 18px;
      font-weight: 700;
      letter-spacing: -0.02em;
      display: flex;
      align-items: center;
      gap: 8px;
    }

    .live-pill {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      font-size: 11px;
      font-family: var(--font-mono);
      color: var(--green);
      background: rgba(52, 211, 153, 0.1);
      border: 1px solid rgba(52, 211, 153, 0.25);
      padding: 2px 8px;
      border-radius: 999px;
    }

    .live-dot {
      width: 6px;
      height: 6px;
      border-radius: 50%;
      background: var(--green);
      box-shadow: 0 0 8px var(--green);
    }

    .brand-sub {
      font-size: 12.5px;
      color: var(--muted);
      font-family: var(--font-mono);
      margin-top: 2px;
    }

    .top-actions {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
    }

    .btn {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      padding: 7px 13px;
      border-radius: 8px;
      font-size: 12.5px;
      font-weight: 500;
      color: var(--text);
      background: var(--surface);
      border: 1px solid var(--border);
      text-decoration: none;
      cursor: pointer;
      transition: all 0.15s ease;
    }
    .btn:hover {
      background: var(--surface-hover);
      border-color: var(--border-strong);
    }
    .btn-accent {
      background: rgba(56, 189, 248, 0.12);
      border-color: rgba(56, 189, 248, 0.35);
      color: #7dd3fc;
    }
    .btn-accent:hover {
      background: rgba(56, 189, 248, 0.2);
      border-color: rgba(56, 189, 248, 0.55);
    }

    /* Telemetry Strip */
    .telemetry {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
      gap: 12px;
      margin: 24px 0 32px;
    }

    .stat-card {
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 12px;
      padding: 14px 16px;
    }

    .stat-label {
      font-size: 11px;
      text-transform: uppercase;
      letter-spacing: 0.08em;
      color: var(--muted);
      font-family: var(--font-mono);
    }

    .stat-val {
      margin-top: 6px;
      font-size: 15px;
      font-weight: 600;
      font-family: var(--font-mono);
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }

    /* Projects Header & Search */
    .section-bar {
      display: flex;
      align-items: center;
      justify-content: space-between;
      flex-wrap: wrap;
      gap: 12px;
      margin-bottom: 16px;
    }

    .section-title {
      font-size: 14px;
      font-weight: 600;
      letter-spacing: -0.01em;
      display: flex;
      align-items: center;
      gap: 8px;
    }

    .count-badge {
      font-family: var(--font-mono);
      font-size: 11px;
      color: var(--text-soft);
      background: var(--surface);
      border: 1px solid var(--border);
      padding: 2px 7px;
      border-radius: 6px;
    }

    .search-wrap {
      position: relative;
      width: 280px;
      max-width: 100%;
    }

    .search-input {
      width: 100%;
      background: rgba(0, 0, 0, 0.4);
      border: 1px solid var(--border);
      border-radius: 9px;
      padding: 8px 54px 8px 12px;
      color: var(--text);
      font-size: 13px;
      font-family: inherit;
      outline: none;
      transition: border-color 0.15s, box-shadow 0.15s;
    }
    .search-input:focus {
      border-color: rgba(56, 189, 248, 0.6);
      box-shadow: 0 0 0 3px rgba(56, 189, 248, 0.12);
    }

    .kbd {
      position: absolute;
      right: 8px;
      top: 50%;
      transform: translateY(-50%);
      font-family: var(--font-mono);
      font-size: 10.5px;
      color: var(--muted);
      background: var(--surface);
      border: 1px solid var(--border);
      padding: 2px 6px;
      border-radius: 5px;
      pointer-events: none;
    }

    /* Sites Grid */
    .sites-grid {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(295px, 1fr));
      gap: 12px;
    }

    .site-card {
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 12px;
      padding: 16px;
      display: flex;
      flex-direction: column;
      justify-content: space-between;
      gap: 14px;
      transition: border-color 0.18s, background 0.18s, transform 0.18s;
    }

    .site-card:hover {
      background: var(--surface-hover);
      border-color: var(--border-strong);
      transform: translateY(-1px);
    }

    .site-top {
      display: flex;
      align-items: flex-start;
      justify-content: space-between;
      gap: 10px;
    }

    .site-name {
      font-size: 15px;
      font-weight: 600;
      letter-spacing: -0.01em;
    }

    .site-domain {
      font-family: var(--font-mono);
      font-size: 12px;
      color: var(--text-soft);
      margin-top: 3px;
    }

    .fw-badge {
      font-family: var(--font-mono);
      font-size: 11px;
      font-weight: 600;
      padding: 2px 8px;
      border-radius: 6px;
      border: 1px solid var(--border);
      background: rgba(255, 255, 255, 0.04);
      white-space: nowrap;
    }

    .site-footer {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 8px;
      padding-top: 10px;
      border-top: 1px solid var(--border);
    }

    .site-meta {
      font-family: var(--font-mono);
      font-size: 11px;
      color: var(--muted);
    }

    .site-btns {
      display: flex;
      gap: 6px;
    }

    .btn-xs {
      padding: 4px 10px;
      font-size: 12px;
      border-radius: 6px;
    }

    .empty {
      grid-column: 1 / -1;
      text-align: center;
      padding: 40px 20px;
      border: 1px dashed var(--border);
      border-radius: 12px;
      color: var(--muted);
      font-size: 13.5px;
    }

    .footer {
      margin-top: 48px;
      padding-top: 20px;
      border-top: 1px solid var(--border);
      display: flex;
      justify-content: space-between;
      flex-wrap: wrap;
      gap: 10px;
      font-size: 12px;
      color: var(--muted);
      font-family: var(--font-mono);
    }
  </style>
</head>
<body>
  <div class="wrap">
    <header class="topbar">
      <div class="brand">
        <div class="brand-icon" aria-hidden="true">
          <svg width="24" height="24" viewBox="0 0 64 64" fill="none">
            <path d="M14 34c0-11 8-19 19-19 10 0 18 7 18 17 0 6-2 10 3 12 2 1 5-1 5-3" stroke="#fff" stroke-width="5.5" stroke-linecap="round"/>
            <path d="M16 32v18a4 4 0 0 0 8 0v-6h12v6a4 4 0 0 0 8 0V32" fill="#fff"/>
            <ellipse cx="28" cy="31" rx="7" ry="9" fill="#cfe6ff"/>
            <circle cx="42" cy="27" r="2.6" fill="#0969da"/>
          </svg>
        </div>
        <div>
          <div class="brand-title">
            OpenGon
            <span class="live-pill"><span class="live-dot"></span>ONLINE</span>
          </div>
          <div class="brand-sub"><?= htmlspecialchars($docRoot) ?></div>
        </div>
      </div>

      <div class="top-actions">
        <a href="?info=1" class="btn">phpinfo()</a>
        <a href="http://127.0.0.1:8088" target="_blank" rel="noopener" class="btn">Adminer</a>
        <a href="http://127.0.0.1:8025" target="_blank" rel="noopener" class="btn">Mailpit</a>
      </div>
    </header>

    <section class="telemetry">
      <div class="stat-card">
        <div class="stat-label">PHP Runtime</div>
        <div class="stat-val" style="color:var(--accent);">PHP <?= htmlspecialchars($phpVersion) ?></div>
      </div>
      <div class="stat-card">
        <div class="stat-label">Web Server</div>
        <div class="stat-val" title="<?= htmlspecialchars($serverSoft) ?>"><?= htmlspecialchars($serverSoft) ?></div>
      </div>
      <div class="stat-card">
        <div class="stat-label">Environment</div>
        <div class="stat-val"><?= htmlspecialchars($osFamily) ?> &middot; <?= $extCount ?> ext</div>
      </div>
      <div class="stat-card">
        <div class="stat-label">Local Projects</div>
        <div class="stat-val"><?= count($sites) ?> site<?= count($sites) === 1 ? '' : 's' ?></div>
      </div>
    </section>

    <div class="section-bar">
      <div class="section-title">
        Local Projects
        <span class="count-badge" id="site-count"><?= count($sites) ?></span>
      </div>
      <div class="search-wrap">
        <input type="text" id="search" class="search-input" placeholder="Search projects..." autocomplete="off" />
        <span class="kbd">Ctrl K</span>
      </div>
    </div>

    <section class="sites-grid" id="sites-grid">
      <?php if (empty($sites)): ?>
        <div class="empty">
          No project folders found in <code><?= htmlspecialchars($docRoot) ?></code> yet.<br />
          Create a project with <strong>+ New App</strong> in OpenGon to see it here automatically.
        </div>
      <?php else: ?>
        <?php foreach ($sites as $s): ?>
          <article class="site-card" data-search="<?= htmlspecialchars(strtolower($s['name'] . ' ' . $s['framework'] . ' ' . $s['domain'])) ?>">
            <div class="site-top">
              <div>
                <div class="site-name"><?= htmlspecialchars($s['name']) ?></div>
                <div class="site-domain"><?= htmlspecialchars($s['domain']) ?><?= $s['proxyPort'] ? ' &rarr; :' . htmlspecialchars($s['proxyPort']) : '' ?></div>
              </div>
              <span class="fw-badge" style="color:<?= htmlspecialchars($s['color']) ?>;border-color:<?= htmlspecialchars($s['color']) ?>40;">
                <?= htmlspecialchars($s['framework']) ?>
              </span>
            </div>
            <div class="site-footer">
              <span class="site-meta"><?= htmlspecialchars($s['modified']) ?></span>
              <div class="site-btns">
                <button type="button" class="btn btn-xs" onclick="copyUrl('<?= htmlspecialchars($s['url'], ENT_QUOTES) ?>', this)">Copy</button>
                <a href="<?= htmlspecialchars($s['url']) ?>" target="_blank" rel="noopener" class="btn btn-xs btn-accent">Open &nearr;</a>
              </div>
            </div>
          </article>
        <?php endforeach; ?>
      <?php endif; ?>
    </section>

    <footer class="footer">
      <span>OpenGon v1.0 &middot; MIT Open Source</span>
      <span>Press <strong>Ctrl+K</strong> or <strong>/</strong> to filter projects</span>
    </footer>
  </div>

  <script>
    const input = document.getElementById('search');
    const cards = Array.from(document.querySelectorAll('.site-card'));
    const countEl = document.getElementById('site-count');

    function filterSites() {
      const q = (input.value || '').trim().toLowerCase();
      let shown = 0;
      cards.forEach((c) => {
        const match = !q || c.dataset.search.includes(q);
        c.style.display = match ? '' : 'none';
        if (match) shown++;
      });
      if (countEl) countEl.textContent = shown;
    }

    input.addEventListener('input', filterSites);
    window.addEventListener('keydown', (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        input.focus();
      } else if (e.key === '/' && document.activeElement !== input) {
        e.preventDefault();
        input.focus();
      } else if (e.key === 'Escape' && document.activeElement === input) {
        input.value = '';
        filterSites();
        input.blur();
      }
    });

    function copyUrl(url, btn) {
      navigator.clipboard?.writeText(url).then(() => {
        const orig = btn.textContent;
        btn.textContent = 'Copied';
        setTimeout(() => (btn.textContent = orig), 1200);
      });
    }
  </script>
</body>
</html>
