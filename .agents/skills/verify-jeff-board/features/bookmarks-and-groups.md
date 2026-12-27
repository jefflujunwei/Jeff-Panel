# Bookmarks and groups

Bookmarks and groups lets the user switch between Website Navigation (`网站导航`) and Webpage Favorites (`网页收藏`), add a new site card to a group, persist it across reloads, and keep bookmark collections separate from the self-apps studio.

## Sub-features

- `nav-tabs` switches between `网站导航` and `网页收藏` via click and keyboard arrow keys.
- `bookmark-add` opens the `添加项目` modal from a group's `+` button and saves a new bookmark.
- `bookmark-persist` retains the new bookmark after reload and stores the row in `item_icon`.
- `group-collapse` collapses and expands a bookmark group header.

## How to get to it (user POV)

- Choose the `网站导航` or `网页收藏` tab in the top segmented switcher (or press `ArrowRight` / `ArrowLeft` while focus is on a tab).
- Hover a bookmark group header and choose its `+` (`添加`) button to open `添加项目`.
- Click a bookmark group header row or its right-hand chevron to collapse or expand that group.

## Driving it with control-jeff-board

Preconditions:

- The disposable instance is healthy (`doctor` reports `ok: true`).
- The browser is signed in as `admin` on `/#/`.
- No bookmark is titled `Verify Bookmark Example`.

- **Switch to Webpage Favorites tab.** Click `网页收藏`. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role tab --name "网页收藏"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser snapshot --aria --path "bookmarks-and-groups/webpage-tab.aria.txt"`. The `网页收藏` tab is `[selected]` and the `我的自研应用` section hides while browsing pure webpage favorites.
- **Return to Website Navigation via keyboard.** Press `ArrowLeft` on the focused tab. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser press --key "ArrowLeft"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "网站收藏与常用导航" --timeout 6000`. The `网站导航` tab is selected again.
- **Open add bookmark modal.** Click the first group's `+` button (`添加`). Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "添加" --nth 0` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "添加项目" --timeout 6000`. The `添加项目` modal appears on the `链接` tab.
- **Fill and save bookmark.** Enter URL and title and save. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role textbox --name "地址" --value "https://verify-bookmark.example.org"`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role textbox --name "标题" --value "Verify Bookmark Example"`, and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "保存"`. Wait for the card: run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "Verify Bookmark Example" --timeout 8000`.
- **Confirm persistence and SQLite row.** Reload and check the database. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser goto --url "/#/"`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "Verify Bookmark Example" --timeout 8000`, and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs db-check --sql "SELECT id, title, url FROM item_icon WHERE deleted_at IS NULL AND title = 'Verify Bookmark Example'"`. Both the reloaded UI and SQLite show `Verify Bookmark Example`.
- **Proof.** Capture the final state. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser snapshot --aria --path "bookmarks-and-groups/after-add.aria.txt"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser screenshot --path "bookmarks-and-groups/after-add.png"`.

## Gotchas

- URL validation blocks `javascript:`, `data:`, and malformed URLs (`仅支持 http://、https:// 或站内 / 路径`); always use a valid `https://` test URL.
- Duplicate URLs within the same group return an API error (`已有重复链接`); use a unique test URL per run.
- Group header hover buttons (`添加`, `修改分组名称`) are hidden with opacity on desktop until hovered, though clickable by role/name.
