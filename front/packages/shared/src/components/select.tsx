import { Select as BaseSelect } from "@base-ui/react/select"
import { Check, ChevronDown } from "lucide-react"
import {
  Children,
  isValidElement,
  useState,
  type ComponentProps,
  type ReactElement,
  type ReactNode,
} from "react"
import { cn } from "cn"

import { menuPopupClass } from "./action-menu"
import { buttonVariants } from "./button"
import { controlClass } from "./input"

export interface SelectProps {
  id?: string
  name?: string
  "aria-label"?: string
  value?: string | number
  defaultValue?: string | number
  required?: boolean
  disabled?: boolean
  autoFocus?: boolean
  className?: string
  // 传入时只显示图标，不显示选中的内容
  icon?: ReactNode
  // <option> 元素，写法与原生下拉框相同
  children: ReactNode
  onChange?: (event: { target: { value: string } }) => void
}

// 与原生下拉框一样，当前值不在选项中时选中第一个可用的选项
export function Select({
  name,
  value,
  defaultValue,
  required,
  disabled,
  className,
  icon,
  children,
  onChange,
  ...props
}: SelectProps) {
  const [chosen, setChosen] = useState(defaultValue)
  const options = Children.toArray(children)
    .filter((child): child is ReactElement<ComponentProps<"option">> =>
      isValidElement(child)
    )
    .map(({ props: { value, disabled, children } }) => {
      const label = Children.toArray(children).join("")
      return { value: String(value ?? label), label, disabled }
    })
  const current =
    options.find((option) => option.value === String(value ?? chosen)) ??
    options.find((option) => !option.disabled)

  return (
    // 校验提示指向组件内隐藏的 input，把它固定在下拉框底部；字号不小于 16px，iOS 聚焦时不放大页面
    <div className="relative min-w-0 [&>input]:absolute! [&>input]:inset-auto! [&>input]:start-4! [&>input]:bottom-0! [&>input]:text-base!">
      <BaseSelect.Root
        name={name}
        value={current?.value ?? null}
        required={required}
        disabled={disabled}
        onValueChange={(next) => {
          if (next === null) return
          setChosen(next)
          onChange?.({ target: { value: next } })
        }}
      >
        <BaseSelect.Trigger
          className={cn(
            icon
              ? buttonVariants({ variant: "ghost", size: "icon" })
              : [
                  controlClass,
                  "flex h-11 items-center justify-between gap-2 text-start aria-expanded:border-ring compact:h-9",
                ],
            className
          )}
          title={icon ? props["aria-label"] : undefined}
          {...props}
        >
          {icon ?? (
            <>
              <span className="min-w-0 truncate">{current?.label}</span>
              <ChevronDown
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground"
              />
            </>
          )}
        </BaseSelect.Trigger>
        <BaseSelect.Portal>
          <BaseSelect.Positioner
            className="z-[100]"
            align="start"
            sideOffset={4}
            alignItemWithTrigger={false}
          >
            <BaseSelect.Popup
              className={cn(
                menuPopupClass,
                "max-h-[min(var(--available-height),24rem)] max-w-(--available-width) min-w-(--anchor-width) overscroll-contain"
              )}
            >
              <BaseSelect.List>
                {options.map(({ value, label, disabled }) => (
                  <BaseSelect.Item
                    key={value}
                    value={value}
                    disabled={disabled}
                    className="flex min-h-11 cursor-pointer items-center gap-2 rounded-md px-3 outline-none data-disabled:cursor-default data-disabled:opacity-50 data-highlighted:bg-accent data-selected:font-medium compact:min-h-9"
                  >
                    <BaseSelect.ItemText className="min-w-0 flex-1 wrap-anywhere">
                      {label}
                    </BaseSelect.ItemText>
                    <BaseSelect.ItemIndicator>
                      <Check aria-hidden className="size-4 text-primary" />
                    </BaseSelect.ItemIndicator>
                  </BaseSelect.Item>
                ))}
              </BaseSelect.List>
            </BaseSelect.Popup>
          </BaseSelect.Positioner>
        </BaseSelect.Portal>
      </BaseSelect.Root>
    </div>
  )
}
