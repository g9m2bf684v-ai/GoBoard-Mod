import type { Language } from "@goboard/shared/lib/i18n"

import type { SiteConfig } from "../../api/site"

type Appearance = SiteConfig["appearance"]
type Copy = { title?: string; description?: string; button?: string }

// 按用户语言取出 Nextin 文案的显式覆盖值。zh-TW 与简体中文共用 zh 覆盖。
export function nextinCopy(
  appearance: Appearance,
  language: Language
): Copy {
  const key =
    language === "zh-CN" || language === "zh-TW"
      ? "zh"
      : language === "vi-VN"
        ? "vi"
        : language === "en-US"
          ? "en"
          : undefined
  const localized: Copy | undefined =
    key === "zh"
      ? {
          title: appearance.nextin_login_title_zh,
          description: appearance.nextin_login_description_zh,
          button: appearance.nextin_login_button_zh,
        }
      : key === "vi"
        ? {
            title: appearance.nextin_login_title_vi,
            description: appearance.nextin_login_description_vi,
            button: appearance.nextin_login_button_vi,
          }
        : key === "en"
          ? {
              title: appearance.nextin_login_title_en,
              description: appearance.nextin_login_description_en,
              button: appearance.nextin_login_button_en,
            }
          : undefined
  return {
    title:
      localized?.title?.trim() ||
      appearance.nextin_login_title?.trim() ||
      undefined,
    description:
      localized?.description?.trim() ||
      appearance.nextin_login_description?.trim() ||
      undefined,
    button:
      localized?.button?.trim() ||
      appearance.nextin_login_button?.trim() ||
      undefined,
  }
}
