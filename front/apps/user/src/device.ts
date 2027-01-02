export function isAppleDevice(): boolean {
  if (typeof navigator === "undefined") return false
  const ua = navigator.userAgent || ""
  const platform =
    (navigator as { userAgentData?: { platform?: string } }).userAgentData
      ?.platform ||
    navigator.platform ||
    ""
  return (
    /iPhone|iPad|iPod|Macintosh|Mac OS X/i.test(ua) ||
    /iPhone|iPad|iPod|Mac/i.test(platform) ||
    (platform === "MacIntel" && navigator.maxTouchPoints > 1)
  )
}
