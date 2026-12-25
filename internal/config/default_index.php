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
$suffix  = '.test';
$cfgFile = dirname($docRoot) . DIRECTORY_SEPARATOR . 'usr' . DIRECTORY_SEPARATOR . 'opengon.json';
if (is_file($cfgFile)) {
    $raw = (string) file_get_contents($cfgFile);
    $raw = preg_replace('/^\xEF\xBB\xBF/', '', $raw);
    $cfg = json_decode((string) $raw, true);
    if (!empty($cfg['domainSuffix'])) {
        $suffix = $cfg['domainSuffix'];
    }
}

function detectStack(string $dir): string {
    if (is_file($dir . '/artisan') && is_dir($dir . '/public')) return 'Laravel';
    if (is_file($dir . '/wp-config.php') || is_dir($dir . '/wp-includes')) return 'WordPress';
    if (is_file($dir . '/go.mod')) return 'Go';
    if (is_file($dir . '/Cargo.toml')) return 'Rust';
    if (is_file($dir . '/manage.py')) return 'Django';
    if (is_file($dir . '/app.py') || is_file($dir . '/main.py') || is_file($dir . '/requirements.txt') || is_file($dir . '/pyproject.toml')) return 'Python';
    if (is_file($dir . '/Gemfile')) return 'Ruby';
    if (is_file($dir . '/pom.xml') || is_file($dir . '/build.gradle')) return 'Java';
    if (is_file($dir . '/package.json')) {
        if (is_file($dir . '/next.config.js') || is_file($dir . '/next.config.mjs') || is_file($dir . '/next.config.ts')) return 'Next.js';
        if (is_file($dir . '/vite.config.js') || is_file($dir . '/vite.config.ts')) return 'Vite';
        return 'Node.js';
    }
    if (is_file($dir . '/index.php') || is_dir($dir . '/public')) return 'PHP';
    return 'Static';
}

function formatPhpPin(string $raw): string {
    $raw = trim($raw);
    if ($raw === '') return '';
    if (preg_match('/(\d+\.\d+(?:\.\d+)?)/', $raw, $m)) {
        return 'PHP ' . $m[1];
    }
    return $raw;
}

