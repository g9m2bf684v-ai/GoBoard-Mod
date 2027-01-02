# EZ-GoBoard 用户端主题

EZ-GoBoard 是 GoBoard 用户端内置的第二套 React/TS 主题。它保留默认主题的登录态、接口、路由、表单校验和套餐计算逻辑，只替换用户端的展示层。管理端与员工端不加载这套样式。

## 1. 在主题配置中切换

1. 打开管理端，进入 `主题配置`。
2. 在 `用户端主题` 中选择 `EZ-GoBoard 主题`。
3. 点击该区域底部的 `保存`。页面提示保存成功后立即生效，不需要重新构建或重启后端。
4. 用户端刷新页面即可看到新主题；已登录用户最多在一分钟内自动刷新主题配置，不需要重新登录。

主题标识保存在 `appearance.theme_id`：

- `classic`：默认 React/TS 用户端。
- `ez-goboard`：EZ-GoBoard 用户端。

如果同时启用了下方的“旧版 Vue 主题”，服务器仍优先返回旧版主题页面。需要显示 EZ-GoBoard 时，请关闭旧版 Vue 主题。

## 2. Nextin 一键登录

`主题配置 → Nextin 一键登录` 提供以下字段：

| 字段 | 说明 |
| --- | --- |
| `启用 Nextin 一键登录` | 打开后，EZ-GoBoard 首页顶部显示 Nextin 卡片。 |
| `Nextin 站点标识` | `@NextinApp_bot` 分配的站点标识。启用时必填。 |
| `Nextin 图标网址` | 可选；留空使用内置的 Nextin 图标。只接受 HTTPS。 |
| `Nextin 卡片标题` | 所有语言的统一标题。留空时按用户语言自动显示。 |
| `Nextin 卡片描述` | 所有语言的统一描述。留空时按用户语言自动显示。 |
| `Nextin 按钮文字` | 所有语言的统一按钮文字。留空时按用户语言自动显示。 |
| `Nextin 文案按语言覆盖` | 可选。分别填写简体中文、越南语、英语的标题、描述和按钮，优先级高于统一文案。 |
| `Nextin 深链模板` | 跳转地址模板。启用时必须包含 `{authData}` 占位符。 |

默认文案由用户端 i18n 提供：

| 语言 | 标题 | 描述 | 按钮 |
| --- | --- | --- | --- |
| 简体中文 | `Nextin 一键登录` | `无需密码直接登录 Nextin` | `一键登录` |
| Tiếng Việt | `Đăng nhập nhanh Nextin` | `Đăng nhập Nextin không cần nhập mật khẩu` | `Đăng nhập` |
| English | `Nextin One-Click Login` | `Sign in without re-entering your password` | `Login` |

优先级从高到低为：同语言覆盖字段 → 统一文案 → 用户端 i18n 默认值。旧版本默认保存的英文标题和描述会在加载设置时识别并忽略，管理员保存后即可从数据库中移除。

默认深链模板为：

```text
nextin://install-config?siteIdentifier={siteIdentifier}&authData={authData}
```

支持以下占位符：

- `{siteIdentifier}`：站点标识。
- `{authData}`：当前用户的 GoBoard 登录令牌。`{token}` 是同一值的别名。
- `{apiDomain}`：当前用户端来源地址 `scheme://host`。
- `{subscriptionContent}`：预留的订阅内容占位符，目前为空。

前端在点击按钮时读取本机保存的登录令牌，替换模板并对占位符值进行 URL 编码。深链会把当前登录令牌带入 Nextin App，因此只能在可信的深链模板中使用，并且应使用 HTTPS 或 `nextin://` 地址。

Nextin 卡片仅在以下条件同时满足时显示：启用开关打开、站点标识非空、用户已登录。按钮沿用 GoBoard 的登录令牌与 Nextin 的兼容会话，不新增接口，也不改变原有会话有效期。

登录页的“记住我”只在浏览器中记住邮箱，方便下次预填；GoBoard 的登录令牌、会话时长和退出逻辑保持原样。

