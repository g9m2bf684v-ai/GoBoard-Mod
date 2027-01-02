// The backend rewrites the built index.html to the active staff mount
// (/staff/ or /{staff_path}/). Deriving the basename from the module URL keeps
// the router and redirects in sync without a hard-coded /staff prefix.
export function staffPathFromBasePath(base: string): string {
  return base.split("/").filter(Boolean).at(-1) ?? ""
}

export const basePath = new URL(/* @vite-ignore */ "..", import.meta.url).pathname

export const staffPath =
  (import.meta.env.VITE_STAFF_PATH as string | undefined)
    ?.trim()
    .replace(/^\/+|\/+$/g, "") ||
  staffPathFromBasePath(basePath) ||
  "staff"
