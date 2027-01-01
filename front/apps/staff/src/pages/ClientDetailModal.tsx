import { Button } from "@goboard/shared/components/button"
import { CopyButton } from "@goboard/shared/components/copy-button"
import {
  ConfirmDialog,
  FormModal,
  Modal,
  ModalBody,
} from "@goboard/shared/components/dialog"
import { TextareaField } from "@goboard/shared/components/fields"
import { OrderStatusBadge } from "@goboard/shared/components/order"
import { DateTimeText, Details } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { StatusBadge } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Paging } from "@goboard/shared/lib/paging"
import { Limit, Traffic } from "@goboard/shared/lib/units"
import { useState } from "react"
import { Link } from "react-router"

import {
  staffApi,
  type Device,
  type StaffClientStatus,
} from "../api/staff"
import { ClientModeNote, useClientOnly } from "../site-config"
import { CreateOrderDialog } from "./CreateOrderDialog"

const statusMap: Record<StaffClientStatus, "active" | "expired" | "exhausted" | "banned"> = {
  active: "active",
  expired: "expired",
  traffic: "exhausted",
  banned: "banned",
}

function deviceStatus(status: number) {
  switch (status) {
    case 1:
      return t("在线")
    case 2:
      return t("已退出")
    case 3:
      return t("已踢出")
    case 4:
      return t("等待中")
    default:
      return t("未知")
  }
}