## 3. 站点 Logo 上传

管理端 `主题配置 → 站点品牌` 和 `系统配置 → 站点` 都提供 Logo 上传组件：

- 显示当前 Logo，未设置时显示站点名称首字母。
- `上传 Logo` 选择 `.png`、`.jpg`、`.jpeg`、`.webp`、`.ico` 文件，上传后立即写入 `site.logo_url`，无需再点外层表单保存。
- `删除 Logo` 清空 `site.logo_url`，恢复默认图标。
- 折叠的 `或输入 URL` 仍可填写外部 HTTPS 图片地址。
- 错误会在组件内显示，前端会先检查扩展名和 2 MB 大小限制。

上传接口为 `POST /api/v1/admin/upload/logo`，只接受管理员会话。服务端会同时检查扩展名、HTTP 嗅探出的 MIME、图片文件头和结构，拒绝 SVG、伪装格式和超过 2 MB 的文件。文件由服务器随机命名并规范扩展名为 `logo_<random>.<ext>`，存放在 `GOBOARD_UPLOAD_DIR`（未设置时优先使用绝对路径 `GOBOARD_WEB_DIR` 上级目录的 `data/uploads`，否则使用可执行文件旁的 `data/uploads`），通过公开的 `/uploads/` 路由以不可变缓存提供，并带有 `X-Content-Type-Options: nosniff`。

安装脚本会设置并创建 `/usr/local/goboard/data/uploads`；更新旧安装时会补上 `GOBOARD_UPLOAD_DIR` 和 systemd 的 `WorkingDirectory=/usr/local/goboard`。未配置 `GOBOARD_UPLOAD_DIR` 且未配置绝对路径的 `GOBOARD_WEB_DIR` 时，程序会使用可执行文件所在目录下的 `data/uploads`，不再依赖进程当前目录。手动部署时应确保该目录由运行 GoBoard 的用户持有并可写，例如：

```bash
sudo install -d -o goboard -g goboard -m 755 /usr/local/goboard/data/uploads
sudo chown goboard:goboard /usr/local/goboard/data/uploads
sudo chmod 755 /usr/local/goboard/data/uploads
```

上传目录不可写时，接口会返回服务器错误的安全提示，详细路径和原因写入 GoBoard 日志（例如 `journalctl -u goboard -n 100`），不会返回给浏览器。上传目录不在数据库备份中，需要和网站文件一起备份。

## 4. 与现有站点配置同步

EZ-GoBoard 直接读取 GoBoard 的公开站点配置，不单独保存一份副本：

- 站点名称、描述、Logo、favicon 与页标题。
- 顶部公告。
- 主色 `theme_color` 与深浅色偏好。四季主题会覆盖主行动按钮、当前平台、底部当前 Tab、Nextin 和下载区块的季节强调色；其他控件继续跟随站点主色。
- 背景图。
- `自定义 HTML`：用户端内容页插入在主体内容之后，认证页插入在卡片之后，均使用独立容器避免撑破布局。
- 页面语言：全部复用 GoBoard 现有的 i18n key，语言切换后立即重新渲染。
- 登录、注册、忘记密码、邮件登录、套餐、节点、设备、订单、账单、邀请、工单、公告、使用文档、账号、礼品卡等页面共享同一套主题变量。

建议在主题配置中把主色设为 `#F97316`，与 EZ-GoBoard 的橙色强调保持一致；主题不会覆盖管理员保存的主色，也不会改变 GoBoard 的默认主题。

浏览器首屏通过 `appearance.js` 读取内嵌站点配置，在绘制前写入 `data-ui-theme`，避免默认主题闪烁。

### 4.1 四季主题

管理端 `主题配置 → 用户端主题 → 季节风格` 仅在选择 `EZ-GoBoard 主题` 时显示；选择 `GoBoard 默认主题` 时隐藏，用户端也不会写入 `data-season` 或渲染季节装饰。

设置保存在 `appearance` 组的两个字段：

