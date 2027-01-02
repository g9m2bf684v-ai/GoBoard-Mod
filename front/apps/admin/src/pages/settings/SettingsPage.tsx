import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Tabs } from "@goboard/shared/components/tabs"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import {
  DatabaseBackup,
  Globe2,
  HandCoins,
  Mail,
  MessageCircle,
  MonitorSmartphone,
  Palette,
  Send,
  Server,
  ShieldCheck,
  Smartphone,
  TicketPercent,
} from "lucide-react"
import { useEffect, useState } from "react"

import { plansApi, type Plan } from "../../api/plans"
import {
  settingsApi,
  type ServerInfo,
  type Settings,
  type SettingsGroup,
} from "../../api/settings"
import { basePath } from "../../base-path"
import { useSiteSettings } from "../../site-settings"
import { AppearanceSettings } from "./AppearanceSettings"
import { AppSettings } from "./AppSettings"
import { BackupSettings } from "./BackupSettings"
import { ClientSettings } from "./ClientSettings"
import { CrispSettings } from "./CrispSettings"
import { EmailSettings } from "./EmailSettings"
import { InviteSettings } from "./InviteSettings"
import { SafeSettings } from "./SafeSettings"
import { ServerClock } from "./server-clock"
import { ServerSettings } from "./ServerSettings"
import type { GroupProps } from "./SettingsForm"
import { SiteSettings } from "./SiteSettings"
import { SubscribeSettings } from "./SubscribeSettings"
import { TelegramSettings } from "./TelegramSettings"

export function SettingsPage() {
  const query = useQuery(async (signal) => {
    const [settings, plans] = await Promise.all([
      settingsApi.get(signal),
      plansApi.list(signal),
    ])
    return { settings, plans }
  })

  return (
    <>
      <PageHeader
        title={t("系统配置")}
        description={t("配置站点、节点、邮件、客户端等系统设置。")}
      />
      <QueryView query={query}>
        {({ settings, plans }) => (
          <SettingsTabs loaded={settings} plans={plans} />
        )}
      </QueryView>
    </>
  )
}

function SettingsTabs({
  loaded: { hosted, backup_available, server_time, ...loaded },
  plans,
}: {
  loaded: Settings & ServerInfo
  plans: Plan[]
}) {
  const { reload } = useSiteSettings()
  const [settings, setSettings] = useState(loaded)
  const [clock] = useState(() => new ServerClock(server_time))

  // 当前页面在后台路径下时，修改后原来的网址立即失效
  const adminPath = settings.safe.admin_path
  const moved =
    basePath === `/${loaded.safe.admin_path}/` &&
    adminPath !== loaded.safe.admin_path
  useEffect(() => {
    if (moved) window.location.replace(`/${adminPath}/settings?tab=safe`)
  }, [moved, adminPath])

  const tab = <Group extends SettingsGroup>(
    group: Group
  ): GroupProps<Group> => ({
    group,
    settings: settings[group],
    onSaved: (group, saved) => {
      setSettings((settings) => ({ ...settings, [group]: saved }))
      if (group === "site") reload()
    },
  })

  return (
    <Tabs
      label={t("系统设置")}
      tabs={[
        {
          value: "site",
          icon: Globe2,
          label: t("站点"),
          content: () => <SiteSettings {...tab("site")} plans={plans} />,
        },
        {
          value: "safe",
          icon: ShieldCheck,
          label: t("安全"),
          content: () => <SafeSettings {...tab("safe")} hosted={hosted} />,
        },
        {
          value: "subscribe",
          icon: TicketPercent,
          label: t("订阅"),
          content: () => <SubscribeSettings {...tab("subscribe")} />,
        },
        {
          value: "invite",
          icon: HandCoins,
          label: t("邀请佣金"),
          content: () => <InviteSettings {...tab("invite")} />,
        },
        {
          value: "server",
          icon: Server,
          label: t("节点"),
          content: () => <ServerSettings {...tab("server")} />,
        },
        {
          value: "email",
          icon: Mail,
          label: t("邮件"),
          content: () => <EmailSettings {...tab("email")} clock={clock} />,
        },
        {
          value: "telegram",
          icon: Send,
          label: "Telegram",
          content: () => <TelegramSettings {...tab("telegram")} />,
        },
        {
          value: "crisp",
          icon: MessageCircle,
          label: t("在线客服"),
          content: () => <CrispSettings {...tab("crisp")} />,
        },
        {
          value: "app",
          icon: Smartphone,
          label: "APP",
          content: () => <AppSettings {...tab("app")} />,
        },
        {
          value: "client",
          icon: MonitorSmartphone,
          label: t("客户端"),
          content: () => <ClientSettings {...tab("client")} />,
        },
        {
          value: "appearance",
          icon: Palette,
          label: t("外观"),
          content: () => (
            <AppearanceSettings
              {...tab("appearance")}
              site={settings.site}
              adminHost={settings.safe.admin_host}
              hosted={hosted}
            />
          ),
        },
        {
          value: "backup",
          icon: DatabaseBackup,
          label: t("备份"),
          content: () => (
            <BackupSettings
              {...tab("backup")}
              available={backup_available}
              clock={clock}
            />
          ),
        },
      ]}
    />
  )
}
