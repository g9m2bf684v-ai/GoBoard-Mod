import { Popover } from "@base-ui/react/popover"
import { Appearance } from "@goboard/shared/lib/appearance"
import { I18n, languageNames, t, type Language } from "@goboard/shared/lib/i18n"
import { Toast } from "@goboard/shared/components/toast"
import { useMediaQuery } from "@goboard/shared/hooks/use-media-query"
import { Check, Languages, Moon, Sun } from "lucide-react"
import { useSyncExternalStore, useState, type ComponentProps } from "react"

// 语言与旗帜资源一一对应。zh-TW 沿用 EZ-Theme 的香港区旗素材。
const flags: Record<Language, string> = {
  "zh-CN": "/flags/CN.svg",
  "zh-TW": "/flags/HK.svg",
  "en-US": "/flags/GB.svg",
  "ja-JP": "/flags/JP.svg",
  "ko-KR": "/flags/KR.svg",
  "vi-VN": "/flags/VN.svg",
  "ru-RU": "/flags/RU.svg",
  "fa-IR": "/flags/IR.svg",
}

function currentFlag(): string {
  return flags[I18n.language] ?? flags["zh-CN"]
}

// 圆角玻璃按钮，认证页和用户端顶栏共用。
export function EzIconButton({
  label,
  className,
  children,
  ...props
}: ComponentProps<"button"> & { label: string }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      className={className ? `ez-icon-btn ${className}` : "ez-icon-btn"}
      {...props}
    >
      {children}
    </button>
  )
}

// 语言切换。切换后 I18n.change 会更新 localStorage，并由根组件重新渲染全部界面。
export function EzLanguageMenu({ className }: { className?: string }) {
  const [open, setOpen] = useState(false)
  const language = I18n.language

  function choose(code: Language) {
    setOpen(false)
    void I18n.change(code).catch(() =>
      Toast.error(t("语言加载失败，请稍后重试"))
    )
  }

  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Popover.Trigger
        render={
          <button
            type="button"
            aria-label={t("语言")}
            title={t("语言")}
            className={className ? `ez-icon-btn ${className}` : "ez-icon-btn"}
          />
        }
      >
        <img src={currentFlag()} alt="" className="ez-flag" />
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Positioner align="end" sideOffset={8} className="z-70">
          <Popover.Popup className="ez-popover">
            <p className="ez-popover-title">
              <Languages aria-hidden className="size-4" />
              {t("语言")}
            </p>
            <div className="grid gap-1">
              {I18n.languages.map((code) => (
                <button
                  key={code}
                  type="button"
                  className="ez-lang-option"
                  aria-pressed={code === language}
                  onClick={() => choose(code)}
                >
                  <img src={flags[code]} alt="" className="ez-flag" />
                  <span className="min-w-0 flex-1 truncate text-start">
                    {languageNames[code]}
                  </span>
                  {code === language && (
                    <Check aria-hidden className="size-4 text-primary" />
                  )}
                </button>
              ))}
            </div>
          </Popover.Popup>
        </Popover.Positioner>
      </Popover.Portal>
    </Popover.Root>
  )
}

// 快捷切换浅色/深色。写入现有 Appearance 偏好，与“外观”菜单保持同步。
export function EzThemeToggle({ className }: { className?: string }) {
  const mode = useSyncExternalStore(Appearance.subscribe, Appearance.get)
  const systemDark = useMediaQuery("(prefers-color-scheme: dark)")
  const dark = mode === "dark" || (mode === "system" && systemDark)
  const label = dark ? t("切换到浅色") : t("切换到深色")

  return (
    <EzIconButton
      label={label}
      className={className}
      onClick={() => Appearance.set(dark ? "light" : "dark")}
    >
      {dark ? <Sun aria-hidden /> : <Moon aria-hidden />}
    </EzIconButton>
  )
}
