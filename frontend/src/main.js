import './style.css';
import { applyI18n, getLang, t } from './i18n';
import {
  GetConfig,
  SaveConfig,
  GetServices,
  RescanServices,
  StartService,
  StopService,
  RestartService,
  StartAllServices,
  StopAllServices,
  GetLogs,
  ClearLogs,
  GetSites,
  SetSitePHP,
  SetSiteProxyPort,
  StartSiteDev,
  StopSiteDev,
  SmartOpenSite,
  OpenInEditor,
  ReadSiteEnv,
  SaveSiteEnv,
  RunArtisan,
  CreateSite,
  SyncVHosts,
  BackupSite,
  GetVersions,
  SetActiveRuntime,
  GetPHPExtensions,
  TogglePHPExtension,
  ReadPHPIni,
  SavePHPIni,
  GetPackageCatalog,
  RefreshPackageCatalog,
  InstallPackage,
  UninstallPackage,
  InstallRecommendedStack,
  DBListSessions,
  DBSaveSession,
  DBDeleteSession,
  LaunchHeidiSQL,
  DBTestConnection,
  DBListDatabases,
  DBCreateDatabase,
  DBDropDatabase,
  DBListTables,
  DBBrowseTable,
  DBDescribeTable,
  DBExecuteQuery,
  DBExportDatabase,
  DBImportSQL,
  OpenDatabaseUI,
  CreateDatabase,
  GetProcfileText,
  SaveProcfileText,
  ListProcfile,
  StartProc,
  StopProc,
  AddToPath,
  StartShareTunnel,
  StopShareTunnel,
  ReadHostsFile,
  SaveHostsFile,
  GenerateSSL,
  TrustSSLCA,
  EnableHTTPS,
  CheckAppUpdate,
  InstallAppUpdate,
  GetAppVersion,
  SetAutorun,
  GetSupporterStatus,
  ActivateSupporterKey,
  DeactivateSupporterKey,
  GetDonationLinks,
  GetMailConfig,
  SaveMailConfig,
  SendTestMail,
  GetMailLaravelEnv,
  GetSystemInfo,
  InspectDefaultPorts,
  InspectPort,
  KillPortPID,
  OpenWeb,
  OpenURL,
  OpenRootFolder,
  OpenFolder,
  OpenSSLFolder,
  OpenEtcFolder,
  OpenTerminal,
  OpenTerminalAt,
} from '../wailsjs/go/main/App';
import { EventsOn } from '../wailsjs/runtime/runtime';

let services = [];
let currentConfig = {};
let allPHPExts = [];
let showAllServices = false;
let editorMode = '';

const $ = (sel) => document.querySelector(sel);

function showToast(msg, isError = false) {
  const el = $('#toast');
  el.textContent = msg;
  el.style.background = isError ? 'var(--red)' : 'var(--text)';
  el.style.color = isError ? '#fff' : 'var(--surface)';
  el.classList.remove('hidden');
  clearTimeout(window.__toastTimer);
  window.__toastTimer = setTimeout(() => el.classList.add('hidden'), 3200);
}

