import { Button } from "@goboard/shared/components/button"
import { Card, CardContent, CardHeader, CardTitle } from "@goboard/shared/components/card"
import { ConfirmDialog, FormModal, Modal, ModalBody } from "@goboard/shared/components/dialog"
import { CheckboxField, InputField, SelectField, SwitchField, TextareaField } from "@goboard/shared/components/fields"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { Tabs } from "@goboard/shared/components/tabs"
import { TagsField } from "@goboard/shared/components/tags-field"
import { Toast } from "@goboard/shared/components/toast"
import { useQuery, type Query } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { ArrowDown, ArrowUp, Copy, HardDrive, Plus, RefreshCw, Server, Trash2 } from "lucide-react"
import { useId, useState } from "react"

import { serversApi, type ServerSummary } from "../api/servers"
import { settingsApi } from "../api/settings"
import {
  v2nodeApi,
  type CreatedMachine,
  type JsonObject,
  type Machine,
  type NodeSummary,
} from "../api/v2node"

export function MachinesPage() {
  const machines = useQuery((signal) => v2nodeApi.machines(signal), "")
  const nodes = useQuery((signal) => v2nodeApi.nodes(signal), "")
  const servers = useQuery((signal) => serversApi.list(signal), "")
  const settings = useQuery((signal) => settingsApi.get(signal), "")
  const panelURL = (settings.data?.site.site_url || window.location.origin).replace(/\/+$/, "")
  const installScriptURL = settings.data?.server.node_install_script_url ?? ""
  return (
    <>
      <PageHeader
        title={t("节点机")}
        description={t("管理节点机、注册状态和 v2node 节点。")}
      />
      <Tabs
        label={t("节点机")}
        tabs={[
          {
            value: "machines",
            icon: HardDrive,
            label: t("节点机"),
            content: () => (
              <MachineList
                machines={machines}
                nodes={nodes}
                servers={servers.data ?? []}
                panelURL={panelURL}
                installScriptURL={installScriptURL}
                reload={machines.reload}
                reloadNodes={nodes.reload}
              />
            ),
          },
          {
            value: "nodes",
            icon: Server,
            label: t("v2node 节点"),
            content: () => (
              <NodeList nodes={nodes} servers={servers.data ?? []} reload={nodes.reload} />
            ),
          },
        ]}
      />
    </>
  )
}

function copyText(text: string) {
  return navigator.clipboard
    .writeText(text)
    .then(() => Toast.success(t("已复制")))
    .catch(() => Toast.error(t("复制失败")))
}

// parseJsonObject turns the JSON text controls into objects before submitting.
// The backend expects JSON objects, not strings containing JSON.
function parseJsonObject(field: string, text: string): JsonObject | undefined {
  const value = text.trim()
  if (value === "") return undefined
  let parsed: unknown
  try {
    parsed = JSON.parse(value)
  } catch {
    throw new Error(t("{{field}} 不是有效的 JSON", { field }))
  }
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw new Error(t("{{field}} 必须是 JSON 对象", { field }))
  }
  return parsed as JsonObject
}

function CodeDialog({
  created,
  panelURL,
  installScriptURL,
  onClose,
}: {
  created: CreatedMachine
  panelURL: string
  installScriptURL: string
  onClose: () => void
}) {
  const command = installScriptURL
    ? `wget -N ${installScriptURL} && bash install.sh --panel ${panelURL} --code ${created.code}`
    : ""
  return (
    <Modal title={t("节点机注册码")} onClose={onClose}>
      <ModalBody className="grid gap-3">
        <p className="text-sm text-muted-foreground">
          {t("在节点机上执行下方安装命令即可完成注册；注册码有效期为 {{time}}。", {
            time: new Date(created.expires_at * 1000).toLocaleString(),
          })}
        </p>
        <div className="flex items-center gap-2 rounded-lg border bg-muted p-2">
          <code className="min-w-0 flex-1 break-all text-sm">{created.code}</code>
          <Button variant="outline" size="sm" onClick={() => void copyText(created.code)}>
            <Copy className="size-4" />
            {t("复制")}
          </Button>
        </div>
        {command ? (
          <div className="grid gap-2">
            <p className="text-sm font-medium">{t("一键安装命令")}</p>
            <div className="flex items-start gap-2 rounded-lg border bg-muted p-2">
              <code className="min-w-0 flex-1 break-all text-xs">{command}</code>
              <Button
                variant="outline"
                size="sm"
                onClick={() => void copyText(command)}
              >
                <Copy className="size-4" />
                {t("复制命令")}
              </Button>
            </div>
            <p className="text-xs text-muted-foreground">
              {t("安装脚本地址来自 系统设置 → 节点 → v2node 一键安装脚本地址。")}
            </p>
          </div>
        ) : (
          <p className="text-sm text-destructive">
            {t("请先在 系统设置 → 节点 填写 v2node 一键安装脚本地址。")}
          </p>
        )}
        <Button onClick={onClose}>{t("完成")}</Button>
      </ModalBody>
    </Modal>
  )
}

