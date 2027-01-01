import { Eye, EyeOff, LockKeyhole, type LucideIcon } from "lucide-react"
import { useId, useState, type ComponentProps, type ReactNode } from "react"

import { t } from "@goboard/shared/lib/i18n"

type InputProps = Omit<ComponentProps<"input">, "className"> & {
  label: string
  icon?: LucideIcon
  trailing?: ReactNode
  fieldClassName?: string
}

// 带左侧图标和必填星号的认证输入框。
export function EzAuthField({
  label,
  icon: Icon,
  trailing,
  fieldClassName,
  ...props
}: InputProps) {
  const id = useId()
  return (
    <div className={fieldClassName ? `ez-field ${fieldClassName}` : "ez-field"}>
      <label htmlFor={id}>
        {label}
        {props.required && (
          <span className="ez-required" aria-hidden>
            *
          </span>
        )}
      </label>
      <div className="ez-control-wrap">
        {Icon && <Icon aria-hidden className="ez-control-icon" />}
        <input
          id={id}
          className={[
            "ez-auth-input",
            Icon && "has-leading",
            trailing && "has-trailing",
          ]
            .filter(Boolean)
            .join(" ")}
          {...props}
        />
        {trailing}
      </div>
    </div>
  )
}

// 密码框，右侧提供显示/隐藏切换。
export function EzPasswordField({
  label,
  icon = LockKeyhole,
  ...props
}: Omit<InputProps, "trailing" | "type">) {
  const [visible, setVisible] = useState(false)
  return (
    <EzAuthField
      {...props}
      label={label}
      icon={icon}
      type={visible ? "text" : "password"}
      trailing={
        <button
          type="button"
          className="ez-eye"
          aria-label={visible ? t("隐藏密码") : t("显示密码")}
          title={visible ? t("隐藏密码") : t("显示密码")}
          onClick={() => setVisible((value) => !value)}
        >
          {visible ? <EyeOff aria-hidden /> : <Eye aria-hidden />}
        </button>
      }
    />
  )
}
