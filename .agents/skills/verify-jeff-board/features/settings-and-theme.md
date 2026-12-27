# Settings and theme

Settings and theme lets the user switch between light, dark, and system themes, switch the interface language across Simplified Chinese, Traditional Chinese, and English, and open the system settings launcher.

## Sub-features

- `theme-switch` switches between `亮色`, `暗色`, and `跟随系统` from the topbar theme dropdown.
- `lang-switch` switches UI copy live between `简体中文`, `繁體中文`, and `English` without reloading.
- `settings-launcher` opens the `系统设置` modal launcher for signed-in users.

## How to get to it (user POV)

- Choose the theme dropdown button (`主题：...`) in the top-right toolbar (or on the login card).
- Choose the language dropdown button (`语言：...`) in the top-right toolbar (or on the login card).
- Choose the `系统设置` button in the top-right toolbar when signed in.

## Driving it with control-jeff-board

Preconditions:

- The disposable instance is healthy (`doctor` reports `ok: true`).
- The browser is signed in as `admin` on `/#/` (viewport `1440x900`).

- **Switch to dark theme.** Open the theme menu and choose `暗色`. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "主题："` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --selector ".n-dropdown-option-body" --nth 2`. Capture proof: run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser screenshot --path "settings-and-theme/dark-mode.png"`. The canvas and cards render in dark obsidian styling.
- **Switch language to English.** Open the language menu and select English. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "语言："` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "English" --timeout 5000`, then click `English`: run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --selector ".n-dropdown-option-body" --nth 3` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "My Built Apps" --timeout 5000`. Capture proof: run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser snapshot --aria --path "settings-and-theme/en-us.aria.txt"`. The studio heading updates immediately to `My Built Apps`.
- **Restore Simplified Chinese.** Switch language back to `简体中文`. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "Language:"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --selector ".n-dropdown-option-body" --nth 1` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "我的自研应用" --timeout 5000`.
- **Open System Settings launcher.** Click `系统设置`. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "系统设置"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "详细设定" --timeout 6000`. Capture proof: run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser screenshot --path "settings-and-theme/settings-launcher.png"`.

## Gotchas

- Theme and language menus use Naive UI dropdown portals rendered at `document.body`; wait for the menu text before clicking an option.
- After switching to English, button accessible names change to English (`Language:`, `Theme:`, `My Built Apps`); restore `简体中文` before running subsequent Chinese-labeled recipes.
- When `auto` language is active, the resolved locale depends on the headless browser's `navigator.language`.