function escapeHTML(str = '') {
  return String(str)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

// --- Tabs ---
function switchTab(tabName) {
  document.querySelectorAll('.tab-btn').forEach((b) => b.classList.toggle('active', b.dataset.tab === tabName));
  document.querySelectorAll('.tab-panel').forEach((p) => p.classList.toggle('active', p.id === `tab-${tabName}`));

  if (tabName === 'sites') loadSites();
  if (tabName === 'database') loadDBSessions();
  if (tabName === 'php') loadPHP();
  if (tabName === 'tools') {
    loadPackages();
    loadProcfile();
    loadPorts();
    loadMailConfig();
  }
  if (tabName === 'logs') loadLogs();
  if (tabName === 'about') loadAbout();
}

document.querySelectorAll('.tab-btn').forEach((btn) => {
  btn.addEventListener('click', () => switchTab(btn.dataset.tab));
});

// --- Services ---
function renderServices(list) {
  services = list || [];
  const anyRunning = services.some((s) => s.status === 'running');
  const toggleBtn = $('#btn-toggle-all');
  toggleBtn.textContent = anyRunning ? t('stop_all') : t('start_all');
  toggleBtn.classList.toggle('btn-danger', anyRunning);
  toggleBtn.classList.toggle('btn-primary', !anyRunning);

  // Show first-run onboarding banner if core runtimes (php-server or mysql) are missing
  const phpSvc = services.find((s) => s.id === 'php-server');
  const dbSvc = services.find((s) => s.id === 'mysql');
  const dismissed = sessionStorage.getItem('opengon-onboarding-dismissed') === '1';
  const needsOnboarding = !dismissed && ((phpSvc && phpSvc.status === 'not_installed') || (dbSvc && dbSvc.status === 'not_installed'));
  $('#onboarding-banner')?.classList.toggle('hidden', !needsOnboarding);

  const visible = showAllServices
    ? services
    : services.filter((s) => s.status !== 'not_installed');

  $('#btn-toggle-uninstalled').textContent = showAllServices
    ? t('hide_uninstalled')
    : `${t('show_all')} (${services.length})`;

  const container = $('#services-list');
  container.innerHTML = visible
    .map((s) => {
      const running = s.status === 'running';
      const installed = s.status !== 'not_installed';
      const sub = [s.port ? `Port ${s.port}` : '', s.pid ? `PID ${s.pid}` : '', s.version || 'Not installed']
        .filter(Boolean)
        .join(' • ');

      return `
        <div class="row-card">
          <div>
            <div class="row-title">
              <span class="dot ${s.status}"></span>
              <span>${escapeHTML(s.name)}</span>
              ${running ? '<span class="badge running">Running</span>' : ''}
            </div>
            <div class="row-sub">${escapeHTML(sub)}</div>
          </div>
          <div class="row-actions">
            ${
              installed
                ? running
                  ? `<button class="btn btn-default btn-sm" data-action="restart" data-id="${s.id}">Restart</button>
                     <button class="btn btn-danger-outline btn-sm" data-action="stop" data-id="${s.id}">Stop</button>`
                  : `<button class="btn btn-default btn-sm" data-action="start" data-id="${s.id}">Start</button>`
                : `<span class="badge">Not installed</span>`
            }
          </div>
        </div>
      `;
    })
    .join('');

  container.querySelectorAll('button[data-action]').forEach((btn) => {
    btn.addEventListener('click', async () => {
      try {
        if (btn.dataset.action === 'start') await StartService(btn.dataset.id);
        if (btn.dataset.action === 'stop') await StopService(btn.dataset.id);
        if (btn.dataset.action === 'restart') await RestartService(btn.dataset.id);
        $('#port-conflict-banner')?.classList.add('hidden');
        renderServices(await GetServices());
      } catch (err) {
        showToast(String(err), true);
        if (btn.dataset.action === 'start' || btn.dataset.action === 'restart') {
          checkServicePortConflict(btn.dataset.id);
        }
      }
    });
  });
}

$('#btn-toggle-uninstalled').addEventListener('click', () => {
  showAllServices = !showAllServices;
  renderServices(services);
});

let editorEnvPath = '';

// --- Sites ---
async function loadSites() {
  try {
    const [sites, phpVersions] = await Promise.all([GetSites(), GetVersions('php')]);
    const el = $('#sites-list');
    if (!sites || sites.length === 0) {
      el.innerHTML = `<div class="card muted">No projects in <code>${escapeHTML(
        currentConfig.wwwDir || 'www/'
      )}</code> yet. Click <b>+ New App</b> to create one.</div>`;
      return;
    }
    el.innerHTML = sites
      .map((s) => {
        const phpOpts = [
          `<option value="" ${!s.phpBin ? 'selected' : ''}>Default PHP</option>`,
          ...(phpVersions || []).map(
            (v) =>
              `<option value="${escapeHTML(v.path)}" ${
                s.phpBin && s.phpBin.toLowerCase() === v.path.toLowerCase() ? 'selected' : ''
              }>${escapeHTML(v.name)}</option>`
          ),
        ].join('');

        const isNonPHP = ['Node.js', 'Next.js', 'Vite', 'Python', 'Django', 'Go', 'Rust', 'Ruby', 'Java'].includes(s.framework);
        const runtimeControl = isNonPHP
          ? `<input type="number" class="compact-select" style="width:92px;min-width:92px;font-size:11.5px;" placeholder="Proxy port" value="${s.proxyPort || ''}" data-site-proxy="${escapeHTML(s.name)}" title="Reverse proxy target port (e.g. 3000, 8000, 8080)" />
             ${
               s.devCommand
                 ? s.devRunning
                   ? `<button class="btn btn-danger-outline btn-sm" data-dev-stop="${escapeHTML(s.name)}">Stop</button>`
                   : `<button class="btn btn-default btn-sm" data-dev-start="${escapeHTML(s.name)}" data-dev-dir="${escapeHTML(s.path)}" data-dev-cmd="${escapeHTML(s.devCommand)}" title="${escapeHTML(s.devCommand)}">Run</button>`
                 : ''
             }`
          : `<select class="compact-select" style="min-width:110px;font-size:11.5px;" data-site-php="${escapeHTML(s.name)}" title="Per-project PHP version">
              ${phpOpts}
            </select>`;

        return `
        <div class="row-card">
          <div>
            <div class="row-title">
              <span>${escapeHTML(s.name)}</span>
              <span class="badge">${escapeHTML(s.framework)}</span>
              ${String(s.url || '').startsWith('https://') ? `<span class="badge running">HTTPS</span>` : ''}
              ${s.proxyPort ? `<span class="badge">:${s.proxyPort}</span>` : ''}
              ${s.devRunning ? `<span class="badge running">Running</span>` : ''}
            </div>
            <div class="row-sub">${escapeHTML(s.domain)} • ${escapeHTML(s.url)}</div>
          </div>
          <div class="row-actions" style="flex-wrap:wrap;justify-content:flex-end;">
            ${runtimeControl}
            ${
              s.framework === 'Laravel'
                ? `<button class="btn btn-default btn-sm" data-artisan="migrate" data-path="${escapeHTML(s.path)}" title="php artisan migrate">Migrate</button>
                   <button class="btn btn-default btn-sm" data-artisan="clear" data-path="${escapeHTML(s.path)}" title="php artisan optimize:clear">Clear</button>`
                : ''
            }
            ${s.hasEnv ? `<button class="btn btn-default btn-sm" data-edit-env="${escapeHTML(s.path)}">.env</button>` : ''}
            <button class="btn btn-default btn-sm" data-copy-url="${escapeHTML(s.url)}" title="Copy ${escapeHTML(s.url)}">Copy</button>
            <button class="btn btn-default btn-sm" data-backup-site="${escapeHTML(s.name)}" title="Save .zip snapshot to backups/">Backup</button>
            <button class="btn btn-default btn-sm" data-open-term="${escapeHTML(s.path)}" title="Open terminal in ${escapeHTML(s.path)}">Terminal</button>
            <button class="btn btn-default btn-sm" data-open-code="${escapeHTML(s.path)}">Code</button>
            <button class="btn btn-default btn-sm" data-open-dir="${escapeHTML(s.path)}">Folder</button>
            <button class="btn btn-primary btn-sm" data-smart-open="${escapeHTML(s.name)}">Open</button>
          </div>
        </div>
      `;
      })
      .join('');

    el.querySelectorAll('[data-smart-open]').forEach((b) =>
      b.addEventListener('click', async () => {
        const name = b.dataset.smartOpen;
        const orig = b.textContent;
        b.disabled = true;
        b.textContent = 'Starting...';
        showToast(`Preparing ${name}.test (Windows may ask permission to update hosts)...`);
        try {
          await SmartOpenSite(name);
          renderServices(await GetServices());
          await loadSites();
        } catch (err) {
          showToast(String(err), true);
        } finally {
          b.disabled = false;
          b.textContent = orig;
        }
      })
    );
    el.querySelectorAll('[data-open-dir]').forEach((b) =>
      b.addEventListener('click', () => OpenFolder(b.dataset.openDir))
    );
    el.querySelectorAll('[data-open-term]').forEach((b) =>
      b.addEventListener('click', async () => {
        try { await OpenTerminalAt(b.dataset.openTerm); }
        catch (err) { showToast(String(err), true); }
      })
    );
    el.querySelectorAll('[data-copy-url]').forEach((b) =>
      b.addEventListener('click', () => {
        const u = b.dataset.copyUrl || '';
        if (navigator.clipboard) navigator.clipboard.writeText(u);
        showToast(`Copied ${u}`);
      })
    );
    el.querySelectorAll('[data-backup-site]').forEach((b) =>
      b.addEventListener('click', async () => {
        const name = b.dataset.backupSite;
        const orig = b.textContent;
        b.disabled = true;
        b.textContent = 'Zipping...';
        try {
          const outPath = await BackupSite(name);
          showToast(`Snapshot saved: ${outPath}`);
        } catch (err) {
          showToast(String(err), true);
        } finally {
          b.disabled = false;
          b.textContent = orig;
        }
      })
    );
    el.querySelectorAll('[data-open-code]').forEach((b) =>
      b.addEventListener('click', async () => {
        try { await OpenInEditor(b.dataset.openCode); }
        catch (err) { showToast(String(err), true); }
      })
    );
    el.querySelectorAll('[data-edit-env]').forEach((b) =>
      b.addEventListener('click', async () => {
        try {
          editorMode = 'env';
          editorEnvPath = b.dataset.editEnv;
          $('#editor-title').textContent = `Edit .env (${editorEnvPath})`;
          $('#file-editor').value = await ReadSiteEnv(editorEnvPath);
          $('#modal-editor').classList.remove('hidden');
        } catch (err) { showToast(String(err), true); }
      })
    );
    el.querySelectorAll('[data-artisan]').forEach((b) =>
      b.addEventListener('click', async () => {
        const orig = b.textContent;
        b.disabled = true;
        b.textContent = '...';
        try {
          await RunArtisan(b.dataset.path, b.dataset.artisan);
          showToast(`artisan ${b.dataset.artisan} completed!`);
        } catch (err) {
          showToast(String(err), true);
        } finally {
          b.disabled = false;
          b.textContent = orig;
        }
      })
    );
    el.querySelectorAll('[data-site-php]').forEach((sel) =>
      sel.addEventListener('change', async () => {
        try {
          await SetSitePHP(sel.dataset.sitePhp, sel.value);
          showToast(`Updated PHP for ${sel.dataset.sitePhp}`);
        } catch (err) { showToast(String(err), true); }
      })
    );
    el.querySelectorAll('[data-site-proxy]').forEach((inp) =>
      inp.addEventListener('change', async () => {
        const port = parseInt(inp.value, 10) || 0;
        try {
          await SetSiteProxyPort(inp.dataset.siteProxy, port);
          showToast(port > 0 ? `Proxying ${inp.dataset.siteProxy}.test -> :${port}` : `Cleared proxy for ${inp.dataset.siteProxy}`);
          await loadSites();
        } catch (err) { showToast(String(err), true); }
      })
    );
    el.querySelectorAll('[data-dev-start]').forEach((b) =>
      b.addEventListener('click', async () => {
        try {
          await StartSiteDev(b.dataset.devStart, b.dataset.devDir, b.dataset.devCmd);
          showToast(`Started dev server for ${b.dataset.devStart} (check Logs)`);
          await loadSites();
        } catch (err) { showToast(String(err), true); }
      })
    );
    el.querySelectorAll('[data-dev-stop]').forEach((b) =>
      b.addEventListener('click', async () => {
        await StopSiteDev(b.dataset.devStop);
        showToast(`Stopped dev server for ${b.dataset.devStop}`);
        await loadSites();
      })
    );
  } catch (err) {
    showToast(String(err), true);
  }
}

// --- PHP & Runtimes (Simple Dropdowns + Extensions) ---
async function loadPHP() {
  const [phpList, nodeList] = await Promise.all([GetVersions('php'), GetVersions('node')]);
  fillSelect('#select-php', phpList, 'No PHP found');
  fillSelect('#select-node', nodeList, 'No Node.js found');

  try {
    const res = await GetPHPExtensions();
    $('#php-ini-path').textContent = res.iniPath || '';
    allPHPExts = res.extensions || [];
    renderPHPExtensions($('#ext-search').value);
  } catch (err) {
    $('#php-ini-path').textContent = String(err);
    $('#php-ext-grid').innerHTML = '';
  }
}

function fillSelect(sel, list, emptyLabel) {
  const el = $(sel);
  if (!list || list.length === 0) {
    el.innerHTML = `<option value="">${emptyLabel}</option>`;
    return;
  }
  el.innerHTML = list
    .map(
      (v) =>
        `<option value="${escapeHTML(v.path)}" ${v.active ? 'selected' : ''}>${escapeHTML(
          v.name
        )} — ${escapeHTML(v.version)}</option>`
    )
    .join('');
}

$('#select-php').addEventListener('change', async (e) => {
  if (!e.target.value) return;
  try {
    currentConfig = await SetActiveRuntime('php', e.target.value);
    showToast('Switched PHP version!');
    await loadPHP();
    renderServices(await GetServices());
  } catch (err) {
    showToast(String(err), true);
  }
});

$('#select-node').addEventListener('change', async (e) => {
  if (!e.target.value) return;
  try {
    currentConfig = await SetActiveRuntime('node', e.target.value);
    showToast('Switched Node.js version!');
  } catch (err) {
    showToast(String(err), true);
  }
});

function renderPHPExtensions(filter = '') {
  const q = filter.trim().toLowerCase();
  const filtered = q ? allPHPExts.filter((e) => e.name.toLowerCase().includes(q)) : allPHPExts;
  const el = $('#php-ext-grid');
  el.innerHTML = filtered
    .map(
      (e) => `
      <label class="ext-item ${e.enabled ? 'enabled' : ''}">
        <input type="checkbox" data-ext="${escapeHTML(e.name)}" ${e.enabled ? 'checked' : ''} />
        <span>${escapeHTML(e.name)}</span>
      </label>
    `
    )
    .join('');

  el.querySelectorAll('input[data-ext]').forEach((cb) => {
    cb.addEventListener('change', async () => {
      try {
        await TogglePHPExtension(cb.dataset.ext, cb.checked);
        cb.closest('.ext-item').classList.toggle('enabled', cb.checked);
        showToast(`${cb.dataset.ext} ${cb.checked ? 'enabled' : 'disabled'}`);
      } catch (err) {
        cb.checked = !cb.checked;
        showToast(String(err), true);
      }
    });
  });
}

$('#ext-search').addEventListener('input', (e) => renderPHPExtensions(e.target.value));

// --- Packages & Procfile ---
let cachedPackages = [];
let activePkgCat = 'php';

function matchPkgCat(p, cat) {
  if (cat === 'all') return true;
  if (cat === 'php') return p.id.startsWith('php-');
  if (cat === 'webdb') return p.category === 'web' || p.category === 'database';
  if (cat === 'tools') return !p.id.startsWith('php-') && p.category !== 'web' && p.category !== 'database';
  return true;
}

function renderPackagesList(list) {
  if (list) cachedPackages = list;
  const filtered = cachedPackages.filter((p) => matchPkgCat(p, activePkgCat));
  const el = $('#packages-list');
  if (filtered.length === 0) {
    el.innerHTML = `<div class="row-card muted">No packages in this category.</div>`;
    return;
  }
  el.innerHTML = filtered
    .map(
      (p) => `
      <div class="row-card">
        <div>
          <div class="row-title">
            <span>${escapeHTML(p.name)}</span>
            ${p.version ? `<span class="badge">${escapeHTML(p.version)}</span>` : ''}
            ${p.installed ? '<span class="badge running">Installed</span>' : ''}
          </div>
          <div class="row-sub">${escapeHTML(p.description)}</div>
        </div>
        <div class="row-actions">
          <button class="btn ${p.installed ? 'btn-default' : 'btn-primary'} btn-sm" data-install-pkg="${p.id}">
            ${p.installed ? 'Reinstall' : 'Install'}
          </button>
          ${p.installed ? `<button class="btn btn-danger btn-sm" data-uninstall-pkg="${p.id}" data-pkg-name="${escapeHTML(p.name)}">Uninstall</button>` : ''}
        </div>
      </div>
    `
    )
    .join('');

  el.querySelectorAll('[data-install-pkg]').forEach((btn) => {
    btn.addEventListener('click', async () => {
      btn.disabled = true;
      btn.textContent = 'Installing...';
      try {
        await InstallPackage(btn.dataset.installPkg);
        showToast('Installed!');
        renderPackagesList(await GetPackageCatalog());
        renderServices(await GetServices());
      } catch (err) {
        showToast(String(err), true);
        btn.disabled = false;
        btn.textContent = 'Install';
      }
    });
  });

  el.querySelectorAll('[data-uninstall-pkg]').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const name = btn.dataset.pkgName || btn.dataset.uninstallPkg;
      if (!confirm(`Uninstall ${name}?\n\nYour projects (www/) and database files (data/) will NOT be deleted.`)) return;
      btn.disabled = true;
      btn.textContent = 'Removing...';
      try {
        await UninstallPackage(btn.dataset.uninstallPkg);
        showToast(`Uninstalled ${name}`);
        renderPackagesList(await GetPackageCatalog());
        renderServices(await GetServices());
      } catch (err) {
        showToast(String(err), true);
        btn.disabled = false;
        btn.textContent = 'Uninstall';
      }
    });
  });
}

