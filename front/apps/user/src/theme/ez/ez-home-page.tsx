import { buttonVariants, Button } from "@goboard/shared/components/button"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { PlatformIcon } from "@goboard/shared/components/client-downloads"
import { DateTimeText } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { StatusBadge } from "@goboard/shared/components/status-badge"
import { TrafficChart } from "@goboard/shared/components/traffic-chart"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { page } from "@goboard/shared/lib/page"
import { Limit, Rate, Traffic } from "@goboard/shared/lib/units"
import { clientPlatforms, type ClientDownload } from "@goboard/shared/lib/clients"
import {
  Download,
  Link2,
  Package,
  QrCode,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
  ShoppingBag,
} from "lucide-react"
import { Suspense, useState } from "react"
import { Link } from "react-router"

import { plansApi } from "../../api/plans"
import { subscriptionApi, type Subscription } from "../../api/subscription"
import {
  RateUsages,
  trafficApi,
  type UserTrafficDay,
} from "../../api/traffic"
import { ResetSubscriptionButton } from "../../components/reset-subscription"
import { PlanPeriods } from "../../plan-periods"
import { usePrivateConfig, useSiteConfig } from "../../site-config"
import {
  UnfinishedOrderNotice,
  useUnfinishedOrder,
} from "../../UnfinishedOrder"
import { HomeNotices } from "../../pages/HomeNotices"
import { OpenTicketNotice } from "../../pages/OpenTicketNotice"
import { EzNextinCard } from "./ez-nextin-card"

const ImportModal = page(
  () => import("../../pages/ImportModal"),
  "ImportModal"
)
const QrCodeModal = page(
  () => import("../../pages/QrCodeModal"),
  "QrCodeModal"
)

// EZ-GoBoard 首页：Nextin 入口、当前套餐、订阅与客户端下载、流量统计和公告。
export function EzHomePage() {
  const subscription = useQuery((signal) => subscriptionApi.get(signal))
  const traffic = useQuery((signal) => trafficApi.recent(signal))
  const unfinished = useUnfinishedOrder()
  const site = useSiteConfig()

  return (
    <div className="ez-home">
      <h1 className="sr-only">{t("首页")}</h1>
      <EzNextinCard />
      {unfinished && <UnfinishedOrderNotice order={unfinished} />}
      <OpenTicketNotice />

      <QueryView query={subscription}>
        {(data) => (
          <>
            <div className="ez-overview">
              <EzPlanCard subscription={data} />
              {!site?.client_only && (
                <EzSubscriptionCard subscription={data} />
              )}
            </div>
            <EzClientCard subscription={data} onReset={subscription.reload} />
          </>
        )}
      </QueryView>

      <QueryView query={traffic}>
        {(items) => (
          <div
            className={
              RateUsages.total(items).length > 0
                ? "ez-analytics"
                : "ez-analytics is-single"
            }
          >
            <TrafficChart items={items} />
            <EzRateCard days={items} />
          </div>
        )}
      </QueryView>

      <HomeNotices />
    </div>
  )
}

