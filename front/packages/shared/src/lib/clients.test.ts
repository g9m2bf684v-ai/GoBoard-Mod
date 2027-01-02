import { describe, expect, it } from "vitest"

import {
  resolveTutorialText,
  tutorialLanguageFromLocale,
} from "./clients"

describe("tutorial language resolution", () => {
  it("maps all eight portal locales", () => {
    expect(tutorialLanguageFromLocale("zh-CN")).toBe("zh-CN")
    expect(tutorialLanguageFromLocale("zh-TW")).toBe("zh-TW")
    expect(tutorialLanguageFromLocale("en-US")).toBe("en")
    expect(tutorialLanguageFromLocale("ja-JP")).toBe("ja")
    expect(tutorialLanguageFromLocale("ko-KR")).toBe("ko")
    expect(tutorialLanguageFromLocale("vi-VN")).toBe("vi")
    expect(tutorialLanguageFromLocale("ru-RU")).toBe("ru")
    expect(tutorialLanguageFromLocale("fa-IR")).toBe("fa")
  })

  it("falls back to en and then zh-CN", () => {
    const values = { "zh-CN": "中文", en: "English", ja: "" }
    expect(resolveTutorialText(values, "ja")).toBe("English")
    expect(resolveTutorialText({ "zh-CN": "中文", en: "" }, "ja")).toBe("中文")
    expect(resolveTutorialText({}, "ja")).toBe("")
  })
})
