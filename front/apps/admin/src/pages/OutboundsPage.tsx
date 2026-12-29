import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { outboundsApi, type Outbound } from "../api/routes"
import { OutboundModal, outboundTypes } from "./OutboundModal"

type OutboundDialog =
  | { kind: "create" }
  | { kind: "edit" | "delete"; outbound: Outbound }

// Outbounds are the external proxy endpoints used by route rules. They are kept
// in the same screen family as routing rules but exposed as their own menu item
// for parity with the upstream menu.
export function OutboundsPage() {
  const query = useQuery((signal) => outboundsApi.list(signal))
  const [dialog, setDialog] = useState<OutboundDialog>()
  const close = () => setDialog(undefined)
  const done = () => {
    close()
    query.reload()
  }
  return (
    <>
      <PageHeader
        title={t("外部节点")}
        description={t("路由规则可用的外部代理出站节点。")}
      >
        <Button onClick={() => setDialog({ kind: "create" })}>
          {t("新建外部节点")}
        </Button>
      </PageHeader>
      <QueryView query={query}>
        {(outbounds) => (
          <DataList
            label={t("外部节点")}
            rows={outbounds}
            rowKey={(outbound) => outbound.id}
            empty={t("暂无外部节点")}
            columns={[
              {
                header: t("名称"),
                cell: (outbound) => <bdi>{outbound.name}</bdi>,
              },
              {
                header: t("类型"),
                cell: ({ type }) => t(outboundTypes[type].label),
              },
              {
                header: t("地址"),
                long: true,
                cell: ({ settings }) =>
                  `${settings.server}:${settings.port}`,
              },
              {
                header: t("规则数"),
                cell: ({ rule_count }) => rule_count,
              },
            ]}
            actions={(outbound) => (
              <span className="flex justify-end gap-1">
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setDialog({ kind: "edit", outbound })}
                >
                  {t("编辑")}
                </Button>
                <Button
                  variant="destructive"
                  size="sm"
                  onClick={() => setDialog({ kind: "delete", outbound })}
                >
                  {t("删除")}
                </Button>
              </span>
            )}
          />
        )}
      </QueryView>
      {dialog?.kind === "create" || dialog?.kind === "edit" ? (
        <OutboundModal
          outbound={dialog.kind === "edit" ? dialog.outbound : undefined}
          onClose={close}
          onDone={done}
        />
      ) : null}
      {dialog?.kind === "delete" ? (
        <ConfirmDialog
          title={t("删除出站“{{name}}”？", { name: dialog.outbound.name })}
          description={t("删除后无法恢复。")}
          confirmLabel={t("删除")}
          onClose={close}
          onConfirm={async () => {
            await outboundsApi.delete(dialog.outbound.id)
            done()
          }}
        />
      ) : null}
    </>
  )
}