function EzPlanCard({ subscription }: { subscription: Subscription }) {
  const { upload, download, traffic_limit, expired_at, next_reset_at, status } =
    subscription
  const used = upload + download
  const ratio = traffic_limit > 0 ? Math.min(1, used / traffic_limit) : 0
  const exhausted = status === "exhausted" || ratio >= 1

  return (
    <section className="ez-panel ez-plan-card" aria-labelledby="plan-title">
      <div className="ez-plan-head">
        <div className="ez-plan-name">
          <span className="ez-plan-icon">
            <Package aria-hidden />
          </span>
          <div className="min-w-0">
            <p className="ez-eyebrow">{t("当前套餐")}</p>
            <h2 id="plan-title">
              <bdi>{subscription.plan_name ?? t("我的套餐")}</bdi>
            </h2>
          </div>
        </div>
        <StatusBadge status={subscription.status} activeTone="primary" />
      </div>

      {subscription.status !== "none" && (
        <>
          <div className="ez-usage">
            <div className="ez-usage-head">
              <span>{t("已用流量")}</span>
              <span className={exhausted ? "is-danger" : undefined}>
                {I18n.percent(ratio)}
              </span>
            </div>
            <p className="ez-usage-value tabular-nums">
              <strong>{Traffic.format(used)}</strong>
              <span>/ {Traffic.format(traffic_limit)}</span>
            </p>
            <div
              role="meter"
              aria-label={t("已用流量")}
              aria-valuenow={Math.round(ratio * 100)}
              aria-valuemin={0}
              aria-valuemax={100}
              className="ez-meter"
            >
              <span
                className={exhausted ? "is-danger" : undefined}
                style={{ width: `${ratio * 100}%` }}
              />
            </div>
          </div>

          <dl className="ez-plan-meta">
            <div>
              <dt>{t("到期时间")}</dt>
              <dd>
                {expired_at ? (
                  <DateTimeText iso={expired_at} />
                ) : (
                  t("长期有效")
                )}
              </dd>
            </div>
            <div>
              <dt>{t("下次重置流量")}</dt>
              <dd>
                {next_reset_at ? (
                  <DateTimeText iso={next_reset_at} />
                ) : (
                  t("不重置")
                )}
              </dd>
            </div>
          </dl>
        </>
      )}

      <div className="ez-plan-stats">
        {subscription.status !== "none" && (
          <>
            <span>
              <small>{t("限速")}</small>
              {Limit.speed(subscription.speed_limit)}
            </span>
            <span>
              <small>{t("IP 在线")}</small>
              {I18n.number(subscription.alive_ip)}
            </span>
            <span>
              <small>{t("设备")}</small>
              {Limit.devicesUsage(
                subscription.device_count,
                subscription.effective_device_limit
              )}
            </span>
          </>
        )}
        <span>
          <small>{t("余额")}</small>
          {Money.format(subscription.balance)}
        </span>
      </div>
    </section>
  )
}

const DAY = 86_400_000

// 与默认主题相同的续费、重置和更换套餐判断，只调整了按钮样式。
function EzPlanActions({ subscription }: { subscription: Subscription }) {
  const { plan_id, status, expired_at, traffic_limit } = subscription
  const { data: plan } = useQuery(
    async (signal) =>
      plan_id === null ? undefined : plansApi.get(plan_id, signal),
    String(plan_id)
  )
  if (plan_id === null) {
    return (
      <Link to="/plans" className={buttonVariants()}>
        <ShoppingBag aria-hidden />
        {t("选购套餐")}
      </Link>
    )
  }
  if (!plan) return null

  const used = subscription.upload + subscription.download
  const renewal =
    expired_at !== null && plan.availability === "available"
      ? PlanPeriods.recurring(plan)[0]
      : undefined
  const expiring =
    expired_at !== null && Date.parse(expired_at) - Date.now() < 7 * DAY
  const resettable = plan.resettable && used >= traffic_limit * 0.8
  const stuck =
    (status === "expired" && !renewal) ||
    (status === "exhausted" && !resettable)

  return (
    <div className="ez-plan-actions">
      {resettable && (
        <Link
          to={`/plans/${plan_id}?period=reset_traffic`}
          className={buttonVariants()}
        >
          <RotateCcw aria-hidden />
          {t("重置流量")}
        </Link>
      )}
      {renewal && (
        <Link
          to={`/plans/${plan_id}?period=${renewal}`}
          className={buttonVariants({
            variant: expiring || !resettable ? "default" : "outline",
          })}
        >
          <RefreshCw aria-hidden />
          {t("续费")}
        </Link>
      )}
      {stuck && (
        <Link to="/plans" className={buttonVariants({ variant: "outline" })}>
          <ShoppingBag aria-hidden />
          {t("选购套餐")}
        </Link>
      )}
    </div>
  )
}