type MachineQuery = Query<Machine[]>
type NodeQuery = Query<NodeSummary[]>

function MachineList({
  machines,
  nodes,
  servers,
  panelURL,
  installScriptURL,
  reload,
  reloadNodes,
}: {
  machines: MachineQuery
  nodes: NodeQuery
  servers: ServerSummary[]
  panelURL: string
  installScriptURL: string
  reload: () => void
  reloadNodes: () => void
}) {
  const [editing, setEditing] = useState<Machine | "new">()
  const [enrollment, setEnrollment] = useState<CreatedMachine>()
  const [revoking, setRevoking] = useState<Machine>()
  const [deleting, setDeleting] = useState<Machine>()

  const serverName = (id: number) => servers.find((server) => server.id === id)?.name ?? `#${id}`
  const v2nodes = nodes.data ?? []

  return (
    <>
      <div className="mb-4 flex justify-end">
        <Button onClick={() => setEditing("new")}>
          <Plus className="size-4" />
          {t("添加节点机")}
        </Button>
      </div>
      <QueryView query={machines}>
        {(list) => (
          <div className="grid gap-4">
            {list.length === 0 && (
              <div className="rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground">
                {t("暂无节点机")}
              </div>
            )}
            {list.map((machine, index) => (
              <Card key={machine.id}>
                <CardHeader className="flex-row flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0">
                    <CardTitle>
                      <h2 className="wrap-anywhere">{machine.name}</h2>
                    </CardTitle>
                    <p className="mt-1 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                      <Badge tone={machine.online ? "good" : "neutral"}>
                        {machine.online ? t("在线") : t("离线")}
                      </Badge>
                      {machine.enrolled ? t("已注册") : t("未注册")}
                      {machine.hostname && <span>{machine.hostname}</span>}
                      {machine.version && <span>v{machine.version}</span>}
                    </p>
                  </div>
                  <div className="flex flex-wrap gap-1">
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label={t("上移")}
                      disabled={index === 0}
                      onClick={() =>
                        void v2nodeApi
                          .sortMachines([
                            ...list.slice(0, index - 1).map((m) => m.id),
                            machine.id,
                            list[index - 1]!.id,
                            ...list.slice(index + 1).map((m) => m.id),
                          ])
                          .then(reload)
                          .catch((error) => Toast.error(ApiError.messageOf(error)))
                      }
                    >
                      <ArrowUp className="size-4" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label={t("下移")}
                      disabled={index === list.length - 1}
                      onClick={() =>
                        void v2nodeApi
                          .sortMachines([
                            ...list.slice(0, index).map((m) => m.id),
                            list[index + 1]!.id,
                            machine.id,
                            ...list.slice(index + 2).map((m) => m.id),
                          ])
                          .then(reload)
                          .catch((error) => Toast.error(ApiError.messageOf(error)))
                      }
                    >
                      <ArrowDown className="size-4" />
                    </Button>
                    <Button variant="outline" size="sm" onClick={() => setEditing(machine)}>
                      {t("编辑")}
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() =>
                        void v2nodeApi
                          .enrollMachine(machine.id)
                          .then(setEnrollment)
                          .catch((error) => Toast.error(ApiError.messageOf(error)))
                      }
                    >
                      <RefreshCw className="size-4" />
                      {t("重新注册")}
                    </Button>
                    <Button variant="outline" size="sm" onClick={() => setRevoking(machine)}>
                      {t("撤销")}
                    </Button>
                    <Button variant="ghost" size="icon" aria-label={t("删除")} onClick={() => setDeleting(machine)}>
                      <Trash2 className="size-4" />
                    </Button>
                  </div>
                </CardHeader>
                <CardContent className="grid gap-2 text-sm">
                  <p className="text-muted-foreground">
                    {t("节点")}：{machine.server_ids.length ? machine.server_ids.map(serverName).join("、") : t("未分配")}
                  </p>
                  {machine.ip && <p className="break-all text-muted-foreground">IP：{machine.ip}</p>}
                  {machine.remark && <p className="wrap-anywhere text-muted-foreground">{machine.remark}</p>}
                  {machine.node_errors.length > 0 && (
                    <ul className="list-disc ps-5 text-destructive">
                      {machine.node_errors.map((nodeError) => (
                        <li key={nodeError.node_id}>
                          {t("节点")} #{nodeError.node_id}: {nodeError.error}
                        </li>
                      ))}
                    </ul>
                  )}
                </CardContent>
              </Card>
            ))}
          </div>
        )}
      </QueryView>

      {editing && (
        <MachineForm
          machine={editing === "new" ? undefined : editing}
          nodes={v2nodes}
          onClose={() => setEditing(undefined)}
          onDone={(created) => {
            setEditing(undefined)
            reload()
            reloadNodes()
            if (created?.code) setEnrollment(created)
          }}
        />
      )}
      {enrollment && (
        <CodeDialog
          created={enrollment}
          panelURL={panelURL}
          installScriptURL={installScriptURL}
          onClose={() => setEnrollment(undefined)}
        />
      )}
      {revoking && (
        <ConfirmDialog
          title={t("撤销该节点机的注册？")}
          description={t("节点机需要重新注册才能继续连接；已注册的节点会话会断开。")}
          confirmLabel={t("撤销")}
          onClose={() => setRevoking(undefined)}
          onConfirm={async () => {
            try {
              await v2nodeApi.revokeMachine(revoking.id)
              Toast.success(t("已撤销"))
              setRevoking(undefined)
              reload()
            } catch (error) {
              Toast.error(ApiError.messageOf(error))
            }
          }}
        />
      )}
      {deleting && (
        <ConfirmDialog
          title={t("删除该节点机？")}
          description={t("其上的节点会失去 v2node 配置，需要重新制作。")}
          confirmLabel={t("删除")}
          onClose={() => setDeleting(undefined)}
          onConfirm={async () => {
            try {
              await v2nodeApi.deleteMachine(deleting.id)
              Toast.success(t("已删除"))
              setDeleting(undefined)
              reload()
              reloadNodes()
            } catch (error) {
              Toast.error(ApiError.messageOf(error))
            }
          }}
        />
      )}
    </>
  )
}