- `ez_season`：`default`、`auto`、`spring`、`summer`、`autumn`、`winter`。
- `ez_season_effect`：布尔值，默认 `false`。

验证规则：保存时 trim + lowercase，空值按 `default` 处理；其他未知值返回 HTTP 400。旧数据库缺少字段或存有未知历史值时，读取和公开配置都会回退到 `default`，效果回退 `false`。

`auto` 按用户本地月份解析：3–5 春、6–8 夏、9–11 秋、12–2 冬。用户端用纯函数 `resolveEzSeason` 解析后，在 `html` 上设置 `data-theme-variant="ez"` 与 `data-season`；切回默认主题时移除这两个属性。

颜色优先级：Theme（仅 EZ）作为开关；EZ 下 `default` 使用暖橙 `#f97316`，四季和 `auto` 解析结果覆盖主行动按钮、当前平台边框、底部当前 Tab、Nextin 卡片、客户端下载图标/按钮/卡片微光；`theme_color` 继续控制其他非状态主色。红/绿/黄等状态色不变。

季节 CSS 位于 `front/apps/user/src/theme/ez/ez-seasons.css`，选择器为 `[data-theme-variant="ez"][data-season="..."]`，变量为 `--ez-accent`、`--ez-accent-soft`、`--ez-glow`。

轻动画由 `SeasonEffectLayer` 提供，只在 EZ、`ez_season_effect=true`、解析结果不是 `default`、且未开启 `prefers-reduced-motion` 时渲染；固定全屏、`pointer-events-none`、最多 16 个纯 CSS 粒子，不使用 canvas。

## 5. 客户端下载与 /download

管理端 `系统配置 → 客户端` 增加 `客户端下载` 配置：

- 控制首页是否显示客户端下载区块，以及是否开放公开 `/download` 页面。
- 标题和副标题可自定义；留空时按用户语言显示，下载页标题自动包含站点名称。
- `/download` 的登录、注册按钮可以分别开关。
- `下载平台` 支持 iOS（Nextin）、Android、macOS、Windows 等平台；每项可启用或禁用、填写名称、副标题、下载地址，选择使用站点 Logo 或上传/填写独立图标，并调整上下顺序。
- 每个平台可编辑 `安装教程`：使用 HTML 文本域直接粘贴完整教程，并提供后台 `预览`。教程标题与 HTML 均支持 8 种语言：`zh-CN`、`zh-TW`、`en`、`ja`、`ko`、`vi`、`ru`、`fa`；当前语言为空时前台回退到 `en`，再回退到 `zh-CN`。
- 每个平台的教程区有 `加载默认教程`，只把该平台 8 种语言替换为样例默认 HTML，不影响其他平台。
- 用户端和后台预览统一用 DOMPurify 净化教程 HTML：移除 `<script>`、`<iframe>`、`on*` 事件属性、`javascript:` 链接和危险 `style`；保留安全布局标签、`class`、`style`、橙边备注与 Nextin 横幅。
- 后台 `恢复默认` 会从后端重新载入 4 个默认平台和对应教程，点击保存后生效。
- 下载地址会同时在前端和后端校验，只允许 `http://`、`https://`；`javascript:`、`data:` 会被拒绝。图标与教程字段也有长度、语言和结构校验。
- 客户端图标上传复用 `POST /api/v1/admin/upload/logo?target=download`，不会改动站点 Logo。

数据库为空或尚无 `client.downloads` 配置时，后台和公开接口会返回 4 个默认平台及 8 种语言的 HTML 安装教程（iOS Nextin、Android、macOS、Windows），并保留旧 `app` 设置中的 Windows、macOS、Android 下载地址。管理员保存过下载配置后（`downloads_configured`）不会被默认平台数据覆盖；教程中已有内容的语言不会被覆盖，但 `tutorial_html` 为空（0/8）或部分语言为空时，会在后台和用户端返回前自动补齐对应平台的默认 HTML。旧版 `client.downloads` 中的 `guide.steps` 会在读取时转换为等效 HTML，保留已有的中文/越南语/英语内容，其余语言自动补默认种子；旧版没有 `enabled` 字段的条目按启用处理。公开配置只返回已启用、下载地址有效且按 `order` 排序的平台；用户端首页与 `/download` 复用同一套下载行组件和安装教程弹窗，`fa` 自动使用 RTL。`/download` 是独立公开页面，Nextin 深链在 2.5 秒内没有离开页面且下载页已开启时会跳转到该页面。

