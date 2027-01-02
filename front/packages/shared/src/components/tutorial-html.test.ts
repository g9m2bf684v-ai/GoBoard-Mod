// @vitest-environment jsdom
import { describe, expect, it } from "vitest"

import { sanitizeTutorialHtml } from "./tutorial-html"

describe("sanitizeTutorialHtml", () => {
  it("移除脚本、iframe、事件属性和 javascript 链接，并保留安全布局", () => {
    const clean = sanitizeTutorialHtml(`
      <div class="step-note" style="border-left:2px solid #f97316;color:red">
        <script>alert("xss")</script>
        <iframe src="https://evil.example"></iframe>
        <img src="/images/nextin-icon.jpg" onerror="alert(1)" />
        <a href="javascript:alert(1)">link</a>
        <div style="background:url(javascript:alert(1));padding:8px">layout</div>
        <p><strong>Safe</strong><span class="step-code">youyivpn</span></p>
      </div>
    `)
    expect(clean).not.toMatch(/<script|<iframe|onerror|javascript:/i)
    expect(clean).toContain('class="step-note"')
    expect(clean).toContain("border-left:2px solid #f97316")
    expect(clean).toContain("color:red")
    expect(clean).toContain("<strong>Safe</strong>")
    expect(clean).toContain('class="step-code"')
    expect(clean).toContain("padding:8px")
  })

  it("保留教程所需的 div、标题、列表、链接和橙边备注样式", () => {
    const clean = sanitizeTutorialHtml(
      '<div class="guide-step"><h3>Title</h3><ol class="guide-steps"><li><span class="step-num">1</span><a href="https://example.com">link</a></li></ol><div class="step-note"><strong>note</strong></div></div>'
    )
    expect(clean).toContain("<h3>Title</h3>")
    expect(clean).toContain('<ol class="guide-steps">')
    expect(clean).toContain('<span class="step-num">1</span>')
    expect(clean).toContain('<a href="https://example.com">link</a>')
    expect(clean).toContain('<div class="step-note"><strong>note</strong></div>')
  })
})
