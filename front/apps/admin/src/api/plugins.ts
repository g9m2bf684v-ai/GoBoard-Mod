import { client } from "./client"

export interface PluginView {
  code: string
  name: string
  version: string
  builtin: boolean
  enabled: boolean
  description: string
}

export const pluginsApi = {
  list: (signal: AbortSignal) => client.get<PluginView[]>("/plugins", signal),
  testWebhook: () => client.post<true>("/plugins/webhook/test"),
}