document.querySelectorAll('.pkg-cat-btn').forEach((btn) => {
  btn.addEventListener('click', () => {
    activePkgCat = btn.dataset.pkgcat;
    document.querySelectorAll('.pkg-cat-btn').forEach((b) => b.classList.toggle('active', b === btn));
    renderPackagesList();
  });
});

let packagesRefreshedOnce = false;
async function loadPackages() {
  renderPackagesList(await GetPackageCatalog());
  if (!packagesRefreshedOnce) {
    packagesRefreshedOnce = true;
    try {
      const updated = await RefreshPackageCatalog();
      renderPackagesList(updated);
    } catch (_) {}
  }
}

$('#btn-check-updates')?.addEventListener('click', async () => {
  const btn = $('#btn-check-updates');
  btn.disabled = true;
  btn.textContent = 'Checking...';
  try {
    const updated = await RefreshPackageCatalog();
    renderPackagesList(updated);
    showToast('Updated package list from official sources!');
  } catch (err) {
    showToast(String(err), true);
  } finally {
    btn.disabled = false;
    btn.textContent = 'Check Latest Versions';
  }
});

async function loadProcfile() {
  const [text, entries] = await Promise.all([GetProcfileText(), ListProcfile()]);
  $('#proc-editor').value = text || '';
  const el = $('#proc-list');
  if (!entries || entries.length === 0) {
    el.innerHTML = `<div class="muted">No active workers yet. Add <code>name: command</code> below.</div>`;
    return;
  }
  el.innerHTML = entries
    .map(
      (e) => `
      <div class="row-card">
        <div>
          <div class="row-title"><span class="dot ${e.running ? 'running' : 'stopped'}"></span>${escapeHTML(e.name)}</div>
          <div class="row-sub"><code>${escapeHTML(e.command)}</code></div>
        </div>
        ${
          e.running
            ? `<button class="btn btn-danger btn-sm" data-proc-stop="${escapeHTML(e.name)}">Stop</button>`
            : `<button class="btn btn-primary btn-sm" data-proc-start="${escapeHTML(e.name)}">Start</button>`
        }
      </div>
    `
    )
    .join('');

  el.querySelectorAll('[data-proc-start]').forEach((b) =>
    b.addEventListener('click', async () => {
      try { await StartProc(b.dataset.procStart); await loadProcfile(); }
      catch (err) { showToast(String(err), true); }
    })
  );
  el.querySelectorAll('[data-proc-stop]').forEach((b) =>
    b.addEventListener('click', async () => {
      await StopProc(b.dataset.procStop);
      await loadProcfile();
    })
  );
}

// --- Logs (with live source filter, search, & copy) ---
let allLogEntries = [];

function matchesLogFilter(entry) {
  const src = ($('#logs-source-filter')?.value || '').toLowerCase();
  const q = ($('#logs-search')?.value || '').trim().toLowerCase();
  if (src && (entry.source || '').toLowerCase() !== src) return false;
  if (q) {
    const hay = `${entry.timestamp || ''} ${entry.source || ''} ${entry.level || ''} ${entry.message || ''}`.toLowerCase();
    if (!hay.includes(q)) return false;
  }
  return true;
}

function renderLogLine(entry) {
  const box = $('#logs-box');
  const div = document.createElement('div');
  div.className = 'log-line';
  div.innerHTML = `
    <span class="log-ts">${escapeHTML(entry.timestamp)}</span>
    <span class="log-src">[${escapeHTML(entry.source)}]</span>
    <span class="log-msg ${escapeHTML(entry.level)}">${escapeHTML(entry.message)}</span>
  `;
  box.appendChild(div);
}

function renderFilteredLogs() {
  const box = $('#logs-box');
  if (!box) return;
  box.innerHTML = '';
  allLogEntries.filter(matchesLogFilter).forEach(renderLogLine);
  box.scrollTop = box.scrollHeight;
}

function appendLogLine(entry) {
  allLogEntries.push(entry);
  if (allLogEntries.length > 1000) allLogEntries = allLogEntries.slice(-800);
  if (matchesLogFilter(entry)) {
    renderLogLine(entry);
    const box = $('#logs-box');
    if (box) box.scrollTop = box.scrollHeight;
  }
}

async function loadLogs() {
  allLogEntries = (await GetLogs()) || [];
  renderFilteredLogs();
}

$('#logs-source-filter')?.addEventListener('change', renderFilteredLogs);
$('#logs-search')?.addEventListener('input', renderFilteredLogs);
$('#btn-copy-logs')?.addEventListener('click', () => {
  const text = allLogEntries
    .filter(matchesLogFilter)
    .map((e) => `${e.timestamp} [${e.source}] (${e.level}) ${e.message}`)
    .join('\n');
  if (!text) return showToast('No logs to copy', true);
  if (navigator.clipboard) navigator.clipboard.writeText(text);
  showToast(`Copied ${text.split('\n').length} log line(s)`);
});

// --- Config ---
async function loadConfig() {
  currentConfig = await GetConfig();
  $('#cfg-wwwDir').value = currentConfig.wwwDir || '';
  $('#cfg-domainSuffix').value = currentConfig.domainSuffix || '.test';
  $('#cfg-webServer').value = currentConfig.webServer || 'php-server';
  if ($('#quick-webserver')) $('#quick-webserver').value = currentConfig.webServer || 'php-server';
  $('#cfg-httpPort').value = currentConfig.httpPort || 80;
  $('#cfg-httpsPort').value = currentConfig.httpsPort || 443;
  $('#cfg-mysqlPort').value = currentConfig.mysqlPort || 3306;
  $('#cfg-postgresPort').value = currentConfig.postgresPort || 5432;
  $('#cfg-redisPort').value = currentConfig.redisPort || 6379;
  $('#cfg-isolatedMode').checked = !!currentConfig.isolatedMode;
  $('#cfg-autoVirtualHosts').checked = !!currentConfig.autoVirtualHosts;
  $('#cfg-sslEnabled').checked = !!currentConfig.sslEnabled;
  $('#cfg-autoStartAll').checked = !!currentConfig.autoStartAll;
}

// --- Actions ---
$('#btn-toggle-all').addEventListener('click', async () => {
  const anyRunning = services.some((s) => s.status === 'running');
  if (anyRunning) {
    await StopAllServices();
    showToast('All services stopped');
  } else {
    showToast('Starting services & syncing *.test hosts (Windows may ask permission)...');
    const errs = (await StartAllServices()) || [];
    showToast(errs.length ? errs[0] : 'Services started!', !!errs.length);
  }
  renderServices(await GetServices());
});

$('#btn-web').addEventListener('click', () => OpenWeb());
$('#btn-terminal').addEventListener('click', () => OpenTerminal());
$('#btn-root').addEventListener('click', () => OpenRootFolder());
$('#btn-db').addEventListener('click', () => switchTab('database'));
$('#btn-dbs-adminer').addEventListener('click', async () => {
  try { showToast('Opening Adminer in browser...'); await OpenDatabaseUI(); }
  catch (err) { showToast(String(err), true); }
});
$('#btn-rescan').addEventListener('click', async () => {
  renderServices(await RescanServices());
  showToast('Rescanned');
});

async function doSyncVHosts() {
  showToast('Syncing *.test domains to hosts (Windows may ask permission)...');
  try {
    const res = await SyncVHosts();
    showToast(res.hostsMessage, !res.hostsUpdated && currentConfig.autoVirtualHosts);
  } catch (err) {
    showToast(String(err), true);
  }
}
$('#btn-sync-vhosts').addEventListener('click', doSyncVHosts);
$('#btn-sync-vhosts-top').addEventListener('click', doSyncVHosts);
$('#btn-enable-https')?.addEventListener('click', async () => {
  const btn = $('#btn-enable-https');
  btn.disabled = true;
  try {
    const msg = await EnableHTTPS();
    currentConfig = await GetConfig();
    $('#cfg-sslEnabled').checked = !!currentConfig.sslEnabled;
    showToast(msg);
  } catch (err) {
    showToast(String(err), true);
  } finally {
    btn.disabled = false;
  }
});
$('#btn-gen-ssl').addEventListener('click', async () => {
  try { await GenerateSSL(); showToast('Local SSL certificates generated!'); }
  catch (err) { showToast(String(err), true); }
});
$('#btn-trust-ssl').addEventListener('click', async () => {
  try { showToast(await TrustSSLCA()); }
  catch (err) { showToast(String(err), true); }
});
$('#btn-autorun-on').addEventListener('click', async () => {
  try { showToast(await SetAutorun(true)); }
  catch (err) { showToast(String(err), true); }
});
$('#btn-add-path').addEventListener('click', async () => {
  try { showToast(await AddToPath()); }
  catch (err) { showToast(String(err), true); }
});
$('#btn-start-share').addEventListener('click', async () => {
  try { showToast(await StartShareTunnel()); }
  catch (err) { showToast(String(err), true); }
});
$('#btn-stop-share').addEventListener('click', async () => {
  await StopShareTunnel();
  showToast('Tunnel stopped');
});
$('#btn-open-ssl').addEventListener('click', () => OpenSSLFolder());
$('#btn-open-etc').addEventListener('click', () => OpenEtcFolder());

$('#btn-create-db').addEventListener('click', async () => {
  const name = $('#db-name').value.trim();
  if (!name) return showToast('Enter a database name', true);
  try {
    await CreateDatabase(name, $('#db-user').value.trim(), $('#db-pass').value);
    $('#db-name').value = '';
    showToast(`Database "${name}" created!`);
  } catch (err) {
    showToast(String(err), true);
  }
});

$('#btn-save-proc').addEventListener('click', async () => {
  try { await SaveProcfileText($('#proc-editor').value); showToast('Procfile saved'); await loadProcfile(); }
  catch (err) { showToast(String(err), true); }
});

