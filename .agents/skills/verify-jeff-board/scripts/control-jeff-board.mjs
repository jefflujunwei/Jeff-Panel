#!/usr/bin/env node
/**
 * control-jeff-board.mjs — Self-contained verification harness for 爱茉莉 / Jeff-Board.
 * Zero external npm dependencies (requires Node.js >= 22 with built-in fetch + WebSocket).
 *
 * Subcommands:
 *   launch   [--mode auto|local|docker|remote-docker] [--run-id <id>] [--port <port>] [--image <imgRef>] [--ssh-host <host>] [--stay-alive]
 *   doctor   [--run-id <id>] [--wait <ms>]
 *   browser  <goto|click|click-point|hover|fill|press|scroll|wait|snapshot|screenshot|state|inspect> [flags]
 *   api      --method <GET|POST> --path </api/...> [--body <json>] [--auth] [--run-id <id>]
 *   db-check [--run-id <id>] [--sql <readonly-select>]
 *   cleanup  [--run-id <id>]
 */

import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import net from 'node:net';
import crypto from 'node:crypto';
import { execFileSync, spawn } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
const REPO_ROOT = path.resolve(__dirname, '../../../..');
const RUNS_DIR = path.join(REPO_ROOT, '.verify-runs');
const ARTIFACTS_ROOT = path.join(REPO_ROOT, '.verify-artifacts');
const LATEST_POINTER = path.join(RUNS_DIR, 'latest.txt');

const DEFAULT_IMAGE = 'ghcr.io/jefflujunwei/jeff-panel:latest';
const DEFAULT_SSH_HOST = 'daoyaotu-vps';
const DEFAULT_ADMIN_USER = 'admin';
const DEFAULT_ADMIN_PASS = 'admin';

function parseArgs(argv) {
  const positionals = [];
  const flags = {};
  for (let i = 0; i < argv.length; i++) {
    const token = argv[i];
    if (token === '--') {
      positionals.push(...argv.slice(i + 1));
      break;
    }
    if (token.startsWith('--')) {
      const eq = token.indexOf('=');
      if (eq > 0) {
        flags[token.slice(2, eq)] = token.slice(eq + 1);
      } else {
        const key = token.slice(2);
        const next = argv[i + 1];
        if (next !== undefined && !next.startsWith('--')) {
          flags[key] = next;
          i++;
        } else {
          flags[key] = true;
        }
      }
    } else {
      positionals.push(token);
    }
  }
  return { positionals, flags };
}

function cmdExists(bin) {
  try {
    const checker = process.platform === 'win32' ? 'where.exe' : 'which';
    execFileSync(checker, [bin], { stdio: 'ignore', timeout: 4000 });
    return true;
  } catch {
    return false;
  }
}

function findBrowserBinary() {
  const envBin = process.env.VERIFY_BROWSER_BIN;
  if (envBin && fs.existsSync(envBin)) return envBin;
  const candidates = process.platform === 'win32'
    ? [
        'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe',
        'C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe',
        'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
        'C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe',
      ]
    : process.platform === 'darwin'
      ? [
          '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
          '/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge',
        ]
      : ['/usr/bin/chromium', '/usr/bin/chromium-browser', '/usr/bin/google-chrome', '/usr/bin/microsoft-edge'];
  for (const c of candidates) {
    if (fs.existsSync(c)) return c;
  }
  throw new Error('No Chromium/Edge browser found. Set VERIFY_BROWSER_BIN to your Chrome/Edge executable.');
}

async function getFreePort(start = 19300) {
  for (let p = start; p < start + 200; p++) {
    const ok = await new Promise((resolve) => {
      const srv = net.createServer();
      srv.unref();
      srv.once('error', () => resolve(false));
      srv.listen(p, '127.0.0.1', () => srv.close(() => resolve(true)));
    });
    if (ok) return p;
  }
  throw new Error(`No free local TCP port found near ${start}`);
}

function sleep(ms) {
  return new Promise((r) => setTimeout(r, ms));
}

function getRepoGitHead() {
  try {
    return execFileSync('git', ['rev-parse', 'HEAD'], { cwd: REPO_ROOT, encoding: 'utf8', timeout: 5000 }).trim();
  } catch {
    return '';
  }
}

