const proxySchemes = [
  "socks5://",
  "socks5h://",
  "http://",
  "https://",
  "vless://",
  "vmess://",
  "ss://",
  "ssr://",
  "trojan://",
  "hysteria2://",
  "hy2://",
  "hysteria://",
  "tuic://",
  "anytls://",
  "naive+https://",
  "naive+quic://",
  "mierus://",
  "wireguard://",
]

// Mirrors the backend's line handling: trim, ignore blanks/# comments, ignore
// unsupported schemes, and deduplicate exact lines.
export function proxyPoolEntryCount(text: string): number {
  const seen = new Set<string>()
  for (const raw of text.replace(/\r\n?/g, "\n").split("\n")) {
    const line = raw.trim()
    if (line === "" || line.startsWith("#")) continue
    const lower = line.toLowerCase()
    if (!proxySchemes.some((scheme) => lower.startsWith(scheme))) continue
    seen.add(line)
  }
  return seen.size
}