// File Editor Modal
$('#btn-edit-phpini').addEventListener('click', async () => {
  try {
    editorMode = 'phpini';
    $('#editor-title').textContent = 'Edit php.ini';
    $('#file-editor').value = await ReadPHPIni();
    $('#modal-editor').classList.remove('hidden');
  } catch (err) { showToast(String(err), true); }
});
$('#btn-edit-hosts').addEventListener('click', async () => {
  try {
    editorMode = 'hosts';
    $('#editor-title').textContent = 'Edit hosts';
    $('#file-editor').value = await ReadHostsFile();
    $('#modal-editor').classList.remove('hidden');
  } catch (err) { showToast(String(err), true); }
});
$('#btn-cancel-editor').addEventListener('click', () => $('#modal-editor').classList.add('hidden'));
$('#btn-save-editor').addEventListener('click', async () => {
  try {
    if (editorMode === 'phpini') await SavePHPIni($('#file-editor').value);
    if (editorMode === 'hosts') await SaveHostsFile($('#file-editor').value);
    if (editorMode === 'env' && editorEnvPath) await SaveSiteEnv(editorEnvPath, $('#file-editor').value);
    $('#modal-editor').classList.add('hidden');
    showToast('Saved!');
  } catch (err) { showToast(String(err), true); }
});

$('#btn-clear-logs').addEventListener('click', async () => {
  await ClearLogs();
  $('#logs-box').innerHTML = '';
});

$('#settings-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  try {
    currentConfig = await SaveConfig({
      ...currentConfig,
      wwwDir: $('#cfg-wwwDir').value.trim(),
      domainSuffix: $('#cfg-domainSuffix').value.trim() || '.test',
      webServer: $('#cfg-webServer').value,
      httpPort: parseInt($('#cfg-httpPort').value, 10) || 80,
      httpsPort: parseInt($('#cfg-httpsPort').value, 10) || 443,
      mysqlPort: parseInt($('#cfg-mysqlPort').value, 10) || 3306,
      postgresPort: parseInt($('#cfg-postgresPort').value, 10) || 5432,
      redisPort: parseInt($('#cfg-redisPort').value, 10) || 6379,
      isolatedMode: $('#cfg-isolatedMode').checked,
      autoVirtualHosts: $('#cfg-autoVirtualHosts').checked,
      sslEnabled: $('#cfg-sslEnabled').checked,
      autoStartAll: $('#cfg-autoStartAll').checked,
    });
    renderServices(await GetServices());
    showToast('Preferences saved!');
  } catch (err) {
    showToast(String(err), true);
  }
});

// Quick Create Modal
function openCreateModal() {
  $('#new-site-name').value = '';
  $('#modal-create').classList.remove('hidden');
  $('#new-site-name').focus();
}
$('#btn-quick-create').addEventListener('click', openCreateModal);
$('#btn-sites-new').addEventListener('click', openCreateModal);
$('#btn-cancel-create').addEventListener('click', () => $('#modal-create').classList.add('hidden'));
let lastCreatedSite = null;
$('#btn-created-dismiss')?.addEventListener('click', () => $('#site-created-banner')?.classList.add('hidden'));
$('#btn-created-open')?.addEventListener('click', async () => {
  if (!lastCreatedSite) return;
  showToast(`Starting server & opening ${lastCreatedSite.url}...`);
  try {
    await SmartOpenSite(lastCreatedSite.name);
    renderServices(await GetServices());
    await loadSites();
  } catch (err) { showToast(String(err), true); }
});
$('#btn-created-terminal')?.addEventListener('click', async () => {
  if (!lastCreatedSite) return;
  try { await OpenTerminalAt(lastCreatedSite.path); }
  catch (err) { showToast(String(err), true); }
});
$('#btn-created-folder')?.addEventListener('click', () => {
  if (lastCreatedSite) OpenFolder(lastCreatedSite.path);
});
$('#btn-created-code')?.addEventListener('click', async () => {
  if (!lastCreatedSite) return;
  try { await OpenInEditor(lastCreatedSite.path); }
  catch (err) { showToast(String(err), true); }
});

$('#btn-confirm-create').addEventListener('click', async () => {
  const name = $('#new-site-name').value.trim();
  if (!name) return showToast('Enter a project name', true);
  const btn = $('#btn-confirm-create');
  btn.disabled = true;
  btn.textContent = 'Creating...';
  try {
    const site = await CreateSite(name, $('#new-site-tpl').value);
    if ($('#new-site-createdb')?.checked) {
      const dbName = name.toLowerCase().replace(/[^a-z0-9_]/g, '_');
      if (dbName) {
        try {
          await CreateDatabase(dbName, 'root', '');
        } catch (_) {}
      }
    }
    $('#modal-create').classList.add('hidden');
    lastCreatedSite = site;
    switchTab('sites');
    await loadSites();
    $('#created-title').textContent = `Project "${site.name}" created!`;
    $('#created-desc').textContent = `${site.path} • ${site.url} — Click "Run & Open" to start and launch it in your browser.`;
    $('#site-created-banner')?.classList.remove('hidden');
    showToast(`Created ${site.name}!`);
  } catch (err) {
    showToast(String(err), true);
  } finally {
    btn.disabled = false;
    btn.textContent = 'Create';
  }
});

// Quick Web Server Switcher on Home
$('#quick-webserver')?.addEventListener('change', async (e) => {
  try {
    currentConfig = await SaveConfig({ ...currentConfig, webServer: e.target.value });
    $('#cfg-webServer').value = currentConfig.webServer;
    showToast(`Web server set to ${e.target.value}`);
  } catch (err) {
    showToast(String(err), true);
  }
});

// Theme Toggle (Light default / Dark optional)
function applyTheme(theme) {
  const isDark = theme === 'dark';
  document.body.classList.toggle('theme-dark', isDark);
  $('#btn-theme').textContent = isDark ? 'Light' : 'Dark';
  localStorage.setItem('opengon-theme', isDark ? 'dark' : 'light');
}
$('#btn-theme').addEventListener('click', () => {
  applyTheme(document.body.classList.contains('theme-dark') ? 'light' : 'dark');
});
applyTheme(localStorage.getItem('opengon-theme') || 'light');

// Live Events
EventsOn('services:updated', (list) => renderServices(list));
EventsOn('services:log', (entry) => appendLogLine(entry));
EventsOn('sites:updated', () => loadSites());

// Full EN / ID Language Switcher
function switchLanguage(lang) {
  applyI18n(lang);
  if ($('#btn-lang')) $('#btn-lang').textContent = lang === 'id' ? 'EN' : 'ID';
  renderServices(services);
}

$('#btn-lang')?.addEventListener('click', () => {
  switchLanguage(getLang() === 'en' ? 'id' : 'en');
});
switchLanguage(getLang());

EventsOn('packages:progress', (p) => {
  const targets = [
    { wrap: $('#dl-progress-wrap'), lbl: $('#dl-label'), pct: $('#dl-pct'), fill: $('#dl-fill') },
    { wrap: $('#home-dl-wrap'), lbl: $('#home-dl-label'), pct: $('#home-dl-pct'), fill: $('#home-dl-fill') },
  ];
  for (const tg of targets) {
    if (!tg.wrap) continue;
    tg.wrap.classList.remove('hidden');
    tg.lbl.textContent = p.error ? `${p.name}: ${p.error}` : `${p.name} — ${p.stage}`;
    tg.pct.textContent = `${p.percent || 0}%`;
    tg.fill.style.width = `${p.percent || 0}%`;
    if (p.done && !p.error) {
      setTimeout(() => tg.wrap.classList.add('hidden'), 2600);
    }
  }
});

// 1-Click Install Recommended Stack (from Tools or Home Onboarding Banner)
async function runRecommendedStackInstall(btn) {
  if (!btn) return;
  const orig = btn.textContent;
  btn.disabled = true;
  btn.textContent = 'Installing...';
  try {
    await InstallRecommendedStack();
    showToast('Recommended portable stack installed!');
    await loadPackages();
    renderServices(await GetServices());
  } catch (err) {
    showToast(String(err), true);
  } finally {
    btn.disabled = false;
    btn.textContent = orig;
  }
}
$('#btn-install-stack')?.addEventListener('click', () => runRecommendedStackInstall($('#btn-install-stack')));
$('#btn-onboarding-install')?.addEventListener('click', () => runRecommendedStackInstall($('#btn-onboarding-install')));

// Background GitHub Release Update Checker
(async () => {
  try {
    const upd = await CheckAppUpdate();
    if (upd && upd.hasUpdate) {
      const badge = $('#btn-update-badge');
      if (badge) {
        badge.textContent = `Update v${upd.latestVersion}`;
        badge.classList.remove('hidden');
        badge.addEventListener('click', () => OpenURL(upd.releaseUrl));
      }
    }
  } catch (_) {}
})();

// --- Built-in Database Studio (HeidiSQL-style Session Manager + Explorer) ---
let dbSessions = [];
let selectedSessionId = '';
let activeSession = null;
let allDatabases = [];
let activeDB = '';
let activeTable = '';
let activeDBTab = 'overview';

function appendSQLLog(sql) {
  const el = $('#dbs-sqllog');
  if (!el || !sql) return;
  const line = document.createElement('div');
  const ts = new Date().toTimeString().slice(0, 8);
  line.textContent = `[${ts}] ${sql}`;
  el.appendChild(line);
  el.scrollTop = el.scrollHeight;
}

function getActiveConn() {
  const s = activeSession || {};
  return {
    driver: s.driver || 'mysql',
    host: s.host || '127.0.0.1',
    port: s.port || (s.driver === 'postgres' ? 5432 : 3306),
    user: s.user || (s.driver === 'postgres' ? 'postgres' : 'root'),
    password: s.password || '',
    database: activeDB || s.database || '',
  };
}

async function loadDBSessions() {
  dbSessions = (await DBListSessions()) || [];
  renderSessionList($('#sess-filter')?.value || '');
  if (!selectedSessionId && dbSessions.length > 0) {
    selectSession(dbSessions[0]);
  }
}