function MachineForm({
  machine,
  nodes,
  onClose,
  onDone,
}: {
  machine?: Machine
  nodes: NodeSummary[]
  onClose: () => void
  onDone: (created?: CreatedMachine) => void
}) {
  return (
    <FormModal
      title={machine ? t("编辑节点机") : t("添加节点机")}
      onClose={onClose}
      onSubmit={async (values) => {
        const input = {
          name: values.text("name"),
          server_ids: values.list("server_ids").map(Number).filter(Boolean),
          log_level: values.text("log_level") as "error" | "warning" | "info" | "debug" | "none",
          remark: values.text("remark"),
        }
        if (machine) {
          await v2nodeApi.updateMachine(machine.id, input)
          onDone()
        } else {
          onDone(await v2nodeApi.createMachine(input))
        }
      }}
    >
      <InputField label={t("名称")} name="name" defaultValue={machine?.name} required />
      <SelectField label={t("日志级别")} name="log_level" defaultValue={machine?.log_level ?? "info"}>
        <option value="error">error</option>
        <option value="warning">warn</option>
        <option value="info">info</option>
        <option value="debug">debug</option>
        <option value="none">none</option>
      </SelectField>
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("备注")}
        name="remark"
        defaultValue={machine?.remark}
      />
      <section
        aria-label={t("分配的 v2node 节点")}
        className="grid gap-2 sm:col-span-2"
      >
        <h3 className="w-full min-w-fit text-sm font-medium whitespace-nowrap">
          {t("分配的 v2node 节点")}
        </h3>
        <div className="grid max-h-64 gap-2 overflow-auto rounded-lg border p-2 sm:grid-cols-2">
          {nodes.map((node) => (
            <CheckboxField
              key={node.id}
              name="server_ids"
              value={node.id}
              defaultChecked={machine?.server_ids.includes(node.id)}
              label={`${node.name} · ${node.protocol} #${node.id}`}
            />
          ))}
          {nodes.length === 0 && (
            <p className="text-sm text-muted-foreground sm:col-span-2">
              {t("请先在 v2node 节点标签中启用节点。")}
            </p>
          )}
        </div>
      </section>
    </FormModal>
  )
}

