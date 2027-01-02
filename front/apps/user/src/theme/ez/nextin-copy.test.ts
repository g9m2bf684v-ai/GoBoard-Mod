import { describe, expect, it } from "vitest"

import type { SiteConfig } from "../../api/site"
import { nextinCopy } from "./nextin-copy"

const base: SiteConfig["appearance"] = {
  theme_color: "#4F46E5",
  allow_custom_theme: true,
  default_color_mode: "system",
  background_url: "",
  custom_html: "",
  custom_notice: "",
  theme_id: "ez-goboard",
  ez_season: "default",
  ez_season_effect: false,
  nextin_login_enabled: true,
  nextin_site_identifier: "demo",
  nextin_login_title: "统一标题",
  nextin_login_description: "统一描述",
  nextin_login_button: "统一按钮",
  nextin_login_title_zh: "中文标题",
  nextin_login_description_zh: "中文描述",
  nextin_login_button_zh: "中文按钮",
  nextin_login_title_vi: "Tiêu đề",
  nextin_login_description_vi: "Mô tả",
  nextin_login_button_vi: "Nút",
  nextin_login_title_en: "English title",
  nextin_login_description_en: "English description",
  nextin_login_button_en: "English button",
  nextin_login_icon_url: "",
  nextin_login_deep_link: "",
}

describe("Nextin 文案优先级", () => {
  it("按语言选择覆盖值", () => {
    expect(nextinCopy(base, "vi-VN").title).toBe("Tiêu đề")
    expect(nextinCopy(base, "zh-TW").button).toBe("中文按钮")
    expect(nextinCopy(base, "en-US").description).toBe("English description")
  })

  it("缺少语言覆盖时回退到统一文案", () => {
    const appearance = { ...base, nextin_login_title_zh: "  " }
    expect(nextinCopy(appearance, "zh-CN").title).toBe("统一标题")
    expect(nextinCopy(base, "ja-JP").title).toBe("统一标题")
  })

  it("统一文案也为空时返回空值，由 i18n 提供默认文案", () => {
    const appearance = {
      ...base,
      nextin_login_title: "",
      nextin_login_description: "",
      nextin_login_button: "",
      nextin_login_title_vi: "",
      nextin_login_description_vi: "",
      nextin_login_button_vi: "",
    }
    expect(nextinCopy(appearance, "vi-VN")).toEqual({
      title: undefined,
      description: undefined,
      button: undefined,
    })
  })
})