function renderSessionList(filter = '') {
  const q = filter.trim().toLowerCase();
  const filtered = q ? dbSessions.filter((s) => s.name.toLowerCase().includes(q) || s.host.includes(q)) : dbSessions;
  const el = $('#sess-list');
  el.innerHTML = filtered
    .map((s) => {
      const tag = s.driver === 'postgres' ? 'PG' : 'MY';
      return `
        <div class="db-item ${s.id === selectedSessionId ? 'active' : ''}" data-sess-id="${escapeHTML(s.id)}">
          <span>[${tag}] ${escapeHTML(s.name)}</span>
          <span class="muted" style="margin:0;font-size:10.5px;">${escapeHTML(s.host)}</span>
        </div>
      `;
    })
    .join('');

  el.querySelectorAll('[data-sess-id]').forEach((row) => {
    row.addEventListener('click', () => {
      const found = dbSessions.find((x) => x.id === row.dataset.sessId);
      if (found) selectSession(found);
    });
    row.addEventListener('dblclick', () => {
      const found = dbSessions.find((x) => x.id === row.dataset.sessId);
      if (found) {
        selectSession(found);
        openSelectedSession();
      }
    });
  });
}

function selectSession(s) {
  selectedSessionId = s.id || '';
  $('#sess-name').value = s.name || '';
  $('#sess-driver').value = s.driver || 'mysql';
  $('#sess-host').value = s.host || '127.0.0.1';
  $('#sess-port').value = s.port || (s.driver === 'postgres' ? 5432 : 3306);
  $('#sess-user').value = s.user || (s.driver === 'postgres' ? 'postgres' : 'root');
  $('#sess-pass').value = s.password || '';
  $('#sess-db').value = s.database || '';
  $('#sess-comment').value = s.comment || '';
  renderSessionList($('#sess-filter').value);
}

function readSessionForm() {
  const driver = $('#sess-driver').value;
  return {
    id: selectedSessionId,
    name: $('#sess-name').value.trim(),
    driver,
    host: $('#sess-host').value.trim() || '127.0.0.1',
    port: parseInt($('#sess-port').value, 10) || (driver === 'postgres' ? 5432 : 3306),
    user: $('#sess-user').value.trim() || (driver === 'postgres' ? 'postgres' : 'root'),
    password: $('#sess-pass').value,
    database: $('#sess-db').value.trim(),
    comment: $('#sess-comment').value.trim(),
  };
}

$('#sess-filter').addEventListener('input', (e) => renderSessionList(e.target.value));
$('#sess-driver').addEventListener('change', (e) => {
  const isPg = e.target.value === 'postgres';
  $('#sess-port').value = isPg ? 5432 : 3306;
  if ($('#sess-user').value === 'root' && isPg) $('#sess-user').value = 'postgres';
  if ($('#sess-user').value === 'postgres' && !isPg) $('#sess-user').value = 'root';
});

$('#btn-sess-new').addEventListener('click', () => {
  selectSession({ id: '', name: 'New Session', driver: 'mysql', host: '127.0.0.1', port: 3306, user: 'root' });
  $('#sess-name').focus();
});

$('#btn-sess-save').addEventListener('click', async () => {
  try {
    const s = readSessionForm();
    dbSessions = await DBSaveSession(s);
    const saved = dbSessions.find((x) => x.name === s.name) || dbSessions[dbSessions.length - 1];
    if (saved) selectedSessionId = saved.id;
    renderSessionList($('#sess-filter').value);
    showToast(`Saved session "${s.name}"`);
  } catch (err) {
    showToast(String(err), true);
  }
});

$('#btn-sess-del').addEventListener('click', async () => {
  if (!selectedSessionId) return;
  try {
    dbSessions = await DBDeleteSession(selectedSessionId);
    selectedSessionId = '';
    if (dbSessions.length > 0) selectSession(dbSessions[0]);
    else renderSessionList('');
    showToast('Session deleted');
  } catch (err) {
    showToast(String(err), true);
  }
});

$('#btn-dbs-heidi').addEventListener('click', async () => {
  try {
    showToast('Launching HeidiSQL...');
    await LaunchHeidiSQL();
  } catch (err) {
    showToast(String(err), true);
  }
});

async function openSelectedSession() {
  activeSession = readSessionForm();
  activeDB = activeSession.database || '';
  activeTable = '';
  try {
    const ver = await DBTestConnection(getActiveConn());
    $('#dbs-view-sessions').classList.add('hidden');
    $('#dbs-view-explorer').classList.remove('hidden');
    const tag = activeSession.driver === 'postgres' ? 'PostgreSQL' : 'MySQL';
    $('#dbs-session-badge').textContent = `${activeSession.name || activeSession.host} (${tag})`;
    $('#dbs-meta').textContent = `${activeSession.host}:${activeSession.port} • ${ver}`;
    $('#dbs-sqllog').innerHTML = '';
    appendSQLLog(`/* Connected to ${activeSession.host}:${activeSession.port} (${ver}) */`);
    await dbRefreshDatabases();
    switchDBSubTab('overview');
  } catch (err) {
    showToast(String(err), true);
  }
}

$('#btn-sess-open').addEventListener('click', openSelectedSession);
$('#btn-dbs-back').addEventListener('click', () => {
  $('#dbs-view-explorer').classList.add('hidden');
  $('#dbs-view-sessions').classList.remove('hidden');
});

function updateDBBreadcrumb() {
  const el = $('#dbs-breadcrumb');
  if (!el) return;
  if (!activeDB) {
    el.textContent = `Databases (${allDatabases.length})`;
  } else if (activeTable) {
    el.textContent = `${activeDB} » ${activeTable}`;
  } else {
    el.textContent = `${activeDB} (${allTables.length} tables)`;
  }
}

function syncSQLLogCount() {
  const log = $('#dbs-sqllog');
  const cnt = $('#dbs-sqllog-count');
  if (log && cnt) cnt.textContent = `(${log.children.length})`;
}

function switchDBSubTab(tab) {
  activeDBTab = tab;
  document.querySelectorAll('.db-subtab').forEach((b) => b.classList.toggle('active', b.dataset.dbtab === tab));
  const isQuery = tab === 'query';
  const isTableView = tab === 'structure' || tab === 'data';
  $('#dbs-query-wrap').classList.toggle('hidden', !isQuery);
  $('#btn-dbs-run').classList.toggle('hidden', !isQuery);
  $('#btn-dbs-reload-view')?.classList.toggle('hidden', !isTableView || !activeDB);

  if (tab === 'overview') {
    $('#btn-dbs-csv')?.classList.add('hidden');
    $('#btn-dbs-json')?.classList.add('hidden');
    renderDatabasesOverview();
    updateDBBreadcrumb();
    return;
  }

  if (tab === 'structure') {
    $('#btn-dbs-csv')?.classList.add('hidden');
    $('#btn-dbs-json')?.classList.add('hidden');
    if (!activeDB) {
      $('#dbs-result').innerHTML = `<div class="db-result-empty">Select a database from the left tree first.</div>`;
    } else if (!activeTable) {
      // phpMyAdmin behavior: Database-level Structure shows all tables in the selected database
      renderTablesOverview();
    } else {
      dbDescribeActiveTable();
    }
    updateDBBreadcrumb();
    return;
  }

  if (tab === 'data') {
    if (!activeDB) {
      $('#btn-dbs-csv')?.classList.add('hidden');
      $('#btn-dbs-json')?.classList.add('hidden');
      $('#dbs-result').innerHTML = `<div class="db-result-empty">Select a database and table from the left tree first.</div>`;
      updateDBBreadcrumb();
      return;
    }
    if (!activeTable && allTables.length > 0) {
      activeTable = allTables[0].name;
      renderDBTree($('#dbs-filter')?.value || '');
    }
    if (!activeTable) {
      $('#btn-dbs-csv')?.classList.add('hidden');
      $('#btn-dbs-json')?.classList.add('hidden');
      $('#dbs-result').innerHTML = `<div class="db-result-empty">Database <code>${escapeHTML(activeDB)}</code> has no tables yet. Click <b>+ Table</b> to create one.</div>`;
      updateDBBreadcrumb();
      return;
    }
    updateDBBreadcrumb();
    dbBrowseActiveTable();
    return;
  }

  updateDBBreadcrumb();
}

document.querySelectorAll('.db-subtab').forEach((b) => {
  b.addEventListener('click', () => switchDBSubTab(b.dataset.dbtab));
});

let allTables = [];
let lastDBResult = null;
let expandedDB = '';

async function selectActiveDatabase(dbName) {
  if (expandedDB === dbName && activeDB === dbName && !activeTable) {
    // Clicking the already-expanded DB header collapses its tree
    expandedDB = '';
    renderDBTree($('#dbs-filter')?.value || '');
    return;
  }
  activeDB = dbName || '';
  expandedDB = activeDB;
  activeTable = '';
  if (!activeDB) {
    allTables = [];
    renderDBTree($('#dbs-filter')?.value || '');
    switchDBSubTab('overview');
    return;
  }
  await dbLoadTables();
  // phpMyAdmin behavior: clicking a database opens its Tables list under "Structure"
  switchDBSubTab('structure');
}

async function dbRefreshDatabases() {
  try {
    allDatabases = (await DBListDatabases(getActiveConn())) || [];
    appendSQLLog(activeSession.driver === 'postgres' ? 'SELECT datname FROM pg_database;' : 'SHOW DATABASES;');
    syncSQLLogCount();
    const cnt = $('#dbs-count');
    if (cnt) cnt.textContent = `(${allDatabases.length})`;
    renderDBTree($('#dbs-filter')?.value || '');
    if (activeDBTab === 'overview') renderDatabasesOverview();
    else if (activeDB) await dbLoadTables();
    updateDBBreadcrumb();
  } catch (err) {
    showToast(String(err), true);
  }
}

