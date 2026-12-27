---
name: verify-jeff-board
description: "Drive and verify 爱茉莉 / Jeff-Board (Go + Vue 3 personal navigation panel and My Built Apps studio) end-to-end like a real user: isolated launch, doctor health check, real headless browser CDP clicks/ARIA snapshots/screenshots, SQLite persistence checks, and safe cleanup. Use whenever verifying UI flows, backend API changes, login/session behavior, Self-Apps Studio CRUD/probe, bookmarks, search, or theme/i18n in c:/Projects/jeff-board."
---

# Verify 爱茉莉 / Jeff-Board

Drive a real, isolated instance of **爱茉莉 / Jeff-Board** (`sun-panel` Go backend + Vue 3 / Naive UI frontend served from the same origin) through its actual browser UI and HTTP APIs, verify persisted SQLite side effects, capture durable proof artifacts, and tear down only the verification instance you started.

- **Primary surface:** Web UI (`/#/` home page and `/#/login` login page, Vue 3 hash history + Naive UI, served by the Go binary on port `3005` by default).
- **Secondary surfaces:** JSON REST API under `/api/*` (read-only verification / side-effect checks; never use API calls to bypass a browser feature test) and Chrome/Edge MV3 extension under `browser-extension/` (tested separately via `pnpm --dir browser-extension test`).
- **Control helper:** `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs` (zero external npm dependencies; requires Node.js `>= 22` and Edge/Chrome installed locally).
- **Feature map:** Read [features/README.md](./features/README.md) before driving any feature.

## Isolation & Safety Rules

- **Never drive the production VPS instance (`https://www.daoyaotu.cn` or `/opt/jeff-board`) or the repo's mutable runtime directories (`database/`, `uploads/`, `conf/conf.ini`).**
- Every verification run uses a unique `--run-id`, an ephemeral local port, a disposable empty data directory (auto-seeded on startup from the image/repo `seed/`), and a dedicated browser profile directory (`--user-data-dir`).
- Two runs can execute side by side without port, cookie, or database collisions.
- Never kill processes by image name (`msedge.exe`, `ssh.exe`, `jeff-board`). Always use `cleanup`, which kills only the PIDs and container name recorded in `.verify-runs/<runId>.json`.

## Launch

Start a disposable instance + isolated headless Chromium/Edge CDP browser:

```bash
# In an interactive shell (or chained single-shell verification script):
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs launch --mode auto

# In an agent tool runner that cleans up non-daemon child processes on exit (e.g. Windows Job Objects),
# launch as a background daemon with --stay-alive, then confirm readiness with doctor --wait:
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs launch --mode auto --stay-alive
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs doctor --wait 45000
```

Supported `--mode` values:

- `auto` (default): picks `local` if `go` is on `PATH`, else `docker` if local `docker` is on `PATH`, else `remote-docker` using passwordless SSH host `daoyaotu-vps` (spawns an isolated container `jeff-board-verify-<runId>` mounted to empty `/tmp/jeff-board-verify-<runId>/data` on `127.0.0.1`, tunneled locally via `ssh -N -L` — completely isolated from production `/opt/jeff-board`).
- `local`: runs `go build ./main.go` into a temp dir and launches it with `-host 127.0.0.1 -port <port> -data-dir <tmp>/data -web-dir ./dist -log-file=false`.
- `docker` / `remote-docker`: launches `ghcr.io/jefflujunwei/jeff-panel:latest` (override with `--image <ref>`, `--ssh-host <host>`).

**Readiness contract:** `launch` does **not** return when the TCP port opens. It waits until:
1. `GET /` returns HTTP `200`,
2. `GET /api/openness/loginConfig` returns `{ "code": 0 }`,
3. `POST /api/login` succeeds with the default seeded admin credentials (`admin` / `admin`), and
4. `POST /api/panel/selfApp/getList` returns `{ "code": 0 }` with seeded rows (confirming Gorm `AutoMigrate` + `seed/database/database.db` + `NotFoundAndCreateDefaultSelfApps` finished).

`launch` prints JSON containing `runId`, `baseUrl`, `cdpPort`, `evidenceDir` (`.verify-artifacts/<runId>`), `repoHead`, and `imageRevision`, and saves `.verify-runs/latest.txt` so subsequent commands automatically target this run (or pass `--run-id <id>` explicitly).