function isPidAlive(pid) {
  if (!pid || !Number.isInteger(pid) || pid <= 0) return false;
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

function killPidTree(pid) {
  if (!pid || !Number.isInteger(pid) || pid <= 0) return;
  try {
    if (process.platform === 'win32') {
      execFileSync('taskkill.exe', ['/PID', String(pid), '/T', '/F'], { stdio: 'ignore', timeout: 8000 });
    } else {
      process.kill(pid, 'SIGTERM');
    }
  } catch {
    // already stopped
  }
}

function resolveRunId(flags) {
  if (flags['run-id']) return String(flags['run-id']);
  if (process.env.JEFFBOARD_VERIFY_RUN_ID) return process.env.JEFFBOARD_VERIFY_RUN_ID;
  if (fs.existsSync(LATEST_POINTER)) return fs.readFileSync(LATEST_POINTER, 'utf8').trim();
  throw new Error('No active verification run found. Run `launch` first or pass --run-id <id>.');
}

function manifestPath(runId) {
  return path.join(RUNS_DIR, `${runId}.json`);
}

function loadManifest(flags) {
  const runId = resolveRunId(flags);
  const p = manifestPath(runId);
  if (!fs.existsSync(p)) {
    throw new Error(`Run manifest not found for runId="${runId}" at ${p}`);
  }
  return JSON.parse(fs.readFileSync(p, 'utf8'));
}

function saveManifest(manifest) {
  fs.mkdirSync(RUNS_DIR, { recursive: true });
  fs.writeFileSync(manifestPath(manifest.runId), JSON.stringify(manifest, null, 2), 'utf8');
  fs.writeFileSync(LATEST_POINTER, manifest.runId, 'utf8');
}

function canReachSshDocker(sshHost) {
  try {
    const out = execFileSync(
      'ssh',
      ['-o', 'BatchMode=yes', '-o', 'ConnectTimeout=5', sshHost, 'docker info --format "{{.ServerVersion}}"'],
      { encoding: 'utf8', timeout: 10000, stdio: ['ignore', 'pipe', 'pipe'] },
    ).trim();
    return Boolean(out);
  } catch {
    return false;
  }
}

function runRemoteBash(sshHost, script) {
  const clean = script.replace(/\r\n/g, '\n');
  return execFileSync('ssh', ['-o', 'BatchMode=yes', sshHost, 'bash -s'], {
    input: clean,
    encoding: 'utf8',
    timeout: 60000,
    stdio: ['pipe', 'pipe', 'pipe'],
  }).trim();
}

async function waitForAppUsable(baseUrl, timeoutMs = 45000) {
  const deadline = Date.now() + timeoutMs;
  let lastErr = 'not started';
  while (Date.now() < deadline) {
    try {
      const idxRes = await fetch(`${baseUrl}/`, { signal: AbortSignal.timeout(3000) });
      if (!idxRes.ok) {
        lastErr = `GET / -> ${idxRes.status}`;
        await sleep(500);
        continue;
      }
      const cfgRes = await fetch(`${baseUrl}/api/openness/loginConfig`, { signal: AbortSignal.timeout(3000) });
      const cfgJson = await cfgRes.json().catch(() => null);
      if (!cfgRes.ok || !cfgJson || cfgJson.code !== 0) {
        lastErr = `loginConfig -> ${cfgRes.status}`;
        await sleep(500);
        continue;
      }
      const loginRes = await fetch(`${baseUrl}/api/login`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username: DEFAULT_ADMIN_USER, password: DEFAULT_ADMIN_PASS }),
        signal: AbortSignal.timeout(4000),
      });
      const loginJson = await loginRes.json().catch(() => null);
      if (!loginRes.ok || !loginJson || loginJson.code !== 0 || !loginJson.data?.token) {
        lastErr = `login -> code=${loginJson?.code} msg=${loginJson?.msg}`;
        await sleep(600);
        continue;
      }
      const token = loginJson.data.token;
      const appRes = await fetch(`${baseUrl}/api/panel/selfApp/getList`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', token, lang: 'zh-CN' },
        body: '{}',
        signal: AbortSignal.timeout(4000),
      });
      const appJson = await appRes.json().catch(() => null);
      if (!appRes.ok || !appJson || appJson.code !== 0 || !Array.isArray(appJson.data?.list)) {
        lastErr = `selfApp/getList -> code=${appJson?.code}`;
        await sleep(600);
        continue;
      }
      return {
        token,
        selfAppCount: appJson.data.list.length,
        publicVisitEnabled: Boolean(cfgJson.data?.publicVisitMode),
      };
    } catch (e) {
      lastErr = e.message || String(e);
      await sleep(600);
    }
  }
  throw new Error(`App at ${baseUrl} did not reach usable state within ${timeoutMs}ms (last error: ${lastErr})`);
}

async function waitForCdpReady(cdpPort, timeoutMs = 15000, preferUrlPrefix = '') {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const res = await fetch(`http://127.0.0.1:${cdpPort}/json/list`, { signal: AbortSignal.timeout(2000) });
      if (res.ok) {
        const targets = await res.json();
        const pages = targets.filter((t) => t.type === 'page' && t.webSocketDebuggerUrl);
        if (pages.length > 0) {
          if (preferUrlPrefix) {
            const matched = pages.find((t) => String(t.url || '').startsWith(preferUrlPrefix));
            if (matched) return matched;
          }
          const blank = pages.find((t) => t.url === 'about:blank');
          return blank || pages[0];
        }
      }
    } catch {
      // retry
    }
    await sleep(300);
  }
  throw new Error(`Headless browser CDP on port ${cdpPort} did not become ready within ${timeoutMs}ms`);
}

class CdpClient {
  constructor(wsUrl) {
    this.wsUrl = wsUrl;
    this.ws = null;
    this.nextId = 1;
    this.pending = new Map();
  }

  async connect() {
    this.ws = new WebSocket(this.wsUrl);
    await new Promise((resolve, reject) => {
      const timer = setTimeout(() => reject(new Error('CDP WebSocket connect timeout')), 10000);
      this.ws.addEventListener('open', () => {
        clearTimeout(timer);
        resolve();
      });
      this.ws.addEventListener('error', (err) => {
        clearTimeout(timer);
        reject(new Error(`CDP WebSocket error: ${err.message || 'failed'}`));
      });
    });
    this.ws.addEventListener('message', (evt) => {
      try {
        const msg = JSON.parse(String(evt.data));
        if (msg.id && this.pending.has(msg.id)) {
          const { resolve, reject } = this.pending.get(msg.id);
          this.pending.delete(msg.id);
          if (msg.error) reject(new Error(msg.error.message || JSON.stringify(msg.error)));
          else resolve(msg.result);
        }
      } catch {
        // ignore malformed event
      }
    });
  }

  send(method, params = {}) {
    const id = this.nextId++;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(id);
        reject(new Error(`CDP timeout: ${method}`));
      }, 15000);
      this.pending.set(id, {
        resolve: (res) => { clearTimeout(timer); resolve(res); },
        reject: (err) => { clearTimeout(timer); reject(err); },
      });
      this.ws.send(JSON.stringify({ id, method, params }));
    });
  }

  async evalJs(expression) {
    const res = await this.send('Runtime.evaluate', {
      expression,
      returnByValue: true,
      awaitPromise: true,
    });
    if (res.exceptionDetails) {
      throw new Error(`Page JS error: ${res.exceptionDetails.text || JSON.stringify(res.exceptionDetails)}`);
    }
    return res.result?.value;
  }

  close() {
    if (this.ws) {
      try { this.ws.close(); } catch {}
      this.ws = null;
    }
  }
}

