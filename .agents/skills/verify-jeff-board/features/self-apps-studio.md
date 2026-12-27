# My Built Apps studio

My Built Apps studio (`我的自研应用`) displays the user's self-built web applications in a dedicated workspace separated from bookmark groups, lets the user filter by deployment stage, trigger live server-side status probes, collapse the panel, and add, edit, or delete apps with SQLite persistence.

## Sub-features

- `selfapps-render` displays the standalone `我的自研应用` studio with seeded apps above the `网站收藏与常用导航` divider.
- `selfapps-filter` switches between `全部`, `已上线`, and `仅本机` without mutating stored data.
- `selfapps-probe` triggers server-side availability probing via `检测状态` and shows a completion toast plus latency/status pills.
- `selfapps-create` adds a new self-built app through the `新增自研应用` modal and persists it across reload and in SQLite.
- `selfapps-edit` updates an existing app card via its edit button and persists the change.
- `selfapps-delete` removes a synthetic app via its delete button and Naive UI confirmation dialog, confirmed in both UI and SQLite.
- `selfapps-collapse` collapses and re-expands the studio section cleanly.

## How to get to it (user POV)

- Sign in and view the top section of the homepage (`/#/` on the `网站导航` tab).
- Choose the `全部`, `已上线`, or `仅本机` filter pills in the studio header.
- Choose `检测状态` in the studio header to refresh live online status.
- Choose `新增` in the studio header to open the `新增自研应用` modal.
- Hover a card and choose its `编辑` or `删除` icon buttons.
- Choose the `我的自研应用` title or the right-hand collapse chevron (`收起分组` / `展开分组`) to toggle the studio body.

## Driving it with control-jeff-board

Preconditions:

- The disposable instance is healthy (`doctor` reports `ok: true` and `seededSelfApps >= 10`).
- The browser is signed in as `admin` on `/#/` (`网站导航` tab active).
- No app is currently titled `Verify Demo App`.

- **Verify initial studio.** Wait for the seeded studio section and capture baseline state. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "我的自研应用" --timeout 8000` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser snapshot --aria --path "self-apps-studio/01-baseline.aria.txt"`. The studio heading `我的自研应用`, the `自研工作台` badge, and seeded apps such as `爱茉莉 · Jeff-Board` are visible above `网站收藏与常用导航`.
- **Filter by stage.** Switch to online-only, then local-only, then back to all. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "已上线"`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "drg.daoyaotu.cn" --timeout 5000`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "仅本机"`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "派序 veriday" --timeout 5000`, and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "全部"`. Each filter narrows the visible cards accurately without removing stored apps.
- **Trigger server health probe.** Wait for any initial silent mount probe to finish, then click `检测状态`. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --role button --name "检测状态" --enabled --timeout 15000`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "检测状态"`, and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "探活完成" --timeout 15000`. A toast reports `探活完成：<online>/<total> 个线上服务响应正常` and online cards display status pills.
- **Open add modal and capture action.** Choose `新增`. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "新增"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "新增自研应用" --timeout 5000`. Fill the fields: run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role textbox --name "应用名称" --value "Verify Demo App"`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role textbox --name "一句话定位说明" --value "End-to-end verification test app"`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role textbox --name "技术栈标签" --value "Go · Vue 3"`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role textbox --name "本机端口" --value "9911"`, and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role textbox --name "本机访问地址" --value "http://127.0.0.1:9911"`. Capture the filled dialog action: run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser screenshot --path "self-apps-studio/02-create-modal.png"`.
- **Save and verify UI + reload persistence.** Click `保存`. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "保存"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "Verify Demo App" --timeout 8000`. Reload the page to confirm persistence: run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser goto --url "/#/"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "Verify Demo App" --timeout 8000`. The `Verify Demo App` card remains rendered with `:9911` and `Go · Vue 3`.
- **Confirm SQLite side effect.** Query the disposable SQLite database. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs db-check --sql "SELECT title, subtitle, stack, local_port, deploy_stage FROM self_app WHERE deleted_at IS NULL AND title = 'Verify Demo App'"`. Output contains `rows` with one matching record for `Verify Demo App` (`local_port: "9911"`).
- **Capture post-create proof.** Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser snapshot --aria --path "self-apps-studio/03-after-create.aria.txt"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser screenshot --path "self-apps-studio/03-after-create.png" --full-page`. Both artifacts show `爱茉莉`, `我的自研应用`, and the persisted `Verify Demo App` card.
- **Delete synthetic app via UI and confirm removal.** Hover the `Verify Demo App` card to reveal its action buttons, click delete, and confirm the Naive UI warning dialog. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser hover --selector ".sp-selfapp-card:last-of-type"`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --selector ".sp-selfapp-card:last-of-type .sp-selfapp-mini-btn.is-danger"`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "你确定要删除Verify Demo App吗" --timeout 5000`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "确定"`, and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "删除成功" --timeout 6000`. Confirm SQLite removal: run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs db-check --sql "SELECT title FROM self_app WHERE deleted_at IS NULL AND title = 'Verify Demo App'"`. Output returns `rows: []`.

## Gotchas

- Card edit/delete buttons appear on hover on desktop (`opacity: 0` at rest) but remain in the DOM; wait for the confirmation dialog text before clicking `确定`.
- The backend health probe (`POST /api/panel/selfApp/probe`) uses an SSRF-safe client that intentionally rejects loopback (`127.0.0.1`) and link-local addresses; only apps with public `domainUrl` / `healthUrl` are probed.
- Clicking `检测状态` while the disposable container has no outbound internet access will report `0/<total>` online; do not weaken the probe check to hide network blocks — report the environment condition in your findings.
- Collapse state is stored in `localStorage` (`sp_home_self_apps_collapsed_v1`); expand the studio before asserting card visibility if a previous step collapsed it.
