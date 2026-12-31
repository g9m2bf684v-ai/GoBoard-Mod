import { Button } from "@goboard/shared/components/button"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import {
  FormError,
  InputField,
  SecretField,
  SelectField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { msg, t } from "@goboard/shared/lib/i18n"
import { Eye, EyeOff } from "lucide-react"
import { useState } from "react"

import type { ServerDetail } from "../api/servers"
import type { NodeSettingsView } from "../api/v2node"
import { GoBoardNodeConfig } from "../goboard-node-config"
import { SogaConfig, type CertFields, type CertMode } from "../soga-config"
import { V2NodeConfig } from "../v2node-config"

type Program = "goboard-node" | "soga" | "v2node"

const certModes: Record<CertMode, string> = {
  none: msg("不设置"),
  http: msg("自动申请（HTTP 验证，需要 80 端口）"),
  dns: msg("自动申请（DNS 验证）"),
  self: msg("自签名"),
  file: msg("证书文件"),
}

const code = {
  className: "font-mono",
  autoCapitalize: "none",
  autoComplete: "off",
  spellCheck: false,
}

// 对接节点程序所需的配置内容与安装命令
export function NodeIntegration({
  siteUrl,
  server,
  v2node,
  installScriptURL,
  onResetConfigToken,
}: {
  siteUrl: string
  server: ServerDetail
  v2node?: NodeSettingsView
  installScriptURL?: string
  onResetConfigToken: () => Promise<void>
}) {
  // 早期的 Trojan 节点没有 tls_type，它们使用 TLS
  const usesTls =
    server.protocol === "hysteria" ||
    server.config.tls_type === "tls" ||
    (server.protocol === "trojan" && server.config.tls_type !== "reality")
  const supported = GoBoardNodeConfig.supports(server)
  const [program, setProgram] = useState<Program>(
    supported ? "goboard-node" : "soga"
  )
  const [url, setUrl] = useState(`${siteUrl || window.location.origin}/node/`)
  const [license, setLicense] = useState("")
  const [cert, setCert] = useState<CertFields>({
    mode: usesTls ? "http" : "none",
    domain: "",
    certFile: "",
    keyFile: "",
    provider: "",
    credentials: "",
  })
  // 开始填写后才显示错误
  const [touched, setTouched] = useState(false)
  const [visible, setVisible] = useState(false)
  const [confirming, setConfirming] = useState(false)

  const panel = { panelUrl: url, key: server.api_key ?? "" }
  const configs: Record<
    Program,
    GoBoardNodeConfig | SogaConfig | V2NodeConfig
  > = {
    "goboard-node": GoBoardNodeConfig.forServer({
      ...panel,
      server,
      cert: usesTls ? cert : undefined,
    }),
    soga: SogaConfig.forTarget({
      ...panel,
      configToken: server.config_token ?? "",
      target: [
        { key: "node_id", value: String(server.node_id) },
        { key: "server_type", value: server.protocol },
      ],
    })
      .withLicense(license)
      .withCert(cert),
    v2node: V2NodeConfig.forServer({
      panelUrl: url,
      serverID: server.id,
      key: v2node?.node_token ?? "",
      installScriptURL: installScriptURL ?? "",
    }),
  }
  const config = configs[program]
  // GoBoardNode 只能使用证书文件；v2node 的证书由机器页面的节点设置下发。
  const certModeOf: Record<Program, CertMode> = {
    "goboard-node": usesTls ? "file" : "none",
    soga: cert.mode,
    v2node: "none",
  }
  const certMode = certModeOf[program]
  const shown = visible ? config : config.masked()
  const problem =
    program === "v2node" && !v2node?.enabled
      ? t("请先在 机器 页面为节点启用 v2node。")
      : config.problem
  const bindCert = (name: Exclude<keyof CertFields, "mode">) => ({
    ...code,
    value: cert[name],
    onChange: (event: { target: { value: string } }) =>
      setCert({ ...cert, [name]: event.target.value }),
  })

  return (
    <section
      className="grid min-w-0 content-start gap-3"
      onChange={() => setTouched(true)}
    >
      <h2 className="font-medium">{t("对接配置")}</h2>
      <SelectField
        label={t("服务端")}
        value={program}
        onChange={(event) => {
          setProgram(event.target.value as Program)
          setTouched(true)
        }}
      >
        <option value="goboard-node" disabled={!supported}>
          {supported ? "GoBoardNode" : t("GoBoardNode（不支持该节点的配置）")}
        </option>
        <option value="soga">soga</option>
        <option value="v2node">v2node</option>
      </SelectField>
      {program === "v2node" && (
        <p className="text-sm text-muted-foreground">
          {t(
            "v2node 的 ApiHost 会自动去掉 /node/ 后缀，节点编号使用面板中的节点 ID，ApiKey 使用该节点的 v2node 密钥。"
          )}
        </p>
      )}
      <InputField
        label={t("面板地址")}
        type="url"
        value={url}
        onChange={(event) => setUrl(event.target.value)}
      />
      {program === "soga" && (
        <>
          <SecretField
            label={t("soga 授权码")}
            placeholder={t("可留空")}
            value={license}
            onChange={(event) => setLicense(event.target.value)}
          />
          <SelectField
            label={t("证书")}
            value={cert.mode}
            onChange={(event) => {
              setCert({ ...cert, mode: event.target.value as CertMode })
              setTouched(true)
            }}
          >
            {Object.entries(certModes).map(([value, label]) => (
              <option key={value} value={value}>
                {t(label)}
              </option>
            ))}
          </SelectField>
        </>
      )}
      {usesTls && program !== "v2node" && (
        <p className="text-sm text-muted-foreground">
          {t("节点使用 TLS，需要设置证书。")}
        </p>
      )}
      {certMode !== "none" && certMode !== "file" && (
        <InputField
          label={t("证书域名")}
          placeholder="hk1.example.com"
          {...bindCert("domain")}
        />
      )}
      {certMode === "dns" && (
        <>
          <InputField
            label={t("DNS 服务商")}
            placeholder="cloudflare"
            {...bindCert("provider")}
          />
          <TextareaField
            label={t("DNS 凭据（每行一条）")}
            placeholder="DNS_CF_Token=xxx"
            {...bindCert("credentials")}
          />
        </>
      )}
      {certMode === "file" && (
        <>
          <InputField
            label={t("证书文件路径")}
            placeholder={`/etc/${program}/cert.pem`}
            {...bindCert("certFile")}
          />
          <InputField
            label={t("私钥文件路径")}
            placeholder={`/etc/${program}/key.pem`}
            {...bindCert("keyFile")}
          />
        </>
      )}
      <Output title={t("安装命令")} text={shown.toInstallCommand()} />
      <Output title={t("配置文件")} text={shown.toFile()} />
      <FormError>{touched ? problem : undefined}</FormError>
      <div className="flex flex-wrap gap-2">
        {problem === undefined && (
          <>
            <CopyButton
              text={config.toInstallCommand()}
              label={t("复制安装命令")}
            />
            <CopyButton text={config.toFile()} label={t("复制配置")} />
          </>
        )}
        <Button variant="outline" onClick={() => setVisible(!visible)}>
          {visible ? <EyeOff /> : <Eye />}
          {visible ? t("隐藏密钥") : t("显示密钥")}
        </Button>
        {program === "soga" && (
          <Button variant="destructive" onClick={() => setConfirming(true)}>
            {t("重置规则地址")}
          </Button>
        )}
      </div>
      {confirming && (
        <ConfirmDialog
          title={t("重置规则地址？")}
          description={t(
            "旧地址立即失效，在 soga 上更新配置前，路由与 DNS 规则不再更新。"
          )}
          confirmLabel={t("重置")}
          onClose={() => setConfirming(false)}
          onConfirm={async () => {
            await onResetConfigToken()
            setConfirming(false)
          }}
        />
      )}
    </section>
  )
}

function Output({ title, text }: { title: string; text: string }) {
  return (
    <figure className="grid min-w-0 gap-2">
      <figcaption className="text-sm leading-none font-medium">
        {title}
      </figcaption>
      <pre
        dir="ltr"
        className="rounded-lg bg-muted p-3 font-mono text-sm break-all whitespace-pre-wrap"
      >
        {text}
      </pre>
    </figure>
  )
}