function renderDBTree(filter = '') {
  const el = $('#dbs-tree');
  if (!el) return;
  const q = filter.trim().toLowerCase();

  const html = allDatabases
    .map((d) => {
      const isExpanded = d.name === expandedDB;
      const isActiveDB = d.name === activeDB && !activeTable;
      const matchingTables = isExpanded
        ? allTables.filter((t) => !q || t.name.toLowerCase().includes(q) || d.name.toLowerCase().includes(q))
        : [];

      if (q && !d.name.toLowerCase().includes(q) && matchingTables.length === 0) {
        return '';
      }

      const tablesHTML = isExpanded
        ? `<div class="db-tree-children">${
            matchingTables.length === 0
              ? `<div class="muted" style="padding:3px 6px;font-size:11.5px;">No tables</div>`
              : matchingTables
                  .map(
                    (t) => `
                    <div class="db-item ${t.name === activeTable ? 'active' : ''}" data-tree-tbl="${escapeHTML(t.name)}">
                      <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${escapeHTML(t.name)}</span>
                      <span class="muted" style="margin:0;font-size:10.5px;">${t.rows}</span>
                    </div>
                  `
                  )
                  .join('')
          }</div>`
        : '';

      return `
        <div class="db-item ${isActiveDB ? 'active' : ''}" data-tree-db="${escapeHTML(d.name)}">
          <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">
            <span class="db-tree-caret">${isExpanded ? '▾' : '▸'}</span>${escapeHTML(d.name)}
          </span>
          <span class="row-actions" style="gap:4px;">
            <span class="muted" style="margin:0;font-size:10.5px;">${d.tables}</span>
            <button class="db-drop" data-drop-db="${escapeHTML(d.name)}" title="Drop database">×</button>
          </span>
        </div>
        ${tablesHTML}
      `;
    })
    .join('');

  el.innerHTML = html || `<div class="muted" style="padding:6px;">No matching databases</div>`;

  el.querySelectorAll('[data-tree-db]').forEach((item) => {
    item.addEventListener('click', (e) => {
      if (e.target.dataset.dropDb) return;
      selectActiveDatabase(item.dataset.treeDb);
    });
  });

  el.querySelectorAll('[data-tree-tbl]').forEach((item) => {
    item.addEventListener('click', () => {
      activeTable = item.dataset.treeTbl;
      renderDBTree($('#dbs-filter')?.value || '');
      // phpMyAdmin behavior: clicking a table in the left tree opens Browse (Data)
      switchDBSubTab('data');
    });
  });

  el.querySelectorAll('[data-drop-db]').forEach((btn) => {
    btn.addEventListener('click', async (e) => {
      e.stopPropagation();
      const target = btn.dataset.dropDb;
      if (!confirm(`Drop database "${target}"? This action cannot be undone.`)) return;
      try {
        await DBDropDatabase(getActiveConn(), target);
        appendSQLLog(`DROP DATABASE ${target};`);
        syncSQLLogCount();
        if (activeDB === target) {
          activeDB = '';
          expandedDB = '';
          activeTable = '';
          allTables = [];
        }
        showToast(`Dropped "${target}"`);
        await dbRefreshDatabases();
        if (!activeDB) switchDBSubTab('overview');
      } catch (err) {
        showToast(String(err), true);
      }
    });
  });
}

$('#dbs-filter')?.addEventListener('input', (e) => renderDBTree(e.target.value));

$('#btn-dbs-new-table')?.addEventListener('click', () => {
  if (!activeDB) return showToast('Select a database first', true);
  switchDBSubTab('query');
  $('#dbs-sql').value = `CREATE TABLE items (\n  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,\n  name VARCHAR(120) NOT NULL,\n  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP\n);`;
  $('#dbs-sql').focus();
});

$('#btn-dbs-reload-view')?.addEventListener('click', () => {
  if (activeDBTab === 'data' && activeTable) dbBrowseActiveTable();
  else if (activeDBTab === 'structure') {
    if (activeTable) dbDescribeActiveTable();
    else dbLoadTables().then(() => renderTablesOverview());
  }
});

function renderDatabasesOverview() {
  const rows = allDatabases
    .map(
      (d) => `
      <tr style="cursor:pointer;" data-ov-db="${escapeHTML(d.name)}">
        <td><b>${escapeHTML(d.name)}</b></td>
        <td>${d.tables}</td>
        <td>${escapeHTML(d.sizeMb)}</td>
        <td>${escapeHTML(d.collation)}</td>
      </tr>
    `
    )
    .join('');
  $('#dbs-result').innerHTML = `
    <table class="db-table">
      <thead><tr><th>Database (${allDatabases.length})</th><th>Tables</th><th>Size</th><th>Default Collation</th></tr></thead>
      <tbody>${rows}</tbody>
    </table>
  `;
  $('#dbs-result').querySelectorAll('[data-ov-db]').forEach((tr) => {
    tr.addEventListener('click', () => selectActiveDatabase(tr.dataset.ovDb));
  });
}

function renderTablesOverview() {
  if (!activeDB) {
    $('#dbs-result').innerHTML = `<div class="db-result-empty">Select a database from the left tree to view its tables.</div>`;
    return;
  }
  if (allTables.length === 0) {
    $('#dbs-result').innerHTML = `<div class="db-result-empty">Database <code>${escapeHTML(activeDB)}</code> has no tables yet. Click <b>+ Table</b> to create one.</div>`;
    return;
  }
  const rows = allTables
    .map(
      (t) => `
      <tr>
        <td><b>${escapeHTML(t.name)}</b></td>
        <td>${t.rows}</td>
        <td style="text-align:right;">
          <button class="btn btn-primary btn-sm" data-ov-tbl="${escapeHTML(t.name)}" data-ov-mode="data">Browse</button>
          <button class="btn btn-default btn-sm" data-ov-tbl="${escapeHTML(t.name)}" data-ov-mode="structure">Structure</button>
        </td>
      </tr>
    `
    )
    .join('');
  $('#dbs-result').innerHTML = `
    <table class="db-table">
      <thead><tr><th>Table in ${escapeHTML(activeDB)} (${allTables.length})</th><th>Rows</th><th style="text-align:right;">Action</th></tr></thead>
      <tbody>${rows}</tbody>
    </table>
  `;
  $('#dbs-result').querySelectorAll('[data-ov-tbl]').forEach((btn) => {
    btn.addEventListener('click', () => {
      activeTable = btn.dataset.ovTbl;
      renderDBTree($('#dbs-filter')?.value || '');
      switchDBSubTab(btn.dataset.ovMode);
    });
  });
}

async function dbLoadTables() {
  try {
    allTables = (await DBListTables(getActiveConn())) || [];
    appendSQLLog(`SHOW TABLES FROM ${activeDB};`);
    syncSQLLogCount();
    renderDBTree($('#dbs-filter')?.value || '');
    updateDBBreadcrumb();
  } catch (err) {
    showToast(String(err), true);
  }
}

function renderDBResult(res) {
  lastDBResult = res;
  if (res.executedSql) appendSQLLog(`${res.executedSql}  /* ${res.message} (${res.durationMs} ms) */`);
  const wrap = $('#dbs-result');
  const hasRows = res.columns && res.columns.length > 0;
  $('#btn-dbs-csv')?.classList.toggle('hidden', !hasRows);
  $('#btn-dbs-json')?.classList.toggle('hidden', !hasRows);
  if (!hasRows) {
    wrap.innerHTML = `<div class="db-result-empty">${escapeHTML(res.message || 'Query executed.')}</div>`;
    return;
  }
  const head = res.columns.map((c) => `<th>${escapeHTML(c)}</th>`).join('');
  const body = (res.rows || [])
    .map((r) => `<tr>${r.map((cell) => `<td title="${escapeHTML(cell)}">${escapeHTML(cell)}</td>`).join('')}</tr>`)
    .join('');
  wrap.innerHTML = `<table class="db-table"><thead><tr>${head}</tr></thead><tbody>${body}</tbody></table>`;
}

function triggerFileDownload(filename, content, mime) {
  const blob = new Blob([content], { type: mime });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

$('#btn-dbs-csv')?.addEventListener('click', () => {
  if (!lastDBResult || !lastDBResult.columns?.length) return;
  const esc = (v) => `"${String(v ?? '').replace(/"/g, '""')}"`;
  const lines = [
    lastDBResult.columns.map(esc).join(','),
    ...(lastDBResult.rows || []).map((r) => r.map(esc).join(',')),
  ];
  triggerFileDownload(`${activeTable || activeDB || 'query'}.csv`, lines.join('\r\n'), 'text/csv;charset=utf-8');
  showToast('Exported CSV');
});

$('#btn-dbs-json')?.addEventListener('click', () => {
  if (!lastDBResult || !lastDBResult.columns?.length) return;
  const cols = lastDBResult.columns;
  const objs = (lastDBResult.rows || []).map((r) => {
    const o = {};
    cols.forEach((c, i) => { o[c] = r[i]; });
    return o;
  });
  triggerFileDownload(`${activeTable || activeDB || 'query'}.json`, JSON.stringify(objs, null, 2), 'application/json');
  showToast('Exported JSON');
});

async function dbBrowseActiveTable() {
  try {
    renderDBResult(await DBBrowseTable(getActiveConn(), activeTable));
  } catch (err) {
    showToast(String(err), true);
  }
}

async function dbDescribeActiveTable() {
  try {
    renderDBResult(await DBDescribeTable(getActiveConn(), activeTable));
  } catch (err) {
    showToast(String(err), true);
  }
}

$('#btn-dbs-refresh').addEventListener('click', dbRefreshDatabases);
$('#btn-dbs-export').addEventListener('click', async () => {
  if (!activeDB) return showToast('Select a database first', true);
  try {
    const outPath = await DBExportDatabase(getActiveConn());
    appendSQLLog(`/* Exported ${activeDB} -> ${outPath} */`);
    showToast(`Exported to ${outPath}`);
  } catch (err) {
    showToast(String(err), true);
  }
});
$('#btn-dbs-import').addEventListener('click', async () => {
  if (!activeDB) return showToast('Select a database first', true);
  try {
    const res = await DBImportSQL(getActiveConn());
    appendSQLLog(`/* Imported SQL into ${activeDB}: ${res.message} */`);
    showToast(`Imported SQL into ${activeDB}!`);
    await dbLoadTables();
  } catch (err) {
    if (!String(err).includes('cancelled')) showToast(String(err), true);
  }
});
$('#btn-dbs-newdb').addEventListener('click', async () => {
  const name = prompt('New database name:');
  if (!name) return;
  try {
    await DBCreateDatabase(getActiveConn(), name.trim());
    appendSQLLog(`CREATE DATABASE ${name.trim()};`);
    showToast(`Database "${name.trim()}" created!`);
    await dbRefreshDatabases();
  } catch (err) {
    showToast(String(err), true);
  }
});

function loadQueryHistory() {
  try {
    return JSON.parse(localStorage.getItem('opengon-sql-history') || '[]');
  } catch (_) {
    return [];
  }
}

function saveQueryHistory(q) {
  let hist = loadQueryHistory().filter((x) => x !== q);
  hist.unshift(q);
  hist = hist.slice(0, 15);
  localStorage.setItem('opengon-sql-history', JSON.stringify(hist));
  renderQueryHistory();
}

function renderQueryHistory() {
  const sel = $('#dbs-history');
  if (!sel) return;
  const hist = loadQueryHistory();
  sel.innerHTML =
    `<option value="">Query history (${hist.length})...</option>` +
    hist
      .map((q, i) => `<option value="${i}">${escapeHTML(q.replace(/\s+/g, ' ').slice(0, 64))}</option>`)
      .join('');
}

$('#dbs-history')?.addEventListener('change', (e) => {
  const idx = parseInt(e.target.value, 10);
  const hist = loadQueryHistory();
  if (!Number.isNaN(idx) && hist[idx]) {
    $('#dbs-sql').value = hist[idx];
  }
  e.target.value = '';
});
renderQueryHistory();

async function runSQL() {
  const q = $('#dbs-sql').value.trim();
  if (!q) return;
  saveQueryHistory(q);
  try {
    renderDBResult(await DBExecuteQuery(getActiveConn(), q));
  } catch (err) {
    appendSQLLog(`/* ERROR: ${err} */`);
    showToast(String(err), true);
  }
}
$('#btn-dbs-run').addEventListener('click', runSQL);
$('#dbs-sql').addEventListener('keydown', (e) => {
  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
    e.preventDefault();
    runSQL();
  }
});

