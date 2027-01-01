import { describe, expect, it } from "vitest"

import { buildNextinDeepLink } from "./ez-nextin-card"

describe("Nextin 深链", () => {
  it("替换站点标识和登录令牌并编码", () => {
    const link = buildNextinDeepLink(
      "nextin://install-config?siteIdentifier={siteIdentifier}&authData={authData}",
      {
        siteIdentifier: "site demo",
        authData: "a+b/c=",
        apiDomain: "https://panel.example.com",
      }
    )
    expect(link).toBe(
      "nextin://install-config?siteIdentifier=site%20demo&authData=a%2Bb%2Fc%3D"
    )
  })

  it("支持 API 域名和订阅内容占位符", () => {
    const link = buildNextinDeepLink(
      "https://nextin.example.com/open?site={siteIdentifier}&token={token}&api={apiDomain}&sub={subscriptionContent}",
      {
        siteIdentifier: "demo",
        authData: "token",
        apiDomain: "https://panel.example.com",
      }
    )
    expect(link).toBe(
      "https://nextin.example.com/open?site=demo&token=token&api=https%3A%2F%2Fpanel.example.com&sub="
    )
  })
})
