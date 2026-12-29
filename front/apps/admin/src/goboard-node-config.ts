import { msg, t } from "@goboard/shared/lib/i18n"

import type { ServerDetail } from "./api/servers"
import { SogaConfig, type CertFields, type ConfigParam } from "./soga-config"

const INSTALL_SCRIPT =
  "https://raw.githubusercontent.com/vaxilu/GoBoardNode/main/install.sh"

// 需要填写的参数在界面上的名称
const labels: Record<string, string> = {
  webapi_url: msg("面板地址"),
  cert_file: msg("证书文件路径"),
  key_file: msg("私钥文件路径"),
}

// GoBoardNode 配置中的一个面板，可以写成配置文件或安装命令
export class GoBoardNodeConfig {
  readonly params: ConfigParam[]

  constructor(params: ConfigParam[]) {
    this.params = params
  }

  // panelUrl 形如 https://www.example.com/node/，cert 只在节点使用 TLS 时提供
  static forServer({
    panelUrl,
    key,
    server,
    cert,
  }: {
    panelUrl: string
    key: string
    server: Pick<ServerDetail, "protocol" | "node_id">
    cert?: Pick<CertFields, "certFile" | "keyFile">
  }): GoBoardNodeConfig {
    return new GoBoardNodeConfig([
      { key: "type", value: "goboard" },
      { key: "webapi_url", value: SogaConfig.baseUrl(panelUrl) },
      { key: "webapi_key", value: key, secret: key },
      {
        key: "nodes",
        // The soga node API calls Hysteria 1 "hysteria" and distinguishes it
        // from Hysteria 2 through the node config's version field.
        value: `${server.protocol === "hysteria1" ? "hysteria" : server.protocol}:${server.node_id}`,
      },
      ...(cert
        ? [
            { key: "cert_file", value: cert.certFile.trim() },
            { key: "key_file", value: cert.keyFile.trim() },
          ]
        : []),
    ])
  }

  // GoBoardNode 使用 xray-core，遇到它没有实现的协议配置时节点无法启动
  static supports({
    protocol,
    config,
  }: Pick<ServerDetail, "protocol" | "config">): boolean {
    switch (protocol) {
      case "vmess":
      case "vless":
      case "trojan":
        return config.stream_type !== "h2"
      case "shadowsocks":
        return (
          config.cipher !== "aes-192-gcm" &&
          (config.obfs ?? "plain") === "plain"
        )
      case "hysteria":
      case "hysteria1":
      case "tuic":
      case "socks":
        return true
      case "anytls":
      case "mieru":
      case "naive":
      case "ssr":
      case "wireguard":
        return false
      default:
        return protocol satisfies never
    }
  }

  // 参数不能原样写入 TOML 的双引号字符串时返回原因，安装脚本同样拒绝这些字符
  get problem(): string | undefined {
    for (const { key, value } of this.params) {
      const name = labels[key] === undefined ? key : t(labels[key])
      if (value === "") return t("请填写“{{name}}”", { name })
      if (/["\\\p{Cc}]/u.test(value)) {
        return t("“{{name}}”不能包含双引号、反斜杠或控制字符", { name })
      }
    }
    return undefined
  }

  // 遮挡密钥后的参数，只用于显示
  masked(): GoBoardNodeConfig {
    return new GoBoardNodeConfig(SogaConfig.mask(this.params))
  }

  toFile(): string {
    return [
      "[[panels]]",
      ...this.params.map(({ key, value }) => `${key} = "${value}"`),
    ].join("\n")
  }

  toInstallCommand(): string {
    return SogaConfig.command(`curl -fLs ${INSTALL_SCRIPT}`, this.params)
  }
}
