// The hash holds the whole route: "#/", "#/notes/3" or "#/notes/3/s2".

export function parseHash(hash) {
  const match = /^#\/notes\/(\d+)(?:\/(s\d+))?$/.exec(hash)
  return match ? { noteId: Number(match[1]), section: match[2] ?? '' } : { noteId: null, section: '' }
}

export function noteHash(id, section = '') {
  return `#/notes/${id}${section && `/${section}`}`
}