## Doctor

Run this read-only check first before driving features and whenever anything behaves unexpectedly:

```bash
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs doctor
```

`doctor` verifies (without mutating app data):
- The exact server PID / SSH tunnel PID / disposable container started by this run is still alive (`ownedProcessAlive: true`).
- The isolated headless browser CDP port is alive (`cdpHealthy: true`).
- `GET /`, `GET /api/openness/loginConfig`, default `admin`/`admin` auth, and seeded `self_app` + `item_icon_group` tables respond cleanly.
- `revisionMatchesHead` reports whether the running binary/image commit matches the current `git rev-parse HEAD` (flagging any drift before you waste time debugging stale code).

## Drive

Drive the app through the real browser via CDP (`browser` subcommand). Prefer accessible ARIA roles/names (`--role`, `--name`) over CSS selectors:

```bash
# Navigate to a hash route on the disposable instance
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser goto --url "/#/login"

# Fill inputs by role + accessible label/placeholder
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role textbox --name "账号" --value "admin"
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role textbox --name "密码" --value "admin"

# Hover an element (e.g., to reveal hover-only card actions)
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser hover --selector ".sp-selfapp-card:last-of-type"

# Click buttons/tabs/links by role + accessible name
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "登录"

# Wait for visible text, URL fragment, or accessible element (use --enabled to wait for non-disabled buttons)
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "我的自研应用" --timeout 10000

# Send keyboard shortcuts (e.g., "/", "Enter", "Escape", "ArrowRight")
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser press --key "/"

# Read current URL, title, H1, and visible text snippet
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser state
```

Follow the feature recipes in [`features/README.md`](./features/README.md) for exact preconditions, steps, and gotchas.

## Evidence

All proof artifacts live under `.verify-artifacts/<runId>/` (gitignored, preserved across `cleanup`).

Capture proof using:

```bash
# ARIA accessibility tree snapshot
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser snapshot --aria --path "<feature>/after.aria.txt"

# Full-viewport or full-page PNG screenshot
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser screenshot --path "<feature>/after.png" --full-page

# Read-only API second view (confirms backend state matches UI)
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs api --method POST --path "/api/panel/selfApp/getList" --auth

# Read-only SQLite side-effect check (confirms row persisted on disk)
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs db-check --sql "SELECT id, title, deploy_stage, local_port FROM self_app WHERE deleted_at IS NULL ORDER BY sort ASC"
```

**Proof standards:**
1. Exercise the real user path in the browser (never invoke internal Vue setters or direct write APIs to fake a UI feature test).
2. Capture both the **action** (e.g., filled dialog / triggered state) and the **resulting persisted state** (after a real page reload or second read-only view), not just the final screen.
3. For every mutation (`self_app`, `item_icon`, `item_icon_group`, user settings), verify the persisted SQLite row via `db-check` or a second read-only `api` view after reloading the browser.
4. Keep external network probes real only on configured public HTTPS URLs (the backend uses `siteFavicon.SafeHTTPClient()`, which blocks loopback/metadata IPs by design). Never weaken a feature journey to hide a broken precondition; record unmet preconditions and report the failure.

## Cleanup

Always run `cleanup` when done — **and after every failed iteration** — so no disposable containers, SSH tunnels, or browser processes are stranded:

```bash
node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs cleanup
```

`cleanup` stops and deletes ONLY the PIDs, container, temp data dir, and run manifest owned by `<runId>`, and **never deletes `.verify-artifacts/<runId>/`**. After `cleanup`, verify the printed `preservedArtifacts` list (and confirm files exist on disk under `.verify-artifacts/<runId>/`).

## Helpers

| Helper | Invocation | Purpose |
| :--- | :--- | :--- |
| `control-jeff-board.mjs` | `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs <cmd>` | Full lifecycle harness: `launch` (`--stay-alive`), `doctor` (`--wait`), `browser` (CDP `goto`/`hover`/`click`/`fill`/`press`/`wait`/`snapshot`/`screenshot`/`state`), `api`, `db-check`, `cleanup`. |
