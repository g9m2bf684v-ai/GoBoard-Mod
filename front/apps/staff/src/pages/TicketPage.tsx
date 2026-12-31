import { Button } from "@goboard/shared/components/button"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { controlClass } from "@goboard/shared/components/input"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { ArrowLeft, Send, XCircle } from "lucide-react"
import { useState, type FormEvent } from "react"
import { Link, useParams } from "react-router"

import { newRequestId } from "../api/client"
import { staffApi } from "../api/staff"

export function TicketPage() {
  const { id = "" } = useParams()
  const ticketID = Number(id)
  const [content, setContent] = useState("")
  const [closing, setClosing] = useState(false)
  const { pending, run } = useAction()
  const ticket = useQuery(
    (signal) => staffApi.ticket(ticketID, 0, signal),
    id
  )

  function send(event: FormEvent) {
    event.preventDefault()
    const text = content.trim()
    if (!text || pending) return
    void run(async () => {
      try {
        await staffApi.replyTicket(ticketID, newRequestId(), text)
        setContent("")
        Toast.success(t("回复已发送"))
        ticket.reload()
      } catch (error) {
        Toast.error(ApiError.messageOf(error))
      }
    })
  }

  return (
    <>
      <PageHeader title={t("工单详情")}>
        <Button variant="outline" render={<Link to="/tickets" />}>
          <ArrowLeft />
          {t("返回工单")}
        </Button>
      </PageHeader>
      <QueryView query={ticket}>
        {({ ticket: item, messages }) => {
          const closed = item.status === "closed"
          return (
            <div className="grid gap-4">
              <div className="flex flex-wrap items-start justify-between gap-3 rounded-xl border bg-background p-4">
                <div className="min-w-0">
                  <h2 className="font-medium wrap-anywhere">{item.subject}</h2>
                  <p className="mt-1 text-sm text-muted-foreground">
                    <bdi>{item.email}</bdi> · {t("公开 ID")} {item.client_id}
                  </p>
                </div>
                <div className="flex shrink-0 flex-wrap items-center gap-2">
                  {item.status === "closed" ? (
                    <Badge tone="neutral">{t("已关闭")}</Badge>
                  ) : item.reply_status === "waiting" ? (
                    <Badge tone="warning">{t("待处理")}</Badge>
                  ) : (
                    <Badge tone="good">{t("已回复")}</Badge>
                  )}
                  {!closed && (
                    <Button variant="outline" onClick={() => setClosing(true)}>
                      <XCircle />
                      {t("关闭工单")}
                    </Button>
                  )}
                </div>
              </div>

              <div className="flex max-h-[55dvh] min-h-48 flex-col gap-3 overflow-y-auto rounded-xl border bg-muted/20 p-4">
                {messages.length === 0 ? (
                  <p className="text-sm text-muted-foreground">{t("暂无消息")}</p>
                ) : (
                  messages.map((message) => (
                    <div
                      key={message.id}
                      className={`flex ${message.from_admin ? "justify-end" : "justify-start"}`}
                    >
                      <div
                        className={`max-w-[85%] rounded-xl px-3 py-2 text-sm ${
                          message.from_admin
                            ? "bg-primary text-primary-foreground"
                            : "bg-background ring-1 ring-foreground/10"
                        }`}
                      >
                        <p className="whitespace-pre-wrap break-words">{message.content}</p>
                        <p className="mt-1 text-[10px] opacity-70">
                          <DateTimeText iso={message.created_at} />
                        </p>
                      </div>
                    </div>
                  ))
                )}
              </div>

              {closed ? (
                <p className="rounded-xl border bg-muted/30 p-4 text-sm text-muted-foreground">
                  {t("该工单已关闭，无法继续回复。")}
                </p>
              ) : (
                <form
                  onSubmit={send}
                  className="sticky bottom-0 z-10 grid gap-2 rounded-xl border bg-background/95 p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] backdrop-blur"
                >
                  <label htmlFor="staff-ticket-reply" className="sr-only">
                    {t("回复")}
                  </label>
                  <div className="flex items-end gap-2">
                    <textarea
                      id="staff-ticket-reply"
                      value={content}
                      onChange={(event) => setContent(event.target.value)}
                      rows={2}
                      maxLength={5000}
                      placeholder={t("输入回复内容…")}
                      className={`${controlClass} max-h-40 min-h-10 resize-y`}
                    />
                    <Button
                      type="submit"
                      size="icon"
                      disabled={pending || !content.trim()}
                      aria-label={t("发送回复")}
                    >
                      <Send />
                    </Button>
                  </div>
                </form>
              )}
            </div>
          )
        }}
      </QueryView>
      {closing && (
        <ConfirmDialog
          title={t("关闭该工单？")}
          description={t("关闭后客户无法继续在该工单中回复。")}
          confirmLabel={t("关闭工单")}
          onClose={() => setClosing(false)}
          onConfirm={async () => {
            await staffApi.closeTicket(ticketID)
            Toast.success(t("工单已关闭"))
            setClosing(false)
            ticket.reload()
          }}
        />
      )}
    </>
  )
}