async function openCdp(manifest) {
  const page = await waitForCdpReady(manifest.cdpPort, 8000, manifest.baseUrl);
  const cdp = new CdpClient(page.webSocketDebuggerUrl);
  await cdp.connect();
  await cdp.send('Page.enable');
  await cdp.send('Runtime.enable');
  return cdp;
}

// ---------- Subcommand: launch ----------
async function handleLaunch(flags) {
  const runId = flags['run-id']
    ? String(flags['run-id']).replace(/[^a-zA-Z0-9_-]/g, '')
    : `${new Date().toISOString().replace(/[-:T.Z]/g, '').slice(0, 14)}-${crypto.randomBytes(2).toString('hex')}`;
  const requestedMode = String(flags.mode || 'auto');
  const sshHost = String(flags['ssh-host'] || DEFAULT_SSH_HOST);
  const imageRef = String(flags.image || DEFAULT_IMAGE);

  let mode = requestedMode;
  if (mode === 'auto') {
    if (cmdExists('go')) mode = 'local';
    else if (cmdExists('docker')) mode = 'docker';
    else if (canReachSshDocker(sshHost)) mode = 'remote-docker';
    else throw new Error('No launch runtime available: neither `go`, local `docker`, nor passwordless SSH `daoyaotu-vps` Docker was detected.');
  }

  const localPort = flags.port ? Number(flags.port) : await getFreePort(19305);
  const cdpPort = await getFreePort(19450);
  const localRunDir = path.join(os.tmpdir(), `jeff-board-verify-${runId}`);
  const browserProfileDir = path.join(localRunDir, 'browser-profile');
  const evidenceDir = path.join(ARTIFACTS_ROOT, runId);
  fs.mkdirSync(localRunDir, { recursive: true });
  fs.mkdirSync(browserProfileDir, { recursive: true });
  fs.mkdirSync(evidenceDir, { recursive: true });

  const manifest = {
    runId,
    mode,
    baseUrl: `http://127.0.0.1:${localPort}`,
    localPort,
    cdpPort,
    localRunDir,
    browserProfileDir,
    evidenceDir,
    repoHead: getRepoGitHead(),
    createdAt: new Date().toISOString(),
    ready: false,
    keeperPid: flags['stay-alive'] ? process.pid : null,
    serverPid: null,
    tunnelPid: null,
    browserPid: null,
    containerName: null,
    remoteHost: null,
    remotePort: null,
    remoteDataDir: null,
    imageRef: null,
    imageRevision: null,
  };

  try {
    if (mode === 'local') {
      const binName = process.platform === 'win32' ? 'jeff-board-verify.exe' : 'jeff-board-verify';
      const binPath = path.join(localRunDir, binName);
      execFileSync('go', ['build', '-o', binPath, './main.go'], { cwd: REPO_ROOT, stdio: 'inherit', timeout: 120000 });
      const dataDir = path.join(localRunDir, 'data');
      fs.mkdirSync(dataDir, { recursive: true });
      const webDir = path.join(REPO_ROOT, 'dist');
      const args = ['-host', '127.0.0.1', '-port', String(localPort), '-data-dir', dataDir, '-log-file=false'];
      if (fs.existsSync(path.join(webDir, 'index.html'))) args.push('-web-dir', webDir);
      const child = spawn(binPath, args, { cwd: REPO_ROOT, detached: true, stdio: 'ignore' });
      child.unref();
      manifest.serverPid = child.pid;
      manifest.imageRevision = manifest.repoHead;
    } else if (mode === 'docker') {
      const containerName = `jeff-board-verify-${runId}`;
      const dataDir = path.join(localRunDir, 'data');
      fs.mkdirSync(dataDir, { recursive: true });
      execFileSync('docker', [
        'run', '-d', '--name', containerName,
        '-p', `127.0.0.1:${localPort}:3005`,
        '-v', `${dataDir}:/data`,
        imageRef,
      ], { stdio: 'inherit', timeout: 60000 });
      manifest.containerName = containerName;
      manifest.imageRef = imageRef;
      try {
        manifest.imageRevision = execFileSync('docker', [
          'inspect', containerName, '--format', '{{ index .Config.Labels "org.opencontainers.image.revision" }}',
        ], { encoding: 'utf8', timeout: 8000 }).trim();
      } catch {}
    } else if (mode === 'remote-docker') {
      const containerName = `jeff-board-verify-${runId}`;
      const remoteDataDir = `/tmp/jeff-board-verify-${runId}/data`;
      const remotePort = 29300 + (localPort % 500);
      const out = runRemoteBash(sshHost, `
set -e
mkdir -p "${remoteDataDir}"
docker rm -f "${containerName}" >/dev/null 2>&1 || true
docker run -d --name "${containerName}" --memory 192m -p "127.0.0.1:${remotePort}:3005" -v "${remoteDataDir}:/data" "${imageRef}" >/dev/null
REV=$(docker inspect "${containerName}" --format '{{ index .Config.Labels "org.opencontainers.image.revision" }}' 2>/dev/null || true)
echo "REMOTE_REV=$REV"
`);
      const revMatch = out.match(/REMOTE_REV=(.*)/);
      manifest.containerName = containerName;
      manifest.remoteHost = sshHost;
      manifest.remotePort = remotePort;
      manifest.remoteDataDir = remoteDataDir;
      manifest.imageRef = imageRef;
      manifest.imageRevision = revMatch ? revMatch[1].trim() : '';

      const tunnel = spawn('ssh', [
        '-o', 'BatchMode=yes',
        '-o', 'ExitOnForwardFailure=yes',
        '-o', 'ServerAliveInterval=30',
        '-N',
        '-L', `127.0.0.1:${localPort}:127.0.0.1:${remotePort}`,
        sshHost,
      ], { detached: true, stdio: 'ignore' });
      tunnel.unref();
      manifest.tunnelPid = tunnel.pid;
    } else {
      throw new Error(`Unsupported mode: ${mode}`);
    }

    // Launch isolated headless Chromium/Edge with CDP
    const browserBin = findBrowserBinary();
    const browserChild = spawn(browserBin, [
      '--headless=new',
      `--remote-debugging-port=${cdpPort}`,
      `--user-data-dir=${browserProfileDir}`,
      '--window-size=1440,900',
      '--disable-extensions',
      '--no-first-run',
      '--no-default-browser-check',
      '--disable-gpu',
      'about:blank',
    ], { detached: true, stdio: 'ignore' });
    browserChild.unref();
    manifest.browserPid = browserChild.pid;

    saveManifest(manifest);

    // Wait for BOTH browser CDP and app usability (migrations + seed + admin auth)
    const [usable] = await Promise.all([
      waitForAppUsable(manifest.baseUrl, 45000),
      waitForCdpReady(cdpPort, 15000),
    ]);

    manifest.ready = true;
    saveManifest(manifest);

    console.log(JSON.stringify({
      ok: true,
      runId: manifest.runId,
      mode: manifest.mode,
      baseUrl: manifest.baseUrl,
      cdpPort: manifest.cdpPort,
      evidenceDir: manifest.evidenceDir,
      containerName: manifest.containerName,
      repoHead: manifest.repoHead,
      imageRevision: manifest.imageRevision,
      seededSelfApps: usable.selfAppCount,
      publicVisitEnabled: usable.publicVisitEnabled,
      stayAlive: Boolean(flags['stay-alive']),
    }, null, 2));

    if (flags['stay-alive']) {
      // Keep the process (and its OS job/process group) alive until cleanup deletes the manifest or a signal arrives.
      const mPath = manifestPath(manifest.runId);
      const stop = () => process.exit(0);
      process.on('SIGINT', stop);
      process.on('SIGTERM', stop);
      await new Promise((resolve) => {
        const timer = setInterval(() => {
          if (!fs.existsSync(mPath)) {
            clearInterval(timer);
            resolve();
          }
        }, 400);
      });
    }
  } catch (err) {
    saveManifest(manifest);
    await handleCleanup({ 'run-id': runId, quiet: true }).catch(() => {});
    throw err;
  }
}

