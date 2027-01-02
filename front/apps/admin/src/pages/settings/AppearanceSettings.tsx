import {
  InputField,
  SelectField,
  SwitchField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { TagsField } from "@goboard/shared/components/tags-field"
import { ThemePicker } from "@goboard/shared/components/theme-provider"
import { msg, t } from "@goboard/shared/lib/i18n"
import { useEffect, useState } from "react"

import type { SiteSettings } from "../../api/settings"
import { AppearancePreview } from "./AppearancePreview"
import { SeasonField } from "./SeasonField"
import { Section, SettingsForm, type GroupProps } from "./SettingsForm"
import { ThemeFamilyField } from "./ThemeFamilyField"

export function AppearanceSettings({
  site,
  adminHost,
  hosted,
  ...props
}: GroupProps<"appearance"> & {
  site: SiteSettings
  adminHost: string
  hosted: boolean
}) {
  const [theme, setTheme] = useState<string>(props.settings.theme_color)
  const [themeId, setThemeId] = useState<string>(props.settings.theme_id)
  const [background, setBackground] = useState(props.settings.background_url)
  const [html, setHtml] = useState(props.settings.custom_html)
  useEffect(() => setThemeId(props.settings.theme_id), [props.settings.theme_id])
  return (
    <SettingsForm {...props}>
      {(fields) => (
        <>
          <Section title={t("用户端主题")}>
            <ThemeFamilyField
              name="theme_id"
              value={themeId}
              onChange={setThemeId}
            />
            {themeId === "ez-goboard" && (
              <SeasonField
                value={props.settings.ez_season}
                effect={props.settings.ez_season_effect}
              />
            )}
          </Section>
          <Section title={t("用户端外观")}>
            <fieldset className="min-w-0 sm:col-span-2">
              <legend className="mb-2 text-sm font-medium">{t("主题色")}</legend>
              <ThemePicker value={theme} onChange={setTheme} />
              <input type="hidden" name="theme_color" value={theme} />
            </fieldset>
            <SwitchField
              label={t("允许用户自定义主题色")}
              {...fields.checked("allow_custom_theme")}
            />
            <SelectField
              label={t("默认深浅色")}
              {...fields.select("default_color_mode")}
            >
              <option value="system">{t("跟随系统")}</option>
              <option value="light">{t("浅色")}</option>
              <option value="dark">{t("深色")}</option>
            </SelectField>
            <InputField
              label={t("背景图网址")}
              {...fields.value("background_url")}
              type="url"
              maxLength={2048}
              placeholder="https://"
              onChange={(event) => setBackground(event.target.value.trim())}
            />
            <AppearancePreview
              theme={theme}
              background={background}
              site={site}
            />
          </Section>
          <Section title={t("站点公告")}>
            <TextareaField
              fieldClassName="sm:col-span-2"
              label={t("顶部公告（纯文本）")}
              rows={4}
              maxLength={500}
              {...fields.value("custom_notice")}
            />
          </Section>
          <Section title={t("自定义 HTML")}>
            <TextareaField
              fieldClassName="sm:col-span-2"
              label={t("插入用户端页面底部的内容")}
              aria-describedby="custom-html-warning"
              className="font-mono"
              rows={8}
              {...fields.value("custom_html")}
              onChange={(event) => setHtml(event.target.value)}
            />
            <p
              id="custom-html-warning"
              className="text-sm text-muted-foreground sm:col-span-2"
            >
              {t("保存后，其中的脚本会在所有用户的浏览器中执行。")}
              {html.trim() && !adminHost && (
                <span className="mt-1 block text-foreground">
                  {t(
                    "第三方脚本能读取同域名下的后台登录状态，建议在“安全”中设置后台域名。"
                  )}
                </span>
              )}
            </p>
            {hosted && (
              <TagsField
                fieldClassName="sm:col-span-2"
                label={t("允许脚本加载内容的网址")}
                placeholder="https://*.example.com"
                {...fields.list("external_origins")}
              />
            )}
          </Section>
          <Section title={t("Nextin 一键登录")}>
            <SwitchField
              label={t("启用 Nextin 一键登录")}
              {...fields.checked("nextin_login_enabled")}
            />
            <p className="text-sm text-muted-foreground sm:col-span-2">
              {t(
                "仅 EZ-GoBoard 主题在首页显示该卡片。卡片会携带当前登录令牌，跳转到 Nextin App。"
              )}
            </p>
            <InputField
              label={t("Nextin 站点标识")}
              {...fields.value("nextin_site_identifier")}
              maxLength={128}
              autoComplete="off"
              spellCheck={false}
              placeholder="site_identifier"
              aria-describedby="nextin-site-hint"
            />
            <InputField
              label={t("Nextin 图标网址")}
              {...fields.value("nextin_login_icon_url")}
              type="url"
              maxLength={2048}
              placeholder="https://"
            />
            <p id="nextin-site-hint" className="text-xs text-muted-foreground sm:col-span-2">
              {t(
                "站点标识由 @NextinApp_bot 分配。图标留空时使用内置 Nextin 图标。"
              )}
            </p>
            <p className="text-xs text-muted-foreground sm:col-span-2">
              {t("标题、描述和按钮留空时，按用户当前语言自动显示；填写后作为所有语言的统一文案。")}
            </p>
            <InputField
              fieldClassName="sm:col-span-2"
              label={t("Nextin 卡片标题")}
              {...fields.value("nextin_login_title")}
              maxLength={80}
            />
            <TextareaField
              fieldClassName="sm:col-span-2"
              label={t("Nextin 卡片描述")}
              {...fields.value("nextin_login_description")}
              rows={2}
              maxLength={240}
            />
            <InputField
              fieldClassName="sm:col-span-2"
              label={t("Nextin 按钮文字")}
              {...fields.value("nextin_login_button")}
              maxLength={40}
            />
            <InputField
              fieldClassName="sm:col-span-2"
              label={t("Nextin 深链模板")}
              {...fields.value("nextin_login_deep_link")}
              className="font-mono text-sm"
              maxLength={1024}
              autoComplete="off"
              spellCheck={false}
              placeholder="nextin://install-config?siteIdentifier={siteIdentifier}&authData={authData}"
              aria-describedby="nextin-link-hint"
            />
            <p id="nextin-link-hint" className="text-xs text-muted-foreground sm:col-span-2">
              {t(
                "支持 {siteIdentifier}、{authData}、{apiDomain} 占位符，启用时必须包含 {authData}。深链会暴露当前登录令牌，请只配置可信地址。"
              )}
            </p>
          </Section>
          <Section title={t("Nextin 文案按语言覆盖")}>
            <p className="text-xs text-muted-foreground sm:col-span-2">
              {t("留空时使用统一文案；统一文案也留空时按用户语言自动显示。")}
            </p>
            <div className="grid gap-4 sm:col-span-2 md:grid-cols-3">
              {([
                { code: "zh", label: msg("简体中文") },
                { code: "vi", label: msg("越南语") },
                { code: "en", label: msg("英语") },
              ] as const).map(({ code, label }) => (
                <div
                  key={code}
                  className="grid content-start gap-3 rounded-lg border bg-muted/30 p-3"
                >
                  <p className="text-sm font-medium">{t(label)}</p>
                  <InputField
                    label={t("标题")}
                    {...fields.value(`nextin_login_title_${code}` as const)}
                    maxLength={80}
                  />
                  <TextareaField
                    label={t("描述")}
                    {...fields.value(`nextin_login_description_${code}` as const)}
                    rows={2}
                    maxLength={240}
                  />
                  <InputField
                    label={t("按钮文字")}
                    {...fields.value(`nextin_login_button_${code}` as const)}
                    maxLength={40}
                  />
                </div>
              ))}
            </div>
          </Section>
        </>
      )}
    </SettingsForm>
  )
}
