import type { ThemeColor } from "@goboard/shared/components/theme-provider"
import type { ResetMethod } from "@goboard/shared/lib/billing"
import type { ClientDownload } from "@goboard/shared/lib/clients"

import { client } from "./client"

export interface SiteSettings {
  name: string
  description: string
  site_url: string
  subscribe_urls: string[]
  logo_url: string
  tos_url: string
  registration_enabled: boolean
  force_https: boolean
  trial_plan_id: number | null
  trial_hours: number
  trial_minutes: number
  currency: string
  currency_symbol: string
  ticket_must_wait_reply: boolean
}

export type CaptchaType = "recaptcha" | "recaptcha_v3" | "turnstile"

export interface SafeSettings {
  email_verification_enabled: boolean
  email_alias_blocked: boolean
  email_suffix_whitelist_enabled: boolean
  email_suffix_whitelist: string[]
  login_by_mail_link: boolean
  site_host_only: boolean
  admin_path: string
  admin_host: string
  captcha_enabled: boolean
  captcha_type: CaptchaType
  recaptcha_site_key: string
  recaptcha_secret_key: string
  recaptcha_v3_site_key: string
  recaptcha_v3_secret_key: string
  recaptcha_v3_min_score: number
  turnstile_site_key: string
  turnstile_secret_key: string
  register_limit_enabled: boolean
  register_limit_count: number
  register_limit_minutes: number
  password_limit_enabled: boolean
  password_limit_count: number
  password_limit_minutes: number
}

export interface SubscribeSettings {
  path: string
  default_reset_method: ResetMethod
  plan_change_enabled: boolean
  surplus_enabled: boolean
  reset_on_renewal: boolean
  reset_on_plan_change: boolean
  show_info_nodes: boolean
  show_protocol_in_name: boolean
  show_tags_in_name: boolean
  default_remind_expire: boolean
  default_remind_traffic: boolean
  encryption_enabled: boolean
  encryption_key: string
  encryption_iv: string
  encryption_plan_ids: number[]
  encryption_user_agents: string[]
}

export interface InviteSettings {
  invite_required: boolean
  code_limit: number
  code_reusable: boolean
  commission_rate: number
  commission_first_order_only: boolean
  commission_auto_confirm: boolean
  withdraw_enabled: boolean
  // 单位分
  withdraw_min: number
  withdraw_methods: string[]
  distribution_enabled: boolean
  distribution_rate_l1: number
  distribution_rate_l2: number
  distribution_rate_l3: number
}

export interface ServerSettings {
  node_key: string
  pull_interval: number
  push_interval: number
  disable_node_device_limit: boolean
  node_install_script_url: string
  allow_query_token: boolean
  allow_legacy_shared_token: boolean
}

export type EmailEncryption = "none" | "tls" | "starttls"

export interface EmailSettings {
  host: string
  port: number
  encryption: EmailEncryption
  username: string
  password: string
  from_address: string
  remind_enabled: boolean
}

export interface TelegramSettings {
  bot_enabled: boolean
  bot_token: string
  webhook_url: string
  discuss_link: string
  ticket_notify_enabled: boolean
  payment_notify_enabled: boolean
  server_notify_enabled: boolean
  order_notify_enabled: boolean
  welcome_text: string
  help_text: string
  group_ids: string[]
}

export interface CrispSettings {
  crisp_enabled: boolean
  crisp_website_id: string
}

export interface ClientSettings {
  client_only_mode: boolean
  downloads: ClientDownload[]
  downloads_configured: boolean
  downloads_enabled: boolean
  download_page_enabled: boolean
  download_title: string
  download_subtitle: string
  download_login_enabled: boolean
  download_register_enabled: boolean
  order_client_ua: string
}

export interface AppSettings {
  windows_version: string
  windows_download_url: string
  macos_version: string
  macos_download_url: string
  android_version: string
  android_download_url: string
}

export interface AppearanceSettings {
  theme_color: ThemeColor | `#${string}`
  allow_custom_theme: boolean
  default_color_mode: "system" | "light" | "dark"
  background_url: string
  custom_html: string
  custom_notice: string
  external_origins: string[]
  // 用户端主题：classic 为默认 React/TS 主题，ez-goboard 为 EZ-GoBoard 主题
  theme_id: "classic" | "ez-goboard"
  ez_season: "default" | "auto" | "spring" | "summer" | "autumn" | "winter"
  ez_season_effect: boolean
  nextin_login_enabled: boolean
  nextin_site_identifier: string
  nextin_login_title: string
  nextin_login_description: string
  nextin_login_button: string
  nextin_login_title_zh: string
  nextin_login_title_vi: string
  nextin_login_title_en: string
  nextin_login_description_zh: string
  nextin_login_description_vi: string
  nextin_login_description_en: string
  nextin_login_button_zh: string
  nextin_login_button_vi: string
  nextin_login_button_en: string
  nextin_login_icon_url: string
  nextin_login_deep_link: string
}

