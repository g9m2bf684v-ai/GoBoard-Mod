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
| `Nextin 卡片标题` | 卡片标题与按钮文字，默认 `Nextin One-Click Login`。 |
| `Nextin 卡片描述` | 卡片说明，默认 `Sign in to Nextin from the web without re-entering your password.`。 |
| `Nextin 深链模板` | 跳转地址模板。启用时必须包含 `{authData}` 占位符。 |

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

## 3. 与现有站点配置同步

EZ-GoBoard 直接读取 GoBoard 的公开站点配置，不单独保存一份副本：

- 站点名称、描述、Logo、favicon 与页标题。
- 顶部公告。
- 主色 `theme_color` 与深浅色偏好。橙色只用于 Nextin 卡片和认证页主按钮；其他控件继续跟随站点主色。
- 背景图。
- `自定义 HTML`：用户端内容页插入在主体内容之后，认证页插入在卡片之后，均使用独立容器避免撑破布局。
- 页面语言：全部复用 GoBoard 现有的 i18n key，语言切换后立即重新渲染。
- 登录、注册、忘记密码、邮件登录、套餐、节点、设备、订单、账单、邀请、工单、公告、使用文档、账号、礼品卡等页面共享同一套主题变量。

建议在主题配置中把主色设为 `#F97316`，与 EZ-GoBoard 的橙色强调保持一致；主题不会覆盖管理员保存的主色，也不会改变 GoBoard 的默认主题。

浏览器首屏通过 `appearance.js` 读取内嵌站点配置，在绘制前写入 `data-ui-theme`，避免默认主题闪烁。

## 4. 第三方登录

认证页的第三方登录区域由站点配置中的 `login_providers` 能力列表驱动：数组为空时整个区域不显示；存在提供方时按 `id`、`label`、`url` 渲染对应入口。

当前 GoBoard 后端没有启用第三方 OAuth/Telegram 网页登录接口，因此默认不会显示该区域，页面也不会伪造登录入口。后续接入提供方时，只需要让后端在公开配置中返回对应列表，不需要修改主题组件。

## 5. 源码位置

- `front/apps/user/src/theme/ez/`：主题布局、认证页、首页、Nextin 卡片与样式。
- `front/apps/user/src/theme.ts`：主题标识与当前主题判断。
- `front/apps/admin/src/pages/settings/ThemeFamilyField.tsx`：管理端主题选择卡片。
- `front/apps/admin/src/pages/settings/AppearanceSettings.tsx`：主题与 Nextin 配置表单。
- `front/packages/shared/public/appearance.js`：首屏主题标记。
- `backend/internal/service/settings.go`：主题和 Nextin 配置的默认值与校验。
- `backend/internal/api/user/config.go`：向用户端公开主题与 Nextin 配置。
- `front/packages/shared/public/images/nextin-icon.jpg`：内置 Nextin 图标。
- `front/packages/shared/public/flags/`：语言切换使用的旗帜资源。

## 6. 构建与检查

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
go test ./internal/service -run TestAppearanceThemeAndNextinNormalize
go build ./cmd/goboard
```

主题不需要数据库迁移。旧的 `appearance` 设置缺少新字段时会使用默认值：主题为 `classic`，Nextin 为关闭状态。
