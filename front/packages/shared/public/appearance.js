// 在首屏绘制前应用深浅色和主题色，避免闪烁。CSP 不允许内联脚本，所以是单独的文件
{
  const root = document.documentElement
  const system = matchMedia("(prefers-color-scheme: dark)")
  const embedded = document.getElementById("site-config")
  let site = null
  try {
    site = embedded ? JSON.parse(embedded.textContent) : null
  } catch {
    site = null
  }
  // 首屏绘制前应用用户端主题，避免默认主题闪烁。当前构建仅在用户端加载主题样式。
  if (site?.appearance?.theme_id === "ez-goboard") {
    root.dataset.uiTheme = "ez-goboard"
  } else {
    delete root.dataset.uiTheme
  }
  const apply = () => {
    const saved = localStorage.getItem("goboard.appearance")
    const fallback = site?.appearance?.default_color_mode
    const mode =
      saved === "light" || saved === "dark" || saved === "system"
        ? saved
        : fallback === "light" || fallback === "dark"
          ? fallback
          : "system"
    const dark = mode === "dark" || (mode === "system" && system.matches)
    root.classList.toggle("dark", dark)
    root.style.colorScheme = dark ? "dark" : "light"
  }
  apply()
  system.addEventListener("change", apply)
  // storage 只在其他标签页触发，本页由 Appearance.set 派发 appearancechange
  addEventListener("storage", apply)
  addEventListener("appearancechange", apply)

  const { themeKey } = document.currentScript.dataset
  if (themeKey) {
    const config = document.getElementById("site-config")
    const hex = /^#[0-9a-f]{6}$/i
    let theme = localStorage.getItem(themeKey) ?? "default"
    if (config) {
      const { appearance } = JSON.parse(config.textContent)
      const custom = localStorage.getItem(themeKey + ".custom")
      theme =
        appearance.allow_custom_theme !== false && hex.test(custom)
          ? custom
          : appearance.theme_color
    }
    root.dataset.theme = theme
    if (hex.test(theme)) root.style.setProperty("--theme-color", theme)
  }
}