// ---------- Subcommand: doctor ----------
async function handleDoctor(flags) {
  let manifest = null;
  const waitMs = Number(flags.wait || 0);
  if (waitMs > 0) {
    const deadline = Date.now() + waitMs;
    while (Date.now() < deadline) {
      try {
        const m = loadManifest(flags);
        if (m && m.ready !== false) {
          manifest = m;
          break;
        }
      } catch {
        // launch still initializing
      }
      await sleep(400);
    }
  }
  if (!manifest) manifest = loadManifest(flags);
  const checks = {
    runId: manifest.runId,
    mode: manifest.mode,
    baseUrl: manifest.baseUrl,
    evidenceDir: manifest.evidenceDir,
    repoHead: manifest.repoHead,
    imageRevision: manifest.imageRevision || '',
    revisionMatchesHead: Boolean(manifest.repoHead && manifest.imageRevision && manifest.imageRevision.startsWith(manifest.repoHead.slice(0, 7))),
    ownedProcessAlive: false,
    cdpHealthy: false,
    httpOk: false,
    loginConfigOk: false,
    authOk: false,
    selfAppCount: 0,
    groupCount: 0,
    errors: [],
  };

  if (manifest.mode === 'local') {
    checks.ownedProcessAlive = isPidAlive(manifest.serverPid);
  } else if (manifest.mode === 'docker') {
    try {
      const st = execFileSync('docker', ['inspect', manifest.containerName, '--format', '{{.State.Running}}'], { encoding: 'utf8', timeout: 6000 }).trim();
      checks.ownedProcessAlive = st === 'true';
    } catch {
      checks.ownedProcessAlive = false;
    }
  } else if (manifest.mode === 'remote-docker') {
    const tunnelAlive = isPidAlive(manifest.tunnelPid);
    let remoteRunning = false;
    try {
      const st = runRemoteBash(manifest.remoteHost, `docker inspect "${manifest.containerName}" --format '{{.State.Running}}' 2>/dev/null || echo false`);
      remoteRunning = st.trim() === 'true';
    } catch {}
    checks.ownedProcessAlive = tunnelAlive && remoteRunning;
    if (!tunnelAlive) checks.errors.push(`SSH tunnel PID ${manifest.tunnelPid} is not running`);
    if (!remoteRunning) checks.errors.push(`Remote container ${manifest.containerName} is not running`);
  }

  try {
    const cdpRes = await fetch(`http://127.0.0.1:${manifest.cdpPort}/json/version`, { signal: AbortSignal.timeout(3000) });
    checks.cdpHealthy = cdpRes.ok && isPidAlive(manifest.browserPid);
  } catch (e) {
    checks.errors.push(`CDP unreachable: ${e.message}`);
  }

  try {
    const r = await fetch(`${manifest.baseUrl}/`, { signal: AbortSignal.timeout(4000) });
    checks.httpOk = r.ok;
    const cfgR = await fetch(`${manifest.baseUrl}/api/openness/loginConfig`, { signal: AbortSignal.timeout(4000) });
    const cfg = await cfgR.json();
    checks.loginConfigOk = cfgR.ok && cfg.code === 0;

    const loginR = await fetch(`${manifest.baseUrl}/api/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: DEFAULT_ADMIN_USER, password: DEFAULT_ADMIN_PASS }),
      signal: AbortSignal.timeout(4000),
    });
    const loginJson = await loginR.json();
    if (loginR.ok && loginJson.code === 0 && loginJson.data?.token) {
      checks.authOk = true;
      const token = loginJson.data.token;
      const [saR, grpR] = await Promise.all([
        fetch(`${manifest.baseUrl}/api/panel/selfApp/getList`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', token, lang: 'zh-CN' },
          body: '{}',
        }).then((x) => x.json()),
        fetch(`${manifest.baseUrl}/api/panel/itemIconGroup/getList`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', token, lang: 'zh-CN' },
          body: JSON.stringify({ groupType: 'website' }),
        }).then((x) => x.json()),
      ]);
      checks.selfAppCount = Array.isArray(saR.data?.list) ? saR.data.list.length : 0;
      checks.groupCount = Array.isArray(grpR.data?.list) ? grpR.data.list.length : 0;
    } else {
      checks.errors.push(`Default admin auth failed: code=${loginJson?.code}`);
    }
  } catch (e) {
    checks.errors.push(`HTTP check failed: ${e.message}`);
  }

  const healthy = checks.ownedProcessAlive && checks.cdpHealthy && checks.httpOk && checks.loginConfigOk && checks.authOk;
  console.log(JSON.stringify({ ok: healthy, ...checks }, null, 2));
  if (!healthy) process.exit(1);
}

// ---------- Subcommand: browser ----------
const FIND_ELEMENT_HELPER = `
function __findTarget(opts) {
  const { role, name, selector, nth = 0, allowZeroOpacity = false, enabledOnly = false } = opts;
  const isVisible = (el) => {
    if (!el) return false;
    const style = window.getComputedStyle(el);
    if (style.display === 'none' || style.visibility === 'hidden') return false;
    if (!allowZeroOpacity && Number(style.opacity) === 0) return false;
    if (enabledOnly && (el.disabled || el.getAttribute('aria-disabled') === 'true')) return false;
    const rect = el.getBoundingClientRect();
    return rect.width > 0 && rect.height > 0;
  };
  if (selector) {
    const all = Array.from(document.querySelectorAll(selector)).filter(isVisible);
    return all[nth] || null;
  }
  const norm = (s) => String(s || '').replace(/\\s+/g, ' ').trim();
  const wantName = norm(name);
  const roleMap = {
    button: 'button, [role="button"], input[type="submit"], input[type="button"]',
    tab: '[role="tab"]',
    link: 'a[href], [role="link"]',
    textbox: 'input:not([type="hidden"]):not([type="checkbox"]):not([type="radio"]):not([type="submit"]), textarea, [role="textbox"]',
    searchbox: 'input[type="search"], [role="searchbox"], .sp-search-input',
    dialog: '[role="dialog"], .n-modal, .sp-modal-card',
    heading: 'h1, h2, h3, h4, [role="heading"]',
    switch: '[role="switch"], .n-switch',
    checkbox: 'input[type="checkbox"], [role="checkbox"]',
    region: 'section, main, nav, [role="region"]',
  };
  const css = roleMap[String(role || '').toLowerCase()] || '*';
  const candidates = Array.from(document.querySelectorAll(css)).filter(isVisible);

  const getAccName = (el) => {
    const parts = [];
    const ariaLabel = el.getAttribute('aria-label');
    if (ariaLabel) parts.push(ariaLabel);
    const title = el.getAttribute('title');
    if (title) parts.push(title);
    const ph = el.getAttribute('placeholder');
    if (ph) parts.push(ph);
    if (el.id) {
      const lbl = document.querySelector('label[for="' + CSS.escape(el.id) + '"]');
      if (lbl) parts.push(lbl.textContent || '');
    }
    const formItem = el.closest('.n-form-item');
    if (formItem) {
      const lbl = formItem.querySelector('.n-form-item-label__text, .n-form-item-label');
      if (lbl) parts.push((lbl.textContent || '').replace(/\\*/g, ''));
    }
    if (!['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName)) {
      parts.push(el.innerText || el.textContent || '');
    }
    return parts.map(norm).filter(Boolean);
  };

  if (!wantName) return candidates[nth] || null;

  // Prefer exact match first, then substring match
  const exact = [];
  const partial = [];
  for (const el of candidates) {
    const names = getAccName(el);
    if (names.some((n) => n === wantName)) exact.push(el);
    else if (names.some((n) => n.includes(wantName))) partial.push(el);
  }
  const pool = exact.length > 0 ? exact : partial;
  return pool[nth] || null;
}
`;

function resolveArtifactOutPath(manifest, rawPath) {
  if (!rawPath) throw new Error('--path is required');
  if (path.isAbsolute(rawPath)) {
    fs.mkdirSync(path.dirname(rawPath), { recursive: true });
    return rawPath;
  }
  const full = path.join(manifest.evidenceDir, rawPath);
  fs.mkdirSync(path.dirname(full), { recursive: true });
  return full;
}

async function handleBrowser(sub, flags) {
  const manifest = loadManifest(flags);
  const cdp = await openCdp(manifest);
  try {
    if (sub === 'goto') {
      const rawUrl = String(flags.url || '/');
      const targetUrl = /^https?:\/\//i.test(rawUrl)
        ? rawUrl
        : `${manifest.baseUrl}${rawUrl.startsWith('/') ? '' : '/'}${rawUrl}`;
      await cdp.send('Page.navigate', { url: targetUrl });
      await sleep(900);
      const state = await cdp.evalJs(`({ url: location.href, title: document.title, readyState: document.readyState })`);
      console.log(JSON.stringify({ ok: true, ...state }));
      return;
    }

    if (sub === 'hover') {
      const opts = { role: flags.role, name: flags.name, selector: flags.selector, nth: Number(flags.nth || 0) };
      const box = await cdp.evalJs(`(() => {
        ${FIND_ELEMENT_HELPER}
        const el = __findTarget(${JSON.stringify(opts)});
        if (!el) return null;
        el.scrollIntoView({ block: 'center', inline: 'center' });
        const r = el.getBoundingClientRect();
        return { x: r.left + r.width / 2, y: r.top + r.height / 2, tag: el.tagName };
      })()`);
      if (!box) throw new Error(`Element not found for hover: ${JSON.stringify(opts)}`);
      await cdp.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: box.x, y: box.y, button: 'none' });
      await sleep(250);
      console.log(JSON.stringify({ ok: true, hovered: box }));
      return;
    }

    if (sub === 'click') {
      const opts = { role: flags.role, name: flags.name, selector: flags.selector, nth: Number(flags.nth || 0), allowZeroOpacity: Boolean(flags.force) };
      const box = await cdp.evalJs(`(() => {
        ${FIND_ELEMENT_HELPER}
        const el = __findTarget(${JSON.stringify(opts)});
        if (!el) return null;
        const r0 = el.getBoundingClientRect();
        if (r0.top < 0 || r0.bottom > window.innerHeight || r0.left < 0 || r0.right > window.innerWidth) {
          el.scrollIntoView({ block: 'center', inline: 'center' });
        }
        const r = el.getBoundingClientRect();
        return { x: r.left + r.width / 2, y: r.top + r.height / 2, tag: el.tagName, text: (el.innerText || el.getAttribute('aria-label') || el.getAttribute('title') || '').trim().slice(0, 80) };
      })()`);
      if (!box) throw new Error(`Element not found for click: ${JSON.stringify(opts)}`);
      await cdp.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: box.x, y: box.y, button: 'none' });
      await cdp.send('Input.dispatchMouseEvent', { type: 'mousePressed', x: box.x, y: box.y, button: 'left', clickCount: 1 });
      await cdp.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: box.x, y: box.y, button: 'left', clickCount: 1 });
      await sleep(300);
      console.log(JSON.stringify({ ok: true, clicked: box }));
      return;
    }

    if (sub === 'fill') {
      const opts = { role: flags.role, name: flags.name, selector: flags.selector, nth: Number(flags.nth || 0) };
      const value = String(flags.value ?? '');
      const result = await cdp.evalJs(`(() => {
        ${FIND_ELEMENT_HELPER}
        let el = __findTarget(${JSON.stringify(opts)});
        if (!el) return { found: false };
        if (el.tagName !== 'INPUT' && el.tagName !== 'TEXTAREA') {
          const inner = el.querySelector('input, textarea');
          if (inner) el = inner;
        }
        el.scrollIntoView({ block: 'center', inline: 'center' });
        el.focus();
        const proto = el.tagName === 'TEXTAREA' ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
        const setter = Object.getOwnPropertyDescriptor(proto, 'value')?.set;
        if (setter) setter.call(el, ${JSON.stringify(value)});
        else el.value = ${JSON.stringify(value)};
        el.dispatchEvent(new Event('input', { bubbles: true }));
        el.dispatchEvent(new Event('change', { bubbles: true }));
        return { found: true, tag: el.tagName, valueLen: el.value.length };
      })()`);
      if (!result?.found) throw new Error(`Input not found for fill: ${JSON.stringify(opts)}`);
      await sleep(200);
      console.log(JSON.stringify({ ok: true, filled: result }));
      return;
    }

    if (sub === 'press') {
      const key = String(flags.key || 'Enter');
      const keyDefs = {
        Enter: { key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13, text: '\r' },
        Escape: { key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 },
        Tab: { key: 'Tab', code: 'Tab', windowsVirtualKeyCode: 9 },
        ArrowRight: { key: 'ArrowRight', code: 'ArrowRight', windowsVirtualKeyCode: 39 },
        ArrowLeft: { key: 'ArrowLeft', code: 'ArrowLeft', windowsVirtualKeyCode: 37 },
        '/': { key: '/', code: 'Slash', windowsVirtualKeyCode: 191, text: '/' },
      };
      const def = keyDefs[key] || { key, text: key.length === 1 ? key : undefined };
      await cdp.send('Input.dispatchKeyEvent', { type: 'rawKeyDown', ...def });
      if (def.text) await cdp.send('Input.dispatchKeyEvent', { type: 'char', text: def.text });
      await cdp.send('Input.dispatchKeyEvent', { type: 'keyUp', ...def });
      await sleep(250);
      console.log(JSON.stringify({ ok: true, pressed: key }));
      return;
    }

    if (sub === 'wait') {
      const timeoutMs = Number(flags.timeout || 10000);
      const deadline = Date.now() + timeoutMs;
      while (Date.now() < deadline) {
        const matched = await cdp.evalJs(`(() => {
          ${FIND_ELEMENT_HELPER}
          const wantText = ${JSON.stringify(flags.text || '')};
          const wantUrl = ${JSON.stringify(flags['url-contains'] || '')};
          const wantRole = ${JSON.stringify(flags.role || '')};
          const wantName = ${JSON.stringify(flags.name || '')};
          const wantSel = ${JSON.stringify(flags.selector || '')};
          if (wantUrl && !location.href.includes(wantUrl)) return false;
          if (wantText && !(document.body?.innerText || '').includes(wantText)) return false;
          if (wantRole || wantSel) {
            return Boolean(__findTarget({ role: wantRole, name: wantName, selector: wantSel, enabledOnly: ${JSON.stringify(Boolean(flags.enabled))} }));
          }
          return true;
        })()`);
        if (matched) {
          console.log(JSON.stringify({ ok: true, matched: true }));
          return;
        }
        await sleep(250);
      }
      throw new Error(`Wait timed out after ${timeoutMs}ms: ${JSON.stringify(flags)}`);
    }

    if (sub === 'snapshot') {
      await cdp.send('Accessibility.enable');
      const tree = await cdp.send('Accessibility.getFullAXTree');
      const nodesById = new Map();
      for (const n of tree.nodes || []) nodesById.set(n.nodeId, n);
      const lines = [];
      const SKIP_ROLES = new Set(['none', 'generic', 'StaticText', 'InlineTextBox', 'LineBreak', 'LayoutTable', 'LayoutTableRow', 'LayoutTableCell']);
      const walk = (id, depth) => {
        const n = nodesById.get(id);
        if (!n) return;
        const role = n.role?.value || '';
        const name = (n.name?.value || '').replace(/\s+/g, ' ').trim();
        const ignored = Boolean(n.ignored);
        const emitLine = !ignored && !SKIP_ROLES.has(role) && (name || ['RootWebArea', 'main', 'navigation', 'search', 'dialog', 'tablist', 'region'].includes(role));
        let nextDepth = depth;
        if (emitLine) {
          const props = [];
          for (const p of n.properties || []) {
            if (['selected', 'expanded', 'checked', 'disabled', 'focused', 'required'].includes(p.name) && p.value?.value === true) {
              props.push(p.name);
            }
          }
          const val = n.value?.value ? ` value=${JSON.stringify(String(n.value.value).slice(0, 60))}` : '';
          const stateStr = props.length ? ` [${props.join(', ')}]` : '';
          lines.push(`${'  '.repeat(Math.min(depth, 10))}- ${role}${name ? ` ${JSON.stringify(name.slice(0, 120))}` : ''}${val}${stateStr}`);
          nextDepth = depth + 1;
        }
        for (const cid of n.childIds || []) walk(cid, nextDepth);
      };
      if (tree.nodes?.length) walk(tree.nodes[0].nodeId, 0);

      const content = lines.join('\n') + '\n';
      if (flags.path) {
        const outFile = resolveArtifactOutPath(manifest, String(flags.path));
        fs.writeFileSync(outFile, content, 'utf8');
        console.log(JSON.stringify({ ok: true, path: outFile, lineCount: lines.length }));
      } else {
        process.stdout.write(content);
      }
      return;
    }

    if (sub === 'screenshot') {
      const outFile = resolveArtifactOutPath(manifest, String(flags.path || 'screenshot.png'));
      const fullPage = Boolean(flags['full-page']);
      const shot = await cdp.send('Page.captureScreenshot', { format: 'png', captureBeyondViewport: fullPage });
      fs.writeFileSync(outFile, Buffer.from(shot.data, 'base64'));
      const size = fs.statSync(outFile).size;
      console.log(JSON.stringify({ ok: true, path: outFile, bytes: size }));
      return;
    }

    if (sub === 'click-point') {
      const x = Number(flags.x ?? 16);
      const y = Number(flags.y ?? 16);
      await cdp.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y, button: 'none' });
      await cdp.send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', clickCount: 1 });
      await cdp.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button: 'left', clickCount: 1 });
      await sleep(300);
      console.log(JSON.stringify({ ok: true, clickedPoint: { x, y } }));
      return;
    }

    if (sub === 'scroll') {
      const sel = String(flags.selector || '.sp-scroll-stage');
      const top = Number(flags.top ?? 400);
      const res = await cdp.evalJs(`(() => {
        const el = document.querySelector(${JSON.stringify(sel)});
        if (!el) return { found: false };
        el.scrollTop = ${top};
        el.dispatchEvent(new Event('scroll'));
        return { found: true, scrollTop: el.scrollTop, scrollHeight: el.scrollHeight, clientHeight: el.clientHeight };
      })()`);
      if (!res?.found) throw new Error(`Scroll target not found: ${sel}`);
      await sleep(250);
      console.log(JSON.stringify({ ok: true, ...res }));
      return;
    }

    if (sub === 'inspect') {
      const info = await cdp.evalJs(`(() => {
        const rootStyle = window.getComputedStyle(document.documentElement);
        const stage = document.querySelector('.sp-scroll-stage');
        const stickyShell = document.querySelector('.sp-topbar-sticky-shell');
        const activeTab = document.querySelector('.sp-mode-tab.is-active');
        const loginSub = document.querySelector('.sp-login-subtitle');
        const aboutSlogan = document.querySelector('.sp-about-slogan');
        const modals = Array.from(document.querySelectorAll('.n-modal.n-card, .sp-modal-card')).filter((el) => {
          const r = el.getBoundingClientRect();
          return r.width > 0 && r.height > 0;
        });
        return {
          url: location.href,
          scrollTop: stage ? Math.round(stage.scrollTop) : 0,
          scrollHeight: stage ? Math.round(stage.scrollHeight) : 0,
          topbarStickyEnabled: Boolean(stickyShell?.classList.contains('is-sticky-enabled')),
          topbarStuck: Boolean(stickyShell?.classList.contains('is-stuck')),
          activeTab: activeTab?.textContent?.trim() || '',
          glassBlur: rootStyle.getPropertyValue('--sp-glass-blur').trim(),
          glassBlurStrong: rootStyle.getPropertyValue('--sp-glass-blur-strong').trim(),
          controlBlur: rootStyle.getPropertyValue('--sp-control-blur').trim(),
          openModalCount: modals.length,
          loginSubtitle: loginSub?.textContent?.trim() || '',
          aboutSlogan: aboutSlogan?.textContent?.trim() || '',
        };
      })()`);
      console.log(JSON.stringify({ ok: true, ...info }, null, 2));
      return;
    }

    if (sub === 'state') {
      const st = await cdp.evalJs(`({
        url: location.href,
        title: document.title,
        h1: document.querySelector('h1')?.textContent?.trim() || '',
        bodySnippet: (document.body?.innerText || '').replace(/\\s+/g, ' ').trim().slice(0, 400),
      })`);
      console.log(JSON.stringify({ ok: true, ...st }, null, 2));
      return;
    }

    throw new Error(`Unknown browser subcommand: ${sub}`);
  } finally {
    cdp.close();
  }
}

// ---------- Subcommand: api ----------
async function handleApi(flags) {
  const manifest = loadManifest(flags);
  const method = String(flags.method || 'POST').toUpperCase();
  const apiPath = String(flags.path || '');
  if (!apiPath.startsWith('/')) throw new Error('--path must start with / (e.g. /api/panel/selfApp/getList)');
  const headers = { 'Content-Type': 'application/json', lang: String(flags.lang || 'zh-CN') };
  if (flags.auth) {
    const lr = await fetch(`${manifest.baseUrl}/api/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: DEFAULT_ADMIN_USER, password: DEFAULT_ADMIN_PASS }),
    });
    const lj = await lr.json();
    if (!lj?.data?.token) throw new Error(`Auth failed: ${JSON.stringify(lj)}`);
    headers.token = lj.data.token;
  }
  const init = { method, headers };
  if (method !== 'GET' && method !== 'HEAD') {
    init.body = flags.body ? String(flags.body) : '{}';
  }
  const res = await fetch(`${manifest.baseUrl}${apiPath}`, init);
  const text = await res.text();
  let json = null;
  try { json = JSON.parse(text); } catch {}
  console.log(JSON.stringify({ ok: res.ok, status: res.status, data: json ?? text }, null, 2));
}

