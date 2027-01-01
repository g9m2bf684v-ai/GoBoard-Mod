# GoBoard

[English](README.md) | 简体中文 | [繁體中文](README.zh-TW.md) | [العربية](README.ar.md)

代理服务的管理面板：用户购买套餐、获取订阅，管理员管理用户、订单和节点。节点程序可以使用 [GoBoardNode](https://github.com/vaxilu/GoBoardNode) 或 [soga](https://github.com/vaxilu/soga)。功能参考 [Xboard](https://github.com/cedar2025/Xboard)，用 Go 和 React 重新实现。

## 功能

- **用户端与管理端分开**：后台路径随机生成，也可以使用单独的域名
- **协议**：VMess、VLESS、Trojan、Shadowsocks、Hysteria 2、AnyTLS、Mieru、SOCKS5，支持 REALITY、子节点、动态倍率和路由规则
- **11 种订阅格式**：通用链接、Clash Meta、Clash、Stash、sing-box、Shadowrocket、Quantumult X、Loon、Surge、Surfboard、SIP008，模板可以修改
- **销售**：套餐、订单、优惠券、礼品卡、邀请佣金与提现
- **支付**：易支付、支付宝当面付、BTCPay、CoinPayments、MGate
- **服务**：工单、公告、知识库、邮件提醒、Telegram 机器人
- **界面**：适配手机，支持深色模式。用户端有简体中文、繁体中文、英语、日语、韩语、越南语、俄语、波斯语，管理端有简体中文、英语、俄语

## 环境要求

- 使用 systemd 的 Linux，amd64 或 arm64
- MySQL 8.0.19 以上版本
- nginx 或其他提供 HTTPS 的反向代理
- 至少一台运行 GoBoardNode 或 soga 的节点服务器

## 使用文档

安装、设置、更新和备份见 [GoBoard 使用文档](https://www.yougotme.cc/goboard/)。

用户端主题与 Nextin 一键登录见 [EZ-GoBoard 主题说明](docs/ez-goboard-theme.md)。

## 从源码编译

需要 Go 1.27.5 以上、Node.js 22.22 以上和 pnpm 11。

```bash
git clone https://github.com/vaxilu/GoBoard.git
cd GoBoard/front
pnpm install --frozen-lockfile
pnpm build
cd ../backend
CGO_ENABLED=0 go build -trimpath -o ../goboard ./cmd/goboard
cd ..
mkdir -p web
cp -r front/apps/user/dist web/user
cp -r front/apps/admin/dist web/admin
```

运行程序时，把 `GOBOARD_WEB_DIR` 设为 `web` 目录的绝对路径。

## 许可证

[MIT](LICENSE)。