function NodeList({
  nodes,
  servers,
  reload,
}: {
  nodes: NodeQuery
  servers: ServerSummary[]
  reload: () => void
}) {
  const [editing, setEditing] = useState<{ id: number; view?: Awaited<ReturnType<typeof v2nodeApi.nodeSettings>> }>()
  const [disabling, setDisabling] = useState<number>()

  return (
    <>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
        <p className="text-sm text-muted-foreground">
          {t("节点先在此启用 v2node 设置，再在 Machine 中分配。")}
        </p>
        <Button onClick={() => setEditing({ id: 0 })}>
          <Plus className="size-4" />
          {t("启用 v2node 节点")}
        </Button>
      </div>
      <QueryView query={nodes}>
        {(list) => (
          <div className="grid gap-3">
            {list.length === 0 && (
              <div className="rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground">
                {t("还没有启用 v2node 的节点")}
              </div>
            )}
            {list.map((node, index) => (
              <Card key={node.id}>
                <CardContent className="flex flex-wrap items-center justify-between gap-3 py-4">
                  <div className="min-w-0">
                    <p className="font-medium wrap-anywhere">{node.name}</p>
                    <p className="text-sm text-muted-foreground">
                      {node.protocol} · #{node.id}
                      {node.machine_id ? ` · Machine #${node.machine_id}` : ` · ${t("未分配 Machine")}`}
                    </p>
                  </div>
                  <div className="flex flex-wrap gap-1">
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label={t("上移")}
                      disabled={index === 0}
                      onClick={() =>
                        void v2nodeApi
                          .sortNodes([
                            ...list.slice(0, index - 1).map((n) => n.id),
                            node.id,
                            list[index - 1]!.id,
                            ...list.slice(index + 1).map((n) => n.id),
                          ])
                          .then(reload)
                          .catch((error) => Toast.error(ApiError.messageOf(error)))
                      }
                    >
                      <ArrowUp className="size-4" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label={t("下移")}
                      disabled={index === list.length - 1}
                      onClick={() =>
                        void v2nodeApi
                          .sortNodes([
                            ...list.slice(0, index).map((n) => n.id),
                            list[index + 1]!.id,
                            node.id,
                            ...list.slice(index + 2).map((n) => n.id),
                          ])
                          .then(reload)
                          .catch((error) => Toast.error(ApiError.messageOf(error)))
                      }
                    >
                      <ArrowDown className="size-4" />
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() =>
                        void v2nodeApi
                          .nodeSettings(node.id)
                          .then((view) => (view.node_token ? copyText(view.node_token) : Toast.error(t("没有 node_token"))))
                          .catch((error) => Toast.error(ApiError.messageOf(error)))
                      }
                    >
                      <Copy className="size-4" />
                      node_token
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() =>
                        void v2nodeApi
                          .nodeSettings(node.id)
                          .then((view) => setEditing({ id: node.id, view }))
                          .catch((error) => Toast.error(ApiError.messageOf(error)))
                      }
                    >
                      {t("编辑")}
                    </Button>
                    <Button variant="outline" size="sm" onClick={() => setDisabling(node.id)}>
                      {t("停用")}
                    </Button>
                  </div>
                </CardContent>
              </Card>
            ))}
          </div>
        )}
      </QueryView>
      {editing && (
        <NodeForm
          serverID={editing.id}
          view={editing.view}
          servers={servers}
          onClose={() => setEditing(undefined)}
          onDone={() => {
            setEditing(undefined)
            reload()
          }}
        />
      )}
      {disabling && (
        <ConfirmDialog
          title={t("停用该节点的 v2node 设置？")}
          description={t("节点会从 Machine 的分配列表中移除。")}
          confirmLabel={t("停用")}
          onClose={() => setDisabling(undefined)}
          onConfirm={async () => {
            try {
              await v2nodeApi.deleteNodeSettings(disabling)
              Toast.success(t("已停用"))
              setDisabling(undefined)
              reload()
            } catch (error) {
              Toast.error(ApiError.messageOf(error))
            }
          }}
        />
      )}
    </>
  )
}