## 6. 第三方登录

认证页的第三方登录区域由站点配置中的 `login_providers` 能力列表驱动：数组为空时整个区域不显示；存在提供方时按 `id`、`label`、`url` 渲染对应入口。

当前 GoBoard 后端没有启用第三方 OAuth/Telegram 网页登录接口，因此默认不会显示该区域，页面也不会伪造登录入口。后续接入提供方时，只需要让后端在公开配置中返回对应列表，不需要修改主题组件。

## 7. 源码位置

- `front/apps/user/src/theme/ez/`：主题布局、认证页、首页、Nextin 卡片与样式。
- `front/apps/user/src/theme/ez/nextin-copy.ts`：Nextin 文案的语言覆盖优先级。
- `front/apps/user/src/components/download-center.tsx`：首页与 /download 共用的下载行、卡片和当前设备识别。
- `front/apps/user/src/components/download-icon.tsx`：下载平台图标、OS 徽标和当前设备标记。
- `front/apps/user/src/components/download-guide-dialog.tsx`：移动端安装教程弹窗（HTML、回退、复制识别码与立即下载）。
- `front/packages/shared/src/components/tutorial-html.tsx`：后台预览与用户端共用的 DOMPurify 教程渲染组件。
- `front/apps/user/src/pages/DownloadPage.tsx`：公开 `/download` 页面。
- `front/apps/user/src/theme.ts`：主题标识与当前主题判断。
- `front/apps/admin/src/pages/settings/ThemeFamilyField.tsx`：管理端主题选择卡片。
- `front/apps/admin/src/pages/settings/AppearanceSettings.tsx`：主题与 Nextin 配置表单。
- `front/apps/admin/src/pages/settings/LogoUploadField.tsx`：管理端 Logo 上传组件。
- `front/apps/admin/src/pages/settings/ClientDownloadsEditor.tsx`：管理端下载平台配置卡片、排序与恢复默认。
- `front/apps/admin/src/pages/settings/ClientDownloadGuideEditor.tsx`：管理端 8 语言教程 HTML 编辑与预览。
- `front/apps/admin/src/pages/settings/ClientDownloadIconField.tsx`：管理端下载平台图标上传与选择。
- `front/packages/shared/public/appearance.js`：首屏主题标记。
- `backend/internal/service/settings.go`：主题、Nextin 与 Logo 配置的默认值和校验。
- `backend/internal/api/user/config.go`：向用户端公开主题与 Nextin 配置。
- `backend/internal/upload/`：Logo 存储、格式校验和 `/uploads/` 静态服务。
- `backend/internal/api/admin/upload_logo.go`：管理员 Logo / 客户端图标上传接口。
- `backend/internal/service/client_settings.go`：客户端下载配置、公共过滤、排序与旧数据兼容。
- `backend/internal/service/client_download_defaults.go` / `client_download_defaults.json`：4 个默认平台和 8 语言 HTML 安装教程种子数据。
- `front/packages/shared/public/images/nextin-icon.jpg`：内置 Nextin 图标。
- `front/packages/shared/public/flags/`：语言切换使用的旗帜资源。

## 8. 构建与检查

```bash
cd front
pnpm install --frozen-lockfile
pnpm -r typecheck
pnpm --filter @goboard/user build
pnpm --filter @goboard/admin build
```

后端校验：

```bash
cd backend
go vet ./...
go test -race -count=1 ./...
go build ./cmd/goboard
```

Theme 不需要数据库迁移。旧的 `appearance` 设置缺少新字段时会使用默认值：主题为 `classic`，Nextin 为关闭状态。
