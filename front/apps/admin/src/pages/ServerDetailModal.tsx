import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import { DateTimeText, Details } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { protocolNames } from "@goboard/shared/lib/protocol"
import { Limit } from "@goboard/shared/lib/units"
import type { ReactNode } from "react"

import { serversApi, type ServerDetail } from "../api/servers"
import { settingsApi } from "../api/settings"
import { v2nodeApi } from "../api/v2node"
import { LoadChart } from "./LoadChart"
import { NodeIntegration } from "./NodeIntegration"
import {
  loadItems,
  ServerRate,
  ServerStateBadge,
  ServerTraffic,
} from "./server-parts"

export function ServerDetailModal({
  id,
  names,
  onClose,
}: {
  id: number
  // 全部节点的名称，用于显示父节点
  names: ReadonlyMap<number, string>
  onClose: () => void
}) {
  const query = useQuery(async (signal) => {
    const [server, settings] = await Promise.all([
      serversApi.get(id, signal),
      settingsApi.get(signal),
    ])
    const v2node =
      server.parent_id === null
        ? await v2nodeApi.nodeSettings(id, signal)
        : undefined
    return {
      server,
      siteUrl: settings.site.site_url,
      installScriptURL: settings.server.node_install_script_url,
      v2node,
    }
  })

  return (
    <Modal title={t("节点详情")} className="max-w-4xl" onClose={onClose}>
      <ModalBody>
        <QueryView query={query}>
          {({ server, siteUrl, installScriptURL, v2node }) => (
            <div className="grid gap-6 md:grid-cols-2">
              <Status server={server} />
              {server.parent_id === null ? (
                <NodeIntegration
                  siteUrl={siteUrl}
                  server={server}
                  v2node={v2node}
                  installScriptURL={installScriptURL}
                  onResetConfigToken={async () => {
                    await serversApi.resetConfigToken(id)
                    query.reload()
                  }}
                />
              ) : (
                <section className="grid min-w-0 content-start gap-3">
                  <h2 className="font-medium">{t("对接配置")}</h2>
                  <p className="text-sm wrap-anywhere text-muted-foreground">
                    {t(
                      "子节点通过父节点“{{name}}”对接，流量计入父节点，并按父节点的倍率计费。",
                      { name: names.get(server.parent_id) ?? "" }
                    )}
                  </p>
                </section>
              )}
              <div className="min-w-0 md:col-span-2">
                <LoadChart
                  load={(hours, signal) => serversApi.loads(id, hours, signal)}
                />
              </div>
            </div>
          )}
        </QueryView>
      </ModalBody>
    </Modal>
  )
}

function Status({ server }: { server: ServerDetail }) {
  const time = (iso: string | null) =>
    iso === null ? t("无") : <DateTimeText iso={iso} />
  const items: [string, ReactNode][] = [
    [t("状态"), <ServerStateBadge state={server.state} />],
    [
      t("最近在线"),
      server.last_seen_at === null ? t("从未对接") : time(server.last_seen_at),
    ],
    [t("最近拉取"), time(server.last_pull_at)],
    [t("最近上报"), time(server.last_push_at)],
    [t("协议"), protocolNames[server.protocol]],
    [t("地址"), `${server.host}:${server.port}`],
    [t("倍率"), <ServerRate server={server} />],
    [t("限速"), Limit.speed(server.speed_limit)],
    [t("在线用户"), I18n.number(server.online_users)],
  ]
  if (server.parent_id === null) {
    items.push([t("累计流量"), <ServerTraffic server={server} />])
  }
  if (server.traffic_reset_at !== null) {
    items.push([t("下次重置流量"), time(server.traffic_reset_at)])
  }
  if (server.status) items.push(...loadItems(server.status))

  return (
    <section className="grid min-w-0 content-start gap-3">
      <h2 className="font-medium wrap-anywhere">{server.name}</h2>
      <Details items={items} />
    </section>
  )
}
