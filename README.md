<div align="center">

<img src="./public/logo.png" width="88" height="88" alt="爱茉莉 Jasmine Logo" />

# 爱茉莉 · Jeff-Board

**高颜值、轻量级、开箱即用的个人网站导航与网页收藏面板（Jasmine Edition）。**

*A modern, private-first personal website navigation & bookmarks dashboard.*

</div>

---

## ✨ 特色与定制亮点

- **专属视觉与品牌体系**：采用「四叶环抱白茉莉」完形几何图标与光合翠绿主题强调色（亮色 `#0E8B67` / 暗色 `#34D399`），支持浅色、深色与跟随系统三态切换，简中（爱茉莉）/ 繁中（愛茉莉）/ 英文（Jasmine）三语即时切换。
- **开箱即充实的内容编排**：首次部署预置 **14 个精选分组（9 个网站导航 + 5 个网页收藏，共 189 项高频站点与技术速查）**，覆盖 AI 工具、开发运维、效率办公、VPS 云服、影音资讯、金融经济与网络检测，无任何第三方推广链接。
- **纯个人私密默认策略**：首次部署默认关闭公开访问，访问即进入登录页；你也可以随时在「系统设置 → 账号管理」按需开启公开访问并细粒度控制分组可见性。
- **内嵌专属浏览器扩展（Chrome / Edge MV3）**：Docker 镜像构建时自动编译并内嵌 `爱茉莉` 浏览器扩展包，在面板「系统设置 → 浏览器插件」即可直接从你自己的 VPS 一键下载、解压加载并自动配对，支持一键收藏网页与同步浏览器书签。
- **三阶段全自动 Docker 构建与无损升级**：推送到 `main` 分支后由 GitHub Actions 自动完成测试、扩展编译、前端编译与多架构（`amd64` / `arm64`）镜像推送至 GHCR，VPS 只需 `docker compose pull && docker compose up -d` 即可无损升级。

---

## 🐳 VPS Docker 部署指南（推荐）

### 1. 准备 `docker-compose.yml`

在 VPS 上新建目录（如 `/opt/jeff-board`），放入仓库自带的 [docker-compose.yml](./docker-compose.yml)：

```yaml
services:
  jeff-board:
    image: ghcr.io/jefflujunwei/jeff-panel:latest
    container_name: jeff-board
    restart: unless-stopped
    ports:
      - "${JEFFBOARD_PORT:-3005}:3005"
    environment:
      - TZ=Asia/Shanghai
    volumes:
      - ./data:/data
```

### 2. 一键启动

```bash
docker compose pull
docker compose up -d
```

> **提示**：如果你将 GitHub 仓库设为私有（Private），或在 GHCR 首次发布后默认权限为私有，请先在 GitHub Packages 页面将 `jeff-panel` 设为 Public，或在 VPS 上执行 `echo <GITHUB_PAT> | docker login ghcr.io -u jefflujunwei --password-stdin` 登录后再拉取镜像。

### 3. 首次登录与安全设置

访问 `http://<你的VPS_IP>:3005`（或绑定的域名）：

- **默认管理员账号**：`admin`
- **默认管理员密码**：`admin`

> ⚠️ **安全提醒**：首次登录后请立即在右上角「系统设置 → 我的信息」中修改默认管理员密码！

### 4. 日常无损升级

所有配置、SQLite 数据库、上传图标与壁纸均持久化在 `./data` 目录中：

```bash
docker compose pull && docker compose up -d
```

---

## 🔒 域名与 HTTPS 反向代理示例

### Caddy（最简，自动申请与续签 Let's Encrypt 证书）

```caddyfile
nav.yourdomain.com {
    reverse_proxy 127.0.0.1:3005
}
```

### Nginx

```nginx
server {
    listen 443 ssl http2;
    server_name nav.yourdomain.com;

    # ssl_certificate ...
    # ssl_certificate_key ...

    client_max_body_size 300m; # 支持大体积 ZIP 备份导入

    location / {
        proxy_pass http://127.0.0.1:3005;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

> 使用反代时，建议在 `./data/conf/conf.ini` 中配置 `trusted_proxies=127.0.0.1` 以便登录防爆破限流准确识别客户端真实 IP。

---

## ⚙️ 常用环境变量

监听端口优先级：`-port` 参数 > `JEFFBOARD_PORT`（兼容 `ANGE_PORT`）> `conf/conf.ini` > 默认 `3005`。

| 环境变量 | 说明 | 默认值 |
| :--- | :--- | :--- |
| `JEFFBOARD_PORT` | 容器内 HTTP 监听端口（桥接模式改 `ports` 映射即可） | `3005` |
| `JEFFBOARD_HOST` | 绑定监听地址 | 空（全网卡） |
| `JEFFBOARD_DATA_DIR` | 持久化数据目录 | `/data` |
| `TZ` | 容器时区（影响顶栏时钟） | `Asia/Shanghai` |

### 忘记密码重置

```bash
docker exec -it jeff-board /app/jeff-board -password-reset
```

---

## 🧩 浏览器扩展安装

1. 登录面板后打开「系统设置 → 浏览器插件」。
2. 点击 **「下载安装包 (.zip)」** 直接下载由当前容器内置的 `jeff-board-extension.zip` 并解压到本地固定文件夹。
3. 在 Chrome / Edge 打开扩展管理页，开启「开发人员模式」→「加载解压缩的扩展」选择该文件夹。
4. 回到面板页面刷新，点击「自动连接」即可免密完成配对。

---

## ❤️ 开源致谢

- 基于开源项目 [Sun-Panel v1.3.0](https://github.com/hslr-s/sun-panel) 与 [AnGe-Panel](https://github.com/liandu2024/AnGe-Panel) 二次开发定制。
- 图标检索能力接入 [Iconify](https://iconify.design/) 与 [igoutu.cn](https://igoutu.cn/icons)。
