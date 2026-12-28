import type { NavGroup } from "@goboard/shared/components/navigation"
import { msg } from "@goboard/shared/lib/i18n"
import { CircleUser, Users } from "lucide-react"

export const navigation: NavGroup[] = [
  {
    items: [
      { to: "/", label: msg("我的客户"), icon: Users },
      { to: "/account", label: msg("账号"), icon: CircleUser },
    ],
  },
]
