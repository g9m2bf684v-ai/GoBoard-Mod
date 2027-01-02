# Crisp Live Chat

Crisp 只集成到用户端 `front/apps/user`。管理端和员工端不会加载 `client.crisp.chat/l.js`，也不会渲染 Crisp 浮窗；它们只提供后台配置入口。

## 管理端配置

`系统配置 → 在线客服` 对应 settings 组的 `crisp`：

| 字段 | 说明 |
| --- | --- |
| `crisp_enabled` | 是否启用。默认 `false`。 |
| `crisp_website_id` | Crisp Dashboard 的 Website UUID，保存时去除首尾空格。 |

启用时必须提供 UUID 格式的 Website ID，否则 Admin API 返回 HTTP 400。停用状态不强制校验，公开配置也不会暴露无效值。缺失 `crisp` 组或空行按 `false` / 空字符串处理，兼容旧数据库。

公开配置 `/api/v1/user/config` 只在 `crisp_enabled=true` 且 Website ID 合法时返回：

```json
{
  "crisp_enabled": true,
  "crisp_website_id": "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
}
```

## 用户端加载

`App` 根组件调用 `useCrispChat`，只在用户端运行：

- 仅当配置启用且 Website ID 合法时加载 `https://client.crisp.chat/l.js`，同一页面只插入一个脚本；切换路由不会重复插入。
- 配置被关闭或根组件卸载时移除脚本、Crisp DOM 和全局状态；自定义 HTML 自行加载的 Crisp 不会被误删。
- 用 `window.CRISP_RUNTIME_CONFIG.locale` 同步 8 种语言：`zh-cn`、`zh-tw`、`en`、`vi`、`ja`、`ko`、`ru`、`fa`。
- 用 `window.$crisp.push(["config", "color:theme", [color]])` 同步色调：`default` `#f97316`、`spring` `#ec4899`、`summer` `#0ea5e9`、`autumn` `#d97706`、`winter` `#6366f1`。经典主题使用默认橙色；EZ 主题按解析后的 `ez_season` 同步。
- 登录用户只推送基础资料：`user:email`、`user:nickname` 和 `session:data` 中的 `plan`、`balance`、`expire`。不发送密码、登录令牌、节点或订阅 UUID。

用户页 CSP 只在 Crisp 启用且 Website ID 合法时放行 `https://client.crisp.chat`、`wss://client.crisp.chat` 和 `https://storage.crisp.chat`。Admin/Staff 的 CSP 不包含 Crisp。

## 移动端位置

`front/apps/user/src/crisp.css` 在 `<768px` 将 Crisp 固定气泡容器抬到 `calc(74px + env(safe-area-inset-bottom))`，避免盖住 EZ 底部导航（`首页 / 套餐 / 设备 / 账号 / 更多`）；`>=768px` 使用 `bottom:20px; right:20px`。当前 Crisp 版本的固定容器是 `.cc-165wh .cc-lk42u .cc-13wro`，旧版本常见的 `.cc-1brb6` 和 `[data-id="chat_box"]` 也保留兼容。已在 375/390/430px 验证无横向溢出且气泡底部高于导航栏。
