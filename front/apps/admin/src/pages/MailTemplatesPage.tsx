import { ActionMenu } from "@goboard/shared/components/action-menu"
import { DataList } from "@goboard/shared/components/data-list"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { useNavigate } from "react-router"

import { mailApi, mailTemplateLabels } from "../api/mail"

export function MailTemplatesPage() {
  const navigate = useNavigate()
  const templates = useQuery((signal) => mailApi.templates(signal))

  return (
    <>
      <PageHeader title={t("邮件模板")} />
      <QueryView query={templates}>
        {(items) => (
          <DataList
            label={t("邮件模板")}
            rows={items.map((item, id) => ({ ...item, id }))}
            rowKey={({ id }) => id}
            empty={t("暂无邮件模板")}
            columns={[
              {
                header: t("名称"),
                cell: ({ name }) => t(mailTemplateLabels[name]),
              },
              {
                header: t("主题"),
                long: true,
                cell: ({ subject }) => <bdi>{subject}</bdi>,
              },
              {
                header: t("内容"),
                cell: ({ customized }) => (
                  <Badge tone={customized ? "good" : "neutral"}>
                    {customized ? t("已自定义") : t("默认")}
                  </Badge>
                ),
              },
              {
                header: t("修改时间"),
                cell: ({ updated_at }) =>
                  updated_at === null ? "—" : <DateTimeText iso={updated_at} />,
              },
            ]}
            actions={({ name }) => (
              <ActionMenu
                label={t("更多操作 {{name}}", {
                  name: t(mailTemplateLabels[name]),
                })}
                actions={[
                  {
                    label: t("编辑"),
                    onSelect: () => void navigate(`/mail-templates/${name}`),
                  },
                ]}
              />
            )}
          />
        )}
      </QueryView>
    </>
  )
}
