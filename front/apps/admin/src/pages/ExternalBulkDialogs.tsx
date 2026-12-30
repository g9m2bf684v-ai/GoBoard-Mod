import { FormModal } from "@goboard/shared/components/dialog"
import {
  InputField,
  MultiSelectField,
  SelectField,
} from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import { t } from "@goboard/shared/lib/i18n"

import { externalNodesApi } from "../api/external-nodes"
import type { Group } from "../api/groups"
import type { ExternalNodeGroup } from "../api/external-nodes"

export function ExternalBulkProxyModal({
  ids,
  defaultValue,
  onClose,
  onDone,
}: {
  ids: number[]
  defaultValue?: string
  onClose: () => void
  onDone: () => void
}) {
  return (
    <FormModal
      title={t("批量修改代理地址")}
      submitLabel={t("保存")}
      className="sm:max-w-lg"
      onClose={onClose}
      onSubmit={async (values) => {
        await externalNodesApi.batchSetProxy(ids, values.text("proxy_url"))
        Toast.success(t("已保存"))
        onDone()
      }}
    >
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("代理地址 (SOCKS5 / HTTP / 节点链接)")}
        name="proxy_url"
        defaultValue={defaultValue}
        placeholder="socks5://user:pass@host:1080"
        autoCapitalize="none"
        spellCheck={false}
      />
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("留空表示清除代理地址。")}
      </p>
      <p className="text-xs text-muted-foreground sm:col-span-2">
        {t(
          "支持 socks5://、socks5h://、http://、https:// 以及受支持的节点链接（vless://、vmess://、ss://、trojan://、hysteria2://、hy2://、tuic://、anytls://、naive+https://、mierus://）。节点链接需要服务器安装 mihomo。"
        )}
      </p>
    </FormModal>
  )
}

export function ExternalBulkGroupModal({
  ids,
  nodeGroups,
  onClose,
  onDone,
}: {
  ids: number[]
  nodeGroups: ExternalNodeGroup[]
  onClose: () => void
  onDone: () => void
}) {
  return (
    <FormModal
      title={t("批量修改分组")}
      submitLabel={t("保存")}
      className="sm:max-w-lg"
      onClose={onClose}
      onSubmit={async (values) => {
        const raw = values.text("node_group_id")
        await externalNodesApi.batchSetNodeGroup(
          ids,
          raw === "" ? null : Number(raw)
        )
        Toast.success(t("已保存"))
        onDone()
      }}
    >
      <SelectField
        fieldClassName="sm:col-span-2"
        label={t("节点分组")}
        name="node_group_id"
        defaultValue=""
      >
        <option value="">{t("未分组")}</option>
        {nodeGroups.map((group) => (
          <option key={group.id} value={group.id}>
            {group.name}
          </option>
        ))}
      </SelectField>
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("将覆盖所选节点的节点分组。")}
      </p>
    </FormModal>
  )
}

export function ExternalBulkGroupsModal({
  ids,
  groups,
  onClose,
  onDone,
}: {
  ids: number[]
  groups: Group[]
  onClose: () => void
  onDone: () => void
}) {
  return (
    <FormModal
      title={t("批量修改权限组")}
      submitLabel={t("保存")}
      className="sm:max-w-lg"
      onClose={onClose}
      onSubmit={async (values) => {
        await externalNodesApi.batchSetGroups(
          ids,
          values.list("group_ids").map(Number)
        )
        Toast.success(t("已保存"))
        onDone()
      }}
    >
      <MultiSelectField
        fieldClassName="sm:col-span-2"
        label={t("权限组")}
        name="group_ids"
        options={groups.map(({ id, name }) => ({ value: id, label: name }))}
      />
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t("将覆盖所选节点现有的权限组；不选择则清空。")}
      </p>
    </FormModal>
  )
}
