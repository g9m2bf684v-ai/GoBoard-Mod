import { client } from "./client"

export interface LegacyThemeField {
  label: string
  placeholder?: string
  field_name: string
  field_type: "input" | "textarea" | "select"
  select_options?: Record<string, string>
  default_value?: string
}

export interface LegacyTheme {
  id: string
  name: string
  description: string
  version: string
  fields: LegacyThemeField[]
  config: Record<string, string>
}

export interface LegacyThemeList {
  themes: LegacyTheme[]
  enabled: boolean
  active: string
}

export const legacyThemesApi = {
  list: (signal: AbortSignal) =>
    client.get<LegacyThemeList>("/legacy-themes", signal),
  activate: (enabled: boolean, id: string) =>
    client.put<true>("/legacy-themes/active", { enabled, id }),
  saveConfig: (id: string, values: Record<string, string>) =>
    client.put<Record<string, string>>(
      `/legacy-themes/${encodeURIComponent(id)}/config`,
      values
    ),
}
