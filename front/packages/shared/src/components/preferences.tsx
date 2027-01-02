import { Popover } from "@base-ui/react/popover"
import { Languages, Monitor, Moon, Palette, Sun } from "lucide-react"
import { useContext, useSyncExternalStore, type ReactNode } from "react"
import { cn } from "cn"

import { Appearance, type AppearanceMode } from "../lib/appearance"
import { I18n, languageNames, msg, t } from "../lib/i18n"
import { menuPopupClass } from "./action-menu"
import { Button } from "./button"
import { Select } from "./select"
import { PersonalTheme, ThemePicker } from "./theme-provider"
import { Toast } from "./toast"

const modes: Record<AppearanceMode, string> = {
  light: msg("浅色"),
  dark: msg("深色"),
  system: msg("跟随系统"),
}

export function Preferences() {
  const theme = useContext(PersonalTheme)
  const mode = useSyncExternalStore(Appearance.subscribe, Appearance.get)

  return (
    <>
      <ChoiceButton
        label={t("语言")}
        icon={<Languages />}
        value={I18n.language}
        options={I18n.languages.map((value) => [value, languageNames[value]])}
        onChange={(value) =>
          I18n.change(value).catch(() =>
            Toast.error(t("语言加载失败，请稍后重试"))
          )
        }
      />
      <ChoiceButton
        label={t("外观")}
        icon={
          mode === "light" ? <Sun /> : mode === "dark" ? <Moon /> : <Monitor />
        }
        value={mode}
        options={(["light", "dark", "system"] as const).map((value) => [
          value,
          t(modes[value]),
        ])}
        onChange={Appearance.set}
      />
      {theme && (
        <Popover.Root>
          <Popover.Trigger
            render={
              <Button
                variant="ghost"
                size="icon"
                aria-label={t("主题色")}
                title={t("主题色")}
                className="text-primary"
              />
            }
          >
            <Palette />
          </Popover.Trigger>
          <Popover.Portal>
            <Popover.Positioner className="z-[100]" sideOffset={6}>
              <Popover.Popup
                className={cn(
                  menuPopupClass,
                  "grid w-72 max-w-(--available-width) gap-3 p-4"
                )}
              >
                <Popover.Title className="font-medium">{t("主题色")}</Popover.Title>
                <ThemePicker
                  value={theme.color}
                  onChange={theme.set}
                />
                <Button
                  variant="outline"
                  disabled={!theme.custom}
                  onClick={() => theme.set()}
                >
                  {t("恢复默认")}
                </Button>
              </Popover.Popup>
            </Popover.Positioner>
          </Popover.Portal>
        </Popover.Root>
      )}
    </>
  )
}

function ChoiceButton<Value extends string>({
  label,
  icon,
  value,
  options,
  onChange,
}: {
  label: string
  icon: ReactNode
  value: Value
  options: [Value, string][]
  onChange: (value: Value) => void
}) {
  return (
    <Select
      aria-label={label}
      icon={icon}
      value={value}
      onChange={({ target }) => onChange(target.value as Value)}
    >
      {options.map(([option, name]) => (
        <option key={option} value={option}>
          {name}
        </option>
      ))}
    </Select>
  )
}