export interface ExternalSettings {
  enabled: boolean
  scan_interval_seconds: number
  health_interval_seconds: number
  timeout_millis: number
  max_concurrency: number
}

export interface LegacyThemeSettings {
  enabled: boolean
  id: string
  configs: Record<string, Record<string, string>>
}

export interface PluginSettings {
  webhook_enabled: boolean
  webhook_url: string
  webhook_secret: string
  webhook_events: string[]
}

export interface BackupSettings {
  enabled: boolean
  // hours=每 N 小时，daily=每天，weekly=每周，cron=自定义
  schedule: "hours" | "daily" | "weekly" | "cron"
  // hours 模式的间隔小时数
  interval_hours: number
  // weekly 模式的星期，0 为周日
  weekday: number
  // HH:MM，服务器所在时区，daily/weekly 使用
  time: string
  // cron 模式的 5 段表达式
  cron: string
  keep: number
  upload_enabled: boolean
  endpoint: string
  region: string
  bucket: string
  prefix: string
  access_key: string
  secret_key: string
}

export interface RiskSettings {
  enabled: boolean
  block_status_code: 403 | 444
  auto_ban_enabled: boolean
  auto_ban_threshold: number
  auto_ban_window_seconds: number
  login_scan_enabled: boolean
  login_scan_threshold: number
  login_scan_window_seconds: number
  auto_ban_seconds: number
  common_user_agents: string[]
  ip_allowlist: string[]
  activity_enabled: boolean
  activity_retention_days: number
}

export interface NodeRef {
  type: string
  id: number
}

export interface NodeWhitelistRule {
  id: number
  name: string
  ua: string
  all_nodes: boolean
  nodes: NodeRef[]
  remark: string
}

export interface ExternalClashRule {
  id: number
  enabled: boolean
  name: string
  url: string
  prefix: string
  filter_regex: string
  cache_minutes: number
  target_type: "all" | "plan" | "user" | "group"
  target_plans: number[]
  target_users: string[]
  target_groups: number[]
  fetch_ua: string
  ua_whitelist: string[]
  ua_rule_ids: number[]
  proxy_dns_server: string
}

export interface DomainRewriteRule {
  ua: string
  domain: string
  ip: string
}

export interface GuardSettings {
  external_clash_enabled: boolean
  external_clash_rules: ExternalClashRule[]
  node_whitelist_rules: NodeWhitelistRule[]
  domain_rewrite_rules: DomainRewriteRule[]
}

export interface Settings {
  site: SiteSettings
  safe: SafeSettings
  subscribe: SubscribeSettings
  invite: InviteSettings
  server: ServerSettings
  email: EmailSettings
  telegram: TelegramSettings
  crisp: CrispSettings
  risk: RiskSettings
  guard: GuardSettings
  app: AppSettings
  client: ClientSettings
  appearance: AppearanceSettings
  backup: BackupSettings
  plugins: PluginSettings
  legacy_theme: LegacyThemeSettings
  external: ExternalSettings
}

export type SettingsGroup = keyof Settings

// 随设置返回的服务器情况，不能修改
export interface ServerInfo {
  // 页面由后端提供，后台路径、域名限制和外部来源才能生效
  hosted: boolean
  // 服务器设置了备份目录
  backup_available: boolean
  // 带有服务器的时区，如 2026-12-23T08:00:00+08:00
  server_time: string
}

export interface LogoUploadResult {
  url: string
  site?: SiteSettings
}

export const settingsApi = {
  get: (signal: AbortSignal) =>
    client.get<Settings & ServerInfo>("/settings", signal),

  // 没有提交的字段保持不变，返回规范化后的整组设置
  save: <Group extends SettingsGroup>(
    group: Group,
    settings: Partial<Settings[Group]>
  ) => client.put<Settings[Group]>(`/settings/${group}`, settings),

  // 读取 4 个默认平台和安装教程；只填入表单，仍由管理员点击保存后才生效
  clientDownloadDefaults: () =>
    client.get<{ downloads: ClientDownload[] }>(
      "/settings/client/defaults"
    ),

  // 上传站点图标并立即写入 site.logo_url；target=download 只返回 URL 供客户端图标使用
  uploadLogo: (file: File, target: "site" | "download" = "site") => {
    const form = new FormData()
    form.append("file", file)
    const query = target === "download" ? "?target=download" : ""
    return client.postForm<LogoUploadResult>(`/upload/logo${query}`, form)
  },
}
