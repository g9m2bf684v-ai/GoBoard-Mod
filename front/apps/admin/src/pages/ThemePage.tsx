import { Button } from "@goboard/shared/components/button"
import { Card, CardContent } from "@goboard/shared/components/card"
import {
  InputField,
  SelectField,
  SwitchField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { useEffect, useState } from "react"

import {
  legacyThemesApi,
  type LegacyTheme,
  type LegacyThemeList,
} from "../api/legacy-themes"
import { settingsApi, type Settings, type SettingsGroup } from "../api/settings"
import { useSiteSettings } from "../site-settings"
import { AppearanceSettings } from "./settings/AppearanceSettings"
import { LogoUploadField } from "./settings/LogoUploadField"
import { Section, SettingsForm, type GroupProps } from "./settings/SettingsForm"

// Theme configuration is a lightweight page for the React frontend: site name /
// logo, accent color, light/dark default and the plain-text notice. It does not
// port the old Vue external-theme runtime.
export function ThemePage() {
  const query = useQuery(async (signal) => {
    return settingsApi.get(signal)
  })
  const legacy = useQuery((signal) => legacyThemesApi.list(signal), "")
  return (
    <>
      <PageHeader
        title={t("主题配置")}
        description={t(
          "配置用户端主题、站点品牌、主题色、公告、自定义 HTML 与 Nextin 一键登录。"
        )}
      />
      <QueryView query={query}>
        {(loaded) => <ThemeForms loaded={loaded} legacy={legacy} />}
      </QueryView>
    </>
  )
}

function ThemeForms({
  loaded,
  legacy,
}: {
  loaded: Settings
  legacy: ReturnType<typeof useQuery<LegacyThemeList>>
}) {
  const { reload } = useSiteSettings()
  const [settings, setSettings] = useState(loaded)
  const tab = <Group extends SettingsGroup>(group: Group): GroupProps<Group> => ({
    group,
    settings: settings[group],
    onSaved: (group, saved) => {
      setSettings((current) => ({ ...current, [group]: saved }))
      if (group === "site" || group === "appearance") reload()
    },
  })
  const siteTab = tab("site")
  return (
    <div className="grid max-w-3xl gap-6">
      <SettingsForm {...siteTab}>
        {(fields) => (
          <Section title={t("站点品牌")}>
            <InputField
              label={t("站点名称")}
              {...fields.value("name")}
              maxLength={64}
              required
            />
            <LogoUploadField
              siteName={settings.site.name}
              value={settings.site.logo_url}
              onSaved={(site) => siteTab.onSaved("site", site)}
            />
            <InputField
              fieldClassName="sm:col-span-2"
              label={t("站点描述")}
              {...fields.value("description")}
              maxLength={255}
            />
          </Section>
        )}
      </SettingsForm>
      <AppearanceSettings
        {...tab("appearance")}
        site={settings.site}
        adminHost={settings.safe.admin_host}
        hosted={false}
      />
      <Card>
        <CardContent className="text-sm text-muted-foreground">
          {t(
            "主题配置只作用于当前 React 用户端。管理员与员工端使用固定界面，不加载外部主题包。"
          )}
        </CardContent>
      </Card>
      <LegacyThemeSection legacy={legacy} />
    </div>
  )
}

function LegacyThemeSection({
  legacy,
}: {
  legacy: ReturnType<typeof useQuery<LegacyThemeList>>
}) {
  const { pending, run } = useAction()
  const [enabled, setEnabled] = useState(false)
  const [active, setActive] = useState("")
  const list = legacy.data
  const themes = list?.themes ?? []
  const activeTheme = themes.find((theme) => theme.id === active)
  useEffect(() => {
    if (!list) return
    setEnabled(list.enabled)
    setActive(list.active || list.themes[0]?.id || "")
  }, [list])

  if (!list) {
    return (
      <Card>
        <CardContent className="text-sm text-muted-foreground">
          {legacy.error ?? t("正在加载旧主题…")}
        </CardContent>
      </Card>
    )
  }
  return (
    <Card>
      <CardContent className="grid gap-4">
        <div className="grid gap-1">
          <h2 className="font-medium">{t("旧版 Vue 主题（可选）")}</h2>
          <p className="text-sm text-muted-foreground">
            {t(
              "默认仍使用 React/TS 用户端。将旧主题目录放到 GOBOARD_THEME_DIR（或 web/themes）后，可在这里选择启用；未找到有效主题时自动回退 React/TS。"
            )}
          </p>
        </div>
        {themes.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            {t("未检测到旧版 Vue 主题。")}
          </p>
        ) : (
          <>
            <SwitchField
              label={t("启用旧版 Vue 主题")}
              checked={enabled}
              onChange={(event) => setEnabled(event.target.checked)}
            />
            <div className="flex flex-wrap items-end gap-2">
              <SelectField
                label={t("旧主题")}
                fieldClassName="min-w-56 flex-1"
                value={active}
                onChange={(event) => setActive(event.target.value)}
              >
                <option value="">{t("请选择")}</option>
                {themes.map((theme) => (
                  <option key={theme.id} value={theme.id}>
                    {theme.name} ({theme.id})
                  </option>
                ))}
              </SelectField>
              <Button
                disabled={pending}
                onClick={() =>
                  void run(async () => {
                    await legacyThemesApi.activate(enabled, active)
                    Toast.success(t("已保存旧主题选择"))
                    legacy.reload()
                  })
                }
              >
                {t("保存选择")}
              </Button>
            </div>
            {activeTheme && (
              <LegacyThemeConfigForm
                key={activeTheme.id}
                theme={activeTheme}
                onSaved={legacy.reload}
              />
            )}
          </>
        )}
      </CardContent>
    </Card>
  )
}

function LegacyThemeConfigForm({
  theme,
  onSaved,
}: {
  theme: LegacyTheme
  onSaved: () => void
}) {
  const [values, setValues] = useState<Record<string, string>>(theme.config)
  const { pending, run } = useAction()
  return (
    <form
      className="grid gap-3 border-t pt-4 sm:grid-cols-2"
      onSubmit={(event) => {
        event.preventDefault()
        void run(async () => {
          await legacyThemesApi.saveConfig(theme.id, values)
          Toast.success(t("已保存旧主题配置"))
          onSaved()
        })
      }}
    >
      {theme.fields.map((field) => {
        const value = values[field.field_name] ?? ""
        const update = (next: string) =>
          setValues((current) => ({ ...current, [field.field_name]: next }))
        if (field.field_type === "select") {
          return (
            <SelectField
              key={field.field_name}
              label={field.label || field.field_name}
              value={value}
              onChange={(event) => update(event.target.value)}
            >
              {Object.entries(field.select_options ?? {}).map(
                ([key, label]) => (
                  <option key={key} value={key}>
                    {label}
                  </option>
                )
              )}
            </SelectField>
          )
        }
        if (field.field_type === "textarea") {
          return (
            <TextareaField
              key={field.field_name}
              fieldClassName="sm:col-span-2"
              label={field.label || field.field_name}
              placeholder={field.placeholder}
              value={value}
              onChange={(event) => update(event.target.value)}
            />
          )
        }
        return (
          <InputField
            key={field.field_name}
            label={field.label || field.field_name}
            placeholder={field.placeholder}
            value={value}
            onChange={(event) => update(event.target.value)}
          />
        )
      })}
      <div className="sm:col-span-2">
        <Button type="submit" disabled={pending}>
          {pending ? t("保存中…") : t("保存旧主题配置")}
        </Button>
      </div>
    </form>
  )
}