function supporterBadgeIcon(tier) {
  switch (tier) {
    case 'creator':
      return '<svg class="sb-ico" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 18h20"/><path d="M3 15 5 6l4.5 4L12 4l2.5 6L19 6l2 9Z"/></svg>';
    case 'vip':
      return '<svg class="sb-ico" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 3h12l4 6-10 13L2 9Z"/><path d="M2 9h20"/></svg>';
    case 'core':
      return '<svg class="sb-ico" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10Z"/><path d="m13 8-3 4h4l-3 4"/></svg>';
    case 'contributor':
      return '<svg class="sb-ico" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="m12 3-1.9 5.8a2 2 0 0 1-1.3 1.3L3 12l5.8 1.9a2 2 0 0 1 1.3 1.3L12 21l1.9-5.8a2 2 0 0 1 1.3-1.3L21 12l-5.8-1.9a2 2 0 0 1-1.3-1.3Z"/></svg>';
    case 'beta':
      return '<svg class="sb-ico" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M4.5 16.5c-1.5 1.26-2 5-2 5s3.74-.5 5-2c.71-.84.7-2.13-.09-2.91a2.18 2.18 0 0 0-2.91-.09Z"/><path d="m12 15-3-3a22 22 0 0 1 2-3.95A12.88 12.88 0 0 1 22 2c0 2.72-.78 7.5-6 11a22.35 22.35 0 0 1-4 2Z"/></svg>';
    case 'backer':
      return '<svg class="sb-ico" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 9H4.5a2.5 2.5 0 0 1 0-5H6"/><path d="M18 9h1.5a2.5 2.5 0 0 0 0-5H18"/><path d="M4 22h16"/><path d="M10 14.66V17c0 .55-.47.98-.97 1.21C7.85 18.75 7 20.24 7 22"/><path d="M14 14.66V17c0 .55.47.98.97 1.21C16.15 18.75 17 20.24 17 22"/><path d="M18 2H6v7a6 6 0 0 0 12 0V2Z"/></svg>';
    case 'sponsor':
      return '<svg class="sb-ico" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>';
    default:
      return '<svg class="sb-ico" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M19 14c1.49-1.46 3-3.21 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.76 0-3 .5-4.5 2-1.5-1.5-2.74-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4.05 3 5.5l7 7Z"/></svg>';
  }
}

// --- Supporter & Donation ---
function renderSupporterStatus(st) {
  const headerBtn = $('#btn-support-badge');
  const activeBox = $('#supporter-active-box');
  const aboutCard = $('#about-badge-card');
  if (!headerBtn) return;

  headerBtn.className = 'btn btn-subtle btn-sm';
  if (st && st.active) {
    const tier = st.tier || 'supporter';
    const label = st.tierLabel || 'Supporter';
    const iconSVG = supporterBadgeIcon(tier);
    const badgeHTML = `${iconSVG}<span>${escapeHTML(label)}</span>`;
    headerBtn.className = `supporter-badge tier-${tier}`;
    headerBtn.innerHTML = badgeHTML;
    headerBtn.title = `${label} — ${st.name}`;
    if (activeBox) {
      activeBox.classList.remove('hidden');
      const pill = $('#supporter-tier-pill');
      pill.className = `supporter-badge tier-${tier}`;
      pill.innerHTML = badgeHTML;
      $('#supporter-donor-name').textContent = st.name || 'OpenGon Supporter';
      $('#supporter-meta').textContent = `Key ${st.keyMask || ''} • ${st.source || 'offline-key'}${st.issuedAt ? ' • ' + st.issuedAt : ''}`;
    }
    if (aboutCard) {
      aboutCard.className = `about-holo-card tier-${tier}`;
      const crest = $('#about-badge-crest');
      if (crest) crest.innerHTML = iconSVG;
      const aboutPill = $('#about-badge-pill');
      if (aboutPill) {
        aboutPill.className = `supporter-badge tier-${tier}`;
        aboutPill.innerHTML = badgeHTML;
      }
      const aboutName = $('#about-badge-name');
      if (aboutName) aboutName.textContent = st.name || 'OpenGon Supporter';
      const aboutMeta = $('#about-badge-meta');
      if (aboutMeta) aboutMeta.textContent = `✓ ED25519 VERIFIED • Key ${st.keyMask || ''}${st.issuedAt ? ' • ' + st.issuedAt : ''}`;
      const manageBtn = $('#btn-about-manage-badge');
      if (manageBtn && !manageBtn.dataset.bound) {
        manageBtn.dataset.bound = '1';
        manageBtn.addEventListener('click', () => {
          document.querySelector('[data-tab="tools"]')?.click();
          setTimeout(() => $('#supporter-key-input')?.scrollIntoView({ behavior: 'smooth', block: 'center' }), 80);
        });
      }
    }
  } else {
    headerBtn.textContent = t('support_btn');
    headerBtn.title = t('support_title');
    activeBox?.classList.add('hidden');
    aboutCard?.classList.add('hidden');
  }
}

async function loadSupporter() {
  try {
    renderSupporterStatus(await GetSupporterStatus());
    const links = await GetDonationLinks();
    const row = $('#donation-links-row');
    if (row && links) {
      const items = [
        { label: 'GitHub Sponsors', url: links.githubSponsors },
        { label: 'Mayar (QRIS / ID)', url: links.mayar },
        { label: 'Saweria (ID)', url: links.saweria },
        { label: 'Lemon Squeezy (Global)', url: links.lemonSqueezy },
      ].filter((x) => x.url);
      row.innerHTML = items
        .map((x) => `<button type="button" class="btn btn-default btn-sm donate-link-btn" data-url="${escapeHTML(x.url)}">${escapeHTML(x.label)} ↗</button>`)
        .join('');
      row.querySelectorAll('.donate-link-btn').forEach((b) => {
        b.addEventListener('click', () => OpenURL(b.dataset.url));
      });
    }
  } catch (_) {}
}

$('#btn-support-badge')?.addEventListener('click', () => {
  switchTab('tools');
  const panel = $('#support-panel');
  if (panel) {
    panel.open = true;
    panel.scrollIntoView({ behavior: 'smooth', block: 'center' });
  }
});

$('#btn-activate-key')?.addEventListener('click', async () => {
  const input = $('#supporter-key-input');
  const key = (input?.value || '').trim();
  if (!key) return showToast('Enter a supporter or license key first', true);
  try {
    const st = await ActivateSupporterKey(key);
    renderSupporterStatus(st);
    if (input) input.value = '';
    showToast(`Thank you, ${st.name}! ${st.tierLabel} badge activated.`);
  } catch (err) {
    showToast(String(err), true);
  }
});

$('#btn-deactivate-key')?.addEventListener('click', async () => {
  try {
    await DeactivateSupporterKey();
    renderSupporterStatus({ active: false });
    showToast('Supporter key deactivated');
  } catch (err) {
    showToast(String(err), true);
  }
});

$('#btn-onboarding-dismiss')?.addEventListener('click', () => {
  sessionStorage.setItem('opengon-onboarding-dismissed', '1');
  $('#onboarding-banner')?.classList.add('hidden');
});

// --- About & Cross-OS Auto-Updater ---
let latestReleaseInfo = null;

