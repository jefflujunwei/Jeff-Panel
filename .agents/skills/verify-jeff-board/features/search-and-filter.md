# Search and filter

Search and filter lets the user filter both self-built apps and saved bookmarks in real time from the topbar search box or keyboard `/` shortcut, displays a clear empty state when nothing matches, and restores the full workspace when cleared.

## Sub-features

- `search-shortcut` focuses the topbar search input when pressing `/` outside editable fields.
- `search-selfapp` filters `我的自研应用` cards by title, domain, stack, or port.
- `search-empty` hides non-matching sections and displays `未找到包含「<keyword>」的条目` when neither self-apps nor bookmarks match.
- `search-clear` clears the query via `清空` or `Escape` and restores the full homepage.

## How to get to it (user POV)

- Click the search input labeled `请输入搜索内容` in the desktop topbar (or tap the mobile search icon).
- Press `/` while focus is outside any input, textarea, or open modal.
- Click the `清空` (`×`) button inside the search box or press `Escape` to clear the query.

## Driving it with control-jeff-board

Preconditions:

- The disposable instance is healthy (`doctor` reports `ok: true`).
- The browser is signed in as `admin` on `/#/` (`网站导航` tab active, viewport `1440x900`).

- **Focus via shortcut.** Press `/` on the homepage. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser press --key "/"`. The searchbox `请输入搜索内容` receives focus.
- **Filter matching self-app.** Type `DRG` into the searchbox. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role searchbox --name "请输入搜索内容" --value "DRG"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "CHS-DRG" --timeout 5000`. Capture proof: run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser snapshot --aria --path "search-and-filter/match-drg.aria.txt"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser screenshot --path "search-and-filter/match-drg.png"`. The matching `CHS-DRG` self-app card remains visible while unrelated cards are filtered out.
- **Verify empty state.** Enter a non-existent query. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role searchbox --name "请输入搜索内容" --value "zzznomatch999"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "未找到包含「zzznomatch999」的条目" --timeout 5000`. Capture proof: run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser snapshot --aria --path "search-and-filter/empty.aria.txt"`.
- **Clear search.** Click `清空`. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "清空"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "网站收藏与常用导航" --timeout 5000`. The searchbox is empty and both `我的自研应用` and bookmark groups return.

## Gotchas

- Pressing `Enter` inside the searchbox launches an external search engine URL in a new tab instead of filtering local items; local filtering happens live on input.
- Pressing `/` while any modal or drawer is open is intentionally ignored so it never steals focus from dialogs.
- Local bookmark filtering requires `searchBoxSearchIcon` to be enabled in panel settings (enabled by default in the seed database).
