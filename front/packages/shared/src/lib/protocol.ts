export type Protocol =
  | "vmess"
  | "vless"
  | "trojan"
  | "shadowsocks"
  | "hysteria"
  | "hysteria1"
  | "tuic"
  | "naive"
  | "ssr"
  | "wireguard"
  | "anytls"
  | "mieru"
  | "socks"

export const protocolNames: Record<Protocol, string> = {
  vmess: "VMess",
  vless: "VLESS",
  trojan: "Trojan",
  shadowsocks: "Shadowsocks",
  hysteria: "Hysteria 2",
  hysteria1: "Hysteria 1",
  tuic: "TUIC",
  naive: "NaiveProxy",
  ssr: "ShadowsocksR",
  wireguard: "WireGuard",
  anytls: "AnyTLS",
  mieru: "Mieru",
  socks: "SOCKS5",
}