function NodeForm({
  serverID,
  view,
  servers,
  onClose,
  onDone,
}: {
  serverID: number
  view?: Awaited<ReturnType<typeof v2nodeApi.nodeSettings>>
  servers: ServerSummary[]
  onClose: () => void
  onDone: () => void
}) {
  const hintID = useId()
  const [protocol, setProtocol] = useState(view?.protocol ?? "")
  const canMultiplex = protocol === "vless" || protocol === "vmess"
  const canTuic = protocol === "tuic"
  const routingDefault = view?.oxrift_routing ? JSON.stringify(view.oxrift_routing, null, 2) : ""
  return (
    <FormModal
      title={view ? t("编辑 v2node 节点") : t("启用 v2node 节点")}
      className="max-w-2xl"
      onClose={onClose}
      onSubmit={async (values) => {
        const id = serverID || Number(values.text("server_id"))
        if (!id) throw new Error(t("请选择节点"))
        const routing = parseJsonObject("oxrift_routing", values.text("oxrift_routing"))
        const multiplex = canMultiplex
          ? parseJsonObject("oxrift_multiplex", values.text("oxrift_multiplex"))
          : undefined
        const tuic = canTuic ? parseJsonObject("oxrift_tuic", values.text("oxrift_tuic")) : undefined
        await v2nodeApi.saveNodeSettings(id, {
          listen_ip: values.text("listen_ip") || "0.0.0.0",
          trusted_x_forwarded_for: values.list("trusted_x_forwarded_for").map((v) => v.trim()).filter(Boolean),
          cert_mode: values.text("cert_mode"),
          cert_file: values.text("cert_file"),
          key_file: values.text("key_file"),
          provider: values.text("provider"),
          dns_env: values.text("dns_env"),
          tls_cert: values.text("tls_cert"),
          tls_key: values.text("tls_key"),
          reject_unknown_sni: values.checked("reject_unknown_sni"),
          mtu: values.number("mtu") || 0,
          server_port_range: values.text("server_port_range"),
          user_hint_is_mandatory: values.checked("user_hint_is_mandatory"),
          audit_enable: values.checked("audit_enable"),
          ss2022_mode: values.text("ss2022_mode"),
          ...(routing ? { oxrift_routing: routing } : {}),
          ...(multiplex ? { oxrift_multiplex: multiplex } : {}),
          ...(tuic ? { oxrift_tuic: tuic } : {}),
        })
        onDone()
      }}
    >
      {!view && (
        <SelectField
          label={t("节点")}
          name="server_id"
          required
          fieldClassName="sm:col-span-2"
          onChange={(event) => {
            const selected = servers.find((server) => String(server.id) === event.target.value)
            setProtocol(selected?.protocol ?? "")
          }}
        >
          <option value="">{t("请选择")}</option>
          {servers.map((server) => (
            <option key={server.id} value={server.id}>
              {server.name} · {server.protocol} #{server.id}
            </option>
          ))}
        </SelectField>
      )}
      <InputField
        label={t("监听地址")}
        name="listen_ip"
        defaultValue={view?.listen_ip || "0.0.0.0"}
      />
      <SelectField label={t("证书模式")} name="cert_mode" defaultValue={view?.cert_mode || ""}>
        <option value="">{t("自动（TLS 节点默认 http）")}</option>
        <option value="none">none</option>
        <option value="http">http</option>
        <option value="dns">dns</option>
        <option value="self">self</option>
        <option value="file">file</option>
        <option value="remote">remote</option>
      </SelectField>
      <InputField label={t("证书文件")} name="cert_file" defaultValue={view?.cert_file} />
      <InputField label={t("私钥文件")} name="key_file" defaultValue={view?.key_file} />
      <InputField label={t("DNS 提供商")} name="provider" defaultValue={view?.provider} />
      <InputField label={t("DNS 环境变量")} name="dns_env" defaultValue={view?.dns_env} />
      <InputField label={t("TLS 证书")} name="tls_cert" defaultValue={view?.tls_cert} />
      <InputField label={t("TLS 私钥")} name="tls_key" defaultValue={view?.tls_key} />
      <InputField
        label={t("MTU")}
        name="mtu"
        type="number"
        min={0}
        max={65535}
        defaultValue={view?.mtu || 0}
      />
      <InputField
        label={t("端口范围")}
        name="server_port_range"
        defaultValue={view?.server_port_range}
        placeholder="10000-20000"
      />
      <TagsField
        fieldClassName="sm:col-span-2"
        label={t("信任的 X-Forwarded-For")}
        name="trusted_x_forwarded_for"
        defaultValues={view?.trusted_x_forwarded_for ?? []}
      />
      <SwitchField
        fieldClassName="sm:col-span-2"
        label={t("拒绝未知 SNI")}
        name="reject_unknown_sni"
        defaultChecked={view?.reject_unknown_sni}
      />
      <SwitchField
        fieldClassName="sm:col-span-2"
        label={t("必须提供 User-Hint")}
        name="user_hint_is_mandatory"
        defaultChecked={view?.user_hint_is_mandatory}
      />
      <SwitchField
        fieldClassName="sm:col-span-2"
        label={t("启用审计")}
        name="audit_enable"
        defaultChecked={view?.audit_enable}
      />
      <SelectField
        fieldClassName="sm:col-span-2"
        label={t("SS2022 派生模式")}
        name="ss2022_mode"
        defaultValue={view?.ss2022_mode ?? ""}
      >
        <option value="">{t("自动（SS2022 节点使用 v2node 兼容派生）")}</option>
        <option value="v2node">{t("v2node 兼容（base64(uuid[:n])）")}</option>
        <option value="standard">
          {t("标准（GoBoard/soga，base64(SHA-256(uuid)[:n])）")}
        </option>
      </SelectField>
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {t(
          "兼容模式只影响启用了 v2node 的 SS2022 节点订阅密码；其它 soga/Clash 节点保持不变。"
        )}
      </p>
      <TextareaField
        fieldClassName="sm:col-span-2"
        label={t("Oxrift 路由策略（JSON）")}
        name="oxrift_routing"
        className="font-mono text-xs"
        rows={8}
        defaultValue={routingDefault}
        placeholder={`{"schema_version":1,"outbounds":{"direct":{"protocol":"direct"}},"routing":{"default_outbound":"direct"}}`}
        autoCapitalize="none"
        spellCheck={false}
        aria-describedby={`${hintID}-routing`}
      />
      <p
        id={`${hintID}-routing`}
        className="-mt-1 text-sm wrap-anywhere text-muted-foreground sm:col-span-2"
      >
        {t("留空表示不下发该字段。只接受 Oxrift 路由策略对象，不能使用 Xray 旧字段或本地文件。")}
      </p>
      {canMultiplex && (
        <>
          <InputField
            fieldClassName="sm:col-span-2"
            label={t("Oxrift 多路复用（JSON）")}
            name="oxrift_multiplex"
            className="font-mono"
            defaultValue={
              view?.oxrift_multiplex ? JSON.stringify(view.oxrift_multiplex) : ""
            }
            placeholder={`{"enabled":true,"protocols":["h2mux"],"max_streams_per_connection":16}`}
            autoCapitalize="none"
            spellCheck={false}
            aria-describedby={`${hintID}-multiplex`}
          />
          <p
            id={`${hintID}-multiplex`}
            className="-mt-1 text-sm text-muted-foreground sm:col-span-2"
          >
            {t("仅 VLESS / VMess 节点可用。留空表示不下发该字段。")}
          </p>
        </>
      )}
      {canTuic && (
        <>
          <InputField
            fieldClassName="sm:col-span-2"
            label={t("Oxrift TUIC 拥塞控制（JSON）")}
            name="oxrift_tuic"
            className="font-mono"
            defaultValue={view?.oxrift_tuic ? JSON.stringify(view.oxrift_tuic) : ""}
            placeholder={`{"brutal_mbps":100}`}
            autoCapitalize="none"
            spellCheck={false}
            aria-describedby={`${hintID}-tuic`}
          />
          <p
            id={`${hintID}-tuic`}
            className="-mt-1 text-sm text-muted-foreground sm:col-span-2"
          >
            {t("仅 TUIC 节点可用；只接受 {\"brutal_mbps\": 正数} 形式的对象。")}
          </p>
        </>
      )}
    </FormModal>
  )
}
