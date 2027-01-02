/** Sorts notes like the server: pinned ones first, then the newest. */
export const byPinAndDate = (a, b) =>
  b.pinned - a.pinned || new Date(b.created_at) - new Date(a.created_at) || b.id - a.id