export function ClientDetailModal({
  pubid,
  onClose,
  onChanged,
}: {
  pubid: number
  onClose: () => void
  onChanged: () => void
}) {
  const clientOnly = useClientOnly()
  const detail = useQuery((signal) => staffApi.client(pubid, signal), String(pubid))
  const devices = useQuery((signal) => staffApi.devices(pubid, signal), String(pubid))
  const orders = useQuery(
    (signal) => staffApi.orders(new Paging(1, 5), { client: pubid }, signal),
    String(pubid)
  )
  const [confirm, setConfirm] = useState<"password" | "subscription" | "ban" | "unban">()
  const [kick, setKick] = useState<Device>()
  const [notesOpen, setNotesOpen] = useState(false)
  const [secret, setSecret] = useState<{ label: string; value: string }>()
  const [ordering, setOrdering] = useState(false)

  return (
    <>
      <Modal title={t("客户详情")} onClose={onClose}>
        <ModalBody className="grid gap-5">
          <QueryView query={detail}>
            {(client) => (
              <>
                <div className="flex flex-wrap items-center gap-2">
                  <StatusBadge status={statusMap[client.status]} />
                  <span className="text-xs text-muted-foreground">
                    {t("公开 ID")} {client.id}
                  </span>
                </div>
                <Details
                  items={[
                    [t("邮箱"), client.email],
                    [t("套餐", { context: "item" }), client.display_name || t("没有套餐")],
                    [t("到期时间"), client.expired_at ? <DateTimeText iso={client.expired_at} /> : "—"],
                    [t("流量"), client.traffic_limit > 0
                      ? `${Traffic.format(client.upload + client.download)} / ${Traffic.format(client.traffic_limit)}`
                      : `${Traffic.format(client.upload + client.download)} / ∞`],
                    [t("IP 在线"), client.alive_ip],
                    [
                      t("设备"),
                      Limit.devicesUsage(
                        client.device_count,
                        client.effective_device_limit
                      ),
                    ],
                    [t("注册时间"), <DateTimeText iso={client.created_at} />],
                    [t("最后在线"), client.last_online_at ? <DateTimeText iso={client.last_online_at} /> : "—"],
                    [t("备注"), client.remarks || "—"],
                  ]}
                />
                <ClientModeNote />
                {secret && (
                  <div className="grid gap-2 rounded-lg border bg-muted/30 p-3">
                    <p className="text-sm font-medium">{secret.label}</p>
                    <code className="break-all text-xs">{secret.value}</code>
                    <CopyButton text={secret.value} label={t("复制")} />
                    <p className="text-xs text-muted-foreground">
                      {t("该内容只显示一次，请立即保存。")}
                    </p>
                  </div>
                )}
                <div className="flex flex-wrap gap-2">
                  {!clientOnly && client.subscribe_url && (
                    <CopyButton text={client.subscribe_url} label={t("复制订阅地址")} />
                  )}
                  <Button variant="outline" onClick={() => setConfirm("password")}>
                    {t("重置密码")}
                  </Button>
                  <Button variant="outline" onClick={() => setConfirm("subscription")}>
                    {t("重置 UUID")}
                  </Button>
                  <Button variant="outline" onClick={() => setNotesOpen(true)}>
                    {t("编辑备注")}
                  </Button>
                  <Button variant="outline" onClick={() => setOrdering(true)}>
                    {t("分配订单")}
                  </Button>
                  {client.banned ? (
                    <Button onClick={() => setConfirm("unban")}>{t("解封")}</Button>
                  ) : (
                    <Button variant="destructive" onClick={() => setConfirm("ban")}>
                      {t("封禁")}
                    </Button>
                  )}
                </div>
              </>
            )}
          </QueryView>

          <section className="grid gap-2">
            <h3 className="font-medium">{t("设备")}</h3>
            <QueryView query={devices}>
              {(list) =>
                list.items.length === 0 ? (
                  <p className="text-sm text-muted-foreground">{t("暂无设备")}</p>
                ) : (
                  <ul className="divide-y rounded-lg border">
                    {list.items.map((device) => (
                      <li key={device.id} className="flex min-w-0 items-center gap-2 px-3 py-2">
                        <div className="min-w-0 flex-1">
                          <p className="truncate text-sm font-medium">
                            {device.name || device.device_id}
                          </p>
                          <p className="truncate text-xs text-muted-foreground">
                            {device.ip} · {deviceStatus(device.status)}
                          </p>
                        </div>
                        {device.status === 1 || device.status === 2 ? (
                          <Button variant="outline" size="sm" onClick={() => setKick(device)}>
                            {t("踢出设备")}
                          </Button>
                        ) : null}
                      </li>
                    ))}
                  </ul>
                )
              }
            </QueryView>
          </section>

          <section className="grid gap-2">
            <div className="flex items-center justify-between gap-2">
              <h3 className="font-medium">{t("最近订单")}</h3>
              <Link to={`/orders?client=${pubid}`} className="text-sm text-primary hover:underline">
                {t("查看全部")}
              </Link>
            </div>
            <QueryView query={orders}>
              {(data) =>
                data.items.length === 0 ? (
                  <p className="text-sm text-muted-foreground">{t("暂无订单")}</p>
                ) : (
                  <ul className="divide-y rounded-lg border">
                    {data.items.map((order) => (
                      <li key={order.id} className="grid gap-1 px-3 py-2 text-sm">
                        <div className="flex min-w-0 items-center gap-2">
                          <span className="min-w-0 flex-1 truncate font-mono text-xs">
                            {order.order_no}
                          </span>
                          <OrderStatusBadge status={order.status} />
                        </div>
                        <div className="flex flex-wrap gap-x-3 gap-y-0.5 text-xs text-muted-foreground">
                          <span>{order.plan_name}</span>
                          <span>{Money.format(order.total_amount + order.handling_amount)}</span>
                          <span>
                            {t("预计佣金")} {Money.format(order.commission_amount)}
                          </span>
                          <DateTimeText iso={order.created_at} />
                        </div>
                      </li>
                    ))}
                  </ul>
                )
              }
            </QueryView>
          </section>
        </ModalBody>
      </Modal>

      {confirm && (
        <ConfirmDialog
          title={
            confirm === "password"
              ? t("重置该客户的密码？")
              : confirm === "subscription"
                ? t("重置该客户的 UUID 和订阅？")
                : confirm === "ban"
                  ? t("封禁该客户？")
                  : t("解除该客户的封禁？")
          }
          description={
            confirm === "password"
              ? t("旧密码和全部会话将立即失效，新密码只显示一次。")
              : confirm === "subscription"
                ? t("旧订阅地址和 UUID 将失效，Telegram 绑定也会解除。")
                : confirm === "ban"
                  ? t("该客户会立即下线且无法登录，设备名额会被释放。")
                  : t("该客户可以重新登录。")
          }
          confirmLabel={t("确认")}
          onClose={() => setConfirm(undefined)}
          onConfirm={async () => {
            if (confirm === "password") {
              const result = await staffApi.resetClientPassword(pubid)
              setSecret({ label: t("新密码"), value: result.password })
              Toast.success(t("密码已重置"))
            } else if (confirm === "subscription") {
              const result = await staffApi.resetClientSubscription(pubid)
              if (result.subscribe_url) {
                setSecret({ label: t("新订阅地址"), value: result.subscribe_url })
              } else {
                setSecret(undefined)
              }
              Toast.success(t("订阅凭据已重置"))
            } else {
              await staffApi.setClientBanned(pubid, confirm === "ban")
              Toast.success(confirm === "ban" ? t("已封禁客户") : t("已解封客户"))
            }
            setConfirm(undefined)
            detail.reload()
            devices.reload()
            orders.reload()
            onChanged()
          }}
        />
      )}

      {ordering && detail.data && (
        <CreateOrderDialog
          client={{ id: detail.data.id, email: detail.data.email }}
          onClose={() => setOrdering(false)}
          onDone={() => {
            setOrdering(false)
            Toast.success(t("订单已创建"))
            orders.reload()
            onChanged()
          }}
        />
      )}

      {kick && (
        <ConfirmDialog
          title={t("踢出设备？")}
          description={t("设备将立即失去登录会话和订阅节点，名额立即释放。")}
          confirmLabel={t("踢出")}
          onClose={() => setKick(undefined)}
          onConfirm={async () => {
            await staffApi.kickDevice(pubid, kick.id)
            Toast.success(t("已踢出设备"))
            setKick(undefined)
            devices.reload()
            onChanged()
          }}
        />
      )}

      {notesOpen && detail.data && (
        <FormModal
          title={t("编辑客户备注")}
          onClose={() => setNotesOpen(false)}
          onSubmit={async (values) => {
            await staffApi.setClientNotes(pubid, values.text("remarks"))
            Toast.success(t("备注已保存"))
            setNotesOpen(false)
            detail.reload()
            onChanged()
          }}
        >
          <TextareaField
            label={t("备注")}
            name="remarks"
            defaultValue={detail.data.remarks}
            maxLength={500}
          />
        </FormModal>
      )}
    </>
  )
}