$sites = [];
foreach (scandir($docRoot) ?: [] as $entry) {
    if ($entry === '.' || $entry === '..' || str_starts_with($entry, '.')) continue;
    $full = $docRoot . DIRECTORY_SEPARATOR . $entry;
    if (!is_dir($full)) continue;

    $stack     = detectStack($full);
    $proxyPort = is_file($full . '/.opengon-proxy') ? trim((string) file_get_contents($full . '/.opengon-proxy')) : '';
    $phpPin    = is_file($full . '/.opengon-php') ? formatPhpPin((string) file_get_contents($full . '/.opengon-php')) : '';
    $domain    = strtolower((string) preg_replace('/[^a-zA-Z0-9_-]/', '-', $entry)) . $suffix;

    $runtimeLabel = 'Default';
    if ($proxyPort !== '') {
        $runtimeLabel = 'Proxy :' . ltrim($proxyPort, ':');
    } elseif ($phpPin !== '') {
        $runtimeLabel = $phpPin;
    }

    $sites[] = [
        'name'      => $entry,
        'domain'    => $domain,
        'url'       => 'http://' . $domain,
        'stack'     => $stack,
        'proxyPort' => $proxyPort,
        'runtime'   => $runtimeLabel,
        'isCustom'  => ($proxyPort !== '' || $phpPin !== ''),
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
  <title>OpenGon — Localhost</title>
  <script>
    (function () {
      var saved = localStorage.getItem('opengon-localhost-theme');
      var dark = saved ? saved === 'dark' : window.matchMedia('(prefers-color-scheme: dark)').matches;
      document.documentElement.setAttribute('data-theme', dark ? 'dark' : 'light');
    })();
  </script>
  <style>
    :root,
    [data-theme="light"] {
      --bg: #ffffff;
      --bg-subtle: #fafafa;
      --row-hover: #f6f8fa;
      --border: #e5e7eb;
      --border-strong: #d1d5db;
      --text: #111827;
      --text-secondary: #4b5563;
      --text-muted: #6b7280;
      --text-faint: #9ca3af;
      --accent: #0969da;
      --mark-bg: #111827;
      --mark-fg: #ffffff;
      --font-sans: -apple-system, BlinkMacSystemFont, "Segoe UI", Inter, Helvetica, Arial, sans-serif;
      --font-mono: ui-monospace, "SF Mono", "Cascadia Code", Consolas, monospace;
    }

    [data-theme="dark"] {
      --bg: #0c0d0f;
      --bg-subtle: #111317;
      --row-hover: #14171c;
      --border: #20232a;
      --border-strong: #2e333d;
      --text: #f3f4f6;
      --text-secondary: #b4bcc8;
      --text-muted: #8b949e;
      --text-faint: #636c76;
      --accent: #58a6ff;
      --mark-bg: #f3f4f6;
      --mark-fg: #0c0d0f;
    }

    * { box-sizing: border-box; }

    html, body {
      margin: 0;
      padding: 0;
      background: var(--bg);
      color: var(--text);
      font-family: var(--font-sans);
      font-size: 14px;
      line-height: 1.5;
      -webkit-font-smoothing: antialiased;
    }

    a {
      color: inherit;
      text-decoration: none;
    }

    /* Full-width Top Bar */
    .topbar {
      border-bottom: 1px solid var(--border);
      background: var(--bg);
    }

    .topbar-inner {
      max-width: 1120px;
      margin: 0 auto;
      padding: 0 28px;
      height: 56px;
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 16px;
    }

    .brand {
      display: flex;
      align-items: center;
      gap: 10px;
      min-width: 0;
    }

    .brand-mark {
      width: 24px;
      height: 24px;
      border-radius: 5px;
      background: var(--mark-bg);
      color: var(--mark-fg);
      display: inline-flex;
      align-items: center;
      justify-content: center;
      flex-shrink: 0;
    }

    .brand-name {
      font-weight: 600;
      font-size: 15px;
      letter-spacing: -0.02em;
    }

    .brand-sep {
      color: var(--border-strong);
      font-weight: 300;
      user-select: none;
    }

    .brand-path {
      font-family: var(--font-mono);
      font-size: 12px;
      color: var(--text-muted);
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }

    .nav {
      display: flex;
      align-items: center;
      gap: 18px;
      flex-shrink: 0;
    }

    .nav-link {
      font-size: 13px;
      color: var(--text-secondary);
      transition: color 0.12s ease;
    }

    .nav-link:hover {
      color: var(--text);
    }

    .nav-div {
      width: 1px;
      height: 14px;
      background: var(--border);
    }

    .theme-btn {
      appearance: none;
      background: transparent;
      border: 1px solid var(--border);
      color: var(--text-secondary);
      font-family: var(--font-sans);
      font-size: 12px;
      font-weight: 500;
      padding: 4px 10px;
      border-radius: 5px;
      cursor: pointer;
      transition: border-color 0.12s ease, color 0.12s ease;
    }

    .theme-btn:hover {
      border-color: var(--border-strong);
      color: var(--text);
    }

    /* Inline Status Strip (no cards) */
    .status-strip {
      border-bottom: 1px solid var(--border);
      background: var(--bg-subtle);
    }

    .status-inner {
      max-width: 1120px;
      margin: 0 auto;
      padding: 10px 28px;
      display: flex;
      align-items: center;
      flex-wrap: wrap;
      gap: 8px 20px;
      font-family: var(--font-mono);
      font-size: 12px;
      color: var(--text-muted);
    }

    .status-item {
      display: inline-flex;
      align-items: center;
      gap: 6px;
    }

    .status-key {
      color: var(--text-faint);
      text-transform: uppercase;
      font-size: 10.5px;
      letter-spacing: 0.04em;
    }

    .status-val {
      color: var(--text);
      font-weight: 500;
    }

    /* Main Content */
    .main {
      max-width: 1120px;
      margin: 0 auto;
      padding: 28px 28px 64px;
    }

    .toolbar {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 16px;
      margin-bottom: 16px;
      flex-wrap: wrap;
    }

    .heading {
      display: flex;
      align-items: baseline;
      gap: 10px;
    }

    .heading h1 {
      margin: 0;
      font-size: 16px;
      font-weight: 600;
      letter-spacing: -0.02em;
    }

    .heading-count {
      font-family: var(--font-mono);
      font-size: 12px;
      color: var(--text-muted);
    }

    .search-wrap {
      position: relative;
      width: 260px;
      max-width: 100%;
    }

    .search-input {
      width: 100%;
      background: transparent;
      border: none;
      border-bottom: 1px solid var(--border);
      color: var(--text);
      font-family: var(--font-sans);
      font-size: 13px;
      padding: 6px 28px 6px 2px;
      outline: none;
      transition: border-color 0.12s ease;
    }

    .search-input::placeholder {
      color: var(--text-faint);
    }

    .search-input:focus {
      border-bottom-color: var(--text);
    }

    .search-kbd {
      position: absolute;
      right: 2px;
      top: 50%;
      transform: translateY(-50%);
      font-family: var(--font-mono);
      font-size: 11px;
      color: var(--text-faint);
      border: 1px solid var(--border);
      border-radius: 3px;
      padding: 0 5px;
      line-height: 18px;
      pointer-events: none;
    }

    /* Editorial Table */
    .table-wrap {
      width: 100%;
      overflow-x: auto;
    }

    table {
      width: 100%;
      border-collapse: collapse;
      text-align: left;
    }

    thead th {
      font-family: var(--font-mono);
      font-size: 11px;
      font-weight: 500;
      text-transform: uppercase;
      letter-spacing: 0.05em;
      color: var(--text-faint);
      padding: 10px 12px;
      border-top: 1px solid var(--border);
      border-bottom: 1px solid var(--border);
      white-space: nowrap;
    }

    thead th:first-child { padding-left: 8px; }
    thead th:last-child  { padding-right: 8px; text-align: right; }

    tbody tr {
      border-bottom: 1px solid var(--border);
      cursor: pointer;
      transition: background-color 0.1s ease;
    }

    tbody tr:hover {
      background: var(--row-hover);
    }

    tbody td {
      padding: 13px 12px;
      vertical-align: middle;
      white-space: nowrap;
    }

    tbody td:first-child { padding-left: 8px; }
    tbody td:last-child  { padding-right: 8px; text-align: right; }

    .cell-name {
      font-weight: 600;
      color: var(--text);
      display: inline-flex;
      align-items: center;
      gap: 6px;
    }

    .open-arrow {
      font-size: 12px;
      color: var(--accent);
      opacity: 0;
      transform: translate(-2px, 1px);
      transition: opacity 0.12s ease, transform 0.12s ease;
    }

    tbody tr:hover .open-arrow {
      opacity: 1;
      transform: translate(0, 0);
    }

    .cell-domain {
      font-family: var(--font-mono);
      font-size: 12.5px;
      color: var(--text-secondary);
    }

    tbody tr:hover .cell-domain {
      color: var(--accent);
    }

    .cell-stack {
      font-family: var(--font-mono);
      font-size: 12px;
      color: var(--text-secondary);
    }

    .cell-runtime {
      font-family: var(--font-mono);
      font-size: 12px;
      color: var(--text-muted);
    }

    .cell-runtime.is-custom {
      color: var(--text);
      font-weight: 500;
    }

    .cell-time {
      font-family: var(--font-mono);
      font-size: 12px;
      color: var(--text-faint);
      font-variant-numeric: tabular-nums;
    }

    .copy-btn {
      appearance: none;
      background: transparent;
      border: 1px solid transparent;
      color: var(--text-muted);
      font-family: var(--font-mono);
      font-size: 11.5px;
      padding: 3px 8px;
      border-radius: 4px;
      cursor: pointer;
      opacity: 0;
      transition: opacity 0.12s ease, color 0.12s ease, border-color 0.12s ease;
    }

    tbody tr:hover .copy-btn,
    .copy-btn:focus-visible,
    .copy-btn.is-copied {
      opacity: 1;
    }

    .copy-btn:hover {
      border-color: var(--border-strong);
      color: var(--text);
    }

    .copy-btn.is-copied {
      color: var(--accent);
      border-color: var(--border);
    }

    .empty-row td {
      text-align: center !important;
      padding: 40px 12px !important;
      color: var(--text-muted);
      cursor: default;
    }

    .empty-row:hover {
      background: transparent !important;
    }

    /* Footer */
    .footer {
      max-width: 1120px;
      margin: 0 auto;
      padding: 0 28px 36px;
      display: flex;
      align-items: center;
      justify-content: space-between;
      flex-wrap: wrap;
      gap: 12px;
      font-family: var(--font-mono);
      font-size: 11.5px;
      color: var(--text-faint);
    }

    @media (max-width: 720px) {
      .topbar-inner, .status-inner, .main, .footer { padding-left: 16px; padding-right: 16px; }
      .brand-sep, .brand-path { display: none; }
      .col-time, .col-runtime { display: none; }
      .copy-btn { opacity: 1; }
    }
  </style>
</head>
<body>
  <header class="topbar">
    <div class="topbar-inner">
      <div class="brand">
        <span class="brand-mark" aria-hidden="true">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none">
            <path d="M5 12.5C5 8.5 8 6 12 6C15.5 6 18 8 18.8 11.2C19.6 11.7 20 12.6 20 13.8C20 15.6 18.7 16.8 17.2 16.8C16.2 16.8 15.6 16.2 15.6 15.3V13.8H14V18H11.5V15H9.5V18H7V14.2C5.8 13.9 5 13.3 5 12.5Z" fill="currentColor"/>
          </svg>
        </span>
        <span class="brand-name">OpenGon</span>
        <span class="brand-sep">/</span>
        <span class="brand-path"><?= htmlspecialchars($docRoot, ENT_QUOTES, 'UTF-8') ?></span>
      </div>
      <nav class="nav" aria-label="Quick tools">
        <a class="nav-link" href="?info=1" target="_blank" rel="noopener">phpinfo()</a>
        <a class="nav-link" href="http://127.0.0.1:8088" target="_blank" rel="noopener">Adminer</a>
        <a class="nav-link" href="http://127.0.0.1:8025" target="_blank" rel="noopener">Mailpit</a>
        <span class="nav-div" aria-hidden="true"></span>
        <button type="button" class="theme-btn" id="themeBtn">Dark</button>
      </nav>
    </div>
  </header>

  <section class="status-strip" aria-label="Environment status">
    <div class="status-inner">
      <span class="status-item"><span class="status-key">PHP</span><span class="status-val"><?= htmlspecialchars($phpVersion, ENT_QUOTES, 'UTF-8') ?></span></span>
      <span class="status-item"><span class="status-key">Server</span><span class="status-val"><?= htmlspecialchars($serverSoft, ENT_QUOTES, 'UTF-8') ?></span></span>
      <span class="status-item"><span class="status-key">OS</span><span class="status-val"><?= htmlspecialchars($osFamily, ENT_QUOTES, 'UTF-8') ?></span></span>
      <span class="status-item"><span class="status-key">Ext</span><span class="status-val"><?= $extCount ?></span></span>
      <span class="status-item"><span class="status-key">Sites</span><span class="status-val"><?= count($sites) ?></span></span>
    </div>
  </section>

  <main class="main">
    <div class="toolbar">
      <div class="heading">
        <h1>Projects</h1>
        <span class="heading-count" id="visibleCount"><?= count($sites) ?></span>
      </div>
      <div class="search-wrap">
        <input id="filter" class="search-input" type="text" placeholder="Filter projects..." autocomplete="off" spellcheck="false" />
        <span class="search-kbd">/</span>
      </div>
    </div>

    <div class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>Name</th>
            <th>Domain</th>
            <th>Stack</th>
            <th class="col-runtime">Runtime</th>
            <th class="col-time">Updated</th>
            <th></th>
          </tr>
        </thead>
        <tbody id="siteRows">
          <?php if (empty($sites)): ?>
            <tr class="empty-row">
              <td colspan="6">No projects in <?= htmlspecialchars($docRoot, ENT_QUOTES, 'UTF-8') ?> yet. Create a folder or click + New App in OpenGon.</td>
            </tr>
          <?php else: ?>
            <?php foreach ($sites as $s): ?>
              <tr
                class="site-row"
                data-url="<?= htmlspecialchars($s['url'], ENT_QUOTES, 'UTF-8') ?>"
                data-search="<?= htmlspecialchars(strtolower($s['name'] . ' ' . $s['domain'] . ' ' . $s['stack'] . ' ' . $s['runtime']), ENT_QUOTES, 'UTF-8') ?>"
              >
                <td>
                  <a class="cell-name" href="<?= htmlspecialchars($s['url'], ENT_QUOTES, 'UTF-8') ?>" target="_blank" rel="noopener">
                    <?= htmlspecialchars($s['name'], ENT_QUOTES, 'UTF-8') ?>
                    <span class="open-arrow" aria-hidden="true">&#8599;</span>
                  </a>
                </td>
                <td class="cell-domain">
                  <?= htmlspecialchars($s['domain'], ENT_QUOTES, 'UTF-8') ?>
                </td>
                <td class="cell-stack"><?= htmlspecialchars($s['stack'], ENT_QUOTES, 'UTF-8') ?></td>
                <td class="cell-runtime col-runtime<?= $s['isCustom'] ? ' is-custom' : '' ?>">
                  <?= htmlspecialchars($s['runtime'], ENT_QUOTES, 'UTF-8') ?>
                </td>
                <td class="cell-time col-time"><?= htmlspecialchars($s['modified'], ENT_QUOTES, 'UTF-8') ?></td>
                <td>
                  <button type="button" class="copy-btn" data-copy="<?= htmlspecialchars($s['url'], ENT_QUOTES, 'UTF-8') ?>">Copy</button>
                </td>
              </tr>
            <?php endforeach; ?>
          <?php endif; ?>
        </tbody>
      </table>
    </div>
  </main>

  <footer class="footer">
    <span>OpenGon v1.0 &middot; MIT License &middot; by <a href="https://github.com/bsmr71" target="_blank" rel="noopener" style="text-decoration:underline;">Bismar (bsmrlab)</a></span>
    <span>/ filter &middot; Enter open first &middot; Esc clear</span>
  </footer>

  <script>
    (function () {
      var root = document.documentElement;
      var themeBtn = document.getElementById('themeBtn');
      function syncThemeBtn() {
        var isDark = root.getAttribute('data-theme') === 'dark';
        themeBtn.textContent = isDark ? 'Light' : 'Dark';
      }
      syncThemeBtn();
      themeBtn.addEventListener('click', function () {
        var next = root.getAttribute('data-theme') === 'dark' ? 'light' : 'dark';
        root.setAttribute('data-theme', next);
        localStorage.setItem('opengon-localhost-theme', next);
        syncThemeBtn();
      });

      var filter = document.getElementById('filter');
      var rows = Array.prototype.slice.call(document.querySelectorAll('.site-row'));
      var visibleCount = document.getElementById('visibleCount');

      function applyFilter() {
        var q = filter.value.trim().toLowerCase();
        var count = 0;
        rows.forEach(function (row) {
          var match = !q || (row.getAttribute('data-search') || '').indexOf(q) !== -1;
          row.style.display = match ? '' : 'none';
          if (match) count++;
        });
        if (visibleCount) visibleCount.textContent = String(count);
      }

      if (filter) {
        filter.addEventListener('input', applyFilter);
        filter.addEventListener('keydown', function (e) {
          if (e.key === 'Escape') {
            filter.value = '';
            applyFilter();
            filter.blur();
          } else if (e.key === 'Enter') {
            var first = rows.find(function (r) { return r.style.display !== 'none'; });
            if (first) {
              var url = first.getAttribute('data-url');
              if (url) window.open(url, '_blank', 'noopener');
            }
          }
        });
      }

      document.addEventListener('keydown', function (e) {
        if ((e.key === '/' || ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k')) && document.activeElement !== filter) {
          e.preventDefault();
          if (filter) filter.focus();
        }
      });

      rows.forEach(function (row) {
        row.addEventListener('click', function (e) {
          if (e.target.closest('button, a')) return;
          var url = row.getAttribute('data-url');
          if (url) window.open(url, '_blank', 'noopener');
        });
      });

      document.querySelectorAll('.copy-btn').forEach(function (btn) {
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          var text = btn.getAttribute('data-copy') || '';
          if (navigator.clipboard && navigator.clipboard.writeText) {
            navigator.clipboard.writeText(text);
          }
          btn.textContent = 'Copied';
          btn.classList.add('is-copied');
          setTimeout(function () {
            btn.textContent = 'Copy';
            btn.classList.remove('is-copied');
          }, 1200);
        });
      });
    })();
  </script>
</body>
</html>
