import { ApiClient } from "@goboard/shared/lib/api-client"
import { AuthApi } from "@goboard/shared/lib/auth-api"
import { TokenStore } from "@goboard/shared/lib/token-store"

import { staffPath } from "../base-path"

export const tokens = new TokenStore("goboard.staff.token")
export const client = new ApiClient("/api/v1/staff", tokens, {
  "X-Staff-Path": staffPath,
})
export const auth = new AuthApi(client, tokens)

export function newRequestId(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) =>
    byte.toString(16).padStart(2, "0")
  ).join("")
}
