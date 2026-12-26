/** The file name in a Content-Disposition header. */
export function fileName(header, fallback) {
  const encoded = /filename\*=utf-8''([^;]+)/i.exec(header ?? '')?.[1]
  if (encoded) return decodeURIComponent(encoded)
  const [, quoted, plain] = /filename=(?:"((?:[^"\\]|\\.)*)"|([^;\s]+))/i.exec(header ?? '') ?? []
  return quoted?.replace(/\\(.)/g, '$1') ?? plain ?? fallback
}

/** Opens a saved note in the Obsidian program. */
export const obsidianLink = (path) => `obsidian://open?path=${encodeURIComponent(path)}`