// ---------- Subcommand: db-check ----------
async function handleDbCheck(flags) {
  const manifest = loadManifest(flags);
  const sql = String(flags.sql || 'SELECT title, deploy_stage, domain_url, local_port FROM self_app WHERE deleted_at IS NULL ORDER BY sort ASC, id ASC');
  if (!/^\s*SELECT\b/i.test(sql)) {
    throw new Error('db-check only permits read-only SELECT queries.');
  }

  if (manifest.mode === 'remote-docker') {
    const dbPath = `${manifest.remoteDataDir}/database/database.db`;
    const pyB64 = Buffer.from(`
import json, sqlite3
conn = sqlite3.connect(${JSON.stringify(dbPath)})
conn.row_factory = sqlite3.Row
cur = conn.cursor()
counts = {
    'item_icon_group': cur.execute('SELECT COUNT(*) FROM item_icon_group WHERE deleted_at IS NULL').fetchone()[0],
    'item_icon': cur.execute('SELECT COUNT(*) FROM item_icon WHERE deleted_at IS NULL').fetchone()[0],
    'self_app': cur.execute('SELECT COUNT(*) FROM self_app WHERE deleted_at IS NULL').fetchone()[0],
}
rows = [dict(r) for r in cur.execute(${JSON.stringify(sql)}).fetchall()]
print(json.dumps({'ok': True, 'dbPath': ${JSON.stringify(dbPath)}, 'counts': counts, 'rows': rows}, ensure_ascii=False))
`).toString('base64');
    const out = runRemoteBash(manifest.remoteHost, `PYTHONIOENCODING=utf-8 python3 -c "$(echo '${pyB64}' | base64 -d)"`);
    console.log(out);
    return;
  }

  const dbPath = path.join(manifest.localRunDir, 'data', 'database', 'database.db');
  const { DatabaseSync } = await import('node:sqlite');
  const db = new DatabaseSync(dbPath, { open: true, readOnly: true });
  try {
    const counts = {
      item_icon_group: db.prepare('SELECT COUNT(*) AS c FROM item_icon_group WHERE deleted_at IS NULL').get().c,
      item_icon: db.prepare('SELECT COUNT(*) AS c FROM item_icon WHERE deleted_at IS NULL').get().c,
      self_app: db.prepare('SELECT COUNT(*) AS c FROM self_app WHERE deleted_at IS NULL').get().c,
    };
    const rows = db.prepare(sql).all();
    console.log(JSON.stringify({ ok: true, dbPath, counts, rows }, null, 2));
  } finally {
    db.close();
  }
}

