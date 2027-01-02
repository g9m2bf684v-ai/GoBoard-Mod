import { Button } from "@goboard/shared/components/button"
import { InputField, TextareaField } from "@goboard/shared/components/fields"
import type {
  ClientDownloadGuide,
  ClientDownloadGuideStep,
  ClientDownloadGuideText,
} from "@goboard/shared/lib/clients"
import { t } from "@goboard/shared/lib/i18n"
import { ChevronDown, ChevronUp, Plus, Trash2 } from "lucide-react"
import { useState } from "react"

type GuideLanguage = "zh" | "vi" | "en"

const languages: { value: GuideLanguage; label: string }[] = [
  { value: "zh", label: "中文" },
  { value: "vi", label: "Tiếng Việt" },
  { value: "en", label: "English" },
]

function emptyText(): ClientDownloadGuideText {
  return { zh: "", vi: "", en: "" }
}

function emptyStep(): ClientDownloadGuideStep {
  return { title: emptyText(), desc: emptyText(), note: emptyText() }
}

function stepOf(step: ClientDownloadGuideStep): ClientDownloadGuideStep {
  return {
    title: step.title ?? emptyText(),
    desc: step.desc ?? emptyText(),
    note: step.note ?? emptyText(),
  }
}

function updateText(
  current: ClientDownloadGuideText | undefined,
  language: GuideLanguage,
  value: string
): ClientDownloadGuideText {
  return { ...(current ?? emptyText()), [language]: value }
}

export function ClientDownloadGuideEditor({
  guide,
  onChange,
}: {
  guide: ClientDownloadGuide
  onChange: (guide: ClientDownloadGuide) => void
}) {
  const [language, setLanguage] = useState<GuideLanguage>("zh")
  const steps = guide.steps ?? []

  const updateStep = (
    index: number,
    key: "title" | "desc" | "note",
    value: string
  ) => {
    onChange({
      ...guide,
      steps: steps.map((step, i) =>
        i === index ? { ...step, [key]: updateText(step[key], language, value) } : step
      ),
    })
  }

  const moveStep = (index: number, offset: number) => {
    const target = index + offset
    if (target < 0 || target >= steps.length) return
    const next = [...steps]
    ;[next[index], next[target]] = [next[target], next[index]]
    onChange({ ...guide, steps: next })
  }

  return (
    <div className="grid gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-sm font-medium">{t("编辑安装教程")}</span>
        <div className="flex items-center gap-1 rounded-lg border bg-muted/40 p-1">
          {languages.map(({ value, label }) => (
            <button
              key={value}
              type="button"
              aria-pressed={language === value}
              className={`rounded-md px-2.5 py-1 text-xs font-medium transition-colors ${
                language === value
                  ? "bg-primary text-primary-foreground shadow-sm"
                  : "text-muted-foreground hover:bg-background"
              }`}
              onClick={() => setLanguage(value)}
            >
              {label}
            </button>
          ))}
        </div>
      </div>

      <InputField
        label={t("教程标题")}
        value={guide.title?.[language] ?? ""}
        maxLength={160}
        onChange={(event) =>
          onChange({
            ...guide,
            title: updateText(guide.title, language, event.target.value),
          })
        }
      />
      <TextareaField
        label={t("教程简介")}
        value={guide.intro?.[language] ?? ""}
        rows={2}
        maxLength={1000}
        onChange={(event) =>
          onChange({
            ...guide,
            intro: updateText(guide.intro, language, event.target.value),
          })
        }
      />

      <div className="grid gap-3">
        {steps.map((step, index) => {
          const item = stepOf(step)
          return (
            <div
              key={index}
              className="grid gap-3 rounded-lg border bg-background/60 p-3"
            >
              <div className="flex items-center justify-between gap-2">
                <span className="text-sm font-medium">
                  {t("第 {{index}} 步", { index: index + 1 })}
                </span>
                <div className="flex items-center gap-1">
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    aria-label={t("上移")}
                    title={t("上移")}
                    disabled={index === 0}
                    onClick={() => moveStep(index, -1)}
                  >
                    <ChevronUp aria-hidden />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    aria-label={t("下移")}
                    title={t("下移")}
                    disabled={index === steps.length - 1}
                    onClick={() => moveStep(index, 1)}
                  >
                    <ChevronDown aria-hidden />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="text-destructive"
                    aria-label={t("删除步骤")}
                    title={t("删除步骤")}
                    onClick={() =>
                      onChange({
                        ...guide,
                        steps: steps.filter((_, i) => i !== index),
                      })
                    }
                  >
                    <Trash2 aria-hidden />
                  </Button>
                </div>
              </div>
              <InputField
                label={t("步骤标题")}
                value={item.title[language] ?? ""}
                maxLength={160}
                onChange={(event) =>
                  updateStep(index, "title", event.target.value)
                }
              />
              <TextareaField
                label={t("步骤描述")}
                value={item.desc[language] ?? ""}
                rows={2}
                maxLength={2000}
                onChange={(event) =>
                  updateStep(index, "desc", event.target.value)
                }
              />
              <TextareaField
                label={t("步骤备注")}
                value={item.note?.[language] ?? ""}
                rows={2}
                maxLength={2000}
                placeholder={t("可选；会显示为橙色左边框提示")}
                onChange={(event) =>
                  updateStep(index, "note", event.target.value)
                }
              />
            </div>
          )
        })}
        <div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() =>
              onChange({
                ...guide,
                steps: [...steps, emptyStep()],
              })
            }
          >
            <Plus aria-hidden />
            {t("添加步骤")}
          </Button>
        </div>
      </div>
    </div>
  )
}
