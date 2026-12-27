# 爱茉莉 / Jeff-Board verification map

This directory is the maintained source for verifying the user-facing behavior of **爱茉莉 / Jeff-Board**. Read this index before driving the app, then follow the matching feature file as the literal recipe.

## Baseline preconditions

- Launch an isolated disposable instance with `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs launch --mode auto`.
- Confirm the instance started from an empty disposable data directory (auto-seeded with `admin` / `admin`, 14 bookmark groups / 189 items, and 12 default self-built apps).
- Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs doctor` and require `ok: true`, `ownedProcessAlive: true`, `cdpHealthy: true`, and `authOk: true`.
- Never drive the live production VPS (`https://www.daoyaotu.cn`) or any instance not created by the current run.
- Keep the UI language on `简体中文` (`zh-CN`, default) unless the feature recipe explicitly switches languages.

## Driving conventions

- Start every recipe from the baseline state unless its preconditions specify a logged-out or custom state.
- Prefer accessible ARIA roles and labels (`--role`, `--name`) over CSS selectors or DOM positions.
- Treat every command as literal. Keep quoted names and flags unchanged.
- Drive UI actions through `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser <subcommand>`.
- Verify persisted backend/database side effects with read-only `api` and `db-check` commands after UI mutations.
- Restore or delete synthetic test fixtures created during a journey, or rely on full disposable teardown via `cleanup`. Never delete `.verify-artifacts/<runId>/` during cleanup.

## Proof and skip reporting

- Capture both the user action and the resulting persisted state (after a reload or second read-only view), not only the final screen.
- UI proof includes an ARIA snapshot (`browser snapshot --aria`) and a PNG screenshot (`browser screenshot`) with the app identity (`爱茉莉`) visible.
- Mutation proof includes a read-only `db-check` or `api` output confirming the stored row in SQLite.
- Record the feature ID and entry point used alongside every artifact.
- Report any unreachable path with the exact attempted command and unmet precondition.
- Never report a skipped entry point as verified through a different path.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behavior. It then uses exactly four H2 sections in this order.

1. `Sub-features` lists short IDs with one line for each behavior.
2. `How to get to it (user POV)` lists every user entry point.
3. `Driving it with control-jeff-board` starts with `Preconditions:` and uses labeled bullets that pair each user action with an exact command and observable result.
4. `Gotchas` lists traps that can waste or invalidate a verification run.

Keep implementation details out of the map. Name only user paths, stable handles, required state, commands, and observable proof.

## Features

- [Login and session](./login-and-session.md) covers private-mode redirect, invalid credentials error, admin login, reload persistence, and logout.
- [My Built Apps studio](./self-apps-studio.md) covers the standalone self-apps workspace, stage filtering, live server health probe, add/edit/delete CRUD, persistence, and collapse toggle.
- [Bookmarks and groups](./bookmarks-and-groups.md) covers Website Navigation and Webpage Favorites tab switching, keyboard tab navigation, adding a bookmark to a group, and persistence.
- [Search and filter](./search-and-filter.md) covers topbar search and `/` shortcut filtering across both self-apps and bookmarks, empty state, and clearing search.
- [Settings and theme](./settings-and-theme.md) covers theme switching (light/dark/auto), language switching (zh-CN/zh-TW/en-US), and opening the system settings launcher.