// ---------- Subcommand: cleanup ----------
async function handleCleanup(flags) {
  const manifest = loadManifest(flags);
  if (manifest.browserPid) killPidTree(manifest.browserPid);
  if (manifest.tunnelPid) killPidTree(manifest.tunnelPid);
  if (manifest.serverPid) killPidTree(manifest.serverPid);

  if (manifest.mode === 'docker' && manifest.containerName) {
    try { execFileSync('docker', ['rm', '-f', manifest.containerName], { stdio: 'ignore', timeout: 15000 }); } catch {}
  }
  if (manifest.mode === 'remote-docker' && manifest.containerName && manifest.remoteHost) {
    try {
      runRemoteBash(manifest.remoteHost, `docker rm -f "${manifest.containerName}" >/dev/null 2>&1 || true; rm -rf "/tmp/jeff-board-verify-${manifest.runId}"`);
    } catch {}
  }

  try { fs.rmSync(manifestPath(manifest.runId), { force: true }); } catch {}
  if (fs.existsSync(LATEST_POINTER) && fs.readFileSync(LATEST_POINTER, 'utf8').trim() === manifest.runId) {
    try { fs.rmSync(LATEST_POINTER, { force: true }); } catch {}
  }

  await sleep(600);
  if (manifest.keeperPid && manifest.keeperPid !== process.pid && isPidAlive(manifest.keeperPid)) {
    killPidTree(manifest.keeperPid);
  }
  if (manifest.localRunDir && fs.existsSync(manifest.localRunDir)) {
    fs.rmSync(manifest.localRunDir, { recursive: true, force: true });
  }

  // Proof artifacts under manifest.evidenceDir are intentionally NEVER deleted!
  const preservedFiles = [];
  const walkFiles = (dir) => {
    if (!fs.existsSync(dir)) return;
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, e.name);
      if (e.isDirectory()) walkFiles(full);
      else preservedFiles.push(path.relative(manifest.evidenceDir, full).replace(/\\/g, '/'));
    }
  };
  walkFiles(manifest.evidenceDir);

  if (!flags.quiet) {
    console.log(JSON.stringify({
      ok: true,
      cleanedRunId: manifest.runId,
      evidenceDir: manifest.evidenceDir,
      preservedArtifacts: preservedFiles,
    }, null, 2));
  }
}

// ---------- Entrypoint ----------
async function main() {
  const { positionals, flags } = parseArgs(process.argv.slice(2));
  const cmd = positionals[0];
  if (!cmd || cmd === 'help' || flags.help) {
    console.log('Usage: node control-jeff-board.mjs <launch|doctor|browser|api|db-check|cleanup> [options]');
    process.exit(0);
  }
  if (cmd === 'launch') return handleLaunch(flags);
  if (cmd === 'doctor') return handleDoctor(flags);
  if (cmd === 'browser') return handleBrowser(positionals[1], flags);
  if (cmd === 'api') return handleApi(flags);
  if (cmd === 'db-check') return handleDbCheck(flags);
  if (cmd === 'cleanup') return handleCleanup(flags);
  throw new Error(`Unknown command: ${cmd}`);
}

main().catch((err) => {
  console.error(JSON.stringify({ ok: false, error: err.message || String(err) }));
  process.exit(1);
});
