import { useRef, useState } from "react"

import { ApiError } from "../lib/api-client"

export function useAction() {
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string>()
  // 同一操作在 React 重新渲染并禁用按钮之前可能被连点触发两次
  const busy = useRef(false)

  async function run(action: () => Promise<void>): Promise<void> {
    if (busy.current) return
    busy.current = true
    setError(undefined)
    setPending(true)
    try {
      await action()
    } catch (reason) {
      setError(ApiError.messageOf(reason))
    } finally {
      busy.current = false
      setPending(false)
    }
  }

  return { pending, error, setError, run }
}
