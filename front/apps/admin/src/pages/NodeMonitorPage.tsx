import { ActionMenu } from "@goboard/shared/components/action-menu"
import { DataList } from "@goboard/shared/components/data-list"
import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import { SelectField } from "@goboard/shared/components/fields"
import { HelpHint } from "@goboard/shared/components/help-hint"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { Badge } from "@goboard/shared/components/status-badge"
import { StatCard } from "@goboard/shared/components/stat-card"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { protocolNames } from "@goboard/shared/lib/protocol"
import { Traffic } from "@goboard/shared/lib/units"
import { useState } from "react"

import { serversApi, type ServerSummary } from "../api/servers"
import { v2nodeApi } from "../api/v2node"
import { useListParams } from "../use-list-params"
import { LoadChart } from "./LoadChart"
import { Load, ServerStateBadge, serverStates } from "./server-parts"

const REFRESH_MS = 30_000

export function NodeMonitorPage() {
  const { params, setFilter } = useListParams()
  const filter = {
    q: params.get("q") ?? "",
    state: params.get("state") ?? "",
  }
  const query = useQuery(async (signal) => {
    const [servers, machines] = await Promise.all([
      serversApi.list(signal),
      v2nodeApi.machines(signal),
    ])
    return { servers, machines }
  })
  useAutoRefresh(query, false, REFRESH_MS)
  const [detail, setDetail] = useState<ServerSummary>()

  const all = query.data?.servers ?? []
  const machines = query.data?.machines ?? []
  const needle = filter.q.trim().toLowerCase()
  const rows = all.filter(
    (server) =>
      (!filter.state || server.state === filter.state) &&
      (!needle ||
        server.name.toLowerCase().includes(needle) ||
        server.host.toLowerCase().includes(needle) ||
        String(server.node_id ?? "").includes(needle))
  )
  const parents = all.filter(({ parent_id }) => parent_id === null)
  const online = parents.filter(({ state }) => state !== "offline").length
  const normal = parents.filter(({ state }) => state === "normal").length
  const onlineMachines = machines.filter(({ online }) => online).length
  const machineOf = (server: ServerSummary) =>
    machines.find(({ server_ids }) => server_ids.includes(server.id))

  return (
    <>
      <PageHeader
        title={t("节点监控")}
        description={
          <span className="inline-flex items-start gap-1">
            {t("实时查看节点在线状态、流量与负载。")}
            <HelpHint label={t("说明")}>
              {t(
                "基于节点拉取配置、上报流量与负载的数据实时查看运行状态；每 {{seconds}} 秒自动刷新。",
                { seconds: REFRESH_MS / 1000 }
              )}
            </HelpHint>
          </span>
        }
      />
      <QueryView query={query}>
        {() => (
          <>
            <ul className="mb-6 grid grid-cols-2 gap-3 lg:grid-cols-4">
              <StatCard
                label={t("节点总数")}
                value={I18n.number(parents.length)}
              />
              <StatCard
                label={t("在线节点")}
                value={I18n.number(online)}
              />
              <StatCard
                label={t("正常上报")}
                value={I18n.number(normal)}
              />
              <StatCard
                label={t("在线节点机")}
                value={`${I18n.number(onlineMachines)} / ${I18n.number(machines.length)}`}
              />
            </ul>
            <ListFilters
              className="lg:grid-cols-[minmax(0,24rem)_12rem]"
              count={[filter.state].filter(Boolean).length}
              search={
                <SearchForm
                  label={t("名称、地址或节点 ID")}
                  value={filter.q}
                  onSearch={(q) => setFilter("q", q)}
                />
              }
            >
              <SelectField
                label={t("状态")}
                value={filter.state}
                onChange={({ target }) => setFilter("state", target.value)}
              >
                <option value="">{t("全部")}</option>
                {Object.entries(serverStates).map(([value, item]) => (
                  <option key={value} value={value}>
                    {t(item.label)}
                  </option>
                ))}
              </SelectField>
            </ListFilters>
            <DataList
              label={t("节点监控")}
              rows={rows}
              rowKey={(server) => server.id}
              empty={t("没有符合条件的节点")}
              columns={[
                {
                  header: t("状态"),
                  cell: (server) => <ServerStateBadge state={server.state} />,
                },
                {
                  header: t("节点"),
                  long: true,
                  cell: (server) => (
                    <span className="grid gap-0.5">
                      <bdi className="font-medium">{server.name}</bdi>
                      <span className="text-xs text-muted-foreground">
                        {t(protocolNames[server.protocol])} ·{" "}
                        {server.parent_id === null
                          ? `${server.host}:${server.port}`
                          : t("子节点")}
                      </span>
                    </span>
                  ),
                },
                {
                  header: t("在线用户"),
                  cell: (server) =>
                    server.parent_id === null
                      ? I18n.number(server.online_users)
                      : "—",
                },
                {
                  header: t("最近拉取"),
                  cell: (server) =>
                    server.last_pull_at ? (
                      <DateTimeText iso={server.last_pull_at} />
                    ) : (
                      "—"
                    ),
                },
                {
                  header: t("最近上报"),
                  cell: (server) =>
                    server.last_push_at ? (
                      <DateTimeText iso={server.last_push_at} />
                    ) : (
                      "—"
                    ),
                },
                {
                  header: t("负载"),
                  long: true,
                  cell: (server) =>
                    server.status ? (
                      <Load status={server.status} />
                    ) : (
                      "—"
                    ),
                },
                {
                  header: t("节点机"),
                  long: true,
                  cell: (server) => {
                    const machine = machineOf(server)
                    return machine ? (
                      <span>
                        <bdi>{machine.name}</bdi>
                        {machine.version && (
                          <span className="ms-1 text-xs text-muted-foreground">
                            v{machine.version}
                          </span>
                        )}
                      </span>
                    ) : (
                      "—"
                    )
                  },
                },
                {
                  header: t("流量"),
                  long: true,
                  cell: (server) =>
                    server.parent_id === null
                      ? Traffic.format(server.upload + server.download)
                      : "—",
                },
              ]}
              actions={(server) =>
                server.parent_id === null ? (
                  <ActionMenu
                    label={t("更多操作 {{name}}", { name: server.name })}
                    actions={[
                      {
                        label: t("查看负载"),
                        onSelect: () => setDetail(server),
                      },
                    ]}
                  />
                ) : null
              }
            />
            {detail && (
              <Modal
                title={t("节点负载：{{name}}", { name: detail.name })}
                className="sm:max-w-3xl"
                onClose={() => setDetail(undefined)}
              >
                <ModalBody className="grid gap-4">
                  <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                    <ServerStateBadge state={detail.state} />
                    <span>
                      {t(protocolNames[detail.protocol])} · {detail.host}:
                      {detail.port}
                    </span>
                    {detail.last_seen_at && (
                      <Badge tone="neutral">
                        {t("最近活动")}{" "}
                        <DateTimeText iso={detail.last_seen_at} />
                      </Badge>
                    )}
                  </div>
                  <LoadChart
                    load={(hours, signal) =>
                      serversApi.loads(detail.id, hours, signal)
                    }
                  />
                </ModalBody>
              </Modal>
            )}
          </>
        )}
      </QueryView>
    </>
  )
}
