import createDOMPurify, { type Config } from "dompurify"
import { useMemo, type MouseEventHandler } from "react"
import { cn } from "cn"

const ALLOWED_TAGS = [
  "h1", "h2", "h3", "h4", "h5", "h6",
  "p", "div", "span", "strong", "em", "b", "i", "u", "s",
  "br", "hr", "ol", "ul", "li", "a", "code", "pre", "blockquote",
  "img", "small", "sub", "sup", "table", "thead", "tbody", "tfoot", "tr", "th", "td",
]

const ALLOWED_ATTR = [
  "class", "style", "title", "dir", "lang",
  "href", "target", "rel", "src", "alt", "width", "height", "loading",
  "colspan", "rowspan", "align",
]

const UNSAFE_STYLE = /@import[^;]+;?|(?:expression|url|behavior|binding)\s*\([^)]*\)|(?:javascript|vbscript)\s*:|(?:-moz-binding|behavior)\s*:[^;]+;?/gi

const config: Config = {
  ALLOWED_TAGS,
  ALLOWED_ATTR,
  ALLOW_DATA_ATTR: false,
  ALLOW_ARIA_ATTR: false,
  ALLOW_UNKNOWN_PROTOCOLS: false,
  ALLOWED_URI_REGEXP: /^(?:(?:https?|mailto|tel):|[^a-z]|[a-z+.\-]+(?:[^a-z+.\-:]|$))/i,
  FORBID_TAGS: [
    "script", "iframe", "object", "embed", "form", "input", "button",
    "textarea", "select", "option", "link", "meta", "base", "style",
    "svg", "math", "video", "audio", "source", "track", "canvas", "template",
  ],
  FORBID_CONTENTS: ["script", "style", "iframe", "object", "embed", "svg", "math", "template"],
  SANITIZE_DOM: true,
  RETURN_TRUSTED_TYPE: false,
}

let purifier: ReturnType<typeof createDOMPurify> | undefined

function getPurifier() {
  if (purifier) return purifier
  purifier = createDOMPurify(window)
  purifier.addHook("uponSanitizeAttribute", (_node, data) => {
    if (data.attrName === "style") {
      data.attrValue = data.attrValue.replace(UNSAFE_STYLE, "")
    }
  })
  purifier.addHook("afterSanitizeAttributes", (node) => {
    if (node.tagName === "IMG") {
      const src = node.getAttribute("src") ?? ""
      if (!/^(https?:|\.?\.?\/|data:image\/)/i.test(src)) {
        node.removeAttribute("src")
      }
      node.setAttribute("loading", "lazy")
      node.setAttribute("referrerpolicy", "no-referrer")
    }
    if (node.tagName === "A" && node.getAttribute("target") === "_blank") {
      node.setAttribute("rel", "noopener noreferrer")
    }
  })
  return purifier
}

/** Sanitize tutorial HTML before rendering; scripts, frames, event handlers and unsafe URLs are removed. */
export function sanitizeTutorialHtml(html: string) {
  if (!html.trim()) return ""
  return getPurifier().sanitize(html, config)
}

export function TutorialHtml({
  html,
  dir,
  className,
  onClick,
}: {
  html?: string
  dir?: "ltr" | "rtl"
  className?: string
  onClick?: MouseEventHandler<HTMLDivElement>
}) {
  const sanitized = useMemo(() => sanitizeTutorialHtml(html ?? ""), [html])
  if (!sanitized) return null
  return (
    <div
      dir={dir}
      className={cn("tutorial-html", className)}
      onClick={onClick}
      dangerouslySetInnerHTML={{ __html: sanitized }}
    />
  )
}
