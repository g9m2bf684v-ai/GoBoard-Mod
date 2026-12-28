// Served at /staff/ in production; Vite dev runs at the workspace root.
export const basePath = new URL(/* @vite-ignore */ "..", import.meta.url).pathname
