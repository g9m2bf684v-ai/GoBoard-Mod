import { describe, expect, it } from "vitest"

import { V2NodeConfig } from "./v2node-config"

const base = {
  panelUrl: "https://panel.example.com/node/",
  serverID: 42,
  key: "node-token-abc",
  installScriptURL:
    "https://raw.githubusercontent.com/example/v2node/main/install.sh",
}

describe("V2NodeConfig", () => {
  it("strips the soga /node/ suffix from the UniProxy API host", () => {
    expect(V2NodeConfig.apiHost("https://panel.example.com/node/")).toBe(
      "https://panel.example.com"
    )
    expect(V2NodeConfig.apiHost("https://panel.example.com/prefix/node/")).toBe(
      "https://panel.example.com/prefix"
    )
    expect(V2NodeConfig.apiHost("https://panel.example.com")).toBe(
      "https://panel.example.com"
    )
  })

  it("uses the server id and v2node token in config.json", () => {
    const config = V2NodeConfig.forServer(base)
    const file = JSON.parse(config.toFile()) as {
      Nodes: { ApiHost: string; NodeID: number; NodeType: string; ApiKey: string }[]
    }
    expect(file.Nodes[0]).toMatchObject({
      ApiHost: "https://panel.example.com",
      NodeID: 42,
      NodeType: "v2node",
      ApiKey: "node-token-abc",
    })
    expect(config.masked().toFile()).toContain("••••••••")
    expect(config.masked().toFile()).not.toContain("node-token-abc")
  })

  it("generates a one-click install command with the root panel URL", () => {
    const command = V2NodeConfig.forServer(base).toInstallCommand()
    expect(command).toContain(
      "wget -N 'https://raw.githubusercontent.com/example/v2node/main/install.sh' && bash install.sh"
    )
    expect(command).toContain("--api-host 'https://panel.example.com'")
    expect(command).toContain("--node-id 42")
    expect(command).toContain("--api-key 'node-token-abc'")
  })

  it("reports a missing v2node token", () => {
    expect(V2NodeConfig.forServer({ ...base, key: "" }).problem).toBeDefined()
  })
})