function renderSimpleMarkdown(md = '') {
  const esc = escapeHTML(md);
  const lines = esc.split(/\r?\n/);
  let html = '';
  let inList = false;
  const fmtInline = (s) =>
    s
      .replace(/`([^`]+)`/g, '<code>$1</code>')
      .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');

  for (const raw of lines) {
    const line = raw.trim();
    if (!line || line === '---' || line.startsWith('|')) {
      if (inList) { html += '</ul>'; inList = false; }
      continue;
    }
    if (line.startsWith('### ')) {
      if (inList) { html += '</ul>'; inList = false; }
      html += `<h4>${fmtInline(line.slice(4))}</h4>`;
    } else if (line.startsWith('## ')) {
      if (inList) { html += '</ul>'; inList = false; }
      html += `<h3>${fmtInline(line.slice(3))}</h3>`;
    } else if (line.startsWith('- ') || line.startsWith('* ')) {
      if (!inList) { html += '<ul>'; inList = true; }
      html += `<li>${fmtInline(line.slice(2))}</li>`;
    } else {
      if (inList) { html += '</ul>'; inList = false; }
      html += `<p>${fmtInline(line)}</p>`;
    }
  }
  if (inList) html += '</ul>';
  return html;
}

async function loadAbout(forceCheck = false) {
  try {
    const ver = await GetAppVersion();
    const verEl = $('#about-version');
    if (verEl) verEl.textContent = `v${ver}`;
    if (forceCheck || !latestReleaseInfo) {
      await checkAndRenderAboutUpdate();
    }
  } catch (_) {}
}

async function checkAndRenderAboutUpdate() {
  const statusEl = $('#about-update-status');
  const notesEl = $('#about-release-notes');
  const installBtn = $('#btn-install-app-update');
  const checkBtn = $('#btn-check-app-update');
  if (statusEl) statusEl.textContent = 'Checking GitHub Releases...';
  if (checkBtn) checkBtn.disabled = true;

  try {
    const info = await CheckAppUpdate();
    latestReleaseInfo = info;
    if ($('#about-platform') && info.platformLabel) {
      $('#about-platform').textContent = info.platformLabel;
    }
    if (info.hasUpdate) {
      if (statusEl) {
        statusEl.textContent = `New version available: v${info.latestVersion} (current: v${info.currentVersion})${info.assetName ? ' — package: ' + info.assetName : ''}`;
      }
      if (installBtn) {
        installBtn.classList.remove('hidden');
        installBtn.textContent = info.assetName ? `Update to v${info.latestVersion}` : `Download v${info.latestVersion}`;
      }
      if (notesEl && info.releaseNotes) {
        notesEl.innerHTML = renderSimpleMarkdown(info.releaseNotes);
        notesEl.classList.remove('hidden');
      }
    } else {
      if (statusEl) {
        statusEl.textContent = `You are on the latest version (v${info.currentVersion}).`;
      }
      installBtn?.classList.add('hidden');
      notesEl?.classList.add('hidden');
    }
  } catch (err) {
    if (statusEl) statusEl.textContent = `Could not check updates: ${err}`;
  } finally {
    if (checkBtn) checkBtn.disabled = false;
  }
}

$('#btn-check-app-update')?.addEventListener('click', () => checkAndRenderAboutUpdate());

$('#btn-install-app-update')?.addEventListener('click', async () => {
  if (!latestReleaseInfo) return;
  if (!latestReleaseInfo.assetUrl) {
    OpenURL(latestReleaseInfo.releaseUrl || 'https://github.com/bsmr71/opengon/releases');
    return;
  }
  const btn = $('#btn-install-app-update');
  const statusEl = $('#about-update-status');
  if (btn) btn.disabled = true;
  if (statusEl) statusEl.textContent = `Downloading & installing ${latestReleaseInfo.assetName}...`;
  try {
    const msg = await InstallAppUpdate(latestReleaseInfo.assetUrl, latestReleaseInfo.assetName);
    if (statusEl) statusEl.textContent = msg;
    showToast(msg);
  } catch (err) {
    if (statusEl) statusEl.textContent = String(err);
    showToast(String(err), true);
  } finally {
    if (btn) btn.disabled = false;
  }
});

$('#btn-about-repo')?.addEventListener('click', () => OpenURL('https://github.com/bsmr71/opengon'));
$('#btn-about-releases')?.addEventListener('click', () => OpenURL('https://github.com/bsmr71/opengon/releases'));
$('#btn-about-issues')?.addEventListener('click', () => OpenURL('https://github.com/bsmr71/opengon/issues'));
$('#btn-about-author')?.addEventListener('click', () => OpenURL('https://github.com/bsmr71'));

// --- Mail Catcher & Mail Sender ---
const MAIL_PRESETS = {
  gmail:   { host: 'smtp.gmail.com',        port: 587, encryption: 'tls' },
  outlook: { host: 'smtp.office365.com',    port: 587, encryption: 'tls' },
  brevo:   { host: 'smtp-relay.brevo.com',  port: 587, encryption: 'tls' },
  resend:  { host: 'smtp.resend.com',       port: 587, encryption: 'tls' },
  mailgun: { host: 'smtp.mailgun.org',      port: 587, encryption: 'tls' },
  mailpit: { host: '127.0.0.1',             port: 1025, encryption: 'none' },
};

async function loadMailConfig() {
  try {
    const cfg = await GetMailConfig();
    if (!cfg) return;
    $('#mail-enabled').checked = !!cfg.enabled;
    $('#mail-preset').value = cfg.preset || 'gmail';
    $('#mail-host').value = cfg.host || 'smtp.gmail.com';
    $('#mail-port').value = cfg.port || 587;
    $('#mail-encryption').value = cfg.encryption || 'tls';
    $('#mail-user').value = cfg.username || '';
    $('#mail-pass').value = '';
    $('#mail-pass').placeholder = cfg.hasPassword ? '•••••••• (saved & encrypted — leave blank to keep)' : '16-char App Password';
    $('#mail-from-email').value = cfg.fromEmail || '';
    $('#mail-from-name').value = cfg.fromName || 'OpenGon Local';
  } catch (_) {}
}

function collectMailForm() {
  return {
    enabled: $('#mail-enabled').checked,
    preset: $('#mail-preset').value,
    host: $('#mail-host').value.trim(),
    port: parseInt($('#mail-port').value, 10) || 587,
    encryption: $('#mail-encryption').value,
    username: $('#mail-user').value.trim(),
    password: $('#mail-pass').value,
    fromEmail: $('#mail-from-email').value.trim(),
    fromName: $('#mail-from-name').value.trim(),
  };
}

$('#mail-preset')?.addEventListener('change', (e) => {
  const p = MAIL_PRESETS[e.target.value];
  if (p) {
    $('#mail-host').value = p.host;
    $('#mail-port').value = p.port;
    $('#mail-encryption').value = p.encryption;
  }
});

$('#btn-open-mailpit')?.addEventListener('click', () => {
  const port = currentConfig.mailpitPort || 8025;
  OpenURL(`http://127.0.0.1:${port}`);
});

$('#mail-sender-form')?.addEventListener('submit', async (e) => {
  e.preventDefault();
  try {
    const saved = await SaveMailConfig(collectMailForm());
    $('#mail-pass').value = '';
    $('#mail-pass').placeholder = saved.hasPassword ? '•••••••• (saved & encrypted — leave blank to keep)' : '16-char App Password';
    showToast(saved.enabled ? `Mail Sender enabled (${saved.host}:${saved.port})` : 'Saved — Mail Catcher (Mailpit) active');
  } catch (err) {
    showToast(String(err), true);
  }
});

$('#btn-test-mail')?.addEventListener('click', async () => {
  const defaultTo = $('#mail-from-email')?.value.trim() || $('#mail-user')?.value.trim() || '';
  const to = prompt('Send test email to:', defaultTo);
  if (!to || !to.trim()) return;
  const btn = $('#btn-test-mail');
  btn.disabled = true;
  btn.textContent = 'Sending...';
  try {
    // Save current form first so test uses the latest values
    await SaveMailConfig(collectMailForm());
    await SendTestMail(to.trim());
    showToast(`Test email sent to ${to.trim()}!`);
  } catch (err) {
    showToast(String(err), true);
  } finally {
    btn.disabled = false;
    btn.textContent = t('test_mail');
  }
});

$('#btn-copy-mail-env')?.addEventListener('click', async () => {
  try {
    await SaveMailConfig(collectMailForm());
    const snippet = await GetMailLaravelEnv();
    if (navigator.clipboard) navigator.clipboard.writeText(snippet);
    showToast('Copied Laravel MAIL_* .env config!');
  } catch (err) {
    showToast(String(err), true);
  }
});

// --- Port Conflict Inspector & 1-Click Kill ---
let pendingConflict = null;

async function checkServicePortConflict(serviceId) {
  const svc = services.find((s) => s.id === serviceId);
  if (!svc || !svc.port) return;
  try {
    const st = await InspectPort(svc.port);
    if (st && st.inUse && st.pid > 0) {
      pendingConflict = { serviceId, port: st.port, pid: st.pid, name: st.processName || `PID ${st.pid}` };
      $('#port-conflict-title').textContent = `Port ${st.port} is occupied by ${pendingConflict.name} (PID ${st.pid})`;
      $('#port-conflict-desc').textContent = `${svc.name} could not bind to port ${st.port}. Kill the blocking process and retry starting ${svc.name}?`;
      $('#port-conflict-banner')?.classList.remove('hidden');
    }
  } catch (_) {}
}

$('#btn-port-kill-retry')?.addEventListener('click', async () => {
  if (!pendingConflict) return;
  const { serviceId, pid, name } = pendingConflict;
  try {
    await KillPortPID(pid);
    showToast(`Killed ${name} (PID ${pid}), retrying...`);
    $('#port-conflict-banner')?.classList.add('hidden');
    pendingConflict = null;
    await StartService(serviceId);
    renderServices(await GetServices());
  } catch (err) {
    showToast(String(err), true);
  }
});

$('#btn-port-conflict-close')?.addEventListener('click', () => {
  pendingConflict = null;
  $('#port-conflict-banner')?.classList.add('hidden');
});

async function loadPorts() {
  const el = $('#ports-list');
  if (!el) return;
  try {
    const list = await InspectDefaultPorts();
    renderPortsList(list || []);
  } catch (err) {
    el.innerHTML = `<div class="row-card muted">${escapeHTML(String(err))}</div>`;
  }
}

function renderPortsList(list) {
  const el = $('#ports-list');
  if (!el) return;
  el.innerHTML = list
    .map((p) => {
      const statusText = p.inUse
        ? `${p.processName || 'In use'}${p.pid ? ' • PID ' + p.pid : ''}`
        : 'Free (available)';
      return `
        <div class="row-card">
          <div>
            <div class="row-title">
              <span class="dot ${p.inUse ? 'running' : 'stopped'}"></span>
              <span>Port ${p.port}</span>
              <span class="badge">${escapeHTML(p.label || '')}</span>
            </div>
            <div class="row-sub">${escapeHTML(statusText)}</div>
          </div>
          <div class="row-actions">
            ${p.inUse && p.pid > 0 ? `<button class="btn btn-danger-outline btn-sm" data-kill-pid="${p.pid}" data-kill-name="${escapeHTML(p.processName || 'PID ' + p.pid)}">Kill PID ${p.pid}</button>` : '<span class="badge">Free</span>'}
          </div>
        </div>
      `;
    })
    .join('');

  el.querySelectorAll('[data-kill-pid]').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const pid = parseInt(btn.dataset.killPid, 10);
      const name = btn.dataset.killName || `PID ${pid}`;
      if (!confirm(`Terminate ${name} (PID ${pid})?`)) return;
      try {
        await KillPortPID(pid);
        showToast(`Killed ${name} (PID ${pid})`);
        await loadPorts();
        renderServices(await GetServices());
      } catch (err) {
        showToast(String(err), true);
      }
    });
  });
}

$('#btn-refresh-ports')?.addEventListener('click', loadPorts);
$('#btn-check-custom-port')?.addEventListener('click', async () => {
  const port = parseInt($('#custom-port-input')?.value || '', 10);
  if (!port || port < 1 || port > 65535) return showToast('Enter a valid port (1-65535)', true);
  try {
    const st = await InspectPort(port);
    const list = await InspectDefaultPorts();
    renderPortsList([st, ...(list || []).filter((x) => x.port !== port)]);
  } catch (err) {
    showToast(String(err), true);
  }
});
$('#btn-about-support')?.addEventListener('click', () => {
  switchTab('tools');
  const panel = $('#support-panel');
  if (panel) {
    panel.open = true;
    panel.scrollIntoView({ behavior: 'smooth', block: 'center' });
  }
});

// Bootstrap
(async () => {
  await loadConfig();
  renderServices(await GetServices());
  const info = await GetSystemInfo();
  $('#os-badge').textContent = `${info.os.toUpperCase()} / ${info.arch}`;
  await loadLogs();
  await loadSupporter();
})();
