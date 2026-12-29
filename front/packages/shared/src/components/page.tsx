import { createContext, useContext, useLayoutEffect, type ReactNode } from "react"
import { cn } from "cn"

import { DateTime } from "../lib/date-time"

// 页面可以把自己的标题交给布局层的顶栏显示，避免移动端标题重复占位。
export const PageTitleContext = createContext<{
  setTitle: (title: string) => void
} | null>(null)

export function PageHeader({
  title,
  description,
  children,
}: {
  title: string
  description?: ReactNode
  children?: ReactNode
}) {
  const pageTitle = useContext(PageTitleContext)
  const reported = pageTitle !== null

  useLayoutEffect(() => {
    if (!pageTitle) return
    pageTitle.setTitle(title)
    return () => pageTitle.setTitle("")
  }, [pageTitle, title])

  if (reported && !description && !children) return null

  return (
    <div
      className={cn(
        "mb-4 flex min-h-11 flex-wrap items-center justify-between gap-3",
        reported && "max-sm:min-h-0",
        reported && !description && "justify-end"
      )}
    >
      <div className="grid min-w-0 gap-1">
        {!reported && (
          <h1 className="w-full min-w-0 text-xl font-semibold wrap-anywhere">
            {title}
          </h1>
        )}
        {description && (
          <p className="max-w-3xl text-sm wrap-anywhere text-muted-foreground">
            {description}
          </p>
        )}
      </div>
      {children && (
        <div className="ms-auto flex shrink-0 flex-wrap items-center gap-2">
          {children}
        </div>
      )}
    </div>
  )
}

export function Details({ items }: { items: [string, ReactNode][] }) {
  return (
    <dl className="grid gap-x-6 gap-y-3 text-sm">
      {items.map(([name, value]) => (
        <div
          key={name}
          className="flex items-start justify-between gap-4 has-[label]:items-center has-[dd>a]:items-center"
        >
          <dt className="max-w-1/2 shrink-0 text-muted-foreground">{name}</dt>
          <dd className="min-w-0 text-end wrap-anywhere">{value}</dd>
        </div>
      ))}
    </dl>
  )
}

// 空间不足时只在日期与时间之间换行
export function DateTimeText({ iso }: { iso: string }) {
  return (
    <time dateTime={iso} className="whitespace-normal 2xl:whitespace-nowrap">
      <span className="whitespace-nowrap">{DateTime.formatDate(iso)}</span>{" "}
      <span className="whitespace-nowrap">{DateTime.formatTime(iso)}</span>
    </time>
  )
}
