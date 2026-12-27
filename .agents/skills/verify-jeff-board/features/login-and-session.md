# Login and session

Login and session protects the private workspace behind the sign-in screen, rejects invalid credentials with user feedback, signs in the admin account, preserves the session across page reloads, and signs out cleanly.

## Sub-features

- `auth-redirect` routes an unauthenticated visitor to `/#/login` when public visit mode is disabled.
- `auth-invalid` rejects a wrong password and keeps the user on `/#/login` with an error state.
- `auth-signin` signs in with valid credentials and lands on the authenticated homepage (`/#/`).
- `auth-persist` retains the authenticated workspace after a full page reload.
- `auth-logout` clears the session from user settings and returns to `/#/login`.

## How to get to it (user POV)

- Open `/#/` in a fresh browser session (redirects to `/#/login` when private mode is active).
- Navigate directly to `/#/login`.
- Submit credentials by clicking the `登录` button or pressing `Enter` in the password field.
- Open `系统设置` from the top toolbar, choose `我的信息`, and choose `退出登录` to sign out.

## Driving it with control-jeff-board

Preconditions:

- A disposable instance is healthy and `doctor` reports `ok: true` with `publicVisitEnabled: false`.
- The isolated browser profile has no active login token.

- **Private redirect.** Visit `/#/`. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser goto --url "/#/"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --url-contains "/login" --timeout 8000`. The URL resolves to `/#/login` and the heading reads `爱茉莉`.
- **Invalid credentials.** Enter `admin` and `wrong-pass` and submit. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role textbox --name "账号" --value "admin"`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role textbox --name "密码" --value "wrong-pass"`, and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "登录"`. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "用户名或密码错误" --timeout 6000`. The error message appears and the browser stays on `/#/login`.
- **Valid sign-in.** Replace the password with `admin` and submit. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser fill --role textbox --name "密码" --value "admin"`, `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser click --role button --name "登录"`, and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "我的自研应用" --timeout 10000`. The browser navigates to `/#/` and renders both `我的自研应用` and the bookmark groups.
- **Session persistence.** Reload `/#/`. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser goto --url "/#/"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser wait --text "我的自研应用" --timeout 8000`. The workspace remains signed in without redirecting to `/#/login`.
- **Proof.** Capture the authenticated state. Run `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser snapshot --aria --path "login-and-session/signed-in.aria.txt"` and `node .agents/skills/verify-jeff-board/scripts/control-jeff-board.mjs browser screenshot --path "login-and-session/signed-in.png"`. Both artifacts identify `爱茉莉` and show the signed-in toolbar (`系统设置`) and `我的自研应用`.

## Gotchas

- Ten failed login attempts within 15 minutes from the same IP trigger rate limiting (`登录失败次数过多`); do not repeat invalid-password retries in a loop.
- The seeded database ships with public visit mode disabled; if you test against a DB with public visit enabled, `auth-redirect` will land on `/#/` in read-only mode instead of `/#/login` and must be reported as an unmet precondition.
- Pressing `Enter` while an IME composition is active does not submit the form.
