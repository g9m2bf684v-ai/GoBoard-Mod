import { ApiClient } from "@goboard/shared/lib/api-client"
import { AuthApi } from "@goboard/shared/lib/auth-api"
import { TokenStore } from "@goboard/shared/lib/token-store"

export const tokens = new TokenStore("goboard.staff.token")
export const client = new ApiClient("/api/v1/staff", tokens)
export const auth = new AuthApi(client, tokens)
