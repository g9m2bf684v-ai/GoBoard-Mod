import { t } from "@goboard/shared/lib/i18n"

const MASK = "••••••••"

// v2node's config.json uses the node's panel ID (server.id), not the soga
// node_id. The token is the per-node HMAC returned by the v2node admin API.
export class V2NodeConfig {
  readonly apiHost: string
  readonly nodeID: number
  readonly apiKey: string
  readonly installScriptURL: string

  constructor(input: {
    apiHost: string
    nodeID: number
    apiKey: string
    installScriptURL: string
  }) {
    this.apiHost = input.apiHost
    this.nodeID = input.nodeID
    this.apiKey = input.apiKey
    this.installScriptURL = input.installScriptURL
  }

  // The panel address shown for GoBoardNode/soga ends in /node/. UniProxy and
  // /api/v2/server/config live at the panel root, so strip that suffix.
  static apiHost(panelUrl: string): string {
    return panelUrl
      .trim()
      .replace(/\/+$/, "")
      .replace(/\/node$/, "")
      .replace(/\/+$/, "")
  }

  static forServer({
    panelUrl,
    serverID,
    key,
    installScriptURL,
  }: {
    panelUrl: string
    serverID: number
    key: string
    installScriptURL: string
  }): V2NodeConfig {
    return new V2NodeConfig({
      apiHost: V2NodeConfig.apiHost(panelUrl),
      nodeID: serverID,
      apiKey: key,
      installScriptURL: installScriptURL.trim(),
    })
  }

  get problem(): string | undefined {
    try {
      if (new URL(this.apiHost).hostname === "") {
        return t("请填写“面板地址”")
      }
    } catch {
      return t("请填写“面板地址”")
    }
    if (!Number.isInteger(this.nodeID) || this.nodeID <= 0) {
      return t("v2node 节点编号无效")
    }
    if (this.apiKey === "") {
      return t("v2node 节点尚未生成密钥，请先在 机器 页面启用 v2node。")
    }
    if (/[\p{Cc}]/u.test(this.apiKey)) {
      return t("v2node 密钥包含控制字符")
    }
    if (this.installScriptURL === "") {
      return t("请先在 系统设置 → 节点 填写 v2node 一键安装脚本地址。")
    }
    return undefined
  }

  masked(): V2NodeConfig {
    return new V2NodeConfig({
      apiHost: this.apiHost,
      nodeID: this.nodeID,
      apiKey: MASK,
      installScriptURL: this.installScriptURL,
    })
  }

  toFile(): string {
    return JSON.stringify(
      {
        Log: { Level: "warning", Output: "", Access: "none" },
        Nodes: [
          {
            ApiHost: this.apiHost,
            NodeID: this.nodeID,
            NodeType: "v2node",
            ApiKey: this.apiKey,
            Timeout: 15,
          },
        ],
      },
      null,
      2
    )
  }

  toInstallCommand(): string {
    return [
      `wget -N ${shellQuote(this.installScriptURL)} &&`,
      "bash install.sh",
      "--api-host",
      shellQuote(this.apiHost),
      "--node-id",
      String(this.nodeID),
      "--api-key",
      shellQuote(this.apiKey),
    ].join(" ")
  }
}

function shellQuote(value: string): string {
  return `'${value.replaceAll("'", `'\\''`)}'`
}
