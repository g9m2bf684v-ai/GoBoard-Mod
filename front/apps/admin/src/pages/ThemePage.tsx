import { Card, CardContent } from "@goboard/shared/components/card"
import { InputField } from "@goboard/shared/components/fields"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { settingsApi, type Settings, type SettingsGroup } from "../api/settings"
import { useSiteSettings } from "../site-settings"
import { AppearanceSettings } from "./settings/AppearanceSettings"
import { Section, SettingsForm, type GroupProps } from "./settings/SettingsForm"

// Theme configuration is a lightweight page for the React frontend: site name /
// logo, accent color, light/dark default and the plain-text notice. It does not
// port the old Vue external-theme runtime.
export function ThemePage() {
  const query = useQuery(async (signal) => {
    return settingsApi.get(signal)
  })
  return (
    <>
      <PageHeader
        title={t("主题配置")}
        description={t(
          "直接配置 React 用户端可用的站点名称、图标、主题色、默认深浅色与顶部公告。"
        )}
      />
      <QueryView query={query}>{(loaded) => <ThemeForms loaded={loaded} />}</QueryView>
    </>
  )
}

function ThemeForms({ loaded }: { loaded: Settings }) {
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
  return (
    <div className="grid max-w-3xl gap-6">
      <SettingsForm {...tab("site")}>
        {(fields) => (
          <Section title={t("站点品牌")}>
            <InputField
              label={t("站点名称")}
              {...fields.value("name")}
              maxLength={64}
              required
            />
            <InputField
              label={t("站点图标网址")}
              type="url"
              placeholder="https://"
              {...fields.value("logo_url")}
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
    </div>
  )
}