// 订阅地址卡片：复制、二维码与一键导入，保持原有接口和参数不变。
function EzSubscriptionCard({ subscription }: { subscription: Subscription }) {
  const [dialog, setDialog] = useState<"import" | "qrcode">()
  const privateConfig = usePrivateConfig()
  const target = new URL(subscription.subscribe_url, window.location.origin)
  if (privateConfig?.force_https) target.protocol = "https:"
  const url = target.href

  return (
    <section className="ez-panel ez-access-card" aria-labelledby="access-title">
      <div className="ez-panel-head">
        <div className="ez-plan-name">
          <span className="ez-plan-icon">
            <Link2 aria-hidden />
          </span>
          <div className="min-w-0">
            <p className="ez-eyebrow">{t("订阅")}</p>
            <h2 id="access-title">{t("订阅地址")}</h2>
          </div>
        </div>
      </div>
      <div className="ez-access-actions">
        <Button variant="outline" onClick={() => setDialog("import")}>
          <Download aria-hidden />
          {t("一键导入")}
        </Button>
        <CopyButton text={url} label={t("复制")} />
        <Button variant="outline" onClick={() => setDialog("qrcode")}>
          <QrCode aria-hidden />
          {t("二维码")}
        </Button>
      </div>
      <p className="ez-subscribe-url" dir="ltr">
        {url}
      </p>
      <div className="ez-access-note">
        <ShieldCheck aria-hidden />
        <p>
          {t("把订阅地址导入客户端即可使用；重置订阅后需要重新导入。")}
          <Link to="/knowledge" className="ez-auth-link">
            {t("查看使用教程")}
          </Link>
        </p>
      </div>
      <Suspense>
        {dialog === "import" && (
          <ImportModal url={url} onClose={() => setDialog(undefined)} />
        )}
        {dialog === "qrcode" && (
          <QrCodeModal url={url} onClose={() => setDialog(undefined)} />
        )}
      </Suspense>
    </section>
  )
}

// 客户端下载卡片：按平台分组，保留“重置订阅”和续费入口。
function EzClientCard({
  subscription,
  onReset,
}: {
  subscription: Subscription
  onReset: () => void
}) {
  const site = useSiteConfig()
  const clients = site?.clients ?? []

  return (
    <section className="ez-panel ez-client-card" aria-labelledby="client-title">
      <div className="ez-panel-head">
        <div className="ez-plan-name">
          <span className="ez-plan-icon">
            <Download aria-hidden />
          </span>
          <div className="min-w-0">
            <p className="ez-eyebrow">{t("跨平台")}</p>
            <h2 id="client-title">{t("客户端下载")}</h2>
          </div>
        </div>
        <ResetSubscriptionButton onReset={onReset} />
      </div>
      {clients.length === 0 ? (
        <p className="ez-empty-line">{t("暂无官方客户端下载")}</p>
      ) : (
        <EzClientGrid clients={clients} />
      )}
      <div className="ez-client-actions">
        <span className="ez-client-actions-label">{t("套餐操作")}</span>
        <EzPlanActions subscription={subscription} />
      </div>
    </section>
  )
}

function EzClientGrid({ clients }: { clients: ClientDownload[] }) {
  const platforms = clientPlatforms.filter(({ value }) =>
    clients.some((client) => client.platform === value)
  )
  return (
    <ul className="ez-platform-grid">
      {platforms.map(({ value, label }) => (
        <li key={value} className="ez-platform-card">
          <span className="ez-platform-icon">
            <PlatformIcon platform={value} />
          </span>
          <div className="min-w-0">
            <h3>{label}</h3>
            <ul className="ez-platform-links">
              {clients
                .filter((client) => client.platform === value)
                .map((client) => (
                  <li key={`${client.platform}-${client.name}-${client.url}`}>
                    <a
                      href={client.url}
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      {client.icon && (
                        <img src={client.icon} alt="" className="size-4" />
                      )}
                      <span>{client.name}</span>
                      <Download aria-hidden className="size-3.5" />
                    </a>
                  </li>
                ))}
            </ul>
          </div>
        </li>
      ))}
    </ul>
  )
}

function EzRateCard({ days }: { days: UserTrafficDay[] }) {
  const usages = RateUsages.total(days)
  if (usages.length === 0) return null

  return (
    <section className="ez-panel ez-rate-card" aria-labelledby="rate-title">
      <div className="ez-panel-head">
        <div>
          <p className="ez-eyebrow">{t("流量统计")}</p>
          <h2 id="rate-title">{t("各倍率用量")}</h2>
        </div>
      </div>
      <dl className="ez-rate-list">
        {usages.map(({ rate_percent, upload, download, charged }) => (
          <div key={rate_percent}>
            <dt>{Rate.format(rate_percent)}</dt>
            <dd>
              {t("实际 {{used}}，计入额度 {{charged}}", {
                used: Traffic.format(upload + download),
                charged: Traffic.format(charged),
              })}
            </dd>
          </div>
        ))}
      </dl>
      <Link
        to="/traffic"
        className={buttonVariants({ variant: "link", className: "justify-self-start px-0" })}
      >
        {t("流量明细")}
      </Link>
    </section>
  )
}
