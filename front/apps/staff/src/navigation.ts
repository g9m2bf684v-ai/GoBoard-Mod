import type { NavGroup } from "@goboard/shared/components/navigation"
import { msg } from "@goboard/shared/lib/i18n"
import {
  CircleUser,
  Coins,
  Globe2,
  LayoutDashboard,
  MessagesSquare,
  MonitorSmartphone,
  ShoppingCart,
  Users,
} from "lucide-react"

export const navigation: NavGroup[] = [
  {
    items: [
      { to: "/", label: msg("仪表盘"), icon: LayoutDashboard },
      { to: "/clients", label: msg("我的客户"), icon: Users },
      { to: "/devices", label: msg("设备管理"), icon: MonitorSmartphone },
      { to: "/orders", label: msg("订单管理"), icon: ShoppingCart },
      { to: "/commissions", label: msg("佣金与提现"), icon: Coins },
      { to: "/tickets", label: msg("工单管理"), icon: MessagesSquare },
      { to: "/sub-sites", label: msg("子站点 / 域名"), icon: Globe2 },
      { to: "/account", label: msg("账号"), icon: CircleUser },
    ],
  },
]
