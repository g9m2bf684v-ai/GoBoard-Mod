import { Tabs } from "@base-ui/react/tabs"
import { Button } from "@goboard/shared/components/button"
import { FormModal, Modal, ModalBody } from "@goboard/shared/components/dialog"
import {
  CheckboxField,
  FormError,
  InputField,
  SecretField,
  SelectField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { QueryView } from "@goboard/shared/components/query-view"
import { TagsField } from "@goboard/shared/components/tags-field"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { msg, t } from "@goboard/shared/lib/i18n"
import { protocolNames, type Protocol } from "@goboard/shared/lib/protocol"
import { ArrowRight, ChevronDown, Plus, Sparkles, Trash2 } from "lucide-react"
import { useRef, useState, type ReactNode } from "react"
import { flushSync } from "react-dom"

import { groupsApi, type Group } from "../api/groups"
import {
  serversApi,
  type GeneratedKeys,
  type KeyKind,
  type ServerDetail,
  type ServerSummary,
} from "../api/servers"
import {
  ServerForm,
  type RateRangeFields,
  type ServerFields,
} from "../server-form"

const optionLabels: Record<string, string> = {
  tcp: "TCP",
  ws: "WebSocket",
  grpc: "gRPC",
  xhttp: "XHTTP",
  h2: "HTTP/2",
  http: "HTTP",
  none: msg("无"),
  tls: "TLS",
  reality: "Reality",
  plain: msg("无"),
  simple_obfs_http: "simple-obfs HTTP",
  simple_obfs_tls: "simple-obfs TLS",
  salamander: "Salamander",
}

const ciphers = [
  "2022-blake3-aes-128-gcm",
  "2022-blake3-aes-256-gcm",
  "aes-128-gcm",
  "aes-192-gcm",
  "aes-256-gcm",
  "chacha20-ietf-poly1305",
]

const ssrCiphers = [
  "none",
  "table",
  "rc4-md5",
  "aes-128-cfb",
  "aes-192-cfb",
  "aes-256-cfb",
  "aes-128-ctr",
  "aes-192-ctr",
  "aes-256-ctr",
  "bf-cfb",
  "camellia-128-cfb",
  "camellia-192-cfb",
  "camellia-256-cfb",
  "chacha20-ietf",
  "xchacha20",
  "aes-128-gcm",
  "aes-192-gcm",
  "aes-256-gcm",
  "chacha20-ietf-poly1305",
  "xchacha20-ietf-poly1305",
]

const ssrProtocols = [
  "origin",
  "auth_sha1_v4",
  "auth_aes128_md5",
  "auth_aes128_sha1",
  "auth_chain_a",
  "http_simple",
]

const ssrObfs = [
  "plain",
  "http_simple",
  "http_post",
  "random_head",
  "tls1.2_ticket_auth",
  "tls1.2_ticket_fastauth",
]

const xhttpModes = ["auto", "packet-up", "stream-up", "stream-one"]

const fingerprints = [
  "chrome",
  "firefox",
  "safari",
  "ios",
  "android",
  "edge",
  "360",
  "qq",
  "random",
  "randomized",
]

const multiplexing: Record<string, string> = {
  MULTIPLEXING_OFF: msg("关闭"),
  MULTIPLEXING_LOW: msg("低"),
  MULTIPLEXING_MIDDLE: msg("中"),
  MULTIPLEXING_HIGH: msg("高"),
}

const code = {
  className: "font-mono",
  autoCapitalize: "none",
  autoComplete: "off",
  spellCheck: false,
}

const optional = (example: string) => t("可留空，例如 {{example}}", { example })

interface ServerFormProps {
  groups: Group[]
  servers: ServerSummary[]
  onGroupCreated: () => void
  // 新建时传入新节点的 ID，编辑时不传
  onDone: (createdId?: number) => void
  onClose: () => void
}

export function ServerFormModal({
  id,
  ...props
}: ServerFormProps & { id?: number }) {
  return id === undefined ? (
    <ServerEditor {...props} />
  ) : (
    <ExistingServer id={id} {...props} />
  )
}

function ExistingServer({ id, ...props }: ServerFormProps & { id: number }) {
  const server = useQuery((signal) => serversApi.get(id, signal), String(id))

  if (server.data) return <ServerEditor key={server.data.id} server={server.data} {...props} />
  return (
    <Modal title={t("编辑节点")} className="max-w-3xl" onClose={props.onClose}>
      <ModalBody>
        <QueryView query={server}>{() => null}</QueryView>
      </ModalBody>
    </Modal>
  )
}

type TextField = {
  [Key in keyof ServerFields]: ServerFields[Key] extends string ? Key : never
}[keyof ServerFields]

interface EditorProps {
  form: ServerForm
  set: (patch: Partial<ServerFields>) => void
  bind: (name: Exclude<TextField, "protocol">) => BoundProps
}

function ServerEditor({
  server,
  groups,
  servers,
  onGroupCreated,
  onDone,
  onClose,
}: ServerFormProps & { server?: ServerDetail }) {
  const [form, setForm] = useState(() => ServerForm.from(server))
  const [tab, setTab] = useState("basic")
  const panels = useRef<HTMLDivElement>(null)
  const parenting = useAction()
  const { fields } = form
  const set = (patch: Partial<ServerFields>) =>
    setForm((form) => form.with(patch))
  const bind: EditorProps["bind"] = (name) => ({
    value: fields[name],
    onChange: (event) => set({ [name]: event.target.value }),
  })
  const editor = { form, set, bind }

  const sections = [
    { value: "basic", label: t("基本信息") },
    ...(form.isChild ? [] : [{ value: "protocol", label: t("协议配置") }]),
    { value: "client", label: t("客户端", { context: "node" }) },
    { value: "billing", label: form.isChild ? t("权限组") : t("权限与计费") },
  ]

  const isParent = servers.some(({ parent_id }) => parent_id === server?.id)
  const parents = servers.filter(
    ({ id, parent_id }) => parent_id === null && id !== server?.id
  )

  function reveal(field: Element) {
    const section =
      field.closest<HTMLElement>("[data-section]")?.dataset.section
    if (section) setTab(section)
    const details = field.closest("details")
    if (details) details.open = true
  }

  function selectParent(value: string) {
    if (value === "") return setForm((form) => form.withoutParent())
    void parenting.run(async () => {
      const parent = await serversApi.get(Number(value))
      setForm((form) => form.withParent(parent))
    })
  }

  return (
    <FormModal
      title={server ? t("编辑节点") : t("新建节点")}
      className="top-[max(2rem,50dvh-24rem)] max-h-[min(48rem,100dvh-4rem)] max-w-3xl translate-y-0"
      onClose={onClose}
      onSubmit={async (values) => {
        try {
          const input = form.with({ tags: values.list("tags") }).toInput()
          if (server) {
            await serversApi.update(server.id, input)
            onDone()
          } else {
            const { id } = await serversApi.create(input)
            onDone(id)
          }
        } catch (error) {
          const message = ApiError.messageOf(error).toLowerCase()
          let match: Element | undefined
          let length = 0
          // 取最长匹配，避免「倍率」抢先匹配「时段倍率」。括号内的补充说明不出现在错误里。
          for (const label of panels.current?.querySelectorAll(
            "label, summary, legend"
          ) ?? []) {
            const name = label.textContent
              .split(/[（(]/)[0]!
              .trim()
              .toLowerCase()
            if (name.length > length && message.includes(name)) {
              match = label
              length = name.length
            }
          }
          if (match) reveal(match)
          throw error
        }
      }}
    >
      <Tabs.Root
        ref={panels}
        value={tab}
        onValueChange={setTab}
        className="min-w-0 sm:col-span-2"
        onInvalidCapture={(event) => {
          // 浏览器在校验结束后立即聚焦首个无效字段。
          const first = event.currentTarget.querySelector(
            "input:invalid, textarea:invalid"
          )
          if (event.target !== first) {
            event.preventDefault()
            return
          }
          flushSync(() => reveal(first))
        }}
      >
        <Tabs.List
          aria-label={server ? t("编辑节点") : t("新建节点")}
          className="sticky -top-4 z-10 mb-4 flex overflow-x-auto border-b bg-popover [scrollbar-width:none]"
        >
          {sections.map(({ value, label }) => (
            <Tabs.Tab
              key={value}
              value={value}
              className="min-h-11 shrink-0 cursor-pointer border-b-2 border-transparent px-2 text-sm whitespace-nowrap text-muted-foreground -outline-offset-2 hover:text-foreground aria-selected:border-primary aria-selected:font-medium aria-selected:text-primary sm:px-4"
            >
              {label}
            </Tabs.Tab>
          ))}
        </Tabs.List>
        <Panel value="basic">
          <InputField
            label={t("名称")}
            maxLength={64}
            required
            {...bind("name")}
          />
          {parents.length > 0 && !isParent && (
            <div className="grid content-start gap-2">
              <SelectField
                label={t("父节点")}
                value={fields.parentId ?? ""}
                disabled={parenting.pending}
                onChange={(event) => selectParent(event.target.value)}
              >
                <option value="">{t("无，独立对接")}</option>
                {parents.map(({ id, name }) => (
                  <option key={id} value={id}>
                    {name}
                  </option>
                ))}
              </SelectField>
              <FormError>{parenting.error}</FormError>
            </div>
          )}
          {form.isChild && (
            <p className="text-sm text-muted-foreground sm:col-span-2">
              {t(
                "子节点使用父节点的协议、监听端口和倍率，流量计入父节点；这里只设置名称、地址和客户端参数。"
              )}
            </p>
          )}
          <InputField
            label={t("连接地址")}
            placeholder="hk1.example.com"
            autoCapitalize="none"
            autoComplete="off"
            spellCheck={false}
            required
            {...bind("host")}
          />
          {form.isChild ? (
            <PortField label={t("连接端口")} {...bind("port")} />
          ) : (
            <div className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-end gap-2">
              <PortField label={t("连接端口")} {...bind("port")} />
              <Button
                variant="outline"
                size="icon"
                aria-label={t("监听端口使用连接端口")}
                title={t("监听端口使用连接端口")}
                disabled={fields.port === fields.nodePort}
                onClick={() => set({ nodePort: fields.port })}
              >
                <ArrowRight className="rtl:rotate-180" />
              </Button>
              <PortField label={t("监听端口")} {...bind("nodePort")} />
            </div>
          )}
          <TagsField
            label={t("标签")}
            name="tags"
            maxLength={64}
            defaultValues={fields.tags}
          />
          <div className="flex flex-wrap items-end gap-x-6">
            <CheckboxField
              label={t("启用")}
              checked={fields.enabled}
              onChange={(event) => set({ enabled: event.target.checked })}
            />
            <CheckboxField
              label={t("对用户显示")}
              checked={fields.visible}
              onChange={(event) => set({ visible: event.target.checked })}
            />
          </div>
        </Panel>
        {!form.isChild && (
          <Panel value="protocol">
            <SelectField
              fieldClassName="sm:col-span-2 grid-cols-[auto_1fr] items-center rounded-lg bg-muted p-3"
              label={t("协议")}
              value={fields.protocol}
              onChange={(event) =>
                set({ protocol: event.target.value as Protocol })
              }
            >
              {Object.entries(protocolNames).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </SelectField>

            <ProtocolSection {...editor} />
            <AdvancedSection {...editor} />
          </Panel>
        )}
        <Panel value="client">
          <ClientSection {...editor} />
        </Panel>
        <Panel value="billing">
          <Section title={t("权限组")}>
            {groups.length > 0 && (
              <div className="grid gap-x-4 sm:col-span-2 sm:grid-cols-2">
                {groups.map((group) => (
                  <CheckboxField
                    key={group.id}
                    label={group.name}
                    checked={fields.groupIds.includes(group.id)}
                    onChange={(event) =>
                      set({
                        groupIds: event.target.checked
                          ? [...fields.groupIds, group.id]
                          : fields.groupIds.filter((id) => id !== group.id),
                      })
                    }
                  />
                ))}
              </div>
            )}
            <NewGroup
              onCreated={(id) => {
                setForm((form) =>
                  form.with({ groupIds: [...form.fields.groupIds, id] })
                )
                onGroupCreated()
              }}
            />
          </Section>
          {!form.isChild && (
            <>
              <RateField label={t("倍率")} {...bind("rate")} />
              <RateRangesSection {...editor} />
              <LimitSection {...editor} existing={server !== undefined} />
            </>
          )}
        </Panel>
      </Tabs.Root>
    </FormModal>
  )
}

function Panel({ value, children }: { value: string; children: ReactNode }) {
  return (
    <Tabs.Panel
      keepMounted
      value={value}
      data-section={value}
      className="grid min-w-0 gap-4 outline-none [&[hidden]]:hidden sm:grid-cols-2 [&_input]:scroll-mt-16 [&_textarea]:scroll-mt-16"
    >
      {children}
    </Tabs.Panel>
  )
}

function NewGroup({ onCreated }: { onCreated: (id: number) => void }) {
  const [name, setName] = useState("")
  const { pending, error, run } = useAction()
  const create = () =>
    void run(async () => {
      const { id } = await groupsApi.create({ name: name.trim() })
      setName("")
      onCreated(id)
    })
  const ready = name.trim() !== "" && !pending

  return (
    <div className="grid gap-2 sm:col-span-2">
      <div className="flex items-end gap-2">
        <InputField
          fieldClassName="flex-1"
          label={t("新权限组名称")}
          maxLength={64}
          value={name}
          onChange={(event) => setName(event.target.value)}
          onKeyDown={(event) => {
            // 回车新建权限组，不提交整个表单
            if (event.key !== "Enter" || event.nativeEvent.isComposing) return
            event.preventDefault()
            if (ready) create()
          }}
        />
        <Button variant="outline" disabled={!ready} onClick={create}>
          {t("新建权限组")}
        </Button>
      </div>
      <FormError>{error}</FormError>
    </div>
  )
}

// 协议、传输方式与握手所必需的参数
function ProtocolSection({ form, set, bind }: EditorProps) {
  const { fields } = form
  const reality = form.usesReality
  return (
    <>
      <Section
        title={
          fields.protocol === "shadowsocks"
            ? t("加密设置")
            : fields.protocol === "ssr"
              ? t("SSR 设置")
              : fields.protocol === "wireguard"
                ? t("WireGuard 设置")
                : fields.protocol === "hysteria" ||
                    fields.protocol === "hysteria1"
                  ? t("安全设置")
                  : t("传输与安全")
        }
      >
        <OptionField
          label="TLS"
          options={ServerForm.tlsTypes(fields.protocol)}
          {...bind("tlsType")}
        />
        <OptionField
          label={t("传输方式")}
          options={ServerForm.streamTypes(fields.protocol, fields.tlsType)}
          {...bind("streamType")}
        />
        {form.usesPath && (
          <InputField
            label={t("传输路径")}
            placeholder="/ws"
            required
            {...code}
            {...bind("path")}
          />
        )}
        {fields.streamType === "grpc" && (
          <InputField
            label={t("gRPC 服务名")}
            required
            {...code}
            {...bind("serviceName")}
          />
        )}
        {fields.streamType === "xhttp" && (
          <>
            <InputField
              label={t("XHTTP 路径")}
              placeholder="/xhttp"
              required
              {...code}
              {...bind("xhttpPath")}
            />
            <InputField
              label="XHTTP Host" // i18n-ignore
              placeholder={t("可留空")}
              {...code}
              {...bind("xhttpHost")}
            />
            <OptionField
              label={t("XHTTP 模式")}
              options={xhttpModes}
              {...bind("xhttpMode")}
            />
          </>
        )}
        {form.usesSni && (
          <InputField
            label="SNI"
            placeholder={reality ? t("留空使用第一个域名") : "hk1.example.com"}
            required={!reality && !(fields.protocol === "tuic" && fields.disableSni)}
            {...code}
            {...bind("sni")}
          />
        )}
        {form.usesFlow && (
          <SelectField
            label="Flow" // i18n-ignore
            {...bind("flow")}
          >
            <option value="">{t("无")}</option>
            <option value="xtls-rprx-vision">xtls-rprx-vision</option>
          </SelectField>
        )}
        {fields.protocol === "shadowsocks" && (
          <SelectField
            label={t("加密方式")}
            value={fields.cipher}
            onChange={(event) =>
              // 不同加密方式的密钥长度不同，切换后重新生成
              set({ cipher: event.target.value, password: "" })
            }
          >
            {ciphers.map((cipher) => (
              <option key={cipher} value={cipher}>
                {cipher}
              </option>
            ))}
          </SelectField>
        )}
        {form.usesServerPassword && (
          <Generated
            kind="shadowsocks"
            param={fields.cipher}
            label={t("生成节点密码")}
            onDone={(keys) => set({ password: keys.password })}
          >
            <SecretField
              label={t("节点密码")}
              placeholder={t("留空自动生成")}
              {...bind("password")}
            />
          </Generated>
        )}
        {["mieru", "naive"].includes(fields.protocol) && (
          <OptionField
            label={t("传输方式")}
            options={["TCP", "UDP"]}
            {...bind("transport")}
          />
        )}
        {fields.protocol === "naive" && fields.transport === "UDP" && (
          <SelectField
            label={t("QUIC 拥塞控制")}
            {...bind("congestionControl")}
          >
            <option value="bbr">bbr</option>
            <option value="cubic">cubic</option>
            <option value="new_reno">new_reno</option>
          </SelectField>
        )}
        {fields.protocol === "tuic" && (
          <>
            <SelectField
              label={t("拥塞控制")}
              {...bind("congestionControl")}
            >
              <option value="cubic">cubic</option>
              <option value="new_reno">new_reno</option>
              <option value="bbr">bbr</option>
            </SelectField>
            <SelectField
              label={t("UDP 中继模式")}
              {...bind("udpRelayMode")}
            >
              <option value="native">native</option>
              <option value="quic">quic</option>
            </SelectField>
            <CheckboxField
              label={t("0-RTT")}
              checked={fields.zeroRtt}
              onChange={(event) => set({ zeroRtt: event.target.checked })}
            />
            <CheckboxField
              label={t("禁用 SNI")}
              checked={fields.disableSni}
              onChange={(event) => set({ disableSni: event.target.checked })}
            />
          </>
        )}
        {fields.protocol === "ssr" && (
          <>
            <SelectField label={t("加密方式")} {...bind("cipher")}>
              {ssrCiphers.map((cipher) => (
                <option key={cipher} value={cipher}>
                  {cipher}
                </option>
              ))}
            </SelectField>
            <SelectField label={t("SSR 协议")} {...bind("ssrProtocol")}>
              {ssrProtocols.map((value) => (
                <option key={value} value={value}>
                  {value}
                </option>
              ))}
            </SelectField>
            <SelectField label={t("SSR 混淆")} {...bind("ssrObfs")}>
              {ssrObfs.map((value) => (
                <option key={value} value={value}>
                  {value}
                </option>
              ))}
            </SelectField>
            <InputField
              label={t("SSR 协议参数")}
              {...code}
              {...bind("ssrProtocolParam")}
            />
            <InputField
              label={t("SSR 混淆参数")}
              {...code}
              {...bind("ssrObfsParam")}
            />
          </>
        )}
        {fields.protocol === "wireguard" && (
          <>
            <SecretField
              label={t("WireGuard 私钥")}
              placeholder={t("留空自动生成")}
              {...code}
              {...bind("wireGuardPrivateKey")}
            />
            <InputField
              label={t("WireGuard 对端公钥")}
              required
              {...code}
              {...bind("wireGuardPeerPublicKey")}
            />
            <SecretField
              label={t("WireGuard 预共享密钥")}
              placeholder={t("可留空")}
              {...code}
              {...bind("wireGuardPresharedKey")}
            />
            <TextareaField
              fieldClassName="sm:col-span-2"
              label={t("WireGuard 客户端地址（每行一个）")}
              placeholder={"10.0.0.2/32\nfd00::2/128"}
              required
              {...code}
              {...bind("wireGuardAddress")}
            />
            <NumberField
              label={t("WireGuard MTU")}
              min={1280}
              max={1500}
              {...bind("wireGuardMTU")}
            />
            <InputField
              label={t("WireGuard Reserved")}
              placeholder="1,2,3"
              {...code}
              {...bind("wireGuardReserved")}
            />
          </>
        )}
      </Section>
      {reality && (
        <Section title="Reality">
          <InputField
            label={t("Reality 目标地址")}
            placeholder="www.example.com:443"
            required
            {...code}
            {...bind("dest")}
          />
          <Generated
            kind="reality"
            label={t("生成 Reality 私钥")}
            onDone={(keys) => set({ privateKey: keys.private_key })}
          >
            <SecretField
              label={t("Reality 私钥")}
              placeholder={t("留空自动生成")}
              {...bind("privateKey")}
            />
          </Generated>
          <TextareaField
            label={t("Reality 域名（每行一个）")}
            placeholder="www.example.com"
            required
            {...code}
            {...bind("serverNames")}
          />
          <Generated
            kind="short_id"
            label={t("生成 Short ID")}
            onDone={(keys) =>
              set({
                shortIds: `${fields.shortIds.trim()}\n${keys.short_id}`.trim(),
              })
            }
          >
            <TextareaField
              label={t("Short ID（每行一个）")}
              placeholder={t("留空自动生成")}
              {...code}
              {...bind("shortIds")}
            />
          </Generated>
        </Section>
      )}
      {ServerForm.obfsTypes(fields.protocol).length > 0 && (
        <Section title={t("混淆设置")}>
          <OptionField
            label={t("混淆")}
            options={ServerForm.obfsTypes(fields.protocol)}
            {...bind("obfs")}
          />
          {fields.obfs.startsWith("simple_obfs") && (
            <InputField
              label={t("混淆域名")}
              required
              {...code}
              {...bind("obfsHost")}
            />
          )}
          {fields.obfs === "simple_obfs_http" && (
            <InputField
              label={t("混淆路径")}
              placeholder={t("可留空")}
              {...code}
              {...bind("path")}
            />
          )}
          {fields.obfs === "salamander" && (
            <Generated
              kind="obfs_password"
              label={t("生成混淆密码")}
              onDone={(keys) => set({ obfsPassword: keys.obfs_password })}
            >
              <SecretField
                label={t("混淆密码")}
                placeholder={t("留空自动生成")}
                {...bind("obfsPassword")}
              />
            </Generated>
          )}
          {fields.obfs === "xplus" && (
            <InputField
              label={t("obfs 值")}
              required
              {...code}
              {...bind("obfsPassword")}
            />
          )}
        </Section>
      )}
      {["hysteria", "hysteria1"].includes(fields.protocol) && (
        <Section title={t("节点带宽")}>
          <NumberField
            label={t("节点上行带宽")}
            max={1_000_000}
            suffix={t("Mbps")}
            placeholder={t("不限")}
            {...bind("upMbps")}
          />
          <NumberField
            label={t("节点下行带宽")}
            max={1_000_000}
            suffix={t("Mbps")}
            placeholder={t("不限")}
            {...bind("downMbps")}
          />
        </Section>
      )}
    </>
  )
}

// 大多数节点不需要的服务端参数
function AdvancedSection({ form, set, bind }: EditorProps) {
  const { fields } = form
  const [outer, setOuter] = useState("")
  const vless = fields.protocol === "vless"
  const xhttp = fields.streamType === "xhttp"
  const anytls = fields.protocol === "anytls"
  const mieru = fields.protocol === "mieru"
  if (!form.usesEch && !vless && !xhttp && !anytls && !mieru) return null

  return (
    <FoldedSection
      // 切换协议后按新协议的内容决定是否展开
      key={fields.protocol}
      title={t("高级协议参数")}
      open={[
        form.usesEch && fields.echKey,
        vless && fields.decryption,
        xhttp && fields.xhttpExtra,
        anytls && fields.paddingScheme,
        mieru && fields.trafficPattern,
      ].some(Boolean)}
    >
      {vless && (
        <>
          <Generated
            kind="vless"
            label={t("生成 VLESS 加密密钥")}
            onDone={(keys) =>
              set({
                decryption: keys.decryption,
                encryption: keys.encryption,
              })
            }
          >
            <SecretField
              label="Decryption" // i18n-ignore
              placeholder={t("可留空")}
              {...bind("decryption")}
            />
          </Generated>
          {form.usesEncryption && (
            <InputField
              label="Encryption" // i18n-ignore
              placeholder={t("留空自动生成")}
              {...code}
              {...bind("encryption")}
            />
          )}
        </>
      )}
      {xhttp && (
        <TextareaField
          fieldClassName="sm:col-span-2"
          label={t("XHTTP 附加参数（JSON）")}
          placeholder={optional('{"xPaddingBytes": "100-1000"}')}
          rows={6}
          {...code}
          {...bind("xhttpExtra")}
        />
      )}
      {form.usesEch && (
        <>
          <Generated
            kind="ech"
            param={outer.trim()}
            label={t("生成 ECH 密钥")}
            onDone={(keys) => set({ echKey: keys.ech_key })}
          >
            <InputField
              label={t("ECH 外层域名")}
              placeholder="cover.example.com"
              {...code}
              value={outer}
              onChange={(event) => setOuter(event.target.value)}
            />
          </Generated>
          <TextareaField
            fieldClassName="sm:col-span-2"
            label={t("ECH 密钥")}
            placeholder={optional("-----BEGIN ECH KEYS-----")}
            rows={5}
            {...code}
            {...bind("echKey")}
          />
        </>
      )}
      {anytls && (
        <TextareaField
          fieldClassName="sm:col-span-2"
          label={t("填充方案（每行一条）")}
          placeholder={optional("stop=8")}
          rows={5}
          {...code}
          {...bind("paddingScheme")}
        />
      )}
      {mieru && (
        <InputField
          fieldClassName="sm:col-span-2"
          label={t("流量模式（mieru 导出的 base64）")}
          placeholder={t("可留空")}
          {...code}
          {...bind("trafficPattern")}
        />
      )}
    </FoldedSection>
  )
}

// 只影响订阅内容的参数
function ClientSection({ form, set, bind }: EditorProps) {
  const { fields } = form
  return (
    <Section title={t("客户端参数")}>
      {form.showsEntryTls && (
        <CheckboxField
          fieldClassName="sm:col-span-2"
          label={t("入口 TLS（由 CDN 或反向代理提供）")}
          checked={fields.entryTls}
          onChange={(event) => set({ entryTls: event.target.checked })}
        />
      )}
      {form.usesEntryTls && fields.protocol === "socks" && (
        <p className="text-sm text-muted-foreground sm:col-span-2">
          {t(
            "sing-box、Shadowrocket、v2rayN 和 v2rayNG 不显示该节点；SNI 与连接地址不同时，Clash 系列客户端可能也不显示。"
          )}
        </p>
      )}
      {form.isChild && form.usesSni && (
        <InputField
          label="SNI"
          placeholder={
            form.usesEntryTls ? "cdn.example.com" : t("留空沿用父节点")
          }
          required={form.usesEntryTls}
          {...code}
          {...bind("sni")}
        />
      )}
      {form.usesPath && (
        <InputField
          label="Host" // i18n-ignore
          placeholder={form.usesTls ? t("留空使用 SNI") : t("留空使用连接地址")}
          {...code}
          {...bind("clientHost")}
        />
      )}
      {form.usesFingerprint && (
        <SelectField label={t("uTLS 指纹")} {...bind("fingerprint")}>
          <option value="">{t("默认")}</option>
          {fingerprints.map((name) => (
            <option key={name} value={name}>
              {name}
            </option>
          ))}
          {!form.usesReality && <option value="none">{t("关闭")}</option>}
        </SelectField>
      )}
      {form.usesAlpn && (
        <SelectField
          label="ALPN" // i18n-ignore
          {...bind("alpn")}
        >
          <option value="">{t("默认")}</option>
          <option value="h2,http/1.1">h2, http/1.1</option>
          <option value="http/1.1,h2">http/1.1, h2</option>
          <option value="h2">h2</option>
          <option value="http/1.1">http/1.1</option>
        </SelectField>
      )}
      <InputField
        label={
          fields.protocol === "hysteria" ? t("端口跳跃范围") : t("连接端口范围")
        }
        placeholder={optional("20000-30000")}
        pattern="[0-9]{1,5}-[0-9]{1,5}"
        title={t("格式为 20000-30000")}
        {...code}
        {...bind("ports")}
      />
      {fields.protocol === "hysteria" && (
        <>
          <NumberField
            label={t("端口跳跃间隔")}
            min={5}
            max={3600}
            suffix={t("秒")}
            placeholder={t("默认")}
            disabled={fields.ports.trim() === ""}
            {...bind("hopInterval")}
          />
          <NumberField
            label={t("客户端上行带宽")}
            max={1_000_000}
            suffix={t("Mbps")}
            placeholder={t("自动")}
            {...bind("clientUpMbps")}
          />
          <NumberField
            label={t("客户端下行带宽")}
            max={1_000_000}
            suffix={t("Mbps")}
            placeholder={t("自动")}
            {...bind("clientDownMbps")}
          />
        </>
      )}
      {fields.protocol === "mieru" && (
        <SelectField label={t("多路复用")} {...bind("multiplexing")}>
          <option value="">{t("默认")}</option>
          {Object.entries(multiplexing).map(([value, label]) => (
            <option key={value} value={value}>
              {t(label)}
            </option>
          ))}
        </SelectField>
      )}
      {form.usesTls && (
        <CheckboxField
          fieldClassName="self-end"
          label={t("允许不安全的证书")}
          checked={fields.allowInsecure}
          onChange={(event) => set({ allowInsecure: event.target.checked })}
        />
      )}
      {form.showsNoEch && (
        <CheckboxField
          fieldClassName="self-end"
          label={t("不使用 ECH")}
          checked={fields.noEch}
          onChange={(event) => set({ noEch: event.target.checked })}
        />
      )}
    </Section>
  )
}

function RateRangesSection({ form, set }: EditorProps) {
  const { rateRanges } = form.fields
  const change = (index: number, patch: Partial<RateRangeFields>) =>
    set({
      rateRanges: rateRanges.map((range, i) =>
        i === index ? { ...range, ...patch } : range
      ),
    })

  return (
    <FoldedSection
      title={t("倍率时段（服务器时间）")}
      open={rateRanges.length > 0}
    >
      {rateRanges.map((range, index) => (
        <section
          // 时段没有稳定标识，输入框都是受控的，用序号不会错位
          key={index}
          aria-label={t("时段 {{number}}", { number: index + 1 })}
          className="grid min-w-0 grid-cols-2 items-end gap-3 rounded-lg border p-3 sm:col-span-2 sm:grid-cols-[1fr_1fr_1fr_auto]"
        >
          <InputField
            label={t("开始时间")}
            type="time"
            className="appearance-none"
            required
            value={range.start}
            onChange={(event) => change(index, { start: event.target.value })}
          />
          <InputField
            label={t("结束时间")}
            type="time"
            className="appearance-none"
            required
            value={range.end}
            onChange={(event) => change(index, { end: event.target.value })}
          />
          <RateField
            label={t("时段倍率")}
            value={range.rate}
            onChange={(event) => change(index, { rate: event.target.value })}
          />
          <Button
            variant="outline"
            size="icon"
            className="justify-self-end"
            aria-label={t("删除时段 {{number}}", { number: index + 1 })}
            onClick={() =>
              set({ rateRanges: rateRanges.filter((_, i) => i !== index) })
            }
          >
            <Trash2 />
          </Button>
        </section>
      ))}
      {rateRanges.length < 24 && (
        <Button
          variant="outline"
          className="justify-self-start"
          onClick={() =>
            set({
              rateRanges: [...rateRanges, { start: "", end: "", rate: "" }],
            })
          }
        >
          <Plus />
          {t("添加时段")}
        </Button>
      )}
    </FoldedSection>
  )
}

function LimitSection({
  form,
  set,
  bind,
  existing,
}: EditorProps & { existing: boolean }) {
  const { fields } = form
  return (
    <FoldedSection
      title={t("限额与节点 ID")}
      open={Boolean(
        fields.speedLimit || fields.trafficLimit || fields.trafficResetDay
      )}
    >
      <NumberField
        label={t("节点限速")}
        min={1}
        max={1_000_000}
        suffix={t("Mbps")}
        placeholder={t("不限")}
        {...bind("speedLimit")}
      />
      <NumberField
        label={t("节点 ID")}
        min={1}
        max={2_147_483_647}
        placeholder={existing ? undefined : t("自动分配")}
        required={existing}
        {...bind("nodeId")}
      />
      <InputField
        label={t("节点流量限额")}
        type="number"
        inputMode="decimal"
        min={0}
        step="any"
        suffix={t("GB")}
        placeholder={t("不限")}
        {...bind("trafficLimit")}
      />
      <NumberField
        label={t("每月流量重置日")}
        min={1}
        max={31}
        suffix={t("日")}
        placeholder={t("不自动重置")}
        {...bind("trafficResetDay")}
      />
      {fields.trafficLimit.trim() !== "" && (
        <SelectField
          label={t("流量用尽后")}
          value={String(fields.stopOnLimit)}
          onChange={(event) =>
            set({ stopOnLimit: event.target.value === "true" })
          }
        >
          <option value="false">{t("对用户隐藏")}</option>
          <option value="true">{t("对用户隐藏并停止服务")}</option>
        </SelectField>
      )}
    </FoldedSection>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section
      aria-label={title}
      className="grid w-full min-w-0 gap-4 border-t pt-4 first:border-0 first:pt-0 sm:col-span-2 sm:grid-cols-2"
    >
      <h3 className="w-full min-w-fit whitespace-nowrap text-sm font-semibold sm:col-span-2">
        {title}
      </h3>
      {children}
    </section>
  )
}

function FoldedSection({
  title,
  open: initial,
  children,
}: {
  title: string
  open: boolean
  children: ReactNode
}) {
  const [open, setOpen] = useState(initial)
  return (
    <details
      className="group min-w-0 border-t pt-2 sm:col-span-2"
      open={open}
      onToggle={(event) => setOpen(event.currentTarget.open)}
    >
      <summary className="flex min-h-11 cursor-pointer list-none items-center justify-between gap-2 rounded-md text-sm font-semibold outline-none focus-visible:ring-3 focus-visible:ring-ring/60 compact:min-h-9 [&::-webkit-details-marker]:hidden">
        <span className="min-w-fit whitespace-nowrap">{title}</span>
        <ChevronDown
          aria-hidden
          className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-180"
        />
      </summary>
      <div className="grid gap-4 pt-2 pb-1 sm:grid-cols-2">{children}</div>
    </details>
  )
}

// 输入框右侧带生成按钮
function Generated({
  kind,
  param,
  label,
  onDone,
  children,
}: {
  kind: KeyKind
  param?: string
  label: string
  onDone: (keys: GeneratedKeys) => void
  children: ReactNode
}) {
  const [pending, setPending] = useState(false)

  async function generate() {
    setPending(true)
    try {
      onDone(await serversApi.generate(kind, param))
    } catch (error) {
      Toast.error(ApiError.messageOf(error))
    } finally {
      setPending(false)
    }
  }

  return (
    <div className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-end gap-2">
      {children}
      <Button
        variant="outline"
        size="icon"
        aria-label={label}
        title={label}
        disabled={pending}
        onClick={() => void generate()}
      >
        <Sparkles />
      </Button>
    </div>
  )
}

interface BoundProps {
  value: string
  onChange: (event: { target: { value: string } }) => void
}

function NumberField({
  min = 0,
  ...props
}: BoundProps & {
  label: string
  min?: number
  max?: number
  suffix?: string
  placeholder?: string
  required?: boolean
  disabled?: boolean
}) {
  return <InputField type="number" inputMode="numeric" min={min} {...props} />
}

function PortField(props: BoundProps & { label: string }) {
  return <NumberField min={1} max={65535} required {...props} />
}

function RateField(props: BoundProps & { label: string }) {
  return (
    <InputField
      type="number"
      inputMode="decimal"
      min={0}
      max={1000}
      step={0.01}
      suffix={t("倍")}
      required
      {...props}
    />
  )
}

function OptionField({
  label,
  options,
  ...bound
}: BoundProps & {
  label: string
  options: string[]
}) {
  if (options.length === 0) return null
  return (
    <SelectField label={label} {...bound}>
      {options.map((option) => (
        <option key={option} value={option}>
          {t(optionLabels[option] ?? option)}
        </option>
      ))}
    </SelectField>
  )
}
